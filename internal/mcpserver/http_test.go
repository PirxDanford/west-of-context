package mcpserver

import (
	"context"
	"net/http"
	"testing"

	"github.com/PirxDanford/west-of-context/internal/game"
	"github.com/PirxDanford/west-of-context/internal/mcptransport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

type testSecretStore struct {
	value string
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
	server := New(engine, "0.1.0", map[string]game.Storyline{"demo": testStory()})
	token, err := mcptransport.LoadPairingToken(&testSecretStore{})
	if err != nil {
		t.Fatalf("LoadPairingToken() error = %v", err)
	}
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server.Server
	}, &mcp.StreamableHTTPOptions{JSONResponse: true})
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
}
