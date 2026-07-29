package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"wx_channel/internal/interceptor"
	"wx_channel/pkg/system"
)

func withOpenWeChatHooks(t *testing.T, available bool, open func() error) {
	t.Helper()
	oldAvailable := weChatIsAvailable
	oldOpen := openWeChat
	weChatIsAvailable = func() bool { return available }
	openWeChat = open
	t.Cleanup(func() {
		weChatIsAvailable = oldAvailable
		openWeChat = oldOpen
	})
}

func withWeChatProxyAutomationHooks(
	t *testing.T,
	status func() system.WeChatProxyAutomationCapability,
	configure func(system.WeChatProxySettings) system.WeChatProxyAutomationResult,
) {
	t.Helper()
	oldStatus := weChatProxyAutomationStatus
	oldConfigure := configureWeChatProxy
	weChatProxyAutomationStatus = status
	configureWeChatProxy = configure
	t.Cleanup(func() {
		weChatProxyAutomationStatus = oldStatus
		configureWeChatProxy = oldConfigure
	})
}

func newOpenWeChatTestClient() *APIClient {
	gin.SetMode(gin.TestMode)
	client := &APIClient{
		cfg: &APIConfig{
			Hostname: "127.0.0.1",
		},
		engine: gin.New(),
	}
	client.engine.POST("/api/open_wechat", client.handleOpenWeChat)
	return client
}

func performOpenWeChatRequest(client *APIClient, remoteAddress, origin, fetchSite string) *httptest.ResponseRecorder {
	return performLocalAPIRequest(
		client,
		http.MethodPost,
		"/api/open_wechat",
		remoteAddress,
		origin,
		fetchSite,
	)
}

func performLocalAPIRequest(
	client *APIClient,
	method string,
	path string,
	remoteAddress string,
	origin string,
	fetchSite string,
) *httptest.ResponseRecorder {
	return performLocalAPIRequestWithBody(
		client,
		method,
		path,
		remoteAddress,
		origin,
		fetchSite,
		"{}",
	)
}

func performLocalAPIRequestWithBody(
	client *APIClient,
	method string,
	path string,
	remoteAddress string,
	origin string,
	fetchSite string,
	body string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://127.0.0.1:2022"+path, strings.NewReader(body))
	req.RemoteAddr = remoteAddress
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if fetchSite != "" {
		req.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	resp := httptest.NewRecorder()
	client.ServeHTTP(resp, req)
	return resp
}

func newWeChatProxyStatusTestClient(endpoint string, diagnostics *interceptor.Diagnostics) *APIClient {
	client := newOpenWeChatTestClient()
	client.SetWeChatProxyRuntime(endpoint, diagnostics)
	client.engine.GET("/api/wechat/proxy_assist/status", client.handleWeChatProxyStatus)
	client.engine.POST("/api/wechat/proxy_assist/configure", client.handleConfigureWeChatProxy)
	return client
}

func TestHandleOpenWeChatAllowsOnlyLocalSameOriginRequest(t *testing.T) {
	calls := 0
	withOpenWeChatHooks(t, true, func() error {
		calls++
		return nil
	})
	client := newOpenWeChatTestClient()

	success := performOpenWeChatRequest(
		client,
		"127.0.0.1:52345",
		"http://127.0.0.1:2022",
		"same-origin",
	)
	if success.Code != http.StatusOK {
		t.Fatalf("local status = %d, want %d", success.Code, http.StatusOK)
	}
	if calls != 1 {
		t.Fatalf("open calls = %d, want 1", calls)
	}

	crossSite := performOpenWeChatRequest(
		client,
		"127.0.0.1:52345",
		"https://example.com",
		"cross-site",
	)
	if crossSite.Code != http.StatusForbidden {
		t.Fatalf("cross-site status = %d, want %d", crossSite.Code, http.StatusForbidden)
	}

	remote := performOpenWeChatRequest(
		client,
		"192.0.2.10:52345",
		"http://127.0.0.1:2022",
		"same-origin",
	)
	if remote.Code != http.StatusForbidden {
		t.Fatalf("remote status = %d, want %d", remote.Code, http.StatusForbidden)
	}
	if calls != 1 {
		t.Fatalf("open calls after rejected requests = %d, want 1", calls)
	}
}

func TestHandleOpenWeChatReportsCapabilityAndOpenErrors(t *testing.T) {
	for _, test := range []struct {
		name     string
		openErr  error
		wantCode int
	}{
		{
			name:     "unsupported operating system",
			openErr:  system.ErrOpenWeChatUnsupported,
			wantCode: http.StatusNotImplemented,
		},
		{
			name:     "missing application",
			openErr:  system.ErrWeChatNotInstalled,
			wantCode: http.StatusServiceUnavailable,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			withOpenWeChatHooks(t, false, func() error { return test.openErr })
			client := newOpenWeChatTestClient()
			resp := performOpenWeChatRequest(client, "127.0.0.1:52345", "", "")
			if resp.Code != http.StatusOK {
				t.Fatalf("status = %d, want semantic error response with HTTP 200", resp.Code)
			}
			var body struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Code != test.wantCode {
				t.Fatalf("response code = %d, want %d", body.Code, test.wantCode)
			}
		})
	}
}

