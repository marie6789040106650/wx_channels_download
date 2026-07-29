package officialaccount

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dop251/goja"

	"wx_channel/internal/interceptor"
	"wx_channel/internal/interceptor/proxy"
)

type officialAccountPluginContext struct {
	req     *proxy.ContextReq
	res     *proxy.ContextRes
	body    string
	status  int
	headers map[string]string
	mocked  bool
}

func (ctx *officialAccountPluginContext) Req() *proxy.ContextReq {
	return ctx.req
}

func (ctx *officialAccountPluginContext) Res() *proxy.ContextRes {
	return ctx.res
}

func (ctx *officialAccountPluginContext) Mock(status int, headers map[string]string, body string) {
	ctx.status = status
	ctx.headers = headers
	ctx.body = body
	ctx.mocked = true
}

func (ctx *officialAccountPluginContext) GetResponseHeader(key string) string {
	return ctx.res.Header.Get(key)
}

func (ctx *officialAccountPluginContext) SetResponseHeader(key string, val string) {
	ctx.res.Header.Set(key, val)
}

func (ctx *officialAccountPluginContext) SetResponseBody(body string) {
	ctx.body = body
}

func (ctx *officialAccountPluginContext) GetResponseBody() ([]byte, error) {
	return []byte(ctx.body), nil
}

func (ctx *officialAccountPluginContext) SetStatusCode(code int) {
	ctx.res.StatusCode = code
}

func TestOfficialAccountInjectsTimelessWeUICSSInline(t *testing.T) {
	cfg := &OfficialAccountConfig{
		Enabled:  true,
		Protocol: "http",
		Hostname: "127.0.0.1",
		Port:     2022,
	}
	files := newOfficialAccountTestInjectedFiles(t, map[string]string{
		"lib/timeless/0.28.0/timeless.weui.css": `@layer utilities{.tt-py-1{padding-block:calc(var(--spacing) * 1)}}`,
	})
	plugin := CreateOfficialAccountInterceptorPlugin(cfg, files, "test-version", interceptor.NewDiagnostics())
	ctx := &officialAccountPluginContext{
		req: &proxy.ContextReq{
			URL: &proxy.ContextURL{
				Path:     "/s",
				Hostname: func() string { return "mp.weixin.qq.com" },
			},
			Header: make(http.Header),
		},
		res: &proxy.ContextRes{
			Header: http.Header{},
		},
		body: "<!doctype html><html><head></head><body><p>article</p></body></html>",
	}
	ctx.res.Header.Set("Content-Type", "text/html; charset=utf-8")
	ctx.res.Header.Set("Content-Security-Policy", "default-src 'self'; script-src 'nonce-testnonce'; style-src 'self' 'unsafe-inline'")

	plugin.OnResponse(ctx)

	if !strings.Contains(ctx.body, `"officialAccountEnabled":true`) {
		t.Fatalf("official account HTML does not expose officialAccountEnabled=true:\n%s", ctx.body)
	}

	if !strings.Contains(ctx.body, `<style nonce="testnonce">.tt-py-1{padding-block:calc(var(--spacing) * 1)}</style>`) {
		t.Fatalf("official account HTML does not contain inline WeUI CSS:\n%s", ctx.body)
	}
	if strings.Contains(ctx.body, "timeless.weui.css") {
		t.Fatalf("official account HTML should inline WeUI CSS instead of linking it:\n%s", ctx.body)
	}
	if strings.Contains(ctx.body, "@layer") {
		t.Fatalf("inline WeUI CSS should not contain cascade layer wrappers:\n%s", ctx.body)
	}
	componentsCSS := `href="/__wx_channels_assets/src/components.css"`
	if !strings.Contains(ctx.body, `<link nonce="testnonce" rel="stylesheet" `+componentsCSS+`>`) {
		t.Fatalf("official account HTML does not contain components CSS stylesheet link:\n%s", ctx.body)
	}
	if strings.Contains(ctx.body, "127.0.0.1:2022/__wx_channels_assets") {
		t.Fatalf("official account HTML should use same-origin asset URLs:\n%s", ctx.body)
	}
	if !strings.Contains(ctx.body, `assetsBaseURL: "/__wx_channels_assets"`) {
		t.Fatalf("official account HTML does not override runtime asset base URL:\n%s", ctx.body)
	}
	cssIdx := strings.Index(ctx.body, ".tt-py-1")
	jsIdx := strings.Index(ctx.body, "timeless.weui.umd.min.js?v=test-version")
	if cssIdx < 0 || jsIdx < 0 {
		t.Fatalf("expected both weui CSS and JS assets in injected HTML:\n%s", ctx.body)
	}
	if cssIdx > jsIdx {
		t.Fatalf("weui CSS should be injected before weui JS")
	}
}

