package mcptransport

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

type memorySecretStore struct {
	value string
}

func (s *memorySecretStore) Get(_, _ string) (string, error) {
	if s.value == "" {
		return "", keyring.ErrNotFound
	}
	return s.value, nil
}

func (s *memorySecretStore) Set(_, _, value string) error {
	s.value = value
	return nil
}

func (s *memorySecretStore) Delete(_, _ string) error {
	s.value = ""
	return nil
}

func TestPairingTokenLifecycle(t *testing.T) {
	store := &memorySecretStore{}
	first, err := LoadPairingToken(store)
	if err != nil {
		t.Fatalf("LoadPairingToken() error = %v", err)
	}
	initial := first.Current()
	if !validPairingToken(initial) || store.value != initial {
		t.Fatal("LoadPairingToken() did not persist a high-entropy token")
	}
	reloaded, err := LoadPairingToken(store)
	if err != nil || reloaded.Current() != initial {
		t.Fatalf("reload token = %q, error = %v; want persisted token", reloaded.Current(), err)
	}
	if err := first.Rotate(); err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}
	if first.Current() == initial || store.value != first.Current() {
		t.Fatal("Rotate() did not replace the stored token")
	}
	if err := first.Revoke(); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	if first.Current() != "" || store.value != "" {
		t.Fatal("Revoke() left a usable token")
	}
}

func TestClientSetupContainsOnlyMCPConnectionData(t *testing.T) {
	token, err := newPairingToken()
	if err != nil {
		t.Fatal(err)
	}
	setup, err := ClientSetup("http://127.0.0.1:12345/mcp", token)
	if err != nil {
		t.Fatalf("ClientSetup() error = %v", err)
	}
	var parsed clientConfig
	if err := json.Unmarshal([]byte(setup), &parsed); err != nil {
		t.Fatalf("decode client setup: %v", err)
	}
	server, ok := parsed.Servers["westOfContext"]
	if !ok || server.Type != "http" || server.URL != "http://127.0.0.1:12345/mcp" || server.Headers["Authorization"] != "Bearer "+token {
		t.Fatalf("client setup = %#v", parsed)
	}
	if strings.Contains(setup, "game_id") || strings.Contains(setup, "story_id") || strings.Contains(setup, "session") {
		t.Fatalf("client setup contains game/session data: %s", setup)
	}
	if _, err := ClientSetup("file:///tmp/mcp", token); err == nil {
		t.Fatal("ClientSetup() accepted a non-HTTP endpoint")
	}
}
