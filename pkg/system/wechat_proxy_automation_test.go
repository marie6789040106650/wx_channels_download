package system

import (
	"context"
	"errors"
	"testing"
)

type fakeWeChatProxyDriver struct {
	status                   WeChatProxyAutomationCapability
	prompted                 bool
	pid                      int32
	page                     weChatProxyPage
	enabled                  bool
	address                  string
	port                     string
	accountEmpty             bool
	editableSafe             bool
	settable                 bool
	failSetPort              bool
	failAddressReadbackOnce  bool
	failPortReadbackOnce     bool
	mismatchPortReadbackOnce bool
	failEnter                bool
	clicks                   []weChatProxyControl
	snapshotPIDs             []int32
	clickPIDs                []int32
	setFieldPIDs             []int32
	restarts                 int
	restartPID               int32
	ensureError              error
	snapshotError            error
}

func newFakeWeChatProxyDriver() *fakeWeChatProxyDriver {
	return &fakeWeChatProxyDriver{
		status: WeChatProxyAutomationCapability{
			Supported:            true,
			AccessibilityTrusted: true,
			WeChatVersion:        "4.1.12",
			WeChatBuild:          "269341",
			VersionSupported:     true,
		},
		pid:          42,
		page:         weChatProxyPageLogin,
		accountEmpty: true,
		editableSafe: true,
		settable:     true,
	}
}

func TestValidateWeChatProcessIdentities(t *testing.T) {
	verified := weChatProcessIdentity{
		PID:      42,
		BundleID: weChatBundleID,
		Path:     weChatApplicationPath,
		Version:  verifiedWeChatVersion,
		Build:    verifiedWeChatBuild,
	}
	pids, err := validateWeChatProcessIdentities([]weChatProcessIdentity{verified})
	if err != nil || len(pids) != 1 || pids[0] != verified.PID {
		t.Fatalf("verified process = %v, %v", pids, err)
	}

	tests := map[string]weChatProcessIdentity{
		"other path":  {PID: 42, BundleID: weChatBundleID, Path: "/tmp/WeChat.app", Version: verifiedWeChatVersion, Build: verifiedWeChatBuild},
		"other build": {PID: 42, BundleID: weChatBundleID, Path: weChatApplicationPath, Version: verifiedWeChatVersion, Build: "other"},
		"other bundle": {PID: 42, BundleID: "com.example.WeChat", Path: weChatApplicationPath,
			Version: verifiedWeChatVersion, Build: verifiedWeChatBuild},
		"invalid pid": {PID: 0, BundleID: weChatBundleID, Path: weChatApplicationPath,
			Version: verifiedWeChatVersion, Build: verifiedWeChatBuild},
	}
	for name, process := range tests {
		t.Run(name, func(t *testing.T) {
			if pids, err := validateWeChatProcessIdentities([]weChatProcessIdentity{process}); err == nil || len(pids) != 0 {
				t.Fatalf("unverified process accepted: %v, %v", pids, err)
			}
		})
	}
}

func (driver *fakeWeChatProxyDriver) Status(prompt bool) WeChatProxyAutomationCapability {
	driver.prompted = driver.prompted || prompt
	return driver.status
}

func (driver *fakeWeChatProxyDriver) EnsureApplication(context.Context) (int32, error) {
	return driver.pid, driver.ensureError
}

func (driver *fakeWeChatProxyDriver) RestartApplication(context.Context, int32) (int32, error) {
	driver.restarts++
	if driver.restartPID != 0 {
		driver.pid = driver.restartPID
	} else {
		driver.pid++
	}
	driver.page = weChatProxyPageLogin
	return driver.pid, nil
}

func (driver *fakeWeChatProxyDriver) Snapshot(pid int32) (weChatProxySnapshot, error) {
	driver.snapshotPIDs = append(driver.snapshotPIDs, pid)
	if driver.snapshotError != nil {
		return weChatProxySnapshot{}, driver.snapshotError
	}
	snapshot := weChatProxySnapshot{
		Page:            driver.page,
		Enabled:         driver.enabled,
		FieldsVisible:   driver.enabled,
		Address:         driver.address,
		Port:            driver.port,
		AccountEmpty:    driver.accountEmpty,
		EditableSafe:    driver.editableSafe,
		AddressSettable: driver.settable,
		PortSettable:    driver.settable,
		WindowWidth:     280,
		WindowHeight:    380,
	}
	if driver.page == weChatProxyPageMain {
		snapshot.WindowWidth = 900
		snapshot.WindowHeight = 700
	}
	return snapshot, nil
}

