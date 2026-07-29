package system

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

const weChatApplicationPath = "/Applications/WeChat.app"

var (
	ErrOpenWeChatUnsupported = errors.New("opening WeChat is unsupported on this operating system")
	ErrWeChatNotInstalled    = errors.New("WeChat.app is not installed")
	ErrOpenWeChatFailed      = errors.New("failed to open WeChat.app")
	ErrWeChatBusy            = errors.New("another WeChat action is already active")

	weChatGOOS    = runtime.GOOS
	weChatStat    = os.Stat
	runWeChatOpen = func(name string, args ...string) error { return exec.Command(name, args...).Run() }
)

func WeChatAvailable() bool {
	return checkWeChatAvailable() == nil
}

func checkWeChatAvailable() error {
	if weChatGOOS != "darwin" {
		return ErrOpenWeChatUnsupported
	}
	info, err := weChatStat(weChatApplicationPath)
	if err != nil || !info.IsDir() {
		return ErrWeChatNotInstalled
	}
	return nil
}

// OpenWeChat foregrounds the explicitly installed macOS WeChat application
// without sending a private URL or changing its current page/session. A nil
// error means the macOS open command completed successfully, not that a
// particular in-app page was reached.
func OpenWeChat() error {
	if !weChatActionMu.TryLock() {
		return ErrWeChatBusy
	}
	defer weChatActionMu.Unlock()
	return openWeChatUnlocked()
}

func openWeChatUnlocked() error {
	if err := checkWeChatAvailable(); err != nil {
		return err
	}
	if err := runWeChatOpen(
		"open",
		"-a", weChatApplicationPath,
	); err != nil {
		return fmt.Errorf("%w: %v", ErrOpenWeChatFailed, err)
	}
	return nil
}
