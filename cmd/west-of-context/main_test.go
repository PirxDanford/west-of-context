package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/librarylock"
	"github.com/PirxDanford/west-of-context/internal/localbridge"
	"github.com/PirxDanford/west-of-context/internal/mcptransport"
	"github.com/PirxDanford/west-of-context/internal/storyauthor"
	"github.com/PirxDanford/west-of-context/internal/storylib"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestPreparePlaytestUsesIsolatedLibrary(t *testing.T) {
	base := t.TempDir()
	library, err := storylib.New(filepath.Join(base, "stories"), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	document, err := storyauthor.NewPackageDocument(storyauthor.TemplateEmpty, game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	packagePath := filepath.Join(base, "draft.wocstory")
	if _, err := library.ExportPackageFile(packagePath, document); err != nil {
		t.Fatal(err)
	}
	tempDir := filepath.Join(base, "playtest")
	isolated, story, err := preparePlaytest(library, packagePath, tempDir, game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	if story.ID != document.Story.ID || len(story.PackageData) == 0 {
		t.Fatal("playtest did not load the complete validated story package")
	}
	if _, err := isolated.InstallDocument(document, false); err != nil {
		t.Fatal(err)
	}
	if len(library.List().Stories) != 0 {
		t.Fatal("installing in the playtest modified the real library")
	}
	if len(isolated.List().Stories) != 1 {
		t.Fatal("the test story was not installed in the isolated library")
	}
}

type testBridgeStore struct{ path string }

func (s testBridgeStore) Get(_, _ string) (string, error) {
	data, err := os.ReadFile(s.path)
	return string(data), err
}

func (s testBridgeStore) Set(_, _, value string) error {
	return os.WriteFile(s.path, []byte(value), 0o600)
}

func (s testBridgeStore) Delete(_, _ string) error {
	return os.Remove(s.path)
}

func TestStdioBridgeHelper(t *testing.T) {
	if os.Getenv("WOC_TEST_BRIDGE_HELPER") != "1" {
		return
	}
	bridgeStore = testBridgeStore{path: os.Getenv("WOC_TEST_BRIDGE_STORE")}
	flag.CommandLine = flag.NewFlagSet("west-of-context", flag.ContinueOnError)
	os.Args = []string{"west-of-context", "-mcp-only", "-content-dir", os.Getenv("WOC_TEST_BRIDGE_ROOT")}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestStdioProcessUsesRunningDesktopBridge(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "stories")
	owner, err := librarylock.Acquire(root, filepath.Join(base, "games"))
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	store := testBridgeStore{path: filepath.Join(base, "bridge-endpoint")}
	server := mcp.NewServer(&mcp.Implementation{Name: "test-owner", Version: "1.0.0"}, nil)
	type input struct {
		Value string `json:"value"`
	}
	type output struct {
		Value string `json:"value"`
	}
	mcp.AddTool(server, &mcp.Tool{Name: "bridge_probe"}, func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, output, error) {
		return nil, output{Value: in.Value}, nil
	})
	bridge, err := localbridge.Start(root, store, server, mcptransport.NewAdmission(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := bridge.Close(); err != nil {
			t.Errorf("close bridge: %v", err)
		}
	}()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-test.run=^TestStdioBridgeHelper$")
	command.Env = append(os.Environ(),
		"WOC_TEST_BRIDGE_HELPER=1",
		"WOC_TEST_BRIDGE_ROOT="+root,
		"WOC_TEST_BRIDGE_STORE="+store.path,
	)
	command.Stderr = os.Stderr
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "bridge_probe", Arguments: map[string]any{"value": "ok"},
	})
	if err != nil || result.IsError {
		t.Fatalf("bridged tool call = (%#v, %v)", result, err)
	}
	if err := session.Close(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("close stdio client: %v", err)
	}
}
