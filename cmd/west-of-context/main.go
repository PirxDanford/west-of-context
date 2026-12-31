package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/gameui"
	"github.com/PirxDanford/west-of-context/internal/librarylock"
	"github.com/PirxDanford/west-of-context/internal/localbridge"
	"github.com/PirxDanford/west-of-context/internal/mcpserver"
	"github.com/PirxDanford/west-of-context/internal/mcptransport"
	"github.com/PirxDanford/west-of-context/internal/storylib"
)

const (
	// Below the ephemeral port ranges of Windows (49152+) and Linux (32768+), so random client ports cannot take it.
	defaultMCPPort = 31415
)

var bridgeStore localbridge.Store = localbridge.SystemStore{}

// preferredMCPPort keeps the MCP endpoint stable across launches so client configs stay valid.
// Order: WEST_OF_CONTEXT_MCP_PORT, the port saved from the window, then the default.
func preferredMCPPort(settingsFile string) int {
	if value := os.Getenv("WEST_OF_CONTEXT_MCP_PORT"); value != "" {
		if port, err := strconv.Atoi(value); err == nil && port >= 0 && port < 65536 {
			return port
		}
	}
	if data, err := os.ReadFile(settingsFile); err == nil {
		if port, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && port > 0 && port < 65536 {
			return port
		}
	}
	return defaultMCPPort
}

type usageError struct {
	message string
}

func (e *usageError) Error() string {
	return e.message
}

func preparePlaytest(library *storylib.Library, packagePath, tempDir, gameVersion string) (*storylib.Library, game.Storyline, error) {
	document, err := library.OpenPackageFile(packagePath)
	if err != nil {
		return nil, game.Storyline{}, err
	}
	isolated, err := storylib.New(filepath.Join(tempDir, "storylines"), gameVersion)
	if err != nil {
		return nil, game.Storyline{}, fmt.Errorf("create isolated test story library: %w", err)
	}
	return isolated, document.Story, nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		exitCode := 1
		var usageErr *usageError
		if errors.As(err, &usageErr) {
			exitCode = 2
		}
		os.Exit(exitCode)
	}
}

