package interceptor

import (
	"errors"
	"testing"

	"wx_channel/pkg/system"
)

func TestEnableSystemProxyRestoresAfterPartialEnableFailure(t *testing.T) {
	originalFetch := fetchCurrentSystemProxy
	originalEnable := enableSystemProxy
	originalDisable := disableSystemProxy
	t.Cleanup(func() {
		fetchCurrentSystemProxy = originalFetch
		enableSystemProxy = originalEnable
		disableSystemProxy = originalDisable
	})

	var current *system.ProxySettings
	fetchCurrentSystemProxy = func(system.ProxySettings) (*system.ProxySettings, error) {
		return current, nil
	}
	enableSystemProxy = func(settings system.ProxySettings) error {
		current = &system.ProxySettings{
			Device:   settings.Device,
			Hostname: settings.Hostname,
			Port:     settings.Port,
		}
		return errors.New("HTTPS proxy command failed after HTTP changed")
	}
	disableSystemProxy = func(system.ProxySettings) error {
		current = nil
		return nil
	}

	target := &Interceptor{
		Settings: &InterceptorConfig{
			ProxySetSystem:      true,
			ProxyServerHostname: "127.0.0.1",
			ProxyServerPort:     2023,
			ProxyDevice:         "Wi-Fi",
		},
	}
	err := target.EnableSystemProxy()
	if err == nil {
		t.Fatal("EnableSystemProxy() error = nil, want partial enable failure")
	}
	if current != nil {
		t.Fatalf("system proxy after failed enable = %#v, want restored disabled state", current)
	}
	if target.systemProxyConfigured {
		t.Fatal("systemProxyConfigured = true after successful rollback")
	}
}

func TestSameProxyEndpoint(t *testing.T) {
	owned := &system.ProxySettings{Device: "Wi-Fi", Hostname: "127.0.0.1", Port: "2023"}

	tests := []struct {
		name  string
		value *system.ProxySettings
		want  bool
	}{
		{name: "same endpoint on resolved device", value: &system.ProxySettings{Device: "USB 10/100/1000 LAN", Hostname: "127.0.0.1", Port: "2023"}, want: true},
		{name: "different port", value: &system.ProxySettings{Hostname: "127.0.0.1", Port: "1082"}, want: false},
		{name: "different host", value: &system.ProxySettings{Hostname: "localhost", Port: "2023"}, want: false},
		{name: "no previous proxy", value: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameProxyEndpoint(tt.value, owned); got != tt.want {
				t.Fatalf("sameProxyEndpoint() = %v, want %v", got, tt.want)
			}
		})
	}
}
