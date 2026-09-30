package mcptransport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireBearerToken(t *testing.T) {
	called := false
	handler := RequireBearerToken("expected-token", http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		called = true
		writer.WriteHeader(http.StatusNoContent)
	}))

	for _, authorization := range []string{"", "Bearer wrong-token", "expected-token"} {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("authorization %q status = %d, want %d", authorization, response.Code, http.StatusUnauthorized)
		}
	}
	if called {
		t.Fatal("downstream MCP handler was called without a valid bearer token")
	}

	request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	request.Header.Set("Authorization", "bearer expected-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || !called {
		t.Fatalf("valid bearer request status/called = %d/%v, want 204/true", response.Code, called)
	}
}
