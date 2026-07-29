//go:build !darwin

package system

import (
	"context"
)

type unsupportedWeChatProxyDriver struct{}

func newPlatformWeChatProxyAutomationDriver() weChatProxyAutomationDriver {
	return unsupportedWeChatProxyDriver{}
}

func (unsupportedWeChatProxyDriver) Status(bool) WeChatProxyAutomationCapability {
	return WeChatProxyAutomationCapability{}
}

func (unsupportedWeChatProxyDriver) EnsureApplication(context.Context) (int32, error) {
	return 0, errWeChatProxyUnsupported
}

func (unsupportedWeChatProxyDriver) RestartApplication(context.Context, int32) (int32, error) {
	return 0, errWeChatProxyUnsupported
}

func (unsupportedWeChatProxyDriver) Snapshot(int32) (weChatProxySnapshot, error) {
	return weChatProxySnapshot{}, errWeChatProxyUnsupported
}

func (unsupportedWeChatProxyDriver) Click(int32, weChatProxyControl) error {
	return errWeChatProxyUnsupported
}

func (unsupportedWeChatProxyDriver) SetField(int32, weChatProxyControl, string) (string, error) {
	return "", errWeChatProxyUnsupported
}
