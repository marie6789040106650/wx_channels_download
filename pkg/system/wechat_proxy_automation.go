package system

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	verifiedWeChatVersion = "4.1.12"
	verifiedWeChatBuild   = "269341"
	weChatBundleID        = "com.tencent.xinWeChat"
)

type weChatProcessIdentity struct {
	PID      int32
	BundleID string
	Path     string
	Version  string
	Build    string
}

func validateWeChatProcessIdentities(processes []weChatProcessIdentity) ([]int32, error) {
	pids := make([]int32, 0, len(processes))
	for _, process := range processes {
		if process.PID <= 0 ||
			process.BundleID != weChatBundleID ||
			filepath.Clean(process.Path) != filepath.Clean(weChatApplicationPath) ||
			process.Version != verifiedWeChatVersion ||
			process.Build != verifiedWeChatBuild {
			return nil, errors.New("running WeChat application is not the verified installation")
		}
		pids = append(pids, process.PID)
	}
	return pids, nil
}

type WeChatProxyAutomationStage string

const (
	WeChatProxyStagePermission  WeChatProxyAutomationStage = "permission"
	WeChatProxyStageApplication WeChatProxyAutomationStage = "application"
	WeChatProxyStageLoginPage   WeChatProxyAutomationStage = "login_page"
	WeChatProxyStageProxyPage   WeChatProxyAutomationStage = "proxy_page"
	WeChatProxyStageCheckbox    WeChatProxyAutomationStage = "checkbox"
	WeChatProxyStageFields      WeChatProxyAutomationStage = "fields"
	WeChatProxyStageSave        WeChatProxyAutomationStage = "save"
	WeChatProxyStageRestart     WeChatProxyAutomationStage = "restart"
	WeChatProxyStageEnter       WeChatProxyAutomationStage = "enter"
	WeChatProxyStageCompleted   WeChatProxyAutomationStage = "completed"
)

type WeChatProxyAutomationOutcome string

const (
	WeChatProxyOutcomeConfigured         WeChatProxyAutomationOutcome = "configured_saved_and_entered"
	WeChatProxyOutcomeEntryUnconfirmed   WeChatProxyAutomationOutcome = "configured_saved_entry_unconfirmed"
	WeChatProxyOutcomeBusy               WeChatProxyAutomationOutcome = "busy"
	WeChatProxyOutcomePermissionRequired WeChatProxyAutomationOutcome = "permission_required"
	WeChatProxyOutcomeUnsupported        WeChatProxyAutomationOutcome = "unsupported"
	WeChatProxyOutcomeUIChanged          WeChatProxyAutomationOutcome = "ui_changed"
	WeChatProxyOutcomeConflict           WeChatProxyAutomationOutcome = "existing_configuration_conflict"
	WeChatProxyOutcomeCredentialsPresent WeChatProxyAutomationOutcome = "credentials_present"
	WeChatProxyOutcomeInteractionFailed  WeChatProxyAutomationOutcome = "interaction_failed"
	WeChatProxyOutcomeRollbackFailed     WeChatProxyAutomationOutcome = "rollback_failed"
	WeChatProxyOutcomeAlreadyEntered     WeChatProxyAutomationOutcome = "already_entered"
)

type WeChatProxySettings struct {
	Address          string
	Port             string
	RepairConnection bool
}

type WeChatProxyAutomationCapability struct {
	Supported            bool   `json:"supported"`
	AccessibilityTrusted bool   `json:"accessibility_trusted"`
	WeChatVersion        string `json:"wechat_version,omitempty"`
	WeChatBuild          string `json:"wechat_build,omitempty"`
	VersionSupported     bool   `json:"version_supported"`
}

