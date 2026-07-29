package interceptor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"

	"github.com/ltaoo/echo"
	"github.com/rs/zerolog"

	"wx_channel/internal/buildtags"
	"wx_channel/internal/interceptor/proxy"
	"wx_channel/pkg/certificate"
	"wx_channel/pkg/system"
)

type Interceptor struct {
	Version               string
	Debug                 bool
	Settings              *InterceptorConfig
	Headers               map[string]string
	Cert                  *certificate.CertFileAndKeyFile
	proxy                 proxy.InnerProxy
	PostPlugins           []interface{}  // echo 的插件，将在 echo 初始化后传给 echo
	FrontendVariables     map[string]any // 前端额外的全局变量
	log                   *zerolog.Logger
	OnCookies             func(url string, cookies []*http.Cookie) // 捕获到 cookie 时的回调
	Diagnostics           *Diagnostics
	previousSystemProxy   *system.ProxySettings
	systemProxyConfigured bool
}

var (
	fetchCurrentSystemProxy = system.FetchCurProxy
	enableSystemProxy       = system.EnableProxy
	disableSystemProxy      = system.DisableProxy
)

func NewInterceptor(cfg *InterceptorConfig, cert *certificate.CertFileAndKeyFile) *Interceptor {
	log := zerolog.New(io.Discard).With().Timestamp().Str("component", "interceptor").Str("version", cfg.Version).Logger()
	return &Interceptor{
		Version:           cfg.Version,
		Debug:             cfg.DebugShowError,
		Settings:          cfg,
		FrontendVariables: make(map[string]any),
		Cert:              cert,
		log:               &log,
		proxy:             nil,
		Diagnostics:       NewDiagnostics(),
	}
}

func (c *Interceptor) Start() error {
	echo.SetLogEnabled(c.Settings.EchoLogEnabled)
	client, err := proxy.NewProxy(c.Cert.Cert, c.Cert.PrivateKey, c.Settings.ProxyUpstreamProxy, c.Settings.ProxyTun, c.Settings.ProxyServerHostname, c.Settings.ProxyServerPort, c.Settings.ProxyDefaultInterface, &proxy.TCPRelayConfig{
		Enabled:  c.Settings.ProxyTCPRelayEnabled,
		Hostname: c.Settings.ProxyTCPRelayHostname,
		Port:     c.Settings.ProxyTCPRelayPort,
	})
	if err != nil {
		return err
	}
	if len(c.PostPlugins) != 0 {
		for _, plugin := range c.PostPlugins {
			client.AddPlugin(plugin)
		}
	}
	downloadTarget := &proxy.TargetConfig{
		Protocol: c.Settings.APIServerProtocol,
		Host:     c.Settings.APIServerHostname,
		Port:     c.Settings.APIServerPort,
	}
	if c.Settings.RemoteServerEnabled {
		downloadTarget = &proxy.TargetConfig{
			Protocol: c.Settings.RemoteServerProtocol,
			Host:     c.Settings.RemoteServerHostname,
			Port:     c.Settings.RemoteServerPort,
		}
	}
	client.AddPlugin(&proxy.Plugin{
		Match:  "weixin110.qq.com",
		Target: downloadTarget,
	})
	client.AddPlugin(&proxy.Plugin{
		Match: "kf.qq.com",
		Target: &proxy.TargetConfig{
			Protocol: c.Settings.APIServerProtocol,
			Host:     c.Settings.APIServerHostname,
			Port:     c.Settings.APIServerPort,
		},
	})
	plugins := CreateChannelInterceptorPlugins(c, Assets)
	for _, plugin := range plugins {
		client.AddPlugin(plugin)
	}
	c.proxy = client
	if !c.Settings.ProxySkipInstallRootCert {
		existing, err := certificate.IsCertificateInstalled(c.Cert.Cert)
		if err != nil {
			return fmt.Errorf("检查本机证书失败: %v", err)
		}
		if !existing {
			fmt.Printf("正在安装证书...\n")
		}
		if err := certificate.EnsureCertificateTrusted(c.Cert.Name, c.Cert.Cert); err != nil {
			return fmt.Errorf("安装或更新本机证书失败: %v", err)
		}
	}
	if err := client.Start(c.Settings.ProxyServerPort); err != nil {
		closeErr := client.Close()
		return errors.Join(err, closeErr)
	}
	return nil
}