func (driver *fakeWeChatProxyDriver) Click(pid int32, control weChatProxyControl) error {
	driver.clicks = append(driver.clicks, control)
	driver.clickPIDs = append(driver.clickPIDs, pid)
	switch control {
	case weChatProxyControlSettings:
		driver.page = weChatProxyPageProxy
	case weChatProxyControlEnabled:
		driver.enabled = !driver.enabled
	case weChatProxyControlSave:
		driver.page = weChatProxyPageLogin
	case weChatProxyControlEnter:
		if driver.failEnter {
			return errors.New("enter rejected")
		}
		driver.page = weChatProxyPageMain
	default:
		return errors.New("unexpected control")
	}
	return nil
}

func (driver *fakeWeChatProxyDriver) SetField(pid int32, control weChatProxyControl, value string) (string, error) {
	driver.setFieldPIDs = append(driver.setFieldPIDs, pid)
	switch control {
	case weChatProxyControlAddress:
		driver.address = value
		if driver.failAddressReadbackOnce {
			driver.failAddressReadbackOnce = false
			return "", errors.New("address readback failed")
		}
		return driver.address, nil
	case weChatProxyControlPort:
		if driver.failSetPort {
			driver.failSetPort = false
			return driver.port, errors.New("port rejected")
		}
		driver.port = value
		if driver.failPortReadbackOnce {
			driver.failPortReadbackOnce = false
			return "", errors.New("port readback failed")
		}
		if driver.mismatchPortReadbackOnce {
			driver.mismatchPortReadbackOnce = false
			return "different", nil
		}
		return driver.port, nil
	default:
		return "", errors.New("unexpected field")
	}
}

func TestConfigureWeChatProxyCompletesOnlyAfterVerifiedSave(t *testing.T) {
	driver := newFakeWeChatProxyDriver()
	result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
		Address: "127.0.0.1",
		Port:    "2023",
	})
	if result.Outcome != WeChatProxyOutcomeConfigured ||
		result.Stage != WeChatProxyStageCompleted ||
		!result.CheckboxConfirmed ||
		!result.AddressConfirmed ||
		!result.PortConfirmed ||
		!result.PageDismissed ||
		!result.EntryConfirmed {
		t.Fatalf("result = %#v", result)
	}
	if driver.page != weChatProxyPageMain ||
		!driver.enabled ||
		driver.address != "127.0.0.1" ||
		driver.port != "2023" {
		t.Fatalf("driver state = %#v", driver)
	}
	wantClicks := []weChatProxyControl{
		weChatProxyControlSettings,
		weChatProxyControlEnabled,
		weChatProxyControlSave,
		weChatProxyControlEnter,
	}
	if len(driver.clicks) != len(wantClicks) {
		t.Fatalf("clicks = %v, want %v", driver.clicks, wantClicks)
	}
	for index := range wantClicks {
		if driver.clicks[index] != wantClicks[index] {
			t.Fatalf("clicks = %v, want %v", driver.clicks, wantClicks)
		}
	}
}

func TestConfigureWeChatProxyDoesNotRestartAnAlreadyEnteredSessionWithoutRepair(t *testing.T) {
	driver := newFakeWeChatProxyDriver()
	driver.page = weChatProxyPageMain
	result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
		Address: "127.0.0.1",
		Port:    "2023",
	})
	if result.Outcome != WeChatProxyOutcomeAlreadyEntered ||
		result.SessionRestarted ||
		driver.restarts != 0 {
		t.Fatalf("result = %#v, driver = %#v", result, driver)
	}
}

