package api

import (
	"os"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func loadLibraryStateRuntime(t *testing.T) *goja.Runtime {
	t.Helper()
	script, err := os.ReadFile("ui/library.js")
	if err != nil {
		t.Fatalf("read library.js: %v", err)
	}
	const trailer = `  window.addEventListener("DOMContentLoaded", init);
})();`
	const replacement = `  window.__libraryTest = {
    state,
    el,
    uniqueMatchingAccount,
    isCurrentMPCapture,
    isCurrentContentRequest,
    invalidateContentLoad,
    resetContentState,
    stopMPCapturePolling,
    cancelMPCaptureForRefresh,
    mpCaptureTimeoutMessage,
    proxyTargetTotals,
    proxyAssistProgress,
    weChatProxyAutomationMessage,
    isCurrentWeChatProxyAssist,
    isCurrentWeChatProxyConfigure,
    canWeChatProxyPollUpdate,
    stopWeChatProxyAssist,
    consumeWeChatProxyRepairOffer,
  };
})();`
	source := strings.Replace(string(script), trailer, replacement, 1)
	if source == string(script) {
		t.Fatal("library.js test export trailer was not found")
	}

	vm := goja.New()
	if _, err := vm.RunString(`
		var window = {
			location: { search: "" },
			clearTimeout: function () {},
			setTimeout: function () { return 1; }
		};
		function URLSearchParams() {
			this.get = function () { return null; };
		}
	`); err != nil {
		t.Fatalf("prepare JavaScript runtime: %v", err)
	}
	if _, err := vm.RunString(source); err != nil {
		t.Fatalf("load library.js: %v", err)
	}
	return vm
}

func runLibraryStateAssertion(t *testing.T, vm *goja.Runtime, assertion string) {
	t.Helper()
	if _, err := vm.RunString(`
		(function () {
			const api = window.__libraryTest;
			` + assertion + `
		})();
	`); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryOfficialAccountAutoSelectionRequiresUniqueMatch(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		const accounts = [
			{ biz: "a", nickname: "新华日报" },
			{ biz: "b", nickname: "新华社" }
		];
		if (api.uniqueMatchingAccount(accounts, 2, "新华") !== null) {
			throw new Error("substring matches must not auto-select the first account");
		}
		if (api.uniqueMatchingAccount(accounts, 2, "新华社").biz !== "b") {
			throw new Error("one exact nickname must be selected");
		}
		if (api.uniqueMatchingAccount([accounts[0]], 1, "日报").biz !== "a") {
			throw new Error("one server result must be selected");
		}
	`)
}

func TestLibraryPollingAndContentGenerationsRejectStaleResponses(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		api.state.source = "mp";
		api.state.mpSearchKeyword = "目标";
		api.state.mpCaptureStartedAt = 1;
		const captureGeneration = api.state.mpCaptureGeneration;
		if (!api.isCurrentMPCapture("目标", captureGeneration)) {
			throw new Error("current capture request was rejected");
		}
		api.stopMPCapturePolling(false);
		if (api.isCurrentMPCapture("目标", captureGeneration)) {
			throw new Error("cancelled capture request remained current");
		}

		api.state.source = "mp";
		api.state.selectedSource = { id: "account-a" };
		const contentGeneration = api.state.contentGeneration;
		if (!api.isCurrentContentRequest(contentGeneration, "mp", "account-a")) {
			throw new Error("current content request was rejected");
		}
		api.invalidateContentLoad();
		api.state.selectedSource = { id: "account-b" };
		if (api.isCurrentContentRequest(contentGeneration, "mp", "account-a")) {
			throw new Error("account A response can still update account B");
		}
		const nextGeneration = api.state.contentGeneration;
		api.state.source = "channels";
		api.state.selectedSource = { id: "channel-c" };
		if (api.isCurrentContentRequest(nextGeneration, "mp", "account-b")) {
			throw new Error("source switch did not reject the old request");
		}
	`)
}

func TestLibrarySearchMissResetAndPollingErrorMessage(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		api.state.selectedSource = { id: "account-a" };
		api.state.items = [{ key: "old-content" }];
		api.state.selected.add("old-content");
		api.state.hasMore = true;
		api.state.loading = true;
		api.resetContentState();
		if (api.state.selectedSource !== null ||
		    api.state.items.length !== 0 ||
		    api.state.selected.size !== 0 ||
		    api.state.hasMore ||
		    api.state.loading) {
			throw new Error("search miss did not clear the previous account state");
		}

		api.state.mpCaptureHadFailedCheck = true;
		api.state.mpCaptureHadSuccessfulCheck = false;
		if (!api.mpCaptureTimeoutMessage().includes("检查持续失败")) {
			throw new Error("all failed polls were described as an uncaptured account");
		}
		api.state.mpCaptureHadSuccessfulCheck = true;
		if (!api.mpCaptureTimeoutMessage().includes("等待已结束")) {
			throw new Error("successful empty checks did not retain the capture guidance");
		}
	`)
}

func TestLibraryRefreshCancelsInFlightMPCapture(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		api.state.source = "mp";
		api.state.mpCaptureStartedAt = 123;
		api.state.mpCaptureTimer = 456;
		api.state.mpCaptureAttempt = 3;
		api.el["mp-capture-status"] = { textContent: "正在等待" };
		api.el["open-wechat-button"] = { disabled: true };
		const captureGeneration = api.state.mpCaptureGeneration;
		const requestID = api.state.mpAccountsRequestID;

		api.cancelMPCaptureForRefresh();

		if (api.state.mpCaptureStartedAt !== 0 ||
		    api.state.mpCaptureTimer !== 0 ||
		    api.state.mpCaptureAttempt !== 0) {
			throw new Error("refresh left the capture wait active");
		}
		if (api.state.mpCaptureGeneration !== captureGeneration + 1) {
			throw new Error("refresh did not invalidate the capture generation");
		}
		if (api.state.mpAccountsRequestID !== requestID + 1) {
			throw new Error("refresh did not invalidate the in-flight list request");
		}
		if (api.el["mp-capture-status"].textContent !== "" ||
		    api.el["open-wechat-button"].disabled) {
			throw new Error("refresh did not restore the capture controls");
		}
	`)
}

