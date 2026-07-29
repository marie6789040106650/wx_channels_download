package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"wx_channel/internal/interceptor"
)

func TestAPIClientServesChannelLibAsset(t *testing.T) {
	withTestChannelAssets(t, map[string]string{
		"lib/mitt.umd.js": "window.mitt = {};",
	})
	client := newStaticAssetTestClient()

	resp := performStaticAssetRequest(client, http.MethodGet, "/__wx_channels_assets/lib/mitt.umd.js?v=test", nil)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := resp.Header().Get("Cache-Control"); got != interceptor.ChannelLibAssetCacheControl {
		t.Fatalf("Cache-Control = %q, want %q", got, interceptor.ChannelLibAssetCacheControl)
	}
	if got := resp.Body.String(); got != "window.mitt = {};" {
		t.Fatalf("body = %q, want lib asset content", got)
	}
}

func TestAPIClientServesChannelSrcAssetWithETag(t *testing.T) {
	body := "console.log('src');"
	withTestChannelAssets(t, map[string]string{
		"src/utils.js": body,
	})
	client := newStaticAssetTestClient()

	resp := performStaticAssetRequest(client, http.MethodGet, "/__wx_channels_assets/src/utils.js", nil)
	etag := interceptor.ChannelStaticAssetETag([]byte(body))

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := resp.Header().Get("Cache-Control"); got != interceptor.ChannelSrcAssetCacheControl {
		t.Fatalf("Cache-Control = %q, want %q", got, interceptor.ChannelSrcAssetCacheControl)
	}
	if got := resp.Header().Get("ETag"); got != etag {
		t.Fatalf("ETag = %q, want %q", got, etag)
	}

	headers := http.Header{"If-None-Match": []string{etag}}
	cachedResp := performStaticAssetRequest(client, http.MethodGet, "/__wx_channels_assets/src/utils.js", headers)
	if cachedResp.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want %d", cachedResp.Code, http.StatusNotModified)
	}
	if cachedResp.Body.Len() != 0 {
		t.Fatalf("body length = %d, want 0", cachedResp.Body.Len())
	}
}

func TestAPIClientServesDownloadPageTemplate(t *testing.T) {
	withTestChannelAssets(t, map[string]string{
		"index.html": `<!doctype html><link rel="stylesheet" href="/__wx_channels_assets/src/components.css"><script>window.__wx_channels_config__ = __WX_DOWNLOAD_CONFIG_JSON__; window.__wx_channels_version__ = "__WX_DOWNLOAD_VERSION__";</script><script src="/__wx_channels_assets/src/download/index.js"></script>`,
	})
	gin.SetMode(gin.TestMode)
	client := &APIClient{
		cfg:    &APIConfig{Protocol: "http", Hostname: "127.0.0.1", Port: 2022, RemoteServerEnabled: true},
		engine: gin.New(),
	}
	client.engine.GET("/download", client.handleDownloadPage)

	resp := performStaticAssetRequest(client, http.MethodGet, "/download", nil)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := resp.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", got)
	}
	body := resp.Body.String()
	if !strings.Contains(body, `"Protocol":"http"`) {
		t.Fatalf("body = %q, want rendered API config", body)
	}
	if !strings.Contains(body, `"remoteServerEnabled":true`) {
		t.Fatalf("body = %q, want remoteServerEnabled rendered for frontend config", body)
	}
	if !strings.Contains(body, `/__wx_channels_assets/src/download/index.js`) {
		t.Fatalf("body = %q, want download/index.js script", body)
	}
	if !strings.Contains(body, `/__wx_channels_assets/src/components.css`) {
		t.Fatalf("body = %q, want components.css stylesheet", body)
	}
	if strings.Contains(body, "__WX_DOWNLOAD_CONFIG_JSON__") {
		t.Fatalf("body = %q, want config placeholder replaced", body)
	}
}

func TestAPIClientServesLibraryPageAtRoot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client := &APIClient{
		engine: gin.New(),
	}
	client.engine.GET("/", client.handleIndex)

	resp := performStaticAssetRequest(client, http.MethodGet, "/", nil)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	body := resp.Body.String()
	if !strings.Contains(body, "内容工作台") {
		t.Fatalf("body = %q, want library page", body)
	}
	if !strings.Contains(body, "/library-assets/library.js") {
		t.Fatalf("body = %q, want library script", body)
	}
	if !strings.Contains(body, `id="account-search-form"`) {
		t.Fatalf("body = %q, want official account search form", body)
	}
	if !strings.Contains(body, `id="open-wechat-button"`) {
		t.Fatalf("body = %q, want WeChat capture handoff", body)
	}
	if !strings.Contains(body, `id="wechat-proxy-assist"`) ||
		!strings.Contains(body, `id="wechat-proxy-button"`) ||
		!strings.Contains(body, `id="wechat-proxy-configure"`) {
		t.Fatalf("body = %q, want WeChat proxy connection assistant", body)
	}
}

func TestAPIClientServesLibraryAssets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client := &APIClient{engine: gin.New()}
	client.engine.GET("/library-assets/library.css", client.handleLibraryCSS)
	client.engine.GET("/library-assets/library.js", client.handleLibraryJS)

	css := performStaticAssetRequest(client, http.MethodGet, "/library-assets/library.css", nil)
	if css.Code != http.StatusOK {
		t.Fatalf("css status = %d, want %d", css.Code, http.StatusOK)
	}
	if !strings.Contains(css.Body.String(), ".content-grid") {
		t.Fatal("library css is missing content grid styles")
	}
	if !strings.Contains(css.Body.String(), "[hidden]") {
		t.Fatal("library css must preserve hidden UI states")
	}

	js := performStaticAssetRequest(client, http.MethodGet, "/library-assets/library.js", nil)
	if js.Code != http.StatusOK {
		t.Fatalf("js status = %d, want %d", js.Code, http.StatusOK)
	}
	if !strings.Contains(js.Body.String(), "/api/mp/msg/list") {
		t.Fatal("library js is missing official account integration")
	}
	if !strings.Contains(js.Body.String(), "/api/channels/contact/feed/list") {
		t.Fatal("library js is missing channels integration")
	}
	if !strings.Contains(js.Body.String(), `keyword,`) {
		t.Fatal("library js is missing server-side official account filtering")
	}
	if !strings.Contains(js.Body.String(), "/api/open_wechat") {
		t.Fatal("library js is missing WeChat capture handoff")
	}
	if !strings.Contains(js.Body.String(), "/api/wechat/proxy_assist/status") {
		t.Fatal("library js is missing WeChat proxy evidence polling")
	}
	if !strings.Contains(js.Body.String(), "/api/wechat/proxy_assist/configure") {
		t.Fatal("library js is missing explicit WeChat proxy configuration")
	}
}
func withTestChannelAssets(t *testing.T, assets map[string]string) {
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

	oldAssets := interceptor.Assets
	interceptor.Assets = interceptor.NewChannelInjectedFiles(injectDir)
	t.Cleanup(func() {
		interceptor.Assets = oldAssets
	})
}

func newStaticAssetTestClient() *APIClient {
	gin.SetMode(gin.TestMode)
	client := &APIClient{engine: gin.New()}
	client.setupStaticAssetRoutes()
	return client
}

func performStaticAssetRequest(client *APIClient, method string, target string, headers http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	resp := httptest.NewRecorder()
	client.ServeHTTP(resp, req)
	return resp
}
