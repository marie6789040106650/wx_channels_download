package system

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

func withWeChatTestHooks(t *testing.T) {
	t.Helper()
	oldGOOS := weChatGOOS
	oldStat := weChatStat
	oldRun := runWeChatOpen
	t.Cleanup(func() {
		weChatGOOS = oldGOOS
		weChatStat = oldStat
		runWeChatOpen = oldRun
	})
}

func TestOpenWeChatUsesExplicitMacApplicationAndWaitsForCommand(t *testing.T) {
	withWeChatTestHooks(t)
	appDir := t.TempDir()
	weChatGOOS = "darwin"
	weChatStat = func(string) (os.FileInfo, error) {
		return os.Stat(appDir)
	}
	var command string
	var args []string
	runWeChatOpen = func(name string, values ...string) error {
		command = name
		args = append([]string(nil), values...)
		return nil
	}

	if err := OpenWeChat(); err != nil {
		t.Fatalf("OpenWeChat() error = %v", err)
	}
	if command != "open" {
		t.Fatalf("command = %q, want open", command)
	}
	wantArgs := []string{"-a", weChatApplicationPath}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}
}

func TestOpenWeChatRejectsUnsupportedOperatingSystem(t *testing.T) {
	withWeChatTestHooks(t)
	weChatGOOS = "linux"
	runWeChatOpen = func(string, ...string) error {
		t.Fatal("open command must not run on an unsupported operating system")
		return nil
	}

	if err := OpenWeChat(); !errors.Is(err, ErrOpenWeChatUnsupported) {
		t.Fatalf("OpenWeChat() error = %v, want ErrOpenWeChatUnsupported", err)
	}
	if WeChatAvailable() {
		t.Fatal("WeChatAvailable() = true on unsupported operating system")
	}
}

func TestOpenWeChatReportsMissingApplicationAndCommandFailure(t *testing.T) {
	withWeChatTestHooks(t)
	weChatGOOS = "darwin"
	weChatStat = func(string) (os.FileInfo, error) {
		return nil, os.ErrNotExist
	}
	if err := OpenWeChat(); !errors.Is(err, ErrWeChatNotInstalled) {
		t.Fatalf("missing application error = %v, want ErrWeChatNotInstalled", err)
	}

	appDir := t.TempDir()
	weChatStat = func(string) (os.FileInfo, error) {
		return os.Stat(appDir)
	}
	runWeChatOpen = func(string, ...string) error {
		return errors.New("open failed")
	}
	if err := OpenWeChat(); !errors.Is(err, ErrOpenWeChatFailed) {
		t.Fatalf("command failure error = %v, want ErrOpenWeChatFailed", err)
	}
}
