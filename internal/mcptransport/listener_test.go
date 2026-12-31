package mcptransport

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestListenerWorksWithAvailableAddressFamilies(t *testing.T) {
	for _, test := range []struct {
		name        string
		unavailable string
		wantHost    string
		wantMessage string
	}{
		{"both", "", "::1", "MCP listener is ready"},
		{"ipv4-only", "tcp6", "127.0.0.1", "MCP listener is ready (IPv6 unavailable)"},
		{"ipv6-only", "tcp4", "::1", "MCP listener is ready (IPv4 unavailable)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, family := range []struct{ network, address string }{
				{"tcp6", "[::1]:0"}, {"tcp4", "127.0.0.1:0"},
			} {
				if family.network == test.unavailable {
					continue
				}
				probe, err := net.Listen(family.network, family.address)
				if err != nil {
					t.Skipf("%s unavailable on test host: %v", family.network, err)
				}
				_ = probe.Close()
			}
			listener, err := bindWith(false, 0, func(network, address string) (net.Listener, error) {
				if network == test.unavailable {
					return nil, errors.New("simulated unavailable address family")
				}
				return net.Listen(network, address)
			})
			if err != nil {
				t.Fatal(err)
			}
			token, err := LoadPairingToken(&memorySecretStore{})
			if err != nil {
				t.Fatal(err)
			}
			service := NewHTTPService(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}), token)
			service.serveLocked(listener, false)
			t.Cleanup(func() { _ = service.Close() })
			status := service.Status()
			if want := endpoint(test.wantHost, status.Port); !status.Listening || status.LocalURL != want || status.Message != test.wantMessage {
				t.Fatalf("status = %#v, want URL %s and message %q", status, want, test.wantMessage)
			}
			setup, err := service.ClientSetup(false, token)
			if err != nil || !strings.Contains(setup, status.LocalURL) {
				t.Fatalf("client setup does not contain %s: %v", status.LocalURL, err)
			}
			request, err := http.NewRequest(http.MethodPost, status.LocalURL, nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer "+token.Current())
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.StatusCode != http.StatusNoContent {
				t.Fatalf("response = %d, want 204", response.StatusCode)
			}
			if test.unavailable == "" {
				conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(status.Port)), time.Second)
				if err != nil {
					t.Fatalf("IPv4 listener is unavailable: %v", err)
				}
				_ = conn.Close()
			}
		})
	}
}

func TestListenerReportsWhenNoAddressFamilyIsAvailable(t *testing.T) {
	unavailable := errors.New("family unavailable")
	listener, err := bindWith(false, 0, func(string, string) (net.Listener, error) {
		return nil, unavailable
	})
	if listener != nil || !errors.Is(err, unavailable) || !strings.Contains(err.Error(), "tcp6") || !strings.Contains(err.Error(), "tcp4") {
		t.Fatalf("bind with no family = (%v, %v)", listener, err)
	}
}

func TestListenerContinuesWhenOneAddressFamilyFails(t *testing.T) {
	for _, test := range []struct {
		name        string
		failedIndex int
		wantHost    string
		wantMessage string
	}{
		{"ipv6-fails", 0, "127.0.0.1", "MCP listener is ready (IPv6 unavailable)"},
		{"ipv4-fails", 1, "::1", "MCP listener is ready (IPv4 unavailable)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, err := bind(false, 0)
			if err != nil {
				t.Fatal(err)
			}
			ipv4, ipv6 := listener.families()
			if !ipv4 || !ipv6 {
				_ = listener.Close()
				t.Skip("both address families are needed to test runtime failure")
			}
			token, err := LoadPairingToken(&memorySecretStore{})
			if err != nil {
				t.Fatal(err)
			}
			service := NewHTTPService(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}), token)
			service.serveLocked(listener, false)
			t.Cleanup(func() { _ = service.Close() })
			if err := listener.listeners[test.failedIndex].Close(); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for {
				status := service.Status()
				if status.LocalURL == endpoint(test.wantHost, status.Port) && status.Message == test.wantMessage {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("listener did not fall back: %#v", status)
				}
				time.Sleep(time.Millisecond)
			}
			status := service.Status()
			if !status.Listening {
				t.Fatalf("status after one family fails = %#v", status)
			}
			request, err := http.NewRequest(http.MethodPost, status.LocalURL, nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer "+token.Current())
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.StatusCode != http.StatusNoContent {
				t.Fatalf("response after one family fails = %d", response.StatusCode)
			}
			if err := listener.listeners[1-test.failedIndex].Close(); err != nil {
				t.Fatal(err)
			}
			deadline = time.Now().Add(5 * time.Second)
			for service.Status().Listening {
				if time.Now().After(deadline) {
					t.Fatal("listener did not report failure after both families stopped")
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}

func TestLANEndpointsOnlyIncludeBoundFamilies(t *testing.T) {
	all := lanEndpoints(31415, true, true)
	var wantIPv4, wantIPv6 []string
	for _, value := range all {
		parsed, err := url.Parse(value)
		if err != nil {
			t.Fatal(err)
		}
		if net.ParseIP(parsed.Hostname()).To4() == nil {
			wantIPv6 = append(wantIPv6, value)
		} else {
			wantIPv4 = append(wantIPv4, value)
		}
	}
	if len(all) == 0 {
		t.Skip("no private LAN addresses available")
	}
	if got := lanEndpoints(31415, true, false); !reflect.DeepEqual(got, append([]string{}, wantIPv4...)) {
		t.Fatalf("IPv4-only endpoints = %v, want %v", got, wantIPv4)
	}
	if got := lanEndpoints(31415, false, true); !reflect.DeepEqual(got, append([]string{}, wantIPv6...)) {
		t.Fatalf("IPv6-only endpoints = %v, want %v", got, wantIPv6)
	}
	if want := append(append([]string{}, wantIPv6...), wantIPv4...); !reflect.DeepEqual(all, want) {
		t.Fatalf("LAN endpoints = %v, want IPv6 before IPv4: %v", all, want)
	}
}
