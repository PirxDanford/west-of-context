package mcpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/gameui"
	"github.com/PirxDanford/west-of-context/internal/mcptransport"
	"github.com/PirxDanford/west-of-context/internal/storylib"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

type testSecretStore struct {
	value string
}

func TestHTTPHandlerClassifiesTransportPeer(t *testing.T) {
	for _, test := range []struct {
		name       string
		remoteAddr string
		local      bool
	}{
		{"ipv4 loopback", "127.0.0.1:1234", true},
		{"ipv6 loopback", "[::1]:1234", true},
		{"mapped loopback", "[::ffff:127.0.0.1]:1234", true},
		{"nonlocal", "192.0.2.1:1234", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine := game.NewEngine(game.CurrentGameVersion)
			library, err := storylib.New(t.TempDir(), game.CurrentGameVersion)
			if err != nil {
				t.Fatal(err)
			}
			ui := gameui.NewController()
			local := NewHTTPWithLibrary(engine, game.CurrentGameVersion, library, ui, true)
			nonlocal := NewHTTPWithLibrary(engine, game.CurrentGameVersion, library, ui, false)
			handler := NewHTTPHandler(local, nonlocal)
			httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.RemoteAddr = test.remoteAddr
				r.Header.Set("X-Forwarded-For", "127.0.0.1")
				handler.ServeHTTP(w, r)
			}))
			defer httpServer.Close()

			client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
			session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
				Endpoint: httpServer.URL, DisableStandaloneSSE: true, MaxRetries: -1,
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			tools, err := session.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"preview_story_import", "install_storyline", "remove_storyline"} {
				if hasTool(tools.Tools, name) {
					t.Errorf("HTTP exposed stdio-only tool %q", name)
				}
				result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
					Name: name, Arguments: map[string]any{},
				})
				if err == nil && (result == nil || !result.IsError) {
					t.Errorf("HTTP accepted stdio-only tool %q", name)
				}
			}
			started, err := engine.StartGame(testStory())
			if err != nil {
				t.Fatal(err)
			}
			result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "display_game_image",
				Arguments: map[string]any{
					"game_id": started.ID, "state_revision": started.StateRevision, "image_path": "relative.png",
				},
			})
			if err != nil || !result.IsError {
				t.Fatalf("display_game_image = (%#v, %v)", result, err)
			}
			if len(result.Content) == 0 {
				t.Fatal("tool error has no content")
			}
			content, ok := result.Content[0].(*mcp.TextContent)
			if !ok {
				t.Fatalf("unexpected tool error content: %#v", result.Content)
			}
			message := content.Text
			if test.local && !strings.Contains(message, "must be absolute") {
				t.Fatalf("loopback was not classified as local: %s", message)
			}
			if !test.local && !strings.Contains(message, "only to local clients") {
				t.Fatalf("nonlocal peer was not rejected: %s", message)
			}
		})
	}
}

func TestHTTPHandlerBoundsNewSessions(t *testing.T) {
	server := New(game.NewEngine("1.0.0"), "1.0.0", nil)
	for i := 0; i < maxHTTPSessions; i++ {
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		session, err := server.Connect(context.Background(), serverTransport, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		clientConn, err := clientTransport.Connect(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer clientConn.Close()
	}
	handler := NewHTTPHandler(server, New(game.NewEngine("1.0.0"), "1.0.0", nil))
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", strings.NewReader("{}"))
	request.RemoteAddr = "127.0.0.1:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("new session at limit = %d, want 429", response.Code)
	}
}

func TestHTTPHandlerNegotiatesSupportedProtocolVersions(t *testing.T) {
	engine := game.NewEngine(game.CurrentGameVersion)
	library, err := storylib.New(t.TempDir(), game.CurrentGameVersion)
	if err != nil {
		t.Fatal(err)
	}
	ui := gameui.NewController()
	handler := NewHTTPHandler(
		NewHTTPWithLibrary(engine, game.CurrentGameVersion, library, ui, true),
		NewHTTPWithLibrary(engine, game.CurrentGameVersion, library, ui, false),
	)
	token, err := mcptransport.LoadPairingToken(&testSecretStore{})
	if err != nil {
		t.Fatal(err)
	}
	service := mcptransport.NewHTTPService(handler, token)
	if err := service.Start(); err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	for _, test := range []struct{ requested, expected string }{
		{"2025-03-26", "2025-03-26"},
		{"2025-06-18", "2025-06-18"},
		{"2025-11-25", "2025-11-25"},
		{"2026-07-28", "2025-11-25"},
	} {
		t.Run(test.requested, func(t *testing.T) {
			client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
			session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
				Endpoint:             service.Status().LocalURL,
				HTTPClient:           &http.Client{Transport: bearerRoundTripper{token: token.Current()}},
				DisableStandaloneSSE: true, MaxRetries: -1,
			}, &mcp.ClientSessionOptions{ProtocolVersion: test.requested})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if got := session.InitializeResult().ProtocolVersion; got != test.expected {
				t.Fatalf("negotiated protocol %q, want %q", got, test.expected)
			}
			tools, err := session.ListTools(context.Background(), nil)
			if err != nil || !hasTool(tools.Tools, "start_game") {
				t.Fatalf("list tools = (%#v, %v)", tools, err)
			}
		})
	}
}

