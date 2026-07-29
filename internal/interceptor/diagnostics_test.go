package interceptor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiagnosticsRecordsOnlyStageCounters(t *testing.T) {
	diagnostics := NewDiagnostics()
	diagnostics.RecordProxyRequest()
	diagnostics.RecordTargetRequest("channels.weixin.qq.com")
	diagnostics.RecordHTMLResponse("channels.weixin.qq.com", true)
	diagnostics.RecordTargetRequest("unrelated.example")

	snapshot := diagnostics.Snapshot()
	if snapshot.ProxyRequests != 1 {
		t.Fatalf("ProxyRequests = %d, want 1", snapshot.ProxyRequests)
	}
	channels := snapshot.Targets["channels"]
	if channels.Requests != 1 || channels.HTMLResponses != 1 || channels.HTMLInjections != 1 {
		t.Fatalf("channels diagnostics = %#v", channels)
	}
	if _, ok := snapshot.Targets["unrelated.example"]; ok {
		t.Fatal("unexpected unrelated host in diagnostics")
	}
}

func TestDiagnosticsEndpointReturnsJSONForLoopback(t *testing.T) {
	interceptor := &Interceptor{
		Settings:    &InterceptorConfig{ProxyServerHostname: "127.0.0.1"},
		Diagnostics: NewDiagnostics(),
	}
	interceptor.Diagnostics.RecordProxyRequest()

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/diagnostics", nil)
	rec := httptest.NewRecorder()
	interceptor.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var snapshot DiagnosticsSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode diagnostics: %v", err)
	}
	if snapshot.ProxyRequests != 1 {
		t.Fatalf("ProxyRequests = %d, want 1", snapshot.ProxyRequests)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}