func TestHandleOpenWeChatDoesNotClaimSuccessWhenCommandFails(t *testing.T) {
	withOpenWeChatHooks(t, true, func() error {
		return errors.Join(system.ErrOpenWeChatFailed, errors.New("test failure"))
	})
	client := newOpenWeChatTestClient()
	resp := performOpenWeChatRequest(client, "127.0.0.1:52345", "", "")
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want semantic error response with HTTP 200", resp.Code)
	}
	var body struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Code != http.StatusInternalServerError {
		t.Fatalf("response code = %d, want %d", body.Code, http.StatusInternalServerError)
	}
}

func TestHandleOpenWeChatRejectsRemoteServerModeBeforeOpening(t *testing.T) {
	calls := 0
	withOpenWeChatHooks(t, true, func() error {
		calls++
		return nil
	})
	client := newOpenWeChatTestClient()
	client.cfg.RemoteServerMode = true
	resp := performOpenWeChatRequest(client, "127.0.0.1:52345", "", "")
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusForbidden)
	}
	if calls != 0 {
		t.Fatalf("open calls = %d, want 0", calls)
	}
}

func TestOpenWeChatAvailabilityRequiresLocalAPIHost(t *testing.T) {
	withOpenWeChatHooks(t, true, func() error { return nil })
	for _, test := range []struct {
		name     string
		hostname string
		remote   bool
		want     bool
	}{
		{name: "IPv4 loopback", hostname: "127.0.0.1", want: true},
		{name: "IPv6 loopback", hostname: "::1", want: true},
		{name: "localhost", hostname: "localhost", want: true},
		{name: "LAN address", hostname: "192.168.1.10", want: false},
		{name: "remote mode", hostname: "127.0.0.1", remote: true, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &APIClient{cfg: &APIConfig{
				Hostname:         test.hostname,
				RemoteServerMode: test.remote,
			}}
			if got := client.openWeChatAvailable(); got != test.want {
				t.Fatalf("openWeChatAvailable() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestHandleWeChatProxyStatusReturnsRuntimeEvidence(t *testing.T) {
	withWeChatProxyAutomationHooks(
		t,
		func() system.WeChatProxyAutomationCapability {
			return system.WeChatProxyAutomationCapability{
				Supported:            true,
				AccessibilityTrusted: true,
				WeChatVersion:        "4.1.12",
				WeChatBuild:          "269341",
				VersionSupported:     true,
			}
		},
		func(system.WeChatProxySettings) system.WeChatProxyAutomationResult {
			return system.WeChatProxyAutomationResult{}
		},
	)
	diagnostics := interceptor.NewDiagnostics()
	diagnostics.RecordProxyRequest()
	diagnostics.RecordTargetRequest("channels.weixin.qq.com")
	diagnostics.RecordHTMLResponse("channels.weixin.qq.com", true)
	client := newWeChatProxyStatusTestClient("0.0.0.0:2023", diagnostics)

	resp := performLocalAPIRequest(
		client,
		http.MethodGet,
		"/api/wechat/proxy_assist/status",
		"127.0.0.1:52345",
		"http://127.0.0.1:2022",
		"same-origin",
	)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := resp.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Endpoint string `json:"endpoint"`
			Address  string `json:"address"`
			Port     string `json:"port"`
			Frontend struct {
				Any bool `json:"any"`
			} `json:"frontend"`
			Diagnostics interceptor.DiagnosticsSnapshot        `json:"diagnostics"`
			Automation  system.WeChatProxyAutomationCapability `json:"automation"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Code != 0 {
		t.Fatalf("response code = %d, want 0", body.Code)
	}
	if body.Data.Address != "127.0.0.1" ||
		body.Data.Port != "2023" ||
		body.Data.Endpoint != "127.0.0.1:2023" {
		t.Fatalf("endpoint response = %#v", body.Data)
	}
	if body.Data.Frontend.Any {
		t.Fatal("frontend must not be reported ready without a real client connection")
	}
	if body.Data.Diagnostics.ProxyRequests != 1 {
		t.Fatalf("proxy requests = %d, want 1", body.Data.Diagnostics.ProxyRequests)
	}
	if !body.Data.Automation.Supported ||
		!body.Data.Automation.AccessibilityTrusted ||
		!body.Data.Automation.VersionSupported ||
		body.Data.Automation.WeChatVersion != "4.1.12" ||
		body.Data.Automation.WeChatBuild != "269341" {
		t.Fatalf("automation = %#v", body.Data.Automation)
	}
	channels := body.Data.Diagnostics.Targets["channels"]
	if channels.Requests != 1 || channels.HTMLInjections != 1 {
		t.Fatalf("channels diagnostics = %#v", channels)
	}
}

func TestHandleConfigureWeChatProxyDerivesEndpointAndRequiresStrictLocalOrigin(t *testing.T) {
	var calls int
	var gotSettings system.WeChatProxySettings
	withWeChatProxyAutomationHooks(
		t,
		func() system.WeChatProxyAutomationCapability {
			return system.WeChatProxyAutomationCapability{}
		},
		func(settings system.WeChatProxySettings) system.WeChatProxyAutomationResult {
			calls++
			gotSettings = settings
			return system.WeChatProxyAutomationResult{
				Outcome:           system.WeChatProxyOutcomeConfigured,
				Stage:             system.WeChatProxyStageCompleted,
				CheckboxConfirmed: true,
				AddressConfirmed:  true,
				PortConfirmed:     true,
				PageDismissed:     true,
				EntryConfirmed:    true,
			}
		},
	)
	client := newWeChatProxyStatusTestClient("0.0.0.0:2023", interceptor.NewDiagnostics())

	success := performLocalAPIRequest(
		client,
		http.MethodPost,
		"/api/wechat/proxy_assist/configure",
		"127.0.0.1:52345",
		"http://127.0.0.1:2022",
		"same-origin",
	)
	if success.Code != http.StatusOK {
		t.Fatalf("success status = %d, want %d", success.Code, http.StatusOK)
	}
	if calls != 1 ||
		gotSettings.Address != "127.0.0.1" ||
		gotSettings.Port != "2023" ||
		gotSettings.RepairConnection {
		t.Fatalf("calls = %d, settings = %#v", calls, gotSettings)
	}
	bodyText := success.Body.String()
	for _, forbidden := range []string{"password", "account", "coordinate", "ax_tree"} {
		if strings.Contains(strings.ToLower(bodyText), forbidden) {
			t.Fatalf("response exposed %q: %s", forbidden, bodyText)
		}
	}

	repair := performLocalAPIRequestWithBody(
		client,
		http.MethodPost,
		"/api/wechat/proxy_assist/configure",
		"127.0.0.1:52345",
		"http://127.0.0.1:2022",
		"same-origin",
		`{"repair_connection":true}`,
	)
	if repair.Code != http.StatusOK || calls != 2 || !gotSettings.RepairConnection {
		t.Fatalf("repair status = %d, calls = %d, settings = %#v", repair.Code, calls, gotSettings)
	}

	for _, test := range []struct {
		name      string
		remote    string
		origin    string
		fetchSite string
	}{
		{
			name:      "missing browser provenance",
			remote:    "127.0.0.1:52345",
			origin:    "",
			fetchSite: "",
		},
		{
			name:      "remote caller",
			remote:    "192.0.2.10:52345",
			origin:    "http://127.0.0.1:2022",
			fetchSite: "same-origin",
		},
		{
			name:      "cross site",
			remote:    "127.0.0.1:52345",
			origin:    "https://example.com",
			fetchSite: "cross-site",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			resp := performLocalAPIRequest(
				client,
				http.MethodPost,
				"/api/wechat/proxy_assist/configure",
				test.remote,
				test.origin,
				test.fetchSite,
			)
			if resp.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", resp.Code, http.StatusForbidden)
			}
		})
	}
	if calls != 2 {
		t.Fatalf("configure calls after rejected requests = %d, want 2", calls)
	}
}

func TestHandleWeChatProxyStatusRequiresReadyLocalRuntime(t *testing.T) {
	for _, test := range []struct {
		name        string
		endpoint    string
		diagnostics *interceptor.Diagnostics
		remote      string
		origin      string
		fetchSite   string
		remoteMode  bool
		wantHTTP    int
		wantCode    int
	}{
		{
			name:     "diagnostics missing",
			endpoint: "127.0.0.1:2023",
			remote:   "127.0.0.1:52345",
			wantHTTP: http.StatusOK,
			wantCode: http.StatusServiceUnavailable,
		},
		{
			name:        "endpoint missing",
			diagnostics: interceptor.NewDiagnostics(),
			remote:      "127.0.0.1:52345",
			wantHTTP:    http.StatusOK,
			wantCode:    http.StatusServiceUnavailable,
		},
		{
			name:        "remote caller",
			endpoint:    "127.0.0.1:2023",
			diagnostics: interceptor.NewDiagnostics(),
			remote:      "192.0.2.10:52345",
			wantHTTP:    http.StatusForbidden,
			wantCode:    http.StatusForbidden,
		},
		{
			name:        "cross-site caller",
			endpoint:    "127.0.0.1:2023",
			diagnostics: interceptor.NewDiagnostics(),
			remote:      "127.0.0.1:52345",
			origin:      "https://example.com",
			fetchSite:   "cross-site",
			wantHTTP:    http.StatusForbidden,
			wantCode:    http.StatusForbidden,
		},
		{
			name:        "remote server mode",
			endpoint:    "127.0.0.1:2023",
			diagnostics: interceptor.NewDiagnostics(),
			remote:      "127.0.0.1:52345",
			remoteMode:  true,
			wantHTTP:    http.StatusForbidden,
			wantCode:    http.StatusForbidden,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := newWeChatProxyStatusTestClient(test.endpoint, test.diagnostics)
			client.cfg.RemoteServerMode = test.remoteMode
			resp := performLocalAPIRequest(
				client,
				http.MethodGet,
				"/api/wechat/proxy_assist/status",
				test.remote,
				test.origin,
				test.fetchSite,
			)
			if resp.Code != test.wantHTTP {
				t.Fatalf("HTTP status = %d, want %d", resp.Code, test.wantHTTP)
			}
			var body struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Code != test.wantCode {
				t.Fatalf("response code = %d, want %d", body.Code, test.wantCode)
			}
		})
	}
}

func TestWeChatProxyDisplayEndpointRejectsInvalidAddress(t *testing.T) {
	if _, _, _, err := weChatProxyDisplayEndpoint("not-an-endpoint"); err == nil {
		t.Fatal("invalid endpoint was accepted")
	}
}