func TestLibraryProxyAssistRequiresFreshEvidence(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		const baseline = {
			frontend: { any: false },
			diagnostics: {
				startedAt: "same-process",
				proxyRequests: 10,
				targets: {
					channels: { requests: 3, htmlResponses: 1, htmlInjections: 1 },
					officialAccount: { requests: 2, htmlResponses: 1, htmlInjections: 1 }
				}
			}
		};
		const noChange = JSON.parse(JSON.stringify(baseline));
		if (api.proxyAssistProgress(noChange, baseline).state !== "waiting") {
			throw new Error("stale counters were treated as fresh connection evidence");
		}
		api.state.wechatProxyConfigurationSaved = true;
		const savedWaiting = api.proxyAssistProgress(noChange, baseline);
		if (savedWaiting.state !== "waiting" || !savedWaiting.message.includes("已保存并已进入微信")) {
			throw new Error("saved proxy state was overwritten by the next idle poll");
		}
		api.state.wechatProxyConfigurationSaved = false;

		const genericTraffic = JSON.parse(JSON.stringify(baseline));
		genericTraffic.diagnostics.proxyRequests += 1;
		if (api.proxyAssistProgress(genericTraffic, baseline).state !== "traffic") {
			throw new Error("generic proxy traffic was not distinguished from target traffic");
		}

		const targetTraffic = JSON.parse(JSON.stringify(baseline));
		targetTraffic.diagnostics.targets.channels.requests += 1;
		if (api.proxyAssistProgress(targetTraffic, baseline).state !== "traffic") {
			throw new Error("fresh target traffic was not detected");
		}

		const injected = JSON.parse(JSON.stringify(baseline));
		injected.diagnostics.targets.officialAccount.htmlInjections += 1;
		if (api.proxyAssistProgress(injected, baseline).state !== "ready") {
			throw new Error("fresh HTML injection was not accepted as ready evidence");
		}

		const frontend = JSON.parse(JSON.stringify(baseline));
		frontend.frontend.any = true;
		if (api.proxyAssistProgress(frontend, baseline).state !== "ready") {
			throw new Error("live injected frontend connection was not accepted");
		}
		const existingFrontendBaseline = JSON.parse(JSON.stringify(frontend));
		if (api.proxyAssistProgress(frontend, existingFrontendBaseline).state !== "waiting") {
			throw new Error("pre-existing frontend state was treated as fresh connection evidence");
		}

		const restarted = JSON.parse(JSON.stringify(baseline));
		restarted.diagnostics.startedAt = "new-process";
		if (api.proxyAssistProgress(restarted, baseline).state !== "restarted") {
			throw new Error("proxy process restart did not invalidate the baseline");
		}
	`)
}

func TestLibraryProxyConfigureOwnershipAndCloseSafety(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		api.el["wechat-proxy-button"] = { disabled: true };
		api.el["wechat-proxy-assist"] = { hidden: false };
		api.state.wechatProxyAssistStartedAt = 123;
		api.state.wechatProxyConfigureActive = true;
		api.state.wechatProxyConfigureRequestID = 7;
		const generation = api.state.wechatProxyAssistGeneration;
		if (!api.isCurrentWeChatProxyConfigure(generation, 7) ||
		    api.isCurrentWeChatProxyConfigure(generation, 6)) {
			throw new Error("configure request ownership was not enforced");
		}

		const stopped = api.stopWeChatProxyAssist(true);
		if (stopped !== false ||
		    !api.state.wechatProxyConfigureActive ||
		    api.state.wechatProxyAssistStartedAt !== 123 ||
		    api.state.wechatProxyAssistGeneration !== generation ||
		    api.state.wechatProxyConfigureRequestID !== 7) {
			throw new Error("closing the panel cancelled an active backend operation");
		}
		if (!api.el["wechat-proxy-assist"].hidden) {
			throw new Error("active operation panel did not hide");
		}

		api.state.wechatProxyConfigureActive = false;
		api.stopWeChatProxyAssist(false);
		if (api.isCurrentWeChatProxyConfigure(generation, 7) ||
		    api.state.wechatProxyConfigureRequestID !== 8) {
			throw new Error("completed operation was not invalidated on stop");
		}
	`)
}