type WeChatProxyAutomationResult struct {
	Outcome           WeChatProxyAutomationOutcome `json:"outcome"`
	Stage             WeChatProxyAutomationStage   `json:"stage"`
	Reason            string                       `json:"reason,omitempty"`
	CheckboxConfirmed bool                         `json:"checkbox_confirmed"`
	AddressConfirmed  bool                         `json:"address_confirmed"`
	PortConfirmed     bool                         `json:"port_confirmed"`
	PageDismissed     bool                         `json:"page_dismissed"`
	EntryConfirmed    bool                         `json:"entry_confirmed"`
	SessionRestarted  bool                         `json:"session_restarted"`
}

type weChatProxyPage string

const (
	weChatProxyPageUnknown weChatProxyPage = "unknown"
	weChatProxyPageLogin   weChatProxyPage = "login"
	weChatProxyPageProxy   weChatProxyPage = "proxy"
	weChatProxyPageMain    weChatProxyPage = "main"
)

type weChatProxyControl string

const (
	weChatProxyControlSettings weChatProxyControl = "network_proxy_settings"
	weChatProxyControlEnter    weChatProxyControl = "enter_weixin"
	weChatProxyControlEnabled  weChatProxyControl = "use_proxy"
	weChatProxyControlSave     weChatProxyControl = "save"
	weChatProxyControlAddress  weChatProxyControl = "address"
	weChatProxyControlPort     weChatProxyControl = "port"
)

type weChatProxySnapshot struct {
	Page            weChatProxyPage
	Enabled         bool
	FieldsVisible   bool
	Address         string
	Port            string
	AccountEmpty    bool
	EditableSafe    bool
	AddressSettable bool
	PortSettable    bool
	WindowWidth     float64
	WindowHeight    float64
	Diagnostic      string
}

type weChatProxyAutomationDriver interface {
	Status(prompt bool) WeChatProxyAutomationCapability
	EnsureApplication(context.Context) (int32, error)
	RestartApplication(context.Context, int32) (int32, error)
	Snapshot(int32) (weChatProxySnapshot, error)
	Click(int32, weChatProxyControl) error
	SetField(int32, weChatProxyControl, string) (string, error)
}

var (
	weChatActionMu sync.Mutex

	newWeChatProxyAutomationDriver = newPlatformWeChatProxyAutomationDriver
)

func WeChatProxyAutomationStatus() WeChatProxyAutomationCapability {
	return newWeChatProxyAutomationDriver().Status(false)
}

