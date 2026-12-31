package localbridge

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/librarylock"
	"github.com/PirxDanford/west-of-context/internal/mcpserver"
	"github.com/PirxDanford/west-of-context/internal/mcptransport"
	"github.com/PirxDanford/west-of-context/internal/storylib"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type memoryStore struct {
	mu     sync.Mutex
	values map[string]string
}

func TestBridgeImportsOnlyAfterLocalTakeover(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "stories")
	owner, err := librarylock.Acquire(root, filepath.Join(base, "games"))
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if _, err := librarylock.Acquire(root, filepath.Join(base, "games")); !errors.Is(err, librarylock.ErrInUse) {
		t.Fatalf("second writer was not excluded: %v", err)
	}
	library, err := storylib.New(root, game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	server := mcpserver.NewWithLibrary(game.NewEngine(game.CurrentGameVersion), game.CurrentGameVersion, library, nil)
	store := &memoryStore{values: make(map[string]string)}
	admission := mcptransport.NewAdmission()
	bridge, err := Start(root, store, server.Server, admission, mcpserver.MaxHTTPRequestBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	remoteResult := make(chan func(), 1)
	go func() {
		done, _ := admission.Begin(ctx, netip.MustParseAddr("192.0.2.1"), nil)
		remoteResult <- done
	}()
	remoteApproval := waitPending(t, ctx, admission)
	if err := admission.Decide(remoteApproval.ID, true); err != nil {
		t.Fatal(err)
	}
	remoteDone := <-remoteResult
	if remoteDone == nil {
		t.Fatal("remote was not admitted")
	}
	remoteDone()
	stdinReader, clientWriter := io.Pipe()
	clientReader, stdoutWriter := io.Pipe()
	defer stdinReader.Close()
	defer clientWriter.Close()
	defer clientReader.Close()
	defer stdoutWriter.Close()
	proxyDone := make(chan error, 1)
	go func() { proxyDone <- Proxy(ctx, root, store, stdinReader, stdoutWriter) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	type clientResult struct {
		session *mcp.ClientSession
		err     error
	}
	clientDone := make(chan clientResult, 1)
	go func() {
		session, err := client.Connect(ctx, &mcp.IOTransport{Reader: clientReader, Writer: clientWriter}, nil)
		clientDone <- clientResult{session, err}
	}()
	approval := waitPending(t, ctx, admission)
	if approval.Current != "192.0.2.1" || approval.Address != "127.0.0.1" {
		t.Fatalf("local takeover approval = %#v", approval)
	}
	if len(library.List().Stories) != 0 {
		t.Fatal("library changed before takeover approval")
	}
	if err := admission.Decide(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	connected := <-clientDone
	if connected.err != nil {
		t.Fatal(connected.err)
	}
	session := connected.session
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tools.Tools {
		found = found || tool.Name == "install_storyline"
	}
	if !found {
		t.Fatal("bridged stdio did not advertise story import")
	}
	storyID := "1c2b3a49-5d6e-4f70-8123-abcdef012345"
	source, err := json.Marshal(map[string]any{
		"manifest": map[string]any{
			"format_version": "1.0.0", "story_id": storyID, "story_version": "1.0.0",
			"title": "Bridge Test", "language": "en", "minimum_game_version": game.CurrentGameVersion,
		},
		"story": map[string]any{
			"id": storyID, "version": "1.0.0", "title": "Bridge Test", "start_location": "room",
			"locations": map[string]any{"room": map[string]any{"id": "room", "name": "Room"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "install_storyline", Arguments: map[string]any{"source_json": string(source)},
	})
	if err != nil || result.IsError {
		t.Fatalf("bridged install = (%#v, %v)", result, err)
	}
	if len(library.List().Stories) != 1 {
		t.Fatal("bridged install did not update the owner's library")
	}
	_ = session.Close()
	_ = clientWriter.Close()
	select {
	case err := <-proxyDone:
		if err != nil {
			t.Fatalf("proxy: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("proxy did not stop")
	}
}

func TestMaximumSaveThroughBridge(t *testing.T) {
	if os.Getenv("WOC_TEST_MAX_PAYLOAD") != "1" {
		t.Skip("set WOC_TEST_MAX_PAYLOAD=1 to run the maximum-size save test")
	}
	base := t.TempDir()
	root := filepath.Join(base, "stories")
	for _, directory := range []string{root, filepath.Join(base, "games")} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	library, err := storylib.New(root, game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	engine := game.NewEngine(game.CurrentGameVersion)
	started, err := engine.StartGame(game.Storyline{
		ID: "demo", Version: "1.0.0", Title: "Demo", StartLocation: "room",
		Locations: map[string]game.Location{"room": {ID: "room", Name: "Room"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	save, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	padded := bytes.Repeat([]byte(" "), game.MaxSaveBytes)
	copy(padded, save)
	encoded := base64.StdEncoding.EncodeToString(padded)
	padded = nil
	server := mcpserver.NewWithLibrary(engine, game.CurrentGameVersion, library, nil)
	store := &memoryStore{values: make(map[string]string)}
	bridge, err := Start(root, store, server.Server, mcptransport.NewAdmission(), mcpserver.MaxHTTPRequestBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	stdinReader, clientWriter := io.Pipe()
	clientReader, stdoutWriter := io.Pipe()
	defer stdinReader.Close()
	defer clientWriter.Close()
	defer clientReader.Close()
	defer stdoutWriter.Close()
	proxyDone := make(chan error, 1)
	go func() { proxyDone <- Proxy(ctx, root, store, stdinReader, stdoutWriter) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: clientReader, Writer: clientWriter}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "load_game", Arguments: map[string]any{"save_base64": encoded},
	})
	if err != nil || result.IsError {
		t.Fatalf("load maximum-size save through bridge: result=%v error=%v", result, err)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var restored game.GameSummary
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.ID == "" || restored.ID == started.ID {
		t.Fatalf("maximum-size save restored as %#v", restored)
	}
	if _, err := engine.GetGameContext(restored.ID); err != nil {
		t.Fatalf("restored maximum-size save is unavailable: %v", err)
	}
	_ = session.Close()
	_ = clientWriter.Close()
	select {
	case err := <-proxyDone:
		if err != nil {
			t.Fatalf("proxy: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("proxy did not stop")
	}
}

func waitPending(t *testing.T, ctx context.Context, admission *mcptransport.Admission) *mcptransport.Approval {
	t.Helper()
	for {
		_, approval := admission.Status()
		if approval != nil {
			return approval
		}
		select {
		case <-ctx.Done():
			t.Fatal("approval did not appear")
		case <-time.After(time.Millisecond):
		}
	}
}

func (s *memoryStore) Get(service, user string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.values[service+"\x00"+user]
	if !ok {
		return "", errors.New("bridge not found")
	}
	return value, nil
}

func (s *memoryStore) Set(service, user, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[service+"\x00"+user] = value
	return nil
}

func (s *memoryStore) Delete(service, user string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, service+"\x00"+user)
	return nil
}

func TestBridgeProxiesStdioToOwner(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "stories")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "games"), 0o700); err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "test-owner", Version: "1.0.0"}, nil)
	type input struct {
		Value string `json:"value"`
	}
	type output struct {
		Value string `json:"value"`
	}
	mcp.AddTool(server, &mcp.Tool{Name: "local_only"}, func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, output, error) {
		return nil, output{Value: in.Value}, nil
	})
	store := &memoryStore{values: make(map[string]string)}
	admission := mcptransport.NewAdmission()
	bridge, err := Start(root, store, server, admission, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := bridge.Close(); err != nil {
			t.Errorf("close bridge: %v", err)
		}
	}()
	stdinReader, clientWriter := io.Pipe()
	clientReader, stdoutWriter := io.Pipe()
	defer stdinReader.Close()
	defer clientWriter.Close()
	defer clientReader.Close()
	defer stdoutWriter.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	proxyDone := make(chan error, 1)
	go func() { proxyDone <- Proxy(ctx, root, store, stdinReader, stdoutWriter) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: clientReader, Writer: clientWriter}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "local_only", Arguments: map[string]any{"value": "ok"}})
	if err != nil || result.IsError {
		t.Fatalf("local bridge tool call = (%#v, %v)", result, err)
	}
	if selected, _ := admission.Status(); selected != "127.0.0.1" {
		t.Fatalf("bridge admission selected %q", selected)
	}
	_ = session.Close()
	_ = clientWriter.Close()
	select {
	case err := <-proxyDone:
		if err != nil {
			t.Fatalf("proxy: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("proxy did not stop")
	}
}