func TestLibraryProxyRepairOfferIsConsumedOnce(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		api.state.wechatProxyRepairOffered = true;
		if (api.consumeWeChatProxyRepairOffer() !== true) {
			throw new Error("explicit repair offer was not used");
		}
		if (api.state.wechatProxyRepairOffered ||
		    api.consumeWeChatProxyRepairOffer() !== false) {
			throw new Error("repair offer remained available after one request");
		}
		api.state.wechatProxyRepairOffered = true;
		if (api.consumeWeChatProxyRepairOffer() !== true) {
			throw new Error("a newly offered explicit repair was not accepted");
		}
	`)
}

func TestLibraryCriticalProxyErrorCannotBeTreatedAsReady(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		api.state.wechatProxyAssistStartedAt = 123;
		api.state.wechatProxyCriticalStatusPinned = true;
		api.state.wechatProxyStatusPinned = true;
		const baseline = { frontend: { any: false } };
		const current = { frontend: { any: true } };
		if (api.proxyAssistProgress(current, baseline).state !== "ready") {
			throw new Error("test fixture must contain fresh frontend evidence");
		}
		if (!api.state.wechatProxyCriticalStatusPinned ||
		    !api.state.wechatProxyStatusPinned) {
			throw new Error("critical configuration error pin was lost");
		}
		if (api.canWeChatProxyPollUpdate()) {
			throw new Error("polling could overwrite a critical configuration error");
		}
		api.state.wechatProxyCriticalStatusPinned = false;
		api.state.wechatProxyConfigureActive = true;
		if (api.canWeChatProxyPollUpdate()) {
			throw new Error("polling could mark ready during active configuration");
		}
		api.state.wechatProxyConfigureActive = false;
		if (!api.canWeChatProxyPollUpdate()) {
			throw new Error("polling did not resume after the operation completed");
		}
	`)
}

func TestLibraryProxyAssistGenerationRejectsCancelledPolling(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		api.el["wechat-proxy-button"] = { disabled: true };
		api.el["wechat-proxy-assist"] = { hidden: false };
		api.state.wechatProxyAssistStartedAt = 123;
		api.state.wechatProxyAssistTimer = 456;
		const generation = api.state.wechatProxyAssistGeneration;
		if (!api.isCurrentWeChatProxyAssist(generation)) {
			throw new Error("active proxy check was rejected");
		}

		api.stopWeChatProxyAssist(true);

		if (api.state.wechatProxyAssistStartedAt !== 0 ||
		    api.state.wechatProxyAssistTimer !== 0 ||
		    api.state.wechatProxyAssistBaseline !== null) {
			throw new Error("cancelled proxy check left runtime state active");
		}
		if (api.state.wechatProxyAssistGeneration !== generation + 1 ||
		    api.isCurrentWeChatProxyAssist(generation)) {
			throw new Error("cancelled proxy check did not invalidate its generation");
		}
		if (api.el["wechat-proxy-button"].disabled ||
		    !api.el["wechat-proxy-assist"].hidden) {
			throw new Error("cancelled proxy check did not restore the controls");
		}
	`)
}

func TestLibraryProxyAutomationMessagesDoNotOverstateSuccess(t *testing.T) {
	vm := loadLibraryStateRuntime(t)
	runLibraryStateAssertion(t, vm, `
		const conflict = api.weChatProxyAutomationMessage({
			outcome: "existing_configuration_conflict"
		});
		if (!conflict.includes("不会覆盖") && !conflict.includes("已停止")) {
			throw new Error("proxy conflict did not explain the fail-closed behavior");
		}
		const changed = api.weChatProxyAutomationMessage({ outcome: "ui_changed" });
		if (!changed.includes("没有执行保存")) {
			throw new Error("UI mismatch was described as a saved configuration");
		}
		const unknown = api.weChatProxyAutomationMessage({ outcome: "interaction_failed" });
		if (unknown.includes("已保存") || unknown.includes("配置成功")) {
			throw new Error("failed automation overstated success");
		}
	`)
}