func (s *testSecretStore) Get(_, _ string) (string, error) {
	if s.value == "" {
		return "", keyring.ErrNotFound
	}
	return s.value, nil
}

func (s *testSecretStore) Set(_, _, value string) error {
	s.value = value
	return nil
}

func (s *testSecretStore) Delete(_, _ string) error {
	s.value = ""
	return nil
}

type bearerRoundTripper struct {
	token string
}

func (r bearerRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	copy := request.Clone(request.Context())
	copy.Header.Set("Authorization", "Bearer "+r.token)
	return http.DefaultTransport.RoundTrip(copy)
}

func TestAuthenticatedStreamableHTTPMCPConnection(t *testing.T) {
	engine := game.NewEngine("0.3.0")
	stories := map[string]game.Storyline{"demo": testStory()}
	token, err := mcptransport.LoadPairingToken(&testSecretStore{})
	if err != nil {
		t.Fatalf("LoadPairingToken() error = %v", err)
	}

	handler := NewHTTPHandler(
		newServer(engine, "0.1.0", stories, nil, nil, false, true),
		newServer(engine, "0.1.0", stories, nil, nil, false, false),
	)
	service := mcptransport.NewHTTPService(handler, token)
	if err := service.Start(); err != nil {
		t.Fatalf("HTTPService.Start() error = %v", err)
	}
	t.Cleanup(func() { _ = service.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-player-client", Version: "1.0.0"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             service.Status().LocalURL,
		HTTPClient:           &http.Client{Transport: bearerRoundTripper{token: token.Current()}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("client.Connect(authenticated HTTP) error = %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools(authenticated HTTP) error = %v", err)
	}
	if !hasTool(tools.Tools, "get_game_context") || !hasTool(tools.Tools, "start_game") {
		t.Fatalf("HTTP tool list missing core tools: %#v", tools.Tools)
	}
	started, err := engine.StartGame(testStory())
	if err != nil {
		t.Fatal(err)
	}
	media := bytes.Repeat([]byte{1}, maxGameAudioBytes)
	if _, err := engine.AddPresentationArtifact(started.ID, started.StateRevision, "audio/wav", media, false, 1); err != nil {
		t.Fatal(err)
	}
	save, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(save)
	if len(encoded) <= 16<<20 {
		t.Fatal("test save must exceed the previous HTTP request limit")
	}
	restored := callTool[game.GameSummary](t, session, "load_game", map[string]any{"save_base64": encoded})
	artifact, err := engine.GetPresentationArtifact(restored.ID, 1)
	if err != nil || !bytes.Equal(artifact.Data, media) {
		t.Fatalf("restored HTTP save media length = %d, error = %v", len(artifact.Data), err)
	}
}

func TestMaximumSaveOverHTTP(t *testing.T) {
	if os.Getenv("WOC_TEST_MAX_PAYLOAD") != "1" {
		t.Skip("set WOC_TEST_MAX_PAYLOAD=1 to run the maximum-size save test")
	}
	engine := game.NewEngine(game.CurrentGameVersion)
	started, err := engine.StartGame(testStory())
	if err != nil {
		t.Fatal(err)
	}
	save, err := engine.ExportSave(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	overLimit := bytes.Repeat([]byte(" "), game.MaxSaveBytes+1)
	padded := overLimit[:game.MaxSaveBytes]
	copy(padded, save)
	encoded := base64.StdEncoding.EncodeToString(padded)
	padded = nil
	stories := map[string]game.Storyline{"demo": testStory()}
	handler := NewHTTPHandler(
		newServer(engine, game.CurrentGameVersion, stories, nil, nil, false, true),
		newServer(engine, game.CurrentGameVersion, stories, nil, nil, false, false),
	)
	token, err := mcptransport.LoadPairingToken(&testSecretStore{})
	if err != nil {
		t.Fatal(err)
	}
	service := mcptransport.NewHTTPService(handler, token)
	if err := service.Start(); err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             service.Status().LocalURL,
		HTTPClient:           &http.Client{Transport: bearerRoundTripper{token: token.Current()}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	restored := callTool[game.GameSummary](t, session, "load_game", map[string]any{"save_base64": encoded})
	if restored.ID == "" || restored.ID == started.ID {
		t.Fatalf("maximum-size save restored as %#v", restored)
	}
	if _, err := engine.GetGameContext(restored.ID); err != nil {
		t.Fatalf("restored maximum-size save is unavailable: %v", err)
	}
	encoded = base64.StdEncoding.EncodeToString(overLimit)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "load_game", Arguments: map[string]any{"save_base64": encoded},
	})
	if err != nil || !result.IsError {
		t.Fatalf("oversized save result = (%v, %v), want a tool error", result, err)
	}
	if games := engine.ListGames(); len(games) != 2 {
		t.Fatalf("oversized save changed the game library: %d games", len(games))
	}
}
