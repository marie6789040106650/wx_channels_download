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
    isCurrentWeChatProxyAssist,
    stopWeChatProxyAssist,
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

		const restarted = JSON.parse(JSON.stringify(baseline));
		restarted.diagnostics.startedAt = "new-process";
		if (api.proxyAssistProgress(restarted, baseline).state !== "restarted") {
			throw new Error("proxy process restart did not invalidate the baseline");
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