func TestConfigureWeChatProxyRestartsAnAlreadyEnteredSessionForExplicitRepair(t *testing.T) {
	driver := newFakeWeChatProxyDriver()
	driver.page = weChatProxyPageMain
	result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
		Address:          "127.0.0.1",
		Port:             "2023",
		RepairConnection: true,
	})
	if result.Outcome != WeChatProxyOutcomeConfigured ||
		!result.SessionRestarted ||
		!result.EntryConfirmed ||
		driver.restarts != 1 {
		t.Fatalf("result = %#v, driver = %#v", result, driver)
	}
	if len(driver.snapshotPIDs) < 2 || driver.snapshotPIDs[0] != 42 {
		t.Fatalf("snapshot PIDs = %v, want initial PID 42 followed by restarted PID", driver.snapshotPIDs)
	}
	for _, pid := range driver.snapshotPIDs[1:] {
		if pid != 43 {
			t.Fatalf("snapshot PIDs = %v, want all post-restart snapshots on PID 43", driver.snapshotPIDs)
		}
	}
	for _, pid := range append(append([]int32{}, driver.clickPIDs...), driver.setFieldPIDs...) {
		if pid != 43 {
			t.Fatalf("post-restart operation used stale PID %d: clicks=%v fields=%v", pid, driver.clickPIDs, driver.setFieldPIDs)
		}
	}
}

func TestConfigureWeChatProxyAllowsPIDReuseAfterVerifiedRestart(t *testing.T) {
	driver := newFakeWeChatProxyDriver()
	driver.page = weChatProxyPageMain
	driver.restartPID = driver.pid
	result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
		Address:          "127.0.0.1",
		Port:             "2023",
		RepairConnection: true,
	})
	if result.Outcome != WeChatProxyOutcomeConfigured ||
		!result.SessionRestarted ||
		!result.EntryConfirmed ||
		driver.restarts != 1 ||
		driver.page != weChatProxyPageMain {
		t.Fatalf("result = %#v, driver = %#v", result, driver)
	}
}

func TestConfigureWeChatProxyKeepsSaveEvidenceWhenEntryIsUnconfirmed(t *testing.T) {
	driver := newFakeWeChatProxyDriver()
	driver.failEnter = true
	result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
		Address: "127.0.0.1",
		Port:    "2023",
	})
	if result.Outcome != WeChatProxyOutcomeEntryUnconfirmed ||
		result.Stage != WeChatProxyStageEnter ||
		!result.CheckboxConfirmed ||
		!result.AddressConfirmed ||
		!result.PortConfirmed ||
		!result.PageDismissed ||
		result.EntryConfirmed {
		t.Fatalf("result = %#v", result)
	}
}

func TestConfigureWeChatProxyFailsClosedForPermissionVersionAndConflict(t *testing.T) {
	t.Run("permission", func(t *testing.T) {
		driver := newFakeWeChatProxyDriver()
		driver.status.AccessibilityTrusted = false
		result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
			Address: "127.0.0.1",
			Port:    "2023",
		})
		if result.Outcome != WeChatProxyOutcomePermissionRequired || !driver.prompted {
			t.Fatalf("result = %#v, prompted = %v", result, driver.prompted)
		}
		if len(driver.clicks) != 0 {
			t.Fatalf("unexpected clicks: %v", driver.clicks)
		}
	})

	t.Run("version", func(t *testing.T) {
		driver := newFakeWeChatProxyDriver()
		driver.status.VersionSupported = false
		result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
			Address: "127.0.0.1",
			Port:    "2023",
		})
		if result.Outcome != WeChatProxyOutcomeUnsupported {
			t.Fatalf("result = %#v", result)
		}
		if len(driver.clicks) != 0 {
			t.Fatalf("unexpected clicks: %v", driver.clicks)
		}
	})

	t.Run("existing proxy", func(t *testing.T) {
		driver := newFakeWeChatProxyDriver()
		driver.page = weChatProxyPageProxy
		driver.enabled = true
		driver.address = "127.0.0.1"
		driver.port = "9999"
		result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
			Address: "127.0.0.1",
			Port:    "2023",
		})
		if result.Outcome != WeChatProxyOutcomeConflict {
			t.Fatalf("result = %#v", result)
		}
		if len(driver.clicks) != 0 || driver.port != "9999" {
			t.Fatalf("existing proxy was changed: %#v", driver)
		}
	})

	t.Run("disabled proxy reveals a conflicting stored endpoint", func(t *testing.T) {
		driver := newFakeWeChatProxyDriver()
		driver.page = weChatProxyPageProxy
		driver.enabled = false
		driver.address = "127.0.0.1"
		driver.port = "9999"
		result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
			Address: "127.0.0.1",
			Port:    "2023",
		})
		if result.Outcome != WeChatProxyOutcomeConflict {
			t.Fatalf("result = %#v", result)
		}
		if driver.enabled || driver.address != "127.0.0.1" || driver.port != "9999" {
			t.Fatalf("revealed proxy was overwritten: %#v", driver)
		}
		wantClicks := []weChatProxyControl{
			weChatProxyControlEnabled,
			weChatProxyControlEnabled,
		}
		if len(driver.clicks) != len(wantClicks) {
			t.Fatalf("clicks = %v, want enable followed by rollback", driver.clicks)
		}
		for index := range wantClicks {
			if driver.clicks[index] != wantClicks[index] {
				t.Fatalf("clicks = %v, want %v", driver.clicks, wantClicks)
			}
		}
	})
}