func TestOfficialAccountScriptConnectsLocalServiceAndRegistersPageHooks(t *testing.T) {
	files := interceptor.NewChannelInjectedFiles(filepath.Join("..", "interceptor", "inject"))
	script := string(files.JSWechatOfficialAccount)
	if script == "" {
		t.Fatal("official account script is empty")
	}

	vm := goja.New()
	if _, err := vm.RunString(`
		var window = this;
		var __loaded;
		var __websocket;
		var __websocketURL = "";
		var __observed = [];
		var __credential;
		var location = {
			pathname: "/s/example",
			href: "https://mp.weixin.qq.com/s/example#wechat_redirect",
			search: ""
		};
		window.location = location;
		window.biz = "test-biz";
		window.key = "test-key";
		window.uin = "test-uin";
		window.nickname = "Test Account";
		var document = {
			title: "Test Article",
			createElement: function () { return {}; },
			head: { appendChild: function () {} },
			body: { classList: { add: function () {} } }
		};
		var WXEnv = {
			mpWSURL: "ws://127.0.0.1:2022/ws/mp",
			apiOrigin: "http://127.0.0.1:2022"
		};
		var WXU = {
			config: { officialAccountEnabled: true },
			Events: { OfficialAccountRefresh: "refresh" },
			onWindowLoaded: function (callback) { __loaded = callback; },
			observe_node: function (selector) { __observed.push(selector); },
			emit: function (event, credential) { __credential = credential; },
			request: async function () { return [null, {}]; },
			log: function () {},
			parseJSON: function () { return [null, {}]; }
		};
		function WebSocket(url) {
			__websocketURL = url;
			__websocket = this;
			this.readyState = 1;
			this.send = function () {};
		}
		function setInterval() { return 1; }
		function clearInterval() {}
	`); err != nil {
		t.Fatalf("prepare JavaScript runtime: %v", err)
	}
	if _, err := vm.RunString(script); err != nil {
		t.Fatalf("load official account script: %v", err)
	}
	if _, err := vm.RunString(`__loaded(); __websocket.onopen();`); err != nil {
		t.Fatalf("run official account page startup: %v", err)
	}

	if got := vm.Get("__websocketURL").String(); got != "ws://127.0.0.1:2022/ws/mp" {
		t.Fatalf("websocket URL = %q, want local Official Account websocket", got)
	}
	var observed []string
	if err := vm.ExportTo(vm.Get("__observed"), &observed); err != nil {
		t.Fatalf("export observed selectors: %v", err)
	}
	if !containsString(observed, ".wx_follow_media") {
		t.Fatalf("observed selectors = %v, want RSS mount selector", observed)
	}
	if !containsString(observed, ".interaction_bar") {
		t.Fatalf("observed selectors = %v, want download button selector", observed)
	}
	credential := vm.Get("__credential").ToObject(vm)
	if got := credential.Get("refresh_uri").String(); got != "https://mp.weixin.qq.com/s/example" {
		t.Fatalf("refresh_uri = %q, want exact article URL without fragment", got)
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestOfficialAccountMocksSameOriginStaticAssets(t *testing.T) {
	files := newOfficialAccountTestInjectedFiles(t, map[string]string{
		"src/components.css": ".wx-components{}",
	})
	plugin := CreateOfficialAccountInterceptorPlugin(&OfficialAccountConfig{}, files, "test-version", interceptor.NewDiagnostics())
	ctx := &officialAccountPluginContext{
		req: &proxy.ContextReq{
			URL: &proxy.ContextURL{
				Path:     "/__wx_channels_assets/src/components.css",
				Hostname: func() string { return "mp.weixin.qq.com" },
			},
			Header: make(http.Header),
		},
		res: &proxy.ContextRes{
			Header: http.Header{},
		},
	}

	plugin.OnRequest(ctx)

	if !ctx.mocked {
		t.Fatal("expected same-origin static asset request to be mocked")
	}
	if ctx.status != http.StatusOK {
		t.Fatalf("status = %d, want %d", ctx.status, http.StatusOK)
	}
	if got := ctx.headers["Content-Type"]; got != "text/css; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/css", got)
	}
	if ctx.body != ".wx-components{}" {
		t.Fatalf("body = %q, want asset content", ctx.body)
	}
}

func newOfficialAccountTestInjectedFiles(t *testing.T, assets map[string]string) *interceptor.ChannelInjectedFiles {
	t.Helper()

	injectDir := t.TempDir()
	for rel, content := range assets {
		fullPath := filepath.Join(injectDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(fullPath), err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", fullPath, err)
		}
	}
	return interceptor.NewChannelInjectedFiles(injectDir)
}