func ConfigureWeChatProxy(settings WeChatProxySettings) WeChatProxyAutomationResult {
	if !weChatActionMu.TryLock() {
		return weChatProxyResult(WeChatProxyOutcomeBusy, WeChatProxyStageApplication, "another WeChat action is active")
	}
	defer weChatActionMu.Unlock()

	settings.Address = strings.TrimSpace(settings.Address)
	settings.Port = strings.TrimSpace(settings.Port)
	port, err := strconv.Atoi(settings.Port)
	if settings.Address != "127.0.0.1" || err != nil || port < 1 || port > 65535 {
		return weChatProxyResult(WeChatProxyOutcomeUnsupported, WeChatProxyStageFields, "invalid local listener endpoint")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	return configureWeChatProxy(ctx, newWeChatProxyAutomationDriver(), settings)
}

func configureWeChatProxy(
	ctx context.Context,
	driver weChatProxyAutomationDriver,
	settings WeChatProxySettings,
) WeChatProxyAutomationResult {
	sessionRestarted := false
	resultWithSession := func(result WeChatProxyAutomationResult) WeChatProxyAutomationResult {
		result.SessionRestarted = sessionRestarted
		return result
	}
	status := driver.Status(false)
	if !status.Supported || !status.VersionSupported {
		return resultWithSession(weChatProxyResult(WeChatProxyOutcomeUnsupported, WeChatProxyStageApplication, "unsupported WeChat version or platform"))
	}
	if !status.AccessibilityTrusted {
		driver.Status(true)
		return resultWithSession(weChatProxyResult(WeChatProxyOutcomePermissionRequired, WeChatProxyStagePermission, "macOS Accessibility permission is required"))
	}

	pid, err := driver.EnsureApplication(ctx)
	if err != nil {
		return resultWithSession(weChatProxyResult(WeChatProxyOutcomeInteractionFailed, WeChatProxyStageApplication, "WeChat process is unavailable or ambiguous"))
	}

	snapshot, err := driver.Snapshot(pid)
	if err != nil {
		return resultWithSession(weChatProxyResult(WeChatProxyOutcomeUIChanged, WeChatProxyStageLoginPage, "unable to inspect the current WeChat page"))
	}
	if snapshot.Page == weChatProxyPageMain {
		if !settings.RepairConnection {
			return resultWithSession(weChatProxyResult(
				WeChatProxyOutcomeAlreadyEntered,
				WeChatProxyStageRestart,
				"WeChat is already entered; restarting requires an explicit connection repair action",
			))
		}
		pid, err = driver.RestartApplication(ctx, pid)
		if err != nil {
			return resultWithSession(weChatProxyResult(WeChatProxyOutcomeInteractionFailed, WeChatProxyStageRestart, "WeChat did not exit and restart cleanly"))
		}
		sessionRestarted = true
		snapshot, err = waitForWeChatProxySnapshot(ctx, driver, pid, 8*time.Second, func(value weChatProxySnapshot) bool {
			return value.Page == weChatProxyPageLogin
		})
		if err != nil {
			return resultWithSession(weChatProxyResult(WeChatProxyOutcomeInteractionFailed, WeChatProxyStageRestart, "verified WeChat login page did not appear after restart"))
		}
	}
	if snapshot.Page == weChatProxyPageLogin {
		if err := driver.Click(pid, weChatProxyControlSettings); err != nil {
			return resultWithSession(weChatProxyResult(WeChatProxyOutcomeInteractionFailed, WeChatProxyStageLoginPage, "network proxy settings did not open: "+err.Error()))
		}
		snapshot, err = waitForWeChatProxySnapshot(ctx, driver, pid, 3*time.Second, func(value weChatProxySnapshot) bool {
			return value.Page == weChatProxyPageProxy
		})
		if err != nil {
			return resultWithSession(weChatProxyResult(WeChatProxyOutcomeInteractionFailed, WeChatProxyStageProxyPage, "proxy page did not appear"))
		}
	} else if snapshot.Page != weChatProxyPageProxy {
		return resultWithSession(weChatProxyResult(WeChatProxyOutcomeUIChanged, WeChatProxyStageLoginPage, "the verified login or proxy page is not visible"))
	}

	original := snapshot
	changedCheckbox := false
	changedAddress := false
	changedPort := false
	rollback := func(stage WeChatProxyAutomationStage, outcome WeChatProxyAutomationOutcome, reason string) WeChatProxyAutomationResult {
		if !changedCheckbox && !changedAddress && !changedPort {
			return resultWithSession(weChatProxyResult(outcome, stage, reason))
		}
		if !rollbackWeChatProxy(driver, pid, original, changedCheckbox, changedAddress, changedPort) {
			return resultWithSession(weChatProxyResult(WeChatProxyOutcomeRollbackFailed, stage, "automatic changes could not be fully rolled back after: "+reason))
		}
		return resultWithSession(weChatProxyResult(outcome, stage, reason))
	}

	if weChatProxySnapshotConflicts(snapshot, settings) {
		return resultWithSession(weChatProxyResult(WeChatProxyOutcomeConflict, WeChatProxyStageFields, "an active different WeChat proxy is already configured"))
	}

	if !snapshot.Enabled {
		if err := driver.Click(pid, weChatProxyControlEnabled); err != nil {
			return resultWithSession(weChatProxyResult(WeChatProxyOutcomeInteractionFailed, WeChatProxyStageCheckbox, "Use proxy could not be enabled"))
		}
		changedCheckbox = true
		snapshot, err = waitForWeChatProxySnapshot(ctx, driver, pid, 2*time.Second, func(value weChatProxySnapshot) bool {
			return value.Page == weChatProxyPageProxy && value.Enabled && value.FieldsVisible
		})
		if err != nil {
			return rollback(WeChatProxyStageCheckbox, WeChatProxyOutcomeInteractionFailed, "Use proxy was not confirmed")
		}
		if weChatProxySnapshotConflicts(snapshot, settings) {
			return rollback(WeChatProxyStageFields, WeChatProxyOutcomeConflict, "enabling Use proxy revealed a different existing configuration")
		}
	}

	if !snapshot.FieldsVisible || !snapshot.EditableSafe {
		reason := "proxy fields no longer match the verified page"
		if snapshot.Diagnostic != "" {
			reason += " (" + snapshot.Diagnostic + ")"
		}
		return rollback(WeChatProxyStageFields, WeChatProxyOutcomeUIChanged, reason)
	}
	if !snapshot.AccountEmpty {
		return rollback(WeChatProxyStageFields, WeChatProxyOutcomeCredentialsPresent, "proxy credentials are present")
	}
	if !snapshot.AddressSettable || !snapshot.PortSettable {
		return rollback(WeChatProxyStageFields, WeChatProxyOutcomeUIChanged, "proxy address or port is not writable")
	}

	if snapshot.Address != settings.Address {
		// SetField can change the native control before its accessibility
		// readback fails. Mark the field before attempting the write so that
		// every uncertain outcome restores the original value.
		changedAddress = true
		value, setErr := driver.SetField(pid, weChatProxyControlAddress, settings.Address)
		if setErr != nil || value != settings.Address {
			return rollback(WeChatProxyStageFields, WeChatProxyOutcomeInteractionFailed, "proxy address was not confirmed")
		}
	}
	if snapshot.Port != settings.Port {
		changedPort = true
		value, setErr := driver.SetField(pid, weChatProxyControlPort, settings.Port)
		if setErr != nil || strings.TrimSpace(value) != settings.Port {
			return rollback(WeChatProxyStageFields, WeChatProxyOutcomeInteractionFailed, "proxy port was not confirmed")
		}
	}

	finalSnapshot, err := driver.Snapshot(pid)
	if err != nil ||
		finalSnapshot.Page != weChatProxyPageProxy ||
		!finalSnapshot.Enabled ||
		!finalSnapshot.FieldsVisible ||
		!finalSnapshot.EditableSafe ||
		!finalSnapshot.AccountEmpty ||
		finalSnapshot.Address != settings.Address ||
		finalSnapshot.Port != settings.Port {
		return rollback(WeChatProxyStageSave, WeChatProxyOutcomeUIChanged, "final proxy values were not confirmed")
	}

	if err := driver.Click(pid, weChatProxyControlSave); err != nil {
		return rollback(WeChatProxyStageSave, WeChatProxyOutcomeInteractionFailed, "Save could not be clicked")
	}
	loginSnapshot, err := waitForWeChatProxySnapshot(ctx, driver, pid, 3*time.Second, func(value weChatProxySnapshot) bool {
		return value.Page == weChatProxyPageLogin
	})
	if err != nil {
		return resultWithSession(weChatProxyResult(WeChatProxyOutcomeInteractionFailed, WeChatProxyStageSave, "Save completion was not confirmed"))
	}

	savedResult := WeChatProxyAutomationResult{
		Outcome:           WeChatProxyOutcomeEntryUnconfirmed,
		Stage:             WeChatProxyStageEnter,
		Reason:            "proxy settings were saved, but entering WeChat was not confirmed",
		CheckboxConfirmed: true,
		AddressConfirmed:  true,
		PortConfirmed:     true,
		PageDismissed:     true,
		SessionRestarted:  sessionRestarted,
	}
	if err := driver.Click(pid, weChatProxyControlEnter); err != nil {
		savedResult.Reason = "proxy settings were saved, but Enter Weixin could not be clicked: " + err.Error()
		return savedResult
	}
	if _, err := waitForWeChatProxySnapshot(ctx, driver, pid, 20*time.Second, func(value weChatProxySnapshot) bool {
		return value.Page == weChatProxyPageMain &&
			weChatWindowExpanded(value, loginSnapshot)
	}); err != nil {
		return savedResult
	}

	return WeChatProxyAutomationResult{
		Outcome:           WeChatProxyOutcomeConfigured,
		Stage:             WeChatProxyStageCompleted,
		CheckboxConfirmed: true,
		AddressConfirmed:  true,
		PortConfirmed:     true,
		PageDismissed:     true,
		EntryConfirmed:    true,
		SessionRestarted:  sessionRestarted,
	}
}

func weChatProxySnapshotConflicts(snapshot weChatProxySnapshot, settings WeChatProxySettings) bool {
	return snapshot.Enabled &&
		snapshot.FieldsVisible &&
		((snapshot.Address != "" && snapshot.Address != settings.Address) ||
			(snapshot.Port != "" && snapshot.Port != settings.Port))
}

func weChatWindowExpanded(current weChatProxySnapshot, login weChatProxySnapshot) bool {
	minimumWidth := 500.0
	if login.WindowWidth*1.4 > minimumWidth {
		minimumWidth = login.WindowWidth * 1.4
	}
	minimumHeight := 450.0
	if login.WindowHeight*1.1 > minimumHeight {
		minimumHeight = login.WindowHeight * 1.1
	}
	return current.WindowWidth >= minimumWidth && current.WindowHeight >= minimumHeight
}

func waitForWeChatProxySnapshot(
	ctx context.Context,
	driver weChatProxyAutomationDriver,
	pid int32,
	timeout time.Duration,
	accept func(weChatProxySnapshot) bool,
) (weChatProxySnapshot, error) {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(125 * time.Millisecond)
	defer ticker.Stop()
	for {
		snapshot, err := driver.Snapshot(pid)
		if err == nil && accept(snapshot) {
			return snapshot, nil
		}
		select {
		case <-waitCtx.Done():
			return weChatProxySnapshot{}, waitCtx.Err()
		case <-ticker.C:
		}
	}
}

func rollbackWeChatProxy(
	driver weChatProxyAutomationDriver,
	pid int32,
	original weChatProxySnapshot,
	changedCheckbox bool,
	changedAddress bool,
	changedPort bool,
) bool {
	ok := true
	if changedAddress {
		value, err := driver.SetField(pid, weChatProxyControlAddress, original.Address)
		ok = ok && err == nil && value == original.Address
	}
	if changedPort {
		value, err := driver.SetField(pid, weChatProxyControlPort, original.Port)
		ok = ok && err == nil && strings.TrimSpace(value) == strings.TrimSpace(original.Port)
	}
	if changedCheckbox {
		snapshot, err := driver.Snapshot(pid)
		if err != nil {
			return false
		}
		if snapshot.Enabled != original.Enabled {
			if err := driver.Click(pid, weChatProxyControlEnabled); err != nil {
				return false
			}
		}
		confirmed := false
		for attempt := 0; attempt < 8; attempt++ {
			snapshot, err = driver.Snapshot(pid)
			if err == nil && snapshot.Enabled == original.Enabled {
				confirmed = true
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		ok = ok && confirmed
	}
	return ok
}

func weChatProxyResult(
	outcome WeChatProxyAutomationOutcome,
	stage WeChatProxyAutomationStage,
	reason string,
) WeChatProxyAutomationResult {
	return WeChatProxyAutomationResult{
		Outcome: outcome,
		Stage:   stage,
		Reason:  reason,
	}
}

var errWeChatProxyUnsupported = errors.New("WeChat proxy automation is unsupported")
