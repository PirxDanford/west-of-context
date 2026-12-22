package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/gameui"
	"github.com/PirxDanford/west-of-context/internal/mcpserver"
	"github.com/PirxDanford/west-of-context/internal/mcptransport"
	"github.com/PirxDanford/west-of-context/internal/storylib"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	mcpServerVersion = "1.0.0"
	gameVersion      = game.CurrentGameVersion
	// Below the ephemeral port ranges of Windows (49152+) and Linux (32768+), so random client ports cannot take it.
	defaultMCPPort = 31415
)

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
	mcpOnly := flag.Bool("mcp-only", false, "run the stdio MCP server without opening the native game window")
	contentDir := flag.String("content-dir", "", "storyline content directory (overrides WEST_OF_CONTEXT_CONTENT_DIR)")
	installStoryDir := flag.String("install-story-dir", "", "validate and install a source.json storyline directory, then exit")
	replaceStory := flag.Bool("replace-story", false, "allow -install-story-dir to replace an installed story with the same ID")
	playtestPackage := flag.String("playtest-package", "", "open this .wocstory package as an isolated temporary test game")
	flag.Parse()

	root := *contentDir
	if root == "" {
		var err error
		root, err = storylib.DefaultRoot()
		if err != nil {
			return err
		}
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
		if *playtestPackage != "" {
			return &usageError{message: "-install-story-dir cannot be combined with -playtest-package"}
		}
		result, err := library.InstallDirectory(*installStoryDir, *replaceStory)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			return err
		}
		return nil
	}
	if *replaceStory {
		return &usageError{message: "-replace-story requires -install-story-dir"}
	}
	if *playtestPackage != "" && *mcpOnly {
		return &usageError{message: "-playtest-package requires the desktop game app"}
	}

	var playtestStory *game.Storyline
	playtestDir := ""
	if *playtestPackage != "" {
		document, err := library.OpenPackageFile(*playtestPackage)
		if err != nil {
			return err
		}
		playtestStory = &document.Story
		playtestDir, err = os.MkdirTemp("", "west-of-context-game-test-*")
		if err != nil {
			return fmt.Errorf("create isolated test-game directory: %w", err)
		}
		defer func() {
			if err := os.RemoveAll(playtestDir); err != nil {
				runErr = errors.Join(runErr, fmt.Errorf("remove isolated test-game directory: %w", err))
			}
		}()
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
	server := mcpserver.NewWithLibrary(engine, mcpServerVersion, library, uiController)

	if !*mcpOnly {
		portFile := filepath.Join(filepath.Dir(library.Root()), "mcp-port.txt")
		pairingToken, err := mcptransport.LoadPairingToken(nil)
		var httpService *mcptransport.HTTPService
		connectionMessage := "MCP listener is unavailable. Check the OS credential store and restart the app."
		if err == nil {
			mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
				return server.Server
			}, &mcp.StreamableHTTPOptions{
				JSONResponse:        true,
				SessionTimeout:      30 * time.Minute,
				MaxRequestBodyBytes: 16 << 20,
			})
			httpService = mcptransport.NewHTTPService(mcpHandler, pairingToken)
			httpService.SetPreferredPort(preferredMCPPort(portFile))
			if startErr := httpService.Start(); startErr != nil {
				fmt.Fprintln(os.Stderr, startErr)
				connectionMessage = "MCP listener could not start. Check local port availability and restart the app."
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
				if httpService == nil {
					return gameui.ConnectionStatus{Message: connectionMessage}
				}
				status := httpService.Status()
				return gameui.ConnectionStatus{
					Port: status.Port, Listening: status.Listening, LANEnabled: status.LANEnabled,
					LocalURL: status.LocalURL, LANURLs: status.LANURLs, Message: status.Message,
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
				return pairingToken.Rotate()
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
		}
		window := gameui.NewWailsWindow(engine, controller, connectionActions)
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