func TestConfigureWeChatProxyRollsBackPartialChanges(t *testing.T) {
	driver := newFakeWeChatProxyDriver()
	driver.failSetPort = true
	result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
		Address: "127.0.0.1",
		Port:    "2023",
	})
	if result.Outcome != WeChatProxyOutcomeInteractionFailed {
		t.Fatalf("result = %#v", result)
	}
	if driver.enabled || driver.address != "" || driver.port != "" {
		t.Fatalf("partial changes were not rolled back: %#v", driver)
	}
}

func TestConfigureWeChatProxyRollsBackWritesWhenReadbackFails(t *testing.T) {
	tests := []struct {
		name    string
		enabled bool
		prepare func(*fakeWeChatProxyDriver)
	}{
		{
			name: "address readback error with originally disabled proxy",
			prepare: func(driver *fakeWeChatProxyDriver) {
				driver.failAddressReadbackOnce = true
			},
		},
		{
			name:    "port readback error with originally enabled proxy",
			enabled: true,
			prepare: func(driver *fakeWeChatProxyDriver) {
				driver.failPortReadbackOnce = true
			},
		},
		{
			name:    "port readback mismatch with originally enabled proxy",
			enabled: true,
			prepare: func(driver *fakeWeChatProxyDriver) {
				driver.mismatchPortReadbackOnce = true
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			driver := newFakeWeChatProxyDriver()
			driver.enabled = test.enabled
			driver.page = weChatProxyPageProxy
			test.prepare(driver)

			result := configureWeChatProxy(context.Background(), driver, WeChatProxySettings{
				Address: "127.0.0.1",
				Port:    "2023",
			})
			if result.Outcome != WeChatProxyOutcomeInteractionFailed {
				t.Fatalf("result = %#v", result)
			}
			if driver.enabled != test.enabled || driver.address != "" || driver.port != "" {
				t.Fatalf("uncertain native write was not rolled back: %#v", driver)
			}
		})
	}
}

func TestConfigureWeChatProxyRejectsConcurrentAction(t *testing.T) {
	weChatActionMu.Lock()
	defer weChatActionMu.Unlock()
	result := ConfigureWeChatProxy(WeChatProxySettings{
		Address: "127.0.0.1",
		Port:    "2023",
	})
	if result.Outcome != WeChatProxyOutcomeBusy {
		t.Fatalf("result = %#v", result)
	}
}

func TestConfigureWeChatProxyRejectsInvalidListenerPortsBeforeAutomation(t *testing.T) {
	for _, port := range []string{"", "0", "65536", "not-a-port"} {
		result := ConfigureWeChatProxy(WeChatProxySettings{
			Address: "127.0.0.1",
			Port:    port,
		})
		if result.Outcome != WeChatProxyOutcomeUnsupported ||
			result.Stage != WeChatProxyStageFields {
			t.Fatalf("port %q result = %#v", port, result)
		}
	}
}
