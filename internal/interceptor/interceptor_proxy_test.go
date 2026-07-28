package interceptor

import (
	"testing"

	"wx_channel/pkg/system"
)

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
