(() => {
  "use strict";

  const query = new URLSearchParams(window.location.search);
  const state = {
    source: query.get("source") === "channels" ? "channels" : "mp",
    token: query.get("token") || "",
    accounts: [],
    accountsTotal: 0,
    channelResults: [],
    selectedSource: null,
    items: [],
    selected: new Set(),
    contentQuery: "",
    tag: "",
    page: 1,
    pageSize: 24,
    loading: false,
    hasMore: false,
    mpOffset: 0,
    channelMarker: "",
    profileTags: [],
    mpSearchKeyword: "",
    mpCaptureTimer: 0,
    mpCaptureStartedAt: 0,
    mpCaptureAttempt: 0,
    mpCaptureGeneration: 0,
    mpCaptureHadSuccessfulCheck: false,
    mpCaptureHadFailedCheck: false,
    mpAccountsRequestID: 0,
    contentGeneration: 0,
    openWeChatAvailable: false,
    wechatProxyAssistTimer: 0,
    wechatProxyAssistStartedAt: 0,
    wechatProxyAssistAttempt: 0,
    wechatProxyAssistGeneration: 0,
    wechatProxyAssistBaseline: null,
    wechatProxyConfigureActive: false,
    wechatProxyConfigureRequestID: 0,
    wechatProxyConfigurationSaved: false,
    wechatProxyAutomation: null,
    wechatProxyRepairOffered: false,
    wechatProxyStatusPinned: false,
    wechatProxyCriticalStatusPinned: false,
  };

  const el = {};
  let toastTimer = 0;
  const mpCaptureDelays = [2000, 3000, 5000, 8000, 12000, 15000];
  const mpCaptureTimeout = 5 * 60 * 1000;
  const wechatProxyAssistDelays = [1000, 1500, 2500, 4000, 6000, 10000];
  const wechatProxyAssistTimeout = 5 * 60 * 1000;

  function bindElements() {
    [
      "refresh-button", "status-dot", "connection-title", "connection-copy",
      "tab-mp", "tab-channels", "mp-source-panel", "channels-source-panel",
      "account-search-form", "account-search", "account-search-submit",
      "account-result-summary", "account-list", "account-empty",
      "mp-search-assist", "mp-search-assist-title", "open-wechat-button",
      "open-wechat-unavailable", "mp-capture-status",
      "wechat-proxy-button", "wechat-proxy-assist", "wechat-proxy-close",
      "wechat-proxy-address", "wechat-proxy-port",
      "wechat-proxy-copy-address", "wechat-proxy-copy-port",
      "wechat-proxy-status", "wechat-proxy-configure",
      "wechat-proxy-automation-note",
      "channel-search-form", "channel-search", "channel-list",
      "channel-empty", "selected-avatar",
      "selected-title", "selected-subtitle", "download-selected", "selected-count",
      "content-search", "tag-filter", "page-size", "select-page",
      "content-summary", "clear-selection", "notice", "content-grid",
      "blank-state", "pagination", "prev-page", "next-page", "page-indicator",
      "load-more", "toast",
    ].forEach((id) => {
      el[id] = document.getElementById(id);
    });
  }

  async function request(path, options = {}) {
    const response = await fetch(path, {
      ...options,
      headers: {
        "Content-Type": "application/json",
        ...(options.headers || {}),
      },
    });
    if (!response.ok) {
      throw new Error(`本机服务返回 ${response.status}`);
    }
    const body = await response.json();
    if (typeof body.code === "number" && body.code !== 0) {
      const error = new Error(body.msg || `请求失败（${body.code}）`);
      error.code = body.code;
      throw error;
    }
    return Object.prototype.hasOwnProperty.call(body, "data") ? body.data : body;
  }

  function apiQuery(path, params = {}) {
    const url = new URL(path, window.location.origin);
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== "") {
        url.searchParams.set(key, String(value));
      }
    });
    return url.pathname + url.search;
  }

  function toast(message) {
    window.clearTimeout(toastTimer);
    el.toast.textContent = message;
    el.toast.classList.add("show");
    toastTimer = window.setTimeout(() => el.toast.classList.remove("show"), 2600);
  }

  function showNotice(message, type = "") {
    el.notice.hidden = !message;
    el.notice.textContent = message || "";
    el.notice.className = `notice${type ? ` ${type}` : ""}`;
  }

  function friendlyError(error) {
    const message = String(error && error.message ? error.message : "未知错误")
      .replace(/\s*\(loc=.*$/i, "")
      .replace(/\s*\(trace_id=.*$/i, "")
      .trim();
    if (/公众号.*凭证.*失效|凭证.*过期/.test(message)) {
      return "公众号凭证已失效，请回到微信重新打开一篇该公众号文章";
    }
    return message || "未知错误";
  }

  function decodeText(value) {
    const node = document.createElement("textarea");
    node.innerHTML = String(value || "");
    return node.value;
  }

  function absoluteWechatURL(value) {
    const decoded = decodeText(value).trim();
    if (!decoded) return "";
    if (/^https?:\/\//i.test(decoded)) return decoded;
    if (decoded.startsWith("//")) return `https:${decoded}`;
    return `https://mp.weixin.qq.com${decoded.startsWith("/") ? "" : "/"}${decoded}`;
  }

  function proxiedCover(value) {
    const target = absoluteWechatURL(value);
    return target ? `/mp/proxy?url=${encodeURIComponent(target)}` : "";
  }

  function formatDate(timestamp) {
    const value = Number(timestamp);
    if (!value) return "时间未知";
    return new Intl.DateTimeFormat("zh-CN", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(new Date(value * 1000));
  }

  function itemKey(prefix, first, second = "") {
    return `${prefix}:${String(first || "")}:${String(second || "")}`;
  }

  function unique(values) {
    return [...new Set(values.map((value) => String(value || "").trim()).filter(Boolean))];
  }

  function makeAvatar(source, className = "") {
    if (source.avatar) {
      const image = document.createElement("img");
      image.className = className;
      image.src = source.avatar;
      image.alt = "";
      image.referrerPolicy = "no-referrer";
      return image;
    }
    const avatar = document.createElement("div");
    avatar.className = `source-avatar placeholder ${className}`.trim();
    avatar.textContent = (source.name || "微").slice(0, 1);
    return avatar;
  }

  async function checkConnection() {
    try {
      const status = await request("/api/status");
      el["status-dot"].className = "status-dot ok";
      el["connection-title"].textContent = "本机服务已连接";
      const channels = status.channels && status.channels.available;
      const mp = status.official_account && status.official_account.available;
      state.openWeChatAvailable = Boolean(status.open_wechat_available);
      el["open-wechat-button"].hidden = !state.openWeChatAvailable;
      el["open-wechat-unavailable"].hidden = state.openWeChatAvailable;
      el["wechat-proxy-button"].hidden = !state.openWeChatAvailable;
      el["wechat-proxy-button"].textContent =
        channels || mp ? "微信已连接" : "打开微信并检查连接";
      el["connection-copy"].textContent =
        `公众号${mp ? "已连接" : "等待微信页面"} · 视频号${channels ? "已连接" : "等待微信页面"}`;
    } catch (error) {
      state.openWeChatAvailable = false;
      el["open-wechat-button"].hidden = true;
      el["open-wechat-unavailable"].hidden = false;
      el["wechat-proxy-button"].hidden = true;
      el["status-dot"].className = "status-dot error";
      el["connection-title"].textContent = "本机服务未连接";
      el["connection-copy"].textContent = "请保持“启动.command”窗口运行";
    }
  }

  function setSource(source, updateURL = true) {
    stopMPCapturePolling(true);
    invalidateContentLoad();
    state.source = source;
    state.selectedSource = null;
    state.items = [];
    state.selected.clear();
    state.page = 1;
    state.hasMore = false;
    state.profileTags = [];
    showNotice("");

    el["tab-mp"].classList.toggle("active", source === "mp");
    el["tab-channels"].classList.toggle("active", source === "channels");
    el["mp-source-panel"].hidden = source !== "mp";
    el["channels-source-panel"].hidden = source !== "channels";
    el["selected-title"].textContent =
      source === "mp" ? "请选择一个公众号" : "请选择一个视频号";
    el["selected-subtitle"].textContent = "内容只保存在本机下载列表中";
    replaceSelectedAvatar({ name: source === "mp" ? "公" : "视", avatar: "" });
    if (updateURL) {
      const url = new URL(window.location.href);
      url.searchParams.set("source", source);
      ["biz", "username", "nickname", "avatar"].forEach((key) => url.searchParams.delete(key));
      history.replaceState(null, "", url);
    }
    renderContent();
  }

  function invalidateContentLoad() {
    state.contentGeneration += 1;
    state.loading = false;
  }

  function resetContentState() {
    invalidateContentLoad();
    state.selectedSource = null;
    state.items = [];
    state.selected.clear();
    state.page = 1;
    state.mpOffset = 0;
    state.channelMarker = "";
    state.hasMore = false;
    state.profileTags = [];
  }

  function isCurrentContentRequest(generation, source, sourceID) {
    return generation === state.contentGeneration &&
      source === state.source &&
      Boolean(state.selectedSource) &&
      sourceID === state.selectedSource.id;
  }

  function replaceSelectedAvatar(source) {
    const replacement = makeAvatar(source);
    replacement.id = "selected-avatar";
    el["selected-avatar"].replaceWith(replacement);
    el["selected-avatar"] = replacement;
  }

  function setAccountSearchBusy(busy) {
    el["account-search"].disabled = busy;
    el["account-search-submit"].disabled = busy;
    if (busy) {
      el["account-list"].setAttribute("aria-busy", "true");
    } else {
      el["account-list"].removeAttribute("aria-busy");
    }
  }

  async function loadAccounts(keyword = "", reportError = true) {
    const requestID = ++state.mpAccountsRequestID;
    setAccountSearchBusy(true);
    try {
      const data = await request(apiQuery("/api/mp/list", {
        page: 1,
        page_size: 200,
        keyword,
        token: state.token,
      }));
      if (requestID !== state.mpAccountsRequestID) {
        return { ok: true, applied: false, accounts: [], total: 0 };
      }
      state.accounts = Array.isArray(data.list) ? data.list : [];
      state.accountsTotal = Number(data.total) || state.accounts.length;
      renderAccounts();
      updateMPAccountEmptyState(keyword);
      updateAccountResultSummary(keyword);
      return {
        ok: true,
        applied: true,
        accounts: state.accounts,
        total: state.accountsTotal,
      };
    } catch (error) {
      if (requestID !== state.mpAccountsRequestID) {
        return { ok: false, applied: false, error };
      }
      if (reportError) {
        showNotice(`公众号列表检查失败：${friendlyError(error)}`, "error");
      }
      return { ok: false, applied: true, error };
    } finally {
      if (requestID === state.mpAccountsRequestID) {
        setAccountSearchBusy(false);
      }
    }
  }

  function renderAccounts() {
    el["account-list"].replaceChildren();
    state.accounts.forEach((account) => {
        const button = document.createElement("button");
        button.type = "button";
        button.className =
          `source-item${state.selectedSource && state.selectedSource.id === account.biz ? " active" : ""}`;
        const avatar = makeAvatar({
          name: account.nickname,
          avatar: proxiedCover(account.avatar_url),
        });
        const text = document.createElement("span");
        const title = document.createElement("strong");
        title.textContent = account.nickname || "未命名公众号";
        const subtitle = document.createElement("small");
        subtitle.textContent = account.is_effective
          ? "已捕获 · 可下载"
          : "已捕获 · 需在微信重开";
        text.append(title, subtitle);
        button.append(avatar, text);
        button.addEventListener("click", () => selectAccount(account));
        el["account-list"].appendChild(button);
      });
  }

  function updateAccountResultSummary(keyword) {
    if (!keyword) {
      el["account-result-summary"].textContent =
        state.accountsTotal > 200
          ? `共 ${state.accountsTotal} 个，当前显示前 200 个`
          : `本机已捕获 ${state.accountsTotal} 个公众号`;
      return;
    }
    if (state.accountsTotal === 0) {
      el["account-result-summary"].textContent = "";
      return;
    }
    el["account-result-summary"].textContent =
      state.accountsTotal > 200
        ? `匹配 ${state.accountsTotal} 个，当前显示前 200 个`
        : `匹配 ${state.accountsTotal} 个公众号`;
  }

  function uniqueMatchingAccount(accounts, total, keyword) {
    const normalized = keyword.trim().toLocaleLowerCase();
    const exact = accounts.filter((account) =>
      String(account.nickname || "").trim().toLocaleLowerCase() === normalized);
    if (exact.length === 1) return exact[0];
    if (total === 1 && accounts.length === 1) return accounts[0];
    return null;
  }

  function clearSelectedSourceForMPSearch(keyword) {
    resetContentState();
    el["selected-title"].textContent = keyword
      ? `正在等待捕获“${keyword}”`
      : "请选择一个公众号";
    el["selected-subtitle"].textContent =
      keyword ? "请在微信原生搜索中打开该公众号的一篇文章" : "内容只保存在本机下载列表中";
    replaceSelectedAvatar({ name: "公", avatar: "" });
    const url = new URL(window.location.href);
    url.searchParams.set("source", "mp");
    url.searchParams.delete("biz");
    history.replaceState(null, "", url);
    renderAccounts();
    renderContent();
  }

  function updateMPAccountEmptyState(keyword) {
    const hasAccounts = state.accounts.length > 0;
    const hasKeyword = Boolean(keyword);
    el["account-empty"].hidden = hasAccounts || hasKeyword;
    el["mp-search-assist"].hidden = hasAccounts || !hasKeyword;
    if (!hasAccounts && hasKeyword) {
      el["mp-search-assist-title"].textContent = `本机还没有捕获“${keyword}”`;
      if (!state.mpCaptureStartedAt) {
        el["mp-capture-status"].textContent =
          "这里不会用网页结果冒充微信搜索；打开真实公众号文章后才会加入列表。";
      }
    }
  }

  async function searchAccounts(event) {
    event.preventDefault();
    stopMPCapturePolling(true);
    const keyword = el["account-search"].value.trim();
    state.mpSearchKeyword = keyword;
    el["mp-search-assist"].hidden = true;
    el["account-result-summary"].textContent = "正在检查本机已捕获列表…";
    const result = await loadAccounts(keyword);
    if (!result.applied || state.source !== "mp") return;
    if (!result.ok) {
      el["account-result-summary"].textContent = "检查失败，已保留上次结果";
      return;
    }
    if (keyword && result.total === 0) {
      clearSelectedSourceForMPSearch(keyword);
      updateMPAccountEmptyState(keyword);
      return;
    }
    const account = keyword
      ? uniqueMatchingAccount(result.accounts, result.total, keyword)
      : null;
    if (account) {
      await selectAccount(account);
    } else if (keyword && result.total > 1) {
      clearSelectedSourceForMPSearch("");
      showNotice(`找到 ${result.total} 个匹配公众号，请从左侧选择准确账号。`);
    }
  }

  function stopMPCapturePolling(resetStatus = false) {
    if (state.mpCaptureTimer) {
      window.clearTimeout(state.mpCaptureTimer);
    }
    state.mpCaptureTimer = 0;
    state.mpCaptureStartedAt = 0;
    state.mpCaptureAttempt = 0;
    state.mpCaptureHadSuccessfulCheck = false;
    state.mpCaptureHadFailedCheck = false;
    state.mpCaptureGeneration += 1;
    state.mpAccountsRequestID += 1;
    if (el["account-search"]) {
      setAccountSearchBusy(false);
    }
    if (resetStatus && el["mp-capture-status"]) {
      el["mp-capture-status"].textContent = "";
      el["open-wechat-button"].disabled = false;
    }
  }

  function cancelMPCaptureForRefresh() {
    stopMPCapturePolling(true);
  }

  function isCurrentMPCapture(keyword, generation) {
    return Boolean(state.mpCaptureStartedAt) &&
      state.source === "mp" &&
      state.mpSearchKeyword === keyword &&
      state.mpCaptureGeneration === generation;
  }

  function scheduleMPCapturePoll(keyword, generation) {
    const index = Math.min(state.mpCaptureAttempt, mpCaptureDelays.length - 1);
    state.mpCaptureTimer = window.setTimeout(
      () => pollMPCapture(keyword, generation),
      mpCaptureDelays[index],
    );
  }

  function mpCaptureTimeoutMessage() {
    return state.mpCaptureHadFailedCheck && !state.mpCaptureHadSuccessfulCheck
      ? "本机公众号列表检查持续失败。请确认启动窗口仍在运行，再点击“刷新”。"
      : "等待已结束。请确认打开的是公众号文章页，并且页面上的“下载”入口已经出现。";
  }

  function proxyTargetTotals(diagnostics) {
    const targets = diagnostics && diagnostics.targets ? diagnostics.targets : {};
    return ["channels", "officialAccount"].reduce((totals, key) => {
      const item = targets[key] || {};
      totals.requests += Number(item.requests) || 0;
      totals.htmlResponses += Number(item.htmlResponses) || 0;
      totals.htmlInjections += Number(item.htmlInjections) || 0;
      totals.anchorMisses += Number(item.htmlInjectionAnchorMisses) || 0;
      return totals;
    }, {
      requests: 0,
      htmlResponses: 0,
      htmlInjections: 0,
      anchorMisses: 0,
    });
  }

  function proxyAssistProgress(current, baseline) {
    if (baseline &&
        current && current.frontend && current.frontend.any &&
        !(baseline.frontend && baseline.frontend.any)) {
      return {
        state: "ready",
        message: "已检测到真实微信页面连接，工作台会自动继续。",
      };
    }
    const currentDiagnostics = current && current.diagnostics;
    const baselineDiagnostics = baseline && baseline.diagnostics;
    if (!currentDiagnostics || !baselineDiagnostics) {
      return {
        state: "waiting",
        message: "正在等待微信目标页面流量…",
      };
    }
    if (currentDiagnostics.startedAt !== baselineDiagnostics.startedAt) {
      return {
        state: "restarted",
        message: "下载器代理已重新启动，正在重新建立检查基线…",
      };
    }
    const now = proxyTargetTotals(currentDiagnostics);
    const before = proxyTargetTotals(baselineDiagnostics);
    if (now.htmlInjections > before.htmlInjections) {
      return {
        state: "ready",
        message: "已检测到本次真实微信页面注入，工作台会自动继续。",
      };
    }
    if (now.anchorMisses > before.anchorMisses) {
      return {
        state: "traffic",
        message: "微信流量已进入下载器，但当前页面结构未能完成注入。",
      };
    }
    if (now.htmlResponses > before.htmlResponses || now.requests > before.requests) {
      return {
        state: "traffic",
        message: "微信流量已进入下载器，正在等待目标页面完成加载…",
      };
    }
    if ((Number(currentDiagnostics.proxyRequests) || 0) >
        (Number(baselineDiagnostics.proxyRequests) || 0)) {
      return {
        state: "traffic",
        message: "代理端口收到新流量，但尚未确认来自视频号或公众号页面。",
      };
    }
    return {
      state: "waiting",
      message: state.wechatProxyConfigurationSaved
        ? "微信代理已保存并已进入微信。请打开视频号页面或公众号文章；工作台正在等待真实流量。"
        : "尚未观察到本次微信目标页面流量，请按上方步骤设置后打开目标页面。",
    };
  }

  function setWeChatProxyStatus(message, status = "waiting") {
    el["wechat-proxy-status"].textContent = message;
    el["wechat-proxy-status"].className = `proxy-assist-status ${status}`;
  }

  function updateWeChatProxyEndpoint(status) {
    if (!status) return;
    if (status.address) el["wechat-proxy-address"].textContent = status.address;
    if (status.port) el["wechat-proxy-port"].textContent = status.port;
  }

  function updateWeChatProxyAutomation(capability) {
    state.wechatProxyAutomation = capability || null;
    const button = el["wechat-proxy-configure"];
    const note = el["wechat-proxy-automation-note"];
    if (!button || !note || state.wechatProxyConfigureActive) return;
    if (capability && capability.supported && capability.version_supported) {
      button.disabled = false;
      button.textContent = state.wechatProxyRepairOffered
        ? "已确认连接失败：重启后重新配置"
        : capability.accessibility_trusted
          ? "自动配置并进入微信"
          : "授权、配置并进入微信";
      note.textContent = state.wechatProxyRepairOffered
        ? "只有点击左侧明确修复操作，才会正常退出微信并最多重启一次。"
        : `已识别微信 ${capability.wechat_version || ""}（${capability.wechat_build || ""}）；只填写本机地址和端口。已进入微信时不会自动重启。`;
      return;
    }
    button.disabled = true;
    button.textContent = "此版本暂不支持自动配置";
    note.textContent = "当前界面未通过严格验证，请使用下方地址和端口手动设置。";
  }

  function stopWeChatProxyAssist(hide = false) {
    if (state.wechatProxyConfigureActive) {
      if (hide && el["wechat-proxy-assist"]) {
        el["wechat-proxy-assist"].hidden = true;
      }
      return false;
    }
    if (state.wechatProxyAssistTimer) {
      window.clearTimeout(state.wechatProxyAssistTimer);
    }
    state.wechatProxyAssistTimer = 0;
    state.wechatProxyAssistStartedAt = 0;
    state.wechatProxyAssistAttempt = 0;
    state.wechatProxyAssistBaseline = null;
    state.wechatProxyConfigureActive = false;
    state.wechatProxyConfigurationSaved = false;
    state.wechatProxyRepairOffered = false;
    state.wechatProxyStatusPinned = false;
    state.wechatProxyCriticalStatusPinned = false;
    state.wechatProxyAssistGeneration += 1;
    state.wechatProxyConfigureRequestID += 1;
    if (el["wechat-proxy-button"]) el["wechat-proxy-button"].disabled = false;
    updateWeChatProxyAutomation(state.wechatProxyAutomation);
    if (hide && el["wechat-proxy-assist"]) el["wechat-proxy-assist"].hidden = true;
    return true;
  }

  function isCurrentWeChatProxyAssist(generation) {
    return Boolean(state.wechatProxyAssistStartedAt) &&
      state.wechatProxyAssistGeneration === generation;
  }

  function isCurrentWeChatProxyConfigure(generation, requestID) {
    return state.wechatProxyConfigureActive &&
      isCurrentWeChatProxyAssist(generation) &&
      state.wechatProxyConfigureRequestID === requestID;
  }

  function canWeChatProxyPollUpdate() {
    return !state.wechatProxyConfigureActive &&
      !state.wechatProxyCriticalStatusPinned;
  }

  function finishWeChatProxyAssist(generation, message) {
    if (!isCurrentWeChatProxyAssist(generation)) return;
    state.wechatProxyRepairOffered = false;
    state.wechatProxyStatusPinned = false;
    state.wechatProxyCriticalStatusPinned = false;
    setWeChatProxyStatus(message, "ready");
    el["wechat-proxy-button"].textContent = "微信已连接";
    toast("微信代理连接已确认");
    state.wechatProxyAssistTimer = window.setTimeout(() => {
      if (!isCurrentWeChatProxyAssist(generation)) return;
      stopWeChatProxyAssist(true);
      checkConnection();
    }, 1200);
  }

  function scheduleWeChatProxyAssistPoll(generation) {
    const index = Math.min(
      state.wechatProxyAssistAttempt,
      wechatProxyAssistDelays.length - 1,
    );
    state.wechatProxyAssistTimer = window.setTimeout(
      () => pollWeChatProxyAssist(generation),
      wechatProxyAssistDelays[index],
    );
  }

  async function pollWeChatProxyAssist(generation) {
    if (!isCurrentWeChatProxyAssist(generation)) return;
    state.wechatProxyAssistTimer = 0;
    state.wechatProxyAssistAttempt += 1;
    try {
      const status = await request("/api/wechat/proxy_assist/status");
      if (!isCurrentWeChatProxyAssist(generation)) return;
      updateWeChatProxyEndpoint(status);
      updateWeChatProxyAutomation(status.automation);
      if (!canWeChatProxyPollUpdate()) return;
      if (!state.wechatProxyAssistBaseline) {
        state.wechatProxyAssistBaseline = status;
      }
      const progress = proxyAssistProgress(status, state.wechatProxyAssistBaseline);
      if (progress.state === "restarted") {
        state.wechatProxyAssistBaseline = status;
        if (!state.wechatProxyCriticalStatusPinned) {
          setWeChatProxyStatus(progress.message);
        }
      } else if (progress.state === "ready" && !state.wechatProxyCriticalStatusPinned) {
        finishWeChatProxyAssist(generation, progress.message);
        return;
      } else if (!state.wechatProxyStatusPinned &&
          !state.wechatProxyCriticalStatusPinned) {
        setWeChatProxyStatus(progress.message, progress.state);
      }
    } catch (error) {
      if (!isCurrentWeChatProxyAssist(generation)) return;
      if (!canWeChatProxyPollUpdate()) return;
      if (!state.wechatProxyStatusPinned &&
          !state.wechatProxyCriticalStatusPinned) {
        setWeChatProxyStatus("暂时无法读取下载器连接状态，稍后自动重试。", "error");
      }
    }
    if (state.wechatProxyCriticalStatusPinned) return;
    if (Date.now() - state.wechatProxyAssistStartedAt >= wechatProxyAssistTimeout) {
      setWeChatProxyStatus(
        "等待已结束，但尚未观察到微信目标页面流量。请确认地址和端口，并打开视频号页面或公众号文章。",
        "error",
      );
      stopWeChatProxyAssist();
      return;
    }
    scheduleWeChatProxyAssistPoll(generation);
  }

  async function startWeChatProxyAssist(options = {}) {
    if (state.wechatProxyAssistStartedAt) {
      el["wechat-proxy-assist"].hidden = false;
      return true;
    }
    stopWeChatProxyAssist();
    el["wechat-proxy-assist"].hidden = false;
    el["wechat-proxy-button"].disabled = true;
    state.wechatProxyAssistStartedAt = Date.now();
    const generation = state.wechatProxyAssistGeneration;
    setWeChatProxyStatus("正在读取本机连接状态…");

    let initialStatus = null;
    try {
      initialStatus = await request("/api/wechat/proxy_assist/status");
      if (!isCurrentWeChatProxyAssist(generation)) return false;
      updateWeChatProxyEndpoint(initialStatus);
      updateWeChatProxyAutomation(initialStatus.automation);
      state.wechatProxyAssistBaseline = initialStatus;
      const progress = proxyAssistProgress(initialStatus, initialStatus);
      if (progress.state === "ready" && !options.alwaysOpen) {
        finishWeChatProxyAssist(generation, progress.message);
        return true;
      }
    } catch (error) {
      if (!isCurrentWeChatProxyAssist(generation)) return false;
      setWeChatProxyStatus("连接状态暂时不可读，仍会尝试打开微信。", "error");
    }

    try {
      await request("/api/open_wechat", {
        method: "POST",
        body: "{}",
      });
    } catch (error) {
      if (!isCurrentWeChatProxyAssist(generation)) return false;
      setWeChatProxyStatus(`未能自动打开微信：${friendlyError(error)}`, "error");
      stopWeChatProxyAssist();
      return false;
    }
    if (!isCurrentWeChatProxyAssist(generation)) return false;
    const initialProgress = proxyAssistProgress(initialStatus, initialStatus);
    if (initialProgress.state === "ready") {
      finishWeChatProxyAssist(generation, initialProgress.message);
      return true;
    }
    setWeChatProxyStatus(
      "微信已打开。正在等待本次真实目标页面流量；需要时按上方步骤设置一次。",
    );
    scheduleWeChatProxyAssistPoll(generation);
    return true;
  }

  function weChatProxyAutomationMessage(result) {
    switch (result && result.outcome) {
      case "permission_required":
        return "请在已打开的 macOS 设置中允许本程序使用辅助功能，然后点击“授权后重试”。";
      case "busy":
        return "另一项微信操作正在进行，请稍后重试。";
      case "existing_configuration_conflict":
        return "微信已启用另一组代理。为避免覆盖现有设置，自动配置已停止；请手动确认。";
      case "credentials_present":
        return "检测到代理账号信息。自动配置不会读取或覆盖账号、密码，请手动确认。";
      case "configured_saved_entry_unconfirmed":
        return "微信代理已经保存，但无法确认已进入主界面。请查看微信当前状态；再次点击可安全重试。";
      case "unsupported":
        return "当前微信版本或本机环境尚未通过自动配置验证，请使用下方步骤手动设置。";
      case "ui_changed":
        return "当前微信页面与已验证界面不一致，没有执行保存；请回到微信登录页后重试。";
      case "rollback_failed":
        return "自动配置未完成，且无法确认已恢复原状态。请在微信代理页面手动检查后再继续。";
      case "already_entered":
        return "微信已经进入主界面，普通检查不会重启。请先打开目标页面；只有确认页面无法连接时，才使用连接修复。";
      default:
        return "自动配置未完成，也没有把它记为成功。请回到微信登录页后重试或手动设置。";
    }
  }

  function consumeWeChatProxyRepairOffer() {
    const repairConnection = state.wechatProxyRepairOffered === true;
    state.wechatProxyRepairOffered = false;
    return repairConnection;
  }

  async function configureCurrentWeChatProxy() {
    if (state.wechatProxyConfigureActive) return;
    if (!state.wechatProxyAssistStartedAt) {
      const started = await startWeChatProxyAssist({ alwaysOpen: true });
      if (!started || !state.wechatProxyAssistStartedAt) return;
    }
    const generation = state.wechatProxyAssistGeneration;
    const repairConnection = consumeWeChatProxyRepairOffer();
    const requestID = state.wechatProxyConfigureRequestID + 1;
    state.wechatProxyConfigureRequestID = requestID;
    state.wechatProxyConfigureActive = true;
    state.wechatProxyConfigurationSaved = false;
    state.wechatProxyStatusPinned = false;
    state.wechatProxyCriticalStatusPinned = false;
    if (state.wechatProxyAssistTimer) {
      window.clearTimeout(state.wechatProxyAssistTimer);
      state.wechatProxyAssistTimer = 0;
    }
    el["wechat-proxy-configure"].disabled = true;
    el["wechat-proxy-configure"].textContent = repairConnection ? "正在修复连接…" : "正在配置…";
    setWeChatProxyStatus(
      repairConnection
        ? "正在正常退出微信、重新打开登录页并配置代理；本次最多重启一次。"
        : "正在核对微信版本、页面和按钮；只会对已验证界面执行一次操作。",
    );
    try {
      const automationResult = await request("/api/wechat/proxy_assist/configure", {
        method: "POST",
        body: JSON.stringify({ repair_connection: repairConnection }),
      });
      if (!isCurrentWeChatProxyConfigure(generation, requestID)) return;
      if (automationResult.outcome === "configured_saved_and_entered" &&
          automationResult.checkbox_confirmed &&
          automationResult.address_confirmed &&
          automationResult.port_confirmed &&
          automationResult.page_dismissed &&
          automationResult.entry_confirmed) {
        let postConfigurationBaseline = null;
        try {
          postConfigurationBaseline = await request("/api/wechat/proxy_assist/status");
        } catch (error) {
          // The next successful poll establishes a post-configuration baseline.
        }
        if (!isCurrentWeChatProxyConfigure(generation, requestID)) return;
        if (postConfigurationBaseline) {
          updateWeChatProxyEndpoint(postConfigurationBaseline);
          state.wechatProxyAutomation = postConfigurationBaseline.automation || null;
        }
        state.wechatProxyAssistBaseline = postConfigurationBaseline;
        state.wechatProxyAssistStartedAt = Date.now();
        state.wechatProxyAssistAttempt = 0;
        state.wechatProxyConfigurationSaved = true;
        state.wechatProxyRepairOffered = false;
        state.wechatProxyStatusPinned = false;
        state.wechatProxyCriticalStatusPinned = false;
        setWeChatProxyStatus(
          automationResult.session_restarted
            ? "微信已优雅重启，代理已重新保存并进入主界面。请打开视频号页面或公众号文章；工作台会继续等待真实流量。"
            : "微信代理已保存并进入主界面。请打开视频号页面或公众号文章；工作台会继续等待真实流量。",
          "traffic",
        );
        toast("微信代理已保存并进入微信");
      } else if (automationResult.outcome === "already_entered") {
        state.wechatProxyRepairOffered = true;
        state.wechatProxyStatusPinned = true;
        state.wechatProxyCriticalStatusPinned = false;
        setWeChatProxyStatus(weChatProxyAutomationMessage(automationResult), "traffic");
      } else {
        state.wechatProxyStatusPinned = true;
        state.wechatProxyCriticalStatusPinned = true;
        setWeChatProxyStatus(weChatProxyAutomationMessage(automationResult), "error");
      }
    } catch (error) {
      if (!isCurrentWeChatProxyConfigure(generation, requestID)) return;
      state.wechatProxyStatusPinned = true;
      state.wechatProxyCriticalStatusPinned = true;
      setWeChatProxyStatus(`自动配置请求失败：${friendlyError(error)}`, "error");
    } finally {
      if (!isCurrentWeChatProxyConfigure(generation, requestID)) return;
      state.wechatProxyConfigureActive = false;
      updateWeChatProxyAutomation(state.wechatProxyAutomation);
      if (el["wechat-proxy-configure"].disabled) {
        el["wechat-proxy-configure"].textContent = "请按下方步骤手动设置";
      } else if (el["wechat-proxy-status"].classList.contains("error")) {
        el["wechat-proxy-configure"].textContent = "重试自动配置";
      }
      if (!state.wechatProxyCriticalStatusPinned &&
          !state.wechatProxyAssistTimer) {
        scheduleWeChatProxyAssistPoll(generation);
      }
    }
  }

  async function copyWeChatProxyValue(elementID, label) {
    try {
      await navigator.clipboard.writeText(el[elementID].textContent.trim());
      toast(`${label}已复制`);
    } catch (error) {
      toast(`${label}未能自动复制，请手动选择`);
    }
  }

  async function pollMPCapture(keyword, generation) {
    if (!isCurrentMPCapture(keyword, generation)) return;
    state.mpCaptureTimer = 0;
    state.mpCaptureAttempt += 1;
    el["mp-capture-status"].textContent =
      `正在等待微信文章页（第 ${state.mpCaptureAttempt} 次检查）…`;
    const result = await loadAccounts(keyword, false);
    if (!isCurrentMPCapture(keyword, generation) || !result.applied) return;
    if (result.ok) {
      state.mpCaptureHadSuccessfulCheck = true;
    } else {
      state.mpCaptureHadFailedCheck = true;
      el["mp-capture-status"].textContent =
        `第 ${state.mpCaptureAttempt} 次检查失败，稍后自动重试…`;
    }
    const account = result.ok
      ? uniqueMatchingAccount(result.accounts, result.total, keyword)
      : null;
    if (account) {
      stopMPCapturePolling();
      el["open-wechat-button"].disabled = false;
      el["mp-capture-status"].textContent = `已捕获“${account.nickname || keyword}”，正在载入内容。`;
      toast("已捕获公众号");
      await selectAccount(account);
      return;
    }
    if (result.ok && result.total > 1) {
      stopMPCapturePolling();
      el["open-wechat-button"].disabled = false;
      el["mp-capture-status"].textContent =
        `已捕获 ${result.total} 个匹配公众号，请从左侧选择准确账号。`;
      return;
    }
    if (Date.now() - state.mpCaptureStartedAt >= mpCaptureTimeout) {
      const message = mpCaptureTimeoutMessage();
      stopMPCapturePolling();
      el["open-wechat-button"].disabled = false;
      el["mp-capture-status"].textContent = message;
      return;
    }
    scheduleMPCapturePoll(keyword, generation);
  }

  async function openWeChatForAccountSearch() {
    const keyword = el["account-search"].value.trim();
    if (!keyword) {
      toast("请先输入公众号名称");
      return;
    }
    stopMPCapturePolling(true);
    state.mpSearchKeyword = keyword;
    clearSelectedSourceForMPSearch(keyword);
    updateMPAccountEmptyState(keyword);
    try {
      await navigator.clipboard.writeText(keyword);
    } catch (error) {
      toast("名称未能自动复制，请在微信中手动输入");
    }
    el["open-wechat-button"].disabled = true;
    el["mp-capture-status"].textContent = "正在打开微信，随后会自动检查新捕获的公众号…";
    const opened = await startWeChatProxyAssist({ alwaysOpen: true });
    if (!opened) {
      el["open-wechat-button"].disabled = false;
      el["mp-capture-status"].textContent = "打开微信失败，请查看连接助手中的提示。";
      return;
    }
    state.mpCaptureStartedAt = Date.now();
    state.mpCaptureAttempt = 0;
    state.mpCaptureHadSuccessfulCheck = false;
    state.mpCaptureHadFailedCheck = false;
    const generation = state.mpCaptureGeneration;
    scheduleMPCapturePoll(keyword, generation);
  }

  async function selectAccount(account) {
    if (!account || !account.biz) return;
    stopMPCapturePolling();
    invalidateContentLoad();
    state.source = "mp";
    state.selectedSource = {
      id: account.biz,
      name: account.nickname || "未命名公众号",
      avatar: proxiedCover(account.avatar_url),
      effective: Boolean(account.is_effective),
    };
    state.items = [];
    state.selected.clear();
    state.page = 1;
    state.mpOffset = 0;
    state.hasMore = true;
    state.profileTags = [];
    renderAccounts();
    updateSelectedSourceHeader();
    const url = new URL(window.location.href);
    url.searchParams.set("source", "mp");
    url.searchParams.set("biz", account.biz);
    history.replaceState(null, "", url);
    if (!account.is_effective) {
      showNotice("该公众号的访问凭证可能已过期。请在微信中重新打开一篇文章，看到“下载”按钮后再刷新。");
    } else {
      showNotice("");
    }
    await loadMore();
  }

  async function searchChannels(event) {
    event.preventDefault();
    const keyword = el["channel-search"].value.trim();
    if (!keyword) {
      toast("请输入视频号名称");
      return;
    }
    el["channel-search"].disabled = true;
    try {
      const response = await request(apiQuery("/api/channels/contact/search", {
        keyword,
      }));
      const data = response.data || {};
      state.channelResults = Array.isArray(data.infoList) ? data.infoList : [];
      renderChannelResults();
      el["channel-empty"].hidden = state.channelResults.length > 0;
      if (state.channelResults.length === 0) {
        showNotice("没有找到视频号。请确认微信视频号页面已打开并且下载按钮可见。");
      } else {
        showNotice("");
      }
    } catch (error) {
      state.channelResults = [];
      renderChannelResults();
      el["channel-empty"].hidden = false;
      showNotice(`视频号查找失败：${friendlyError(error)}。请先在微信打开视频号页面。`, "error");
    } finally {
      el["channel-search"].disabled = false;
    }
  }

  function renderChannelResults() {
    el["channel-list"].replaceChildren();
    state.channelResults.forEach((item) => {
      const contact = item.contact || {};
      const button = document.createElement("button");
      button.type = "button";
      button.className =
        `source-item${state.selectedSource && state.selectedSource.id === contact.username ? " active" : ""}`;
      const avatar = makeAvatar({ name: contact.nickname, avatar: contact.headUrl });
      const text = document.createElement("span");
      const title = document.createElement("strong");
      title.textContent = contact.nickname || "未命名视频号";
      const subtitle = document.createElement("small");
      subtitle.textContent = contact.signature || contact.username || "视频号";
      text.append(title, subtitle);
      button.append(avatar, text);
      button.addEventListener("click", () => selectChannel(contact));
      el["channel-list"].appendChild(button);
    });
  }

  async function selectChannel(contact) {
    if (!contact || !contact.username) {
      showNotice("缺少视频号账号标识，请从微信主页点击“内容工作台”。", "error");
      return;
    }
    stopMPCapturePolling();
    invalidateContentLoad();
    state.source = "channels";
    state.selectedSource = {
      id: contact.username,
      name: contact.nickname || query.get("nickname") || "视频号",
      avatar: contact.headUrl || query.get("avatar") || "",
    };
    state.items = [];
    state.selected.clear();
    state.page = 1;
    state.channelMarker = "";
    state.hasMore = true;
    state.profileTags = [];
    renderChannelResults();
    updateSelectedSourceHeader();
    const url = new URL(window.location.href);
    url.searchParams.set("source", "channels");
    url.searchParams.set("username", contact.username);
    if (state.selectedSource.name) url.searchParams.set("nickname", state.selectedSource.name);
    history.replaceState(null, "", url);
    showNotice("");
    await loadMore();
  }

  function updateSelectedSourceHeader() {
    if (!state.selectedSource) return;
    el["selected-title"].textContent = state.selectedSource.name;
    el["selected-subtitle"].textContent =
      state.source === "mp"
        ? "公众号文章 · 可搜索并批量选择"
        : "视频号作品 · 可按可用标签筛选";
    replaceSelectedAvatar(state.selectedSource);
  }

  function flattenOfficialMessages(messages, fallbackAuthor) {
    const flattened = [];
    messages.forEach((message, messageIndex) => {
      const main = message.app_msg_ext_info || {};
      const published = message.comm_msg_info && message.comm_msg_info.datetime;
      const articles = [main, ...(Array.isArray(main.multi_app_msg_item_list)
        ? main.multi_app_msg_item_list
        : [])];
      articles.forEach((article, articleIndex) => {
        const url = absoluteWechatURL(article.content_url);
        if (!url) return;
        flattened.push({
          key: itemKey("mp", url, `${published || 0}-${messageIndex}-${articleIndex}`),
          title: decodeText(article.title) || "无标题文章",
          digest: decodeText(article.digest),
          author: decodeText(article.author) || fallbackAuthor,
          cover: proxiedCover(article.cover),
          url,
          createdAt: Number(published || 0),
          tags: [],
          source: "mp",
        });
      });
    });
    return flattened;
  }

  function hashtags(text) {
    const matches = String(text || "").match(/#[^#\s，。！？、]{1,32}/g) || [];
    return matches.map((tag) => tag.slice(1));
  }

  function flattenChannelObjects(objects, fallbackAuthor, profileTags) {
    return objects
      .filter((object) => object && object.id)
      .map((object) => {
        const description = decodeText(object.objectDesc && object.objectDesc.description);
        const media = object.objectDesc && Array.isArray(object.objectDesc.media)
          ? object.objectDesc.media
          : [];
        const cover = media.length > 0 ? media[0].coverUrl : "";
        return {
          key: itemKey("channels", object.id, object.objectNonceId),
          title: description || "无标题视频",
          digest: description,
          author: (object.contact && object.contact.nickname) || fallbackAuthor,
          cover,
          url: object.source_url || "",
          createdAt: Number(object.createtime || 0),
          tags: unique([...profileTags, ...hashtags(description)]),
          source: "channels",
          oid: object.id,
          nid: object.objectNonceId || "",
        };
      });
  }

  function appendUniqueItems(items) {
    const existing = new Set(state.items.map((item) => item.key));
    items.forEach((item) => {
      if (!existing.has(item.key)) {
        state.items.push(item);
        existing.add(item.key);
      }
    });
  }

  async function loadMore() {
    if (!state.selectedSource || state.loading || !state.hasMore) return;
    const generation = state.contentGeneration;
    const source = state.source;
    const sourceID = state.selectedSource.id;
    const fallbackAuthor = state.selectedSource.name;
    const mpOffset = state.mpOffset;
    const channelMarker = state.channelMarker;
    state.loading = true;
    el["load-more"].disabled = true;
    el["load-more"].textContent = "正在载入…";
    try {
      if (source === "mp") {
        const data = await request(apiQuery("/api/mp/msg/list", {
          biz: sourceID,
          offset: mpOffset,
          token: state.token,
        }));
        if (!isCurrentContentRequest(generation, source, sourceID)) return;
        let parsed = { list: [] };
        if (data.general_msg_list) {
          parsed = typeof data.general_msg_list === "string"
            ? JSON.parse(data.general_msg_list)
            : data.general_msg_list;
        }
        const messages = Array.isArray(parsed.list) ? parsed.list : [];
        appendUniqueItems(flattenOfficialMessages(messages, fallbackAuthor));
        state.mpOffset = Number.isFinite(Number(data.next_offset))
          ? Number(data.next_offset)
          : mpOffset + messages.length;
        state.hasMore = Boolean(Number(data.can_msg_continue)) && messages.length > 0;
      } else {
        const response = await request(apiQuery("/api/channels/contact/feed/list", {
          username: sourceID,
          next_marker: channelMarker,
        }));
        if (!isCurrentContentRequest(generation, source, sourceID)) return;
        const data = response.data || {};
        const contact = data.contact || {};
        if (contact.nickname) {
          state.selectedSource.name = contact.nickname;
          state.selectedSource.avatar = contact.headUrl || state.selectedSource.avatar;
          updateSelectedSourceHeader();
        }
        const topics = Array.isArray(data.usualTopics)
          ? data.usualTopics.map((item) => item.topic)
          : [];
        const profileTags = unique([...(data.userTags || []), ...topics]);
        state.profileTags = profileTags;
        const objects = Array.isArray(data.object) ? data.object : [];
        appendUniqueItems(flattenChannelObjects(
          objects,
          state.selectedSource.name || fallbackAuthor,
          profileTags,
        ));
        state.channelMarker = data.lastBuffer || "";
        state.hasMore = Boolean(data.continueFlag) && objects.length > 0 && Boolean(state.channelMarker);
      }
      if (!isCurrentContentRequest(generation, source, sourceID)) return;
      rebuildTagFilter();
      renderContent();
      if (state.items.length === 0) {
        showNotice("当前账号没有返回可下载内容，或微信页面连接已经失效。");
      }
    } catch (error) {
      if (!isCurrentContentRequest(generation, source, sourceID)) return;
      state.hasMore = false;
      showNotice(
        `${source === "mp" ? "公众号推送" : "视频号作品"}载入失败：${friendlyError(error)}`,
        "error",
      );
    } finally {
      if (!isCurrentContentRequest(generation, source, sourceID)) return;
      state.loading = false;
      el["load-more"].disabled = !state.hasMore;
      el["load-more"].textContent = state.hasMore ? "继续载入" : "已载入全部";
      renderContent();
    }
  }

  function rebuildTagFilter() {
    const tags = unique(state.items.flatMap((item) => item.tags || []));
    el["tag-filter"].replaceChildren();
    const all = document.createElement("option");
    all.value = "";
    all.textContent = "全部标签";
    el["tag-filter"].appendChild(all);
    tags.forEach((tag) => {
      const option = document.createElement("option");
      option.value = tag;
      option.textContent = tag;
      el["tag-filter"].appendChild(option);
    });
    el["tag-filter"].hidden = tags.length === 0;
    if (!tags.includes(state.tag)) {
      state.tag = "";
      el["tag-filter"].value = "";
    }
  }

  function filteredItems() {
    const keyword = state.contentQuery.trim().toLowerCase();
    return state.items.filter((item) => {
      const matchesText = !keyword || [
        item.title,
        item.digest,
        item.author,
        ...(item.tags || []),
      ].some((value) => String(value || "").toLowerCase().includes(keyword));
      const matchesTag = !state.tag || (item.tags || []).includes(state.tag);
      return matchesText && matchesTag;
    });
  }

  function currentPageItems() {
    const filtered = filteredItems();
    const pages = Math.max(1, Math.ceil(filtered.length / state.pageSize));
    if (state.page > pages) state.page = pages;
    const start = (state.page - 1) * state.pageSize;
    return filtered.slice(start, start + state.pageSize);
  }

  function renderContent() {
    const filtered = filteredItems();
    const pageItems = currentPageItems();
    const pages = Math.max(1, Math.ceil(filtered.length / state.pageSize));
    el["content-grid"].replaceChildren();

    pageItems.forEach((item) => {
      el["content-grid"].appendChild(renderCard(item));
    });

    const hasSelectedSource = Boolean(state.selectedSource);
    el["blank-state"].hidden = hasSelectedSource && (state.loading || filtered.length > 0);
    if (!hasSelectedSource) {
      el["blank-state"].querySelector("h3").textContent =
        state.source === "mp" ? "选择左侧公众号开始" : "选择左侧视频号开始";
      el["blank-state"].querySelector("p").textContent =
        "工作台不会自动下载；只有你选中内容并确认后才会创建任务。";
    } else if (!state.loading && filtered.length === 0) {
      el["blank-state"].hidden = false;
      el["blank-state"].querySelector("h3").textContent =
        state.items.length > 0 ? "没有匹配内容" : "暂时没有内容";
      el["blank-state"].querySelector("p").textContent =
        state.items.length > 0 ? "换一个关键词或清除标签筛选。" : "尝试继续载入，或回到微信重新打开对应页面。";
    }

    el.pagination.hidden = !hasSelectedSource;
    el["page-indicator"].textContent = `第 ${state.page} / ${pages} 页`;
    el["prev-page"].disabled = state.page <= 1;
    el["next-page"].disabled = state.page >= pages && !state.hasMore;
    el["load-more"].hidden = !state.hasMore && state.items.length === 0;
    el["load-more"].disabled = state.loading || !state.hasMore;
    el["load-more"].textContent = state.loading
      ? "正在载入…"
      : state.hasMore ? "继续载入" : "已载入全部";

    el["content-summary"].textContent = hasSelectedSource
      ? `已载入 ${state.items.length} 条 · 当前筛选 ${filtered.length} 条`
      : "尚未载入内容";
    const allCurrentSelected =
      pageItems.length > 0 && pageItems.every((item) => state.selected.has(item.key));
    el["select-page"].checked = allCurrentSelected;
    el["select-page"].indeterminate =
      !allCurrentSelected && pageItems.some((item) => state.selected.has(item.key));
    updateSelection();
  }

  function renderCard(item) {
    const article = document.createElement("article");
    article.className = `content-card${state.selected.has(item.key) ? " selected" : ""}`;

    const checkWrap = document.createElement("label");
    checkWrap.className = "card-check";
    checkWrap.title = "选择此内容";
    const checkbox = document.createElement("input");
    checkbox.type = "checkbox";
    checkbox.checked = state.selected.has(item.key);
    checkbox.addEventListener("change", () => {
      if (checkbox.checked) state.selected.add(item.key);
      else state.selected.delete(item.key);
      renderContent();
    });
    checkWrap.appendChild(checkbox);
    article.appendChild(checkWrap);

    if (item.cover) {
      const cover = document.createElement("img");
      cover.className = "card-cover";
      cover.src = item.cover;
      cover.alt = "";
      cover.loading = "lazy";
      cover.referrerPolicy = "no-referrer";
      cover.addEventListener("error", () => {
        const empty = document.createElement("div");
        empty.className = "card-cover empty";
        empty.textContent = item.source === "mp" ? "文" : "视";
        cover.replaceWith(empty);
      }, { once: true });
      article.appendChild(cover);
    } else {
      const empty = document.createElement("div");
      empty.className = "card-cover empty";
      empty.textContent = item.source === "mp" ? "文" : "视";
      article.appendChild(empty);
    }

    const body = document.createElement("div");
    body.className = "card-body";
    const title = document.createElement(item.url ? "a" : "div");
    title.className = "card-title";
    title.textContent = item.title;
    if (item.url) {
      title.href = item.url;
      title.target = "_blank";
      title.rel = "noreferrer";
    }
    const digest = document.createElement("p");
    digest.className = "card-digest";
    digest.textContent = item.digest || `${item.author || ""} · ${formatDate(item.createdAt)}`;
    const meta = document.createElement("div");
    meta.className = "card-meta";
    const tags = document.createElement("div");
    tags.className = "card-tags";
    (item.tags || []).slice(0, 2).forEach((tag) => {
      const badge = document.createElement("span");
      badge.className = "card-tag";
      badge.textContent = tag;
      tags.appendChild(badge);
    });
    const date = document.createElement("span");
    date.textContent = formatDate(item.createdAt);
    meta.append(tags, date);
    body.append(title, digest, meta);
    article.appendChild(body);
    return article;
  }

  function updateSelection() {
    const count = state.selected.size;
    el["selected-count"].textContent = String(count);
    el["download-selected"].disabled = count === 0 || state.loading;
  }

  function setPageSelection(checked) {
    currentPageItems().forEach((item) => {
      if (checked) state.selected.add(item.key);
      else state.selected.delete(item.key);
    });
    renderContent();
  }

  async function downloadSelected() {
    const selectedItems = state.items.filter((item) => state.selected.has(item.key));
    if (selectedItems.length === 0) return;
    el["download-selected"].disabled = true;
    const originalLabel = el["download-selected"].firstChild.textContent;
    let completed = 0;
    let skipped = 0;
    let failed = 0;
    const queue = [...selectedItems];

    async function worker() {
      while (queue.length > 0) {
        const item = queue.shift();
        try {
          if (item.source === "mp") {
            await request("/api/task/create2", {
              method: "POST",
              body: JSON.stringify({
                url: `officialaccount://${item.url}`,
                extra: item.createdAt ? { created_at: String(item.createdAt) } : {},
              }),
            });
          } else {
            await request("/api/task/create_channels", {
              method: "POST",
              body: JSON.stringify({ oid: item.oid, nid: item.nid }),
            });
          }
          completed += 1;
        } catch (error) {
          if (error.code === 409) skipped += 1;
          else failed += 1;
        }
        const done = completed + skipped + failed;
        el["download-selected"].firstChild.textContent = `正在提交 ${done}/${selectedItems.length} `;
      }
    }

    await Promise.all(Array.from({ length: Math.min(3, queue.length) }, () => worker()));
    el["download-selected"].firstChild.textContent = originalLabel;
    state.selected.clear();
    renderContent();
    const parts = [`已创建 ${completed} 个任务`];
    if (skipped) parts.push(`${skipped} 个已存在`);
    if (failed) parts.push(`${failed} 个失败`);
    toast(parts.join("，"));
    if (completed > 0) {
      showNotice("任务已加入下载队列。可点击右上角“任务”查看进度。");
    }
  }

  async function refreshCurrent() {
    await checkConnection();
    if (state.source === "mp") {
      cancelMPCaptureForRefresh();
      const selectedID = state.selectedSource && state.selectedSource.id;
      const result = await loadAccounts(state.mpSearchKeyword);
      if (!result.ok || !result.applied) return;
      if (selectedID) {
        const account = result.accounts.find((item) => item.biz === selectedID);
        if (account) await selectAccount(account);
      }
    } else if (state.selectedSource) {
      await selectChannel({
        username: state.selectedSource.id,
        nickname: state.selectedSource.name,
        headUrl: state.selectedSource.avatar,
      });
    }
  }

  function bindEvents() {
    el["tab-mp"].addEventListener("click", () => setSource("mp"));
    el["tab-channels"].addEventListener("click", () => setSource("channels"));
    el["refresh-button"].addEventListener("click", refreshCurrent);
    el["account-search-form"].addEventListener("submit", searchAccounts);
    el["open-wechat-button"].addEventListener("click", openWeChatForAccountSearch);
    el["wechat-proxy-button"].addEventListener("click", () => startWeChatProxyAssist());
    el["wechat-proxy-close"].addEventListener("click", () => stopWeChatProxyAssist(true));
    el["wechat-proxy-configure"].addEventListener("click", configureCurrentWeChatProxy);
    el["wechat-proxy-copy-address"].addEventListener("click", () =>
      copyWeChatProxyValue("wechat-proxy-address", "地址"));
    el["wechat-proxy-copy-port"].addEventListener("click", () =>
      copyWeChatProxyValue("wechat-proxy-port", "端口"));
    el["channel-search-form"].addEventListener("submit", searchChannels);
    el["content-search"].addEventListener("input", () => {
      state.contentQuery = el["content-search"].value;
      state.page = 1;
      renderContent();
    });
    el["tag-filter"].addEventListener("change", () => {
      state.tag = el["tag-filter"].value;
      state.page = 1;
      renderContent();
    });
    el["page-size"].addEventListener("change", () => {
      state.pageSize = Number(el["page-size"].value) || 24;
      state.page = 1;
      renderContent();
    });
    el["select-page"].addEventListener("change", () => {
      setPageSelection(el["select-page"].checked);
    });
    el["clear-selection"].addEventListener("click", () => {
      state.selected.clear();
      renderContent();
    });
    el["download-selected"].addEventListener("click", downloadSelected);
    el["prev-page"].addEventListener("click", () => {
      if (state.page > 1) {
        state.page -= 1;
        renderContent();
        window.scrollTo({ top: 0, behavior: "smooth" });
      }
    });
    el["next-page"].addEventListener("click", async () => {
      const pagesBefore = Math.max(1, Math.ceil(filteredItems().length / state.pageSize));
      if (state.page < pagesBefore) {
        state.page += 1;
      } else if (state.hasMore) {
        await loadMore();
        const pagesAfter = Math.max(1, Math.ceil(filteredItems().length / state.pageSize));
        if (state.page < pagesAfter) state.page += 1;
      }
      renderContent();
      window.scrollTo({ top: 0, behavior: "smooth" });
    });
    el["load-more"].addEventListener("click", loadMore);
  }

  async function init() {
    bindElements();
    bindEvents();
    state.pageSize = Number(el["page-size"].value) || 24;
    setSource(state.source, false);
    const [, accountResult] = await Promise.all([checkConnection(), loadAccounts("")]);

    if (state.source === "mp" && accountResult.ok && accountResult.applied) {
      const requestedBiz = query.get("biz");
      const requested = requestedBiz
        ? accountResult.accounts.find((account) => account.biz === requestedBiz)
        : null;
      if (requested) await selectAccount(requested);
    }

    if (state.source === "channels") {
      const username = query.get("username");
      if (username) {
        await selectChannel({
          username,
          nickname: query.get("nickname") || "视频号",
          headUrl: query.get("avatar") || "",
        });
      }
    }
  }

  window.addEventListener("DOMContentLoaded", init);
})();
