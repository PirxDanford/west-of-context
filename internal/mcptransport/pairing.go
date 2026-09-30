package mcptransport

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "West of Context MCP"
	keyringUser    = "local-pairing-token"
)

type SecretStore interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type systemSecretStore struct{}

func (systemSecretStore) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (systemSecretStore) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (systemSecretStore) Delete(service, user string) error {
	return keyring.Delete(service, user)
}

type PairingToken struct {
	mu    sync.RWMutex
	store SecretStore
	value string
}

func LoadPairingToken(store SecretStore) (*PairingToken, error) {
	if store == nil {
		store = systemSecretStore{}
	}
	value, err := store.Get(keyringService, keyringUser)
	if err != nil {
		if !errors.Is(err, keyring.ErrNotFound) {
			return nil, fmt.Errorf("read MCP pairing token from OS credential store: %w", err)
		}
		value, err = newPairingToken()
		if err != nil {
			return nil, err
		}
		if err := store.Set(keyringService, keyringUser, value); err != nil {
			return nil, fmt.Errorf("store MCP pairing token in OS credential store: %w", err)
		}
	}
	if !validPairingToken(value) {
		return nil, errors.New("stored MCP pairing token is invalid; rotate it from the app")
	}
	return &PairingToken{store: store, value: value}, nil
}

func (t *PairingToken) Current() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.value
}

func (t *PairingToken) Rotate() error {
	value, err := newPairingToken()
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.store.Set(keyringService, keyringUser, value); err != nil {
		return fmt.Errorf("rotate MCP pairing token in OS credential store: %w", err)
	}
	t.value = value
	return nil
}

func (t *PairingToken) Revoke() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.store.Delete(keyringService, keyringUser); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("revoke MCP pairing token from OS credential store: %w", err)
	}
	t.value = ""
	return nil
}

func newPairingToken() (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("generate MCP pairing token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(secret), nil
}

func validPairingToken(value string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(decoded) == 32
}

type serverConfig struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

type clientConfig struct {
	Servers map[string]serverConfig `json:"mcpServers"`
}

func ClientSetup(endpoint, token string) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("MCP endpoint is invalid")
	}
	if !validPairingToken(token) {
		return "", errors.New("MCP pairing token is invalid")
	}
	encoded, err := json.MarshalIndent(clientConfig{Servers: map[string]serverConfig{
		"westOfContext": {
			Type: "http",
			URL:  endpoint,
			Headers: map[string]string{
				"Authorization": "Bearer " + token,
			},
		},
	}}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode MCP connection setup: %w", err)
	}
	return string(encoded), nil
}
