package mcptransport

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHTTPServiceRequiresTokenAndLANIsOptIn(t *testing.T) {
	token, err := LoadPairingToken(&memorySecretStore{})
	if err != nil {
		t.Fatal(err)
	}
	service := NewHTTPService(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/mcp" {
			http.NotFound(writer, request)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	}), token)
	if err := service.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { _ = service.Close() })

	status := service.Status()
	if !status.Listening || status.LANEnabled || !strings.HasPrefix(status.LocalURL, "http://127.0.0.1:") {
		t.Fatalf("initial HTTP status = %#v, want loopback-only", status)
	}

	unauthorized, err := http.Get(status.LocalURL)
	if err != nil {
		t.Fatalf("GET without token: %v", err)
	}
	_, _ = io.Copy(io.Discard, unauthorized.Body)
	_ = unauthorized.Body.Close()
	if unauthorized.StatusCode != http.StatusUnauthorized || unauthorized.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unauthorized response = %d, headers %#v", unauthorized.StatusCode, unauthorized.Header)
	}

	request, err := http.NewRequest(http.MethodPost, status.LocalURL, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token.Current())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("authorized request: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("authorized response = %d, want 204", response.StatusCode)
	}
	request, err = http.NewRequest(http.MethodPost, status.LocalURL, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token.Current())
	request.Header.Set("Origin", "https://untrusted.example")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("cross-origin request: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin response = %d, want 403", response.StatusCode)
	}
	oldToken := token.Current()
	if err := token.Rotate(); err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}
	request, err = http.NewRequest(http.MethodPost, status.LocalURL, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+oldToken)
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request with revoked token: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token response = %d, want 401", response.StatusCode)
	}
	request, err = http.NewRequest(http.MethodPost, status.LocalURL, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token.Current())
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request with rotated token: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("rotated token response = %d, want 204", response.StatusCode)
	}

	if err := service.SetLANEnabled(true); err != nil {
		t.Fatalf("SetLANEnabled(true) error = %v", err)
	}
	status = service.Status()
	if !status.LANEnabled || len(status.LANURLs) == 0 {
		t.Fatalf("LAN HTTP status = %#v, want LAN endpoint", status)
	}
	if err := service.SetLANEnabled(false); err != nil {
		t.Fatalf("SetLANEnabled(false) error = %v", err)
	}
	if status := service.Status(); status.LANEnabled {
		t.Fatalf("HTTP status after disabling LAN = %#v", status)
	}

	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if status := service.Status(); status.Listening || status.Message != "MCP listener is stopped" {
		t.Fatalf("HTTP status after close = %#v", status)
	}
}