// EnableSystemProxy changes the operating system proxy only after the local
// listener is ready. Keeping this separate from Start prevents applications
// from being pointed at a port that is not accepting connections yet.
func (c *Interceptor) EnableSystemProxy() error {
	if !buildtags.UsingSunnyNet && c.Settings.ProxySetSystem && !c.Settings.ProxyTun {
		proxySettings := system.ProxySettings{
			Device:   c.Settings.ProxyDevice,
			Hostname: c.Settings.ProxyServerHostname,
			Port:     strconv.Itoa(c.Settings.ProxyServerPort),
		}
		previous, err := fetchCurrentSystemProxy(system.ProxySettings{
			Device: c.Settings.ProxyDevice,
		})
		if err != nil {
			return fmt.Errorf("读取当前系统代理失败: %v", err)
		}
		// A force-quit can leave our own endpoint enabled in macOS. Treat it as
		// stale state instead of restoring the dead endpoint on the next exit.
		if sameProxyEndpoint(previous, &proxySettings) {
			previous = nil
		}
		// EnableProxy performs multiple operating-system changes and is not
		// atomic on every platform. Establish the restore responsibility before
		// the first change so a partial failure cannot leave a half-configured
		// proxy behind.
		c.previousSystemProxy = previous
		c.systemProxyConfigured = true
		if err := enableSystemProxy(proxySettings); err != nil {
			restoreErr := c.restoreSystemProxy()
			return errors.Join(fmt.Errorf("设置代理失败: %v", err), restoreErr)
		}
	}
	return nil
}

func (c *Interceptor) Stop() error {
	var stopErrors []error
	if err := c.restoreSystemProxy(); err != nil {
		stopErrors = append(stopErrors, err)
	}
	if c.proxy != nil {
		if err := c.proxy.Close(); err != nil {
			stopErrors = append(stopErrors, fmt.Errorf("关闭代理服务失败: %v", err))
		}
	}
	return errors.Join(stopErrors...)
}

func sameProxyEndpoint(left, right *system.ProxySettings) bool {
	if left == nil || right == nil {
		return false
	}
	return left.Hostname == right.Hostname && left.Port == right.Port
}

func (c *Interceptor) restoreSystemProxy() error {
	if buildtags.UsingSunnyNet || !c.systemProxyConfigured {
		return nil
	}

	owned := &system.ProxySettings{
		Device:   c.Settings.ProxyDevice,
		Hostname: c.Settings.ProxyServerHostname,
		Port:     strconv.Itoa(c.Settings.ProxyServerPort),
	}
	current, err := fetchCurrentSystemProxy(system.ProxySettings{Device: c.Settings.ProxyDevice})
	if err != nil {
		return fmt.Errorf("读取当前系统代理失败: %v", err)
	}
	// If the user or another application changed the proxy while we were
	// running, their newer choice owns the setting and must not be overwritten.
	if current == nil || !sameProxyEndpoint(current, owned) {
		c.systemProxyConfigured = false
		return nil
	}

	if c.previousSystemProxy == nil {
		err = disableSystemProxy(*owned)
	} else {
		err = enableSystemProxy(*c.previousSystemProxy)
	}
	if err != nil {
		return fmt.Errorf("恢复系统代理失败: %v", err)
	}
	c.systemProxyConfigured = false
	return nil
}

func (c *Interceptor) SetVersion(v string) {
	c.Version = v
}
func (c *Interceptor) AddPostPlugin(plugin interface{}) {
	c.PostPlugins = append(c.PostPlugins, plugin)
}
func (c *Interceptor) AddPlugin(plugin interface{}) {
	if c.proxy != nil {
		c.proxy.AddPlugin(plugin)
	}
}
func (c *Interceptor) AddVariable(key string, value any) {
	c.FrontendVariables[key] = value
}

func (c *Interceptor) SetLog(writer io.Writer) {
	l := zerolog.New(writer).With().Timestamp().Str("component", "interceptor").Str("version", c.Version).Logger()
	c.log = &l
}
func (c *Interceptor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		host = h
	}
	isLocal := false
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		isLocal = true
	}
	if host == "localhost" || host == c.Settings.ProxyServerHostname {
		isLocal = true
	}
	if isLocal && r.URL.Path == "/cert" {
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Content-Disposition", "attachment; filename=\"SunnyNet.cer\"")
		w.Write(c.Cert.Cert)
		return
	}
	if isLocal && (r.URL.Path == "/" || r.URL.Path == "") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><head><meta charset="utf-8"><title>wx_channels_download</title><style>@media(prefers-color-scheme:dark){body{background:#3c3c3c;color:#e0e0e0}a{color:#7cb8ff}}</style></head><body><h1>代理服务运行中</h1><p><a href="/cert">点击下载证书</a></p></body></html>`)
		return
	}
	if isLocal && r.URL.Path == "/diagnostics" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(c.Diagnostics.Snapshot()); err != nil {
			http.Error(w, "failed to encode diagnostics", http.StatusInternalServerError)
		}
		return
	}
	c.Diagnostics.RecordProxyRequest()
	c.proxy.ServeHTTP(w, r)
}
