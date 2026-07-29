package cmd

import (
	"testing"

	"wx_channel/pkg/system"
)

func TestProxyMatchesAddress(t *testing.T) {
	tests := []struct {
		name     string
		proxy    *system.ProxySettings
		expected string
		want     bool
	}{
		{
			name:     "matching loopback proxy",
			proxy:    &system.ProxySettings{Hostname: "127.0.0.1", Port: "2023"},
			expected: "127.0.0.1:2023",
			want:     true,
		},
		{
			name:     "missing effective proxy",
			proxy:    nil,
			expected: "127.0.0.1:2023",
			want:     false,
		},
		{
			name:     "upstream is not ingress",
			proxy:    &system.ProxySettings{Hostname: "127.0.0.1", Port: "1082"},
			expected: "127.0.0.1:2023",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := proxyMatchesAddress(tt.proxy, tt.expected); got != tt.want {
				t.Fatalf("proxyMatchesAddress() = %v, want %v", got, tt.want)
			}
		})
	}
}