func run() (runErr error) {
	showVersion := flag.Bool("version", false, "print the product version and exit")
	mcpOnly := flag.Bool("mcp-only", false, "run the stdio MCP server without opening the native game window")
	contentDir := flag.String("content-dir", "", "storyline content directory (overrides WEST_OF_CONTEXT_CONTENT_DIR)")
	installStoryDir := flag.String("install-story-dir", "", "validate and install a source.json storyline directory, then exit")
	replaceStory := flag.Bool("replace-story", false, "allow -install-story-dir to replace an installed story with the same ID and version")
	playtestPackage := flag.String("playtest-package", "", "open this .wocstory package as an isolated temporary test game")
	flag.Parse()
	if *showVersion {
		fmt.Println(game.CurrentGameVersion)
		return nil
	}

	gameVersion := game.CurrentGameVersion

	root := *contentDir
	if root == "" {
		var err error
		root, err = storylib.DefaultRoot()
		if err != nil {
			return err
		}
	}
	if *installStoryDir != "" && *playtestPackage != "" {
		return &usageError{message: "-install-story-dir cannot be combined with -playtest-package"}
	}
	if *replaceStory && *installStoryDir == "" {
		return &usageError{message: "-replace-story requires -install-story-dir"}
	}
	if *playtestPackage != "" && *mcpOnly {
		return &usageError{message: "-playtest-package requires the desktop game app"}
	}
	if *playtestPackage == "" {
		libraryOwner, err := librarylock.Acquire(root, filepath.Join(filepath.Dir(root), "games"))
		if err != nil {
			if *mcpOnly && errors.Is(err, librarylock.ErrInUse) {
				ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
				defer stop()
				if proxyErr := localbridge.Proxy(ctx, root, bridgeStore, os.Stdin, os.Stdout); proxyErr != nil && ctx.Err() == nil {
					return fmt.Errorf("game library is in use and the local desktop bridge is unavailable: %w", proxyErr)
				}
				return nil
			}
			return fmt.Errorf("cannot open the game library; close the other game or stdio process first: %w", err)
		}
		defer func() {
			if err := libraryOwner.Close(); err != nil {
				runErr = errors.Join(runErr, fmt.Errorf("release game library lock: %w", err))
			}
		}()
	}
	library, err := storylib.New(root, gameVersion)
	if err != nil {
		return err
	}
	if *playtestPackage == "" {
		if err := library.SeedDefault(); err != nil {
			return err
		}
	}
	if *installStoryDir != "" {
		result, err := library.InstallDirectory(*installStoryDir, *replaceStory)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			return err
		}
		return nil
	}
	var playtestStory *game.Storyline
	playtestDir := ""
	if *playtestPackage != "" {
		playtestDir, err = os.MkdirTemp("", "west-of-context-game-test-*")
		if err != nil {
			return fmt.Errorf("create isolated test-game directory: %w", err)
		}
		defer func() {
			if err := os.RemoveAll(playtestDir); err != nil {
				runErr = errors.Join(runErr, fmt.Errorf("remove isolated test-game directory: %w", err))
			}
		}()
		var story game.Storyline
		library, story, err = preparePlaytest(library, *playtestPackage, playtestDir, gameVersion)
		if err != nil {
			return err
		}
		playtestStory = &story
	}

	engine := game.NewEngine(gameVersion)
	saveDir := filepath.Join(filepath.Dir(root), "games")
	if playtestDir != "" {
		saveDir = filepath.Join(playtestDir, "games")
	}
	if err := engine.EnablePersistence(saveDir); err != nil {
		return err
	}
	controller := gameui.NewController()
	if playtestStory != nil {
		summary, err := engine.StartGame(*playtestStory)
		if err != nil {
			return fmt.Errorf("start temporary test game: %w", err)
		}
		controller.ShowGame(summary.ID)
	}
	var uiController *gameui.Controller
	if !*mcpOnly {
		uiController = controller
	}
	server := mcpserver.NewWithLibrary(engine, gameVersion, library, uiController)

	if !*mcpOnly {
		portFile := filepath.Join(filepath.Dir(library.Root()), "mcp-port.txt")
		admission := mcptransport.NewAdmission()
		var bridge *localbridge.Bridge
		if playtestStory == nil {
			var bridgeErr error
			bridge, bridgeErr = localbridge.Start(root, bridgeStore, server.Server, admission, mcpserver.MaxHTTPRequestBytes)
			if bridgeErr != nil {
				return fmt.Errorf("start the local MCP bridge: %w", bridgeErr)
			}
			defer func() {
				if err := bridge.Close(); err != nil {
					runErr = errors.Join(runErr, fmt.Errorf("stop the local MCP bridge: %w", err))
				}
			}()
		}
		pairingToken, err := mcptransport.LoadPairingToken(nil)
		var httpService *mcptransport.HTTPService
		connectionMessage := "MCP listener is unavailable. Check the OS credential store and restart the app."
		connectionError := gameui.ConnectionErrorCredentialStore
		if err == nil {
			localServer := mcpserver.NewHTTPWithLibrary(engine, gameVersion, library, uiController, true)
			nonlocalServer := mcpserver.NewHTTPWithLibrary(engine, gameVersion, library, uiController, false)
			mcpHandler := mcpserver.NewHTTPHandler(localServer, nonlocalServer)
			httpService = mcptransport.NewHTTPServiceWithAdmission(mcpHandler, pairingToken, admission)
			httpService.SetPreferredPort(preferredMCPPort(portFile))
			if startErr := httpService.Start(); startErr != nil {
				fmt.Fprintln(os.Stderr, startErr)
				connectionMessage = "MCP listener could not start. Check local port availability and restart the app."
				connectionError = gameui.ConnectionErrorListenerStart
				httpService = nil
			}
		} else {
			fmt.Fprintln(os.Stderr, "MCP credential setup failed:", err)
		}
		if httpService != nil {
			defer httpService.Close()
		}
		connectionActions := gameui.ConnectionActions{
			Status: func() gameui.ConnectionStatus {
				selected, pending := admission.Status()
				bridgeError := ""
				if bridge != nil && bridge.Err() != nil {
					bridgeError = "Local stdio bridge stopped. Restart the app before using stdio clients."
				}
				var approval *gameui.ConnectionApproval
				if pending != nil {
					approval = &gameui.ConnectionApproval{ID: pending.ID, Current: pending.Current, Address: pending.Address}
				}
				if httpService == nil {
					return gameui.ConnectionStatus{
						Message: connectionMessage, ErrorCategory: connectionError,
						SelectedPeer: selected, Approval: approval, BridgeError: bridgeError,
					}
				}
				status := httpService.Status()
				var category gameui.ConnectionErrorCategory
				if !status.Listening {
					category = gameui.ConnectionErrorListenerStopped
				}
				return gameui.ConnectionStatus{
					Port: status.Port, Listening: status.Listening, LANEnabled: status.LANEnabled,
					LocalURL: status.LocalURL, LANURLs: status.LANURLs, Message: status.Message, ErrorCategory: category,
					SelectedPeer: selected, Approval: approval, BridgeError: bridgeError,
				}
			},
			CopySetup: func(useLAN bool) (string, error) {
				if httpService == nil {
					return "", fmt.Errorf("MCP listener is unavailable")
				}
				return httpService.ClientSetup(useLAN, pairingToken)
			},
			RotateToken: func() error {
				if pairingToken == nil {
					return fmt.Errorf("MCP pairing token is unavailable")
				}
				return admission.Reset(pairingToken.Rotate)
			},
			RevokeToken: func() error {
				if pairingToken == nil {
					return fmt.Errorf("MCP pairing token is unavailable")
				}
				return admission.Reset(pairingToken.Revoke)
			},
			SetPort: func(port int) error {
				if httpService == nil {
					return fmt.Errorf("MCP listener is unavailable")
				}
				if err := httpService.SetPort(port); err != nil {
					return err
				}
				return os.WriteFile(portFile, []byte(strconv.Itoa(port)), 0o644)
			},
			SetLANAccess: func(enabled bool) error {
				if httpService == nil {
					return fmt.Errorf("MCP listener is unavailable")
				}
				return httpService.SetLANEnabled(enabled)
			},
			Decide:  admission.Decide,
			Release: func() error { return admission.Reset(nil) },
		}
		window := gameui.NewWailsWindow(engine, controller, connectionActions)
		if playtestStory != nil {
			window.EnablePlaytestControls()
		}
		if err := window.Run(); err != nil {
			return err
		}
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := server.Run(ctx); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}
