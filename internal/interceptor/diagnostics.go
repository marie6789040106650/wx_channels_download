package interceptor

import (
	"sync"
	"time"
)

type TargetDiagnostics struct {
	Requests                  uint64 `json:"requests"`
	HTMLResponses             uint64 `json:"htmlResponses"`
	HTMLInjections            uint64 `json:"htmlInjections"`
	HTMLInjectionAnchorMisses uint64 `json:"htmlInjectionAnchorMisses"`
	LastRequestAt             string `json:"lastRequestAt,omitempty"`
	LastInjectionAt           string `json:"lastInjectionAt,omitempty"`
}

type DiagnosticsSnapshot struct {
	StartedAt     string                       `json:"startedAt"`
	ProxyRequests uint64                       `json:"proxyRequests"`
	Targets       map[string]TargetDiagnostics `json:"targets"`
}

// Diagnostics records only stage counters and timestamps. It deliberately does
// not accept or retain URLs, query strings, cookies, titles, or response bodies.
type Diagnostics struct {
	mu            sync.Mutex
	startedAt     string
	proxyRequests uint64
	targets       map[string]TargetDiagnostics
}

func NewDiagnostics() *Diagnostics {
	return &Diagnostics{
		startedAt: time.Now().UTC().Format(time.RFC3339Nano),
		targets: map[string]TargetDiagnostics{
			"channels":        {},
			"officialAccount": {},
		},
	}
}

func (d *Diagnostics) RecordProxyRequest() {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.proxyRequests++
	d.mu.Unlock()
}

func (d *Diagnostics) RecordTargetRequest(host string) {
	if d == nil {
		return
	}
	key := diagnosticTargetKey(host)
	if key == "" {
		return
	}
	d.mu.Lock()
	item := d.targets[key]
	item.Requests++
	item.LastRequestAt = time.Now().UTC().Format(time.RFC3339Nano)
	d.targets[key] = item
	d.mu.Unlock()
}

func (d *Diagnostics) RecordHTMLResponse(host string, injected bool) {
	if d == nil {
		return
	}
	key := diagnosticTargetKey(host)
	if key == "" {
		return
	}
	d.mu.Lock()
	item := d.targets[key]
	item.HTMLResponses++
	if injected {
		item.HTMLInjections++
		item.LastInjectionAt = time.Now().UTC().Format(time.RFC3339Nano)
	} else {
		item.HTMLInjectionAnchorMisses++
	}
	d.targets[key] = item
	d.mu.Unlock()
}

func (d *Diagnostics) Snapshot() DiagnosticsSnapshot {
	if d == nil {
		return DiagnosticsSnapshot{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	targets := make(map[string]TargetDiagnostics, len(d.targets))
	for key, item := range d.targets {
		targets[key] = item
	}
	return DiagnosticsSnapshot{
		StartedAt:     d.startedAt,
		ProxyRequests: d.proxyRequests,
		Targets:       targets,
	}
}

func diagnosticTargetKey(host string) string {
	switch host {
	case "channels.weixin.qq.com":
		return "channels"
	case "mp.weixin.qq.com":
		return "officialAccount"
	default:
		return ""
	}
}
