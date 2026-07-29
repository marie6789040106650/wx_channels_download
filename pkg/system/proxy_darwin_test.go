//go:build darwin

package system

import "testing"

func TestParseScutilProxy(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   *ProxySettings
	}{
		{
			name: "active HTTPS proxy",
			output: `<dictionary> {
  HTTPEnable : 1
  HTTPPort : 2023
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 2023
  HTTPSProxy : 127.0.0.1
}`,
			want: &ProxySettings{Device: "active", Hostname: "127.0.0.1", Port: "2023"},
		},
		{
			name: "packet tunnel without effective proxy",
			output: `<dictionary> {
  FTPPassive : 1
}`,
			want: nil,
		},
		{
			name: "HTTP alone is not enough for WeChat HTTPS traffic",
			output: `<dictionary> {
  HTTPEnable : 1
  HTTPPort : 2023
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 0
}`,
			want: nil,
		},
		{
			name: "scoped HTTPS proxy is not the active global proxy",
			output: `<dictionary> {
  FTPPassive : 1
  Scoped : <dictionary> {
    en0 : <dictionary> {
      HTTPSEnable : 1
      HTTPSPort : 2023
      HTTPSProxy : 127.0.0.1
    }
  }
}`,
			want: nil,
		},
		{
			name: "top-level HTTPS wins over nested scoped proxy",
			output: `<dictionary> {
  HTTPSEnable : 1
  HTTPSPort : 9090
  HTTPSProxy : 127.0.0.2
  Scoped : <dictionary> {
    en0 : <dictionary> {
      HTTPSEnable : 1
      HTTPSPort : 2023
      HTTPSProxy : 127.0.0.1
    }
  }
}`,
			want: &ProxySettings{Device: "active", Hostname: "127.0.0.2", Port: "9090"},
		},
		{
			name: "disabled values are ignored",
			output: `<dictionary> {
  HTTPEnable : 0
  HTTPPort : 2023
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 0
  HTTPSPort : 2023
  HTTPSProxy : 127.0.0.1
}`,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parse_scutil_proxy(tt.output)
			if tt.want == nil {
				if got != nil {
					t.Fatalf("parse_scutil_proxy() = %#v, want nil", got)
				}
				return
			}
			if got == nil || *got != *tt.want {
				t.Fatalf("parse_scutil_proxy() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
