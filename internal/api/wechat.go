package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	result "wx_channel/internal/util"
	"wx_channel/pkg/system"
)

var (
	openWeChat        = system.OpenWeChat
	weChatIsAvailable = system.WeChatAvailable
)

func (c *APIClient) handleOpenWeChat(ctx *gin.Context) {
	if !c.openWeChatAllowed() {
		ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code": http.StatusForbidden,
			"msg":  "仅支持从本机内容工作台打开微信",
		})
		return
	}
	if !isLoopbackRemoteAddress(ctx.Request.RemoteAddr) || !isSameOriginRequest(ctx.Request) {
		ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code": http.StatusForbidden,
			"msg":  "已拒绝非本机或跨站请求",
		})
		return
	}
	if err := openWeChat(); err != nil {
		switch {
		case errors.Is(err, system.ErrOpenWeChatUnsupported):
			result.Err(ctx, http.StatusNotImplemented, "当前操作系统不支持直接打开微信")
		case errors.Is(err, system.ErrWeChatNotInstalled):
			result.Err(ctx, http.StatusServiceUnavailable, "未找到 /Applications/WeChat.app")
		default:
			result.Err(ctx, http.StatusInternalServerError, "打开 WeChat.app 失败")
		}
		return
	}
	result.Ok(ctx, gin.H{"opened": true})
}

func (c *APIClient) handleWeChatProxyStatus(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	if !c.openWeChatAllowed() {
		ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code": http.StatusForbidden,
			"msg":  "仅支持从本机内容工作台检查微信代理",
		})
		return
	}
	if !isLoopbackRemoteAddress(ctx.Request.RemoteAddr) || !isSameOriginRequest(ctx.Request) {
		ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code": http.StatusForbidden,
			"msg":  "已拒绝非本机或跨站请求",
		})
		return
	}
	if c.wechatProxyDiagnostics == nil || strings.TrimSpace(c.wechatProxyEndpoint) == "" {
		result.Err(ctx, http.StatusServiceUnavailable, "微信代理诊断尚未就绪")
		return
	}

	address, port, endpoint, err := weChatProxyDisplayEndpoint(c.wechatProxyEndpoint)
	if err != nil {
		result.Err(ctx, http.StatusServiceUnavailable, "微信代理监听地址无效")
		return
	}
	channelsReady := c.channels != nil && c.channels.Validate() == nil
	officialAccountReady := c.official != nil && c.official.Validate() == nil
	result.Ok(ctx, gin.H{
		"endpoint": endpoint,
		"address":  address,
		"port":     port,
		"frontend": gin.H{
			"channels":         channelsReady,
			"official_account": officialAccountReady,
			"any":              channelsReady || officialAccountReady,
		},
		"diagnostics": c.wechatProxyDiagnostics.Snapshot(),
	})
}

func weChatProxyDisplayEndpoint(endpoint string) (string, string, string, error) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(endpoint))
	if err != nil {
		return "", "", "", err
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	ip := net.ParseIP(host)
	if host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return host, port, net.JoinHostPort(host, port), nil
}

func (c *APIClient) openWeChatAllowed() bool {
	return c != nil &&
		c.cfg != nil &&
		!c.cfg.RemoteServerMode &&
		isLoopbackHostname(c.cfg.Hostname)
}

func (c *APIClient) openWeChatAvailable() bool {
	return c.openWeChatAllowed() && weChatIsAvailable()
}

func isLoopbackHostname(hostname string) bool {
	hostname = strings.Trim(strings.TrimSpace(hostname), "[]")
	if strings.EqualFold(hostname, "localhost") {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackRemoteAddress(remoteAddress string) bool {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err != nil {
		host = remoteAddress
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isSameOriginRequest(request *http.Request) bool {
	if request == nil {
		return false
	}
	if site := strings.ToLower(strings.TrimSpace(request.Header.Get("Sec-Fetch-Site"))); site != "" &&
		site != "same-origin" && site != "none" {
		return false
	}
	origin := strings.TrimSpace(request.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host != "" && strings.EqualFold(parsed.Host, request.Host)
}
