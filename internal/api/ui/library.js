(() => {
  "use strict";

  const query = new URLSearchParams(window.location.search);
  const state = {
    source: query.get("source") === "channels" ? "channels" : "mp",
    token: query.get("token") || "",
    accounts: [],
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
  };

  const el = {};
  let toastTimer = 0;

  function bindElements() {
    [
      "refresh-button", "status-dot", "connection-title", "connection-copy",
      "tab-mp", "tab-channels", "mp-source-panel", "channels-source-panel",
      "account-search", "account-list", "account-empty", "channel-search-form",
      "channel-search", "channel-list", "channel-empty", "selected-avatar",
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
      el["connection-copy"].textContent =
        `公众号${mp ? "已连接" : "等待微信页面"} · 视频号${channels ? "已连接" : "等待微信页面"}`;
    } catch (error) {
      el["status-dot"].className = "status-dot error";
      el["connection-title"].textContent = "本机服务未连接";
      el["connection-copy"].textContent = "请保持“启动.command”窗口运行";
    }
  }

  function setSource(source, updateURL = true) {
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

  function replaceSelectedAvatar(source) {
    const replacement = makeAvatar(source);
    replacement.id = "selected-avatar";
    el["selected-avatar"].replaceWith(replacement);
    el["selected-avatar"] = replacement;
  }

  async function loadAccounts() {
    el["account-list"].setAttribute("aria-busy", "true");
    try {
      const data = await request(apiQuery("/api/mp/list", {
        page: 1,
        page_size: 200,
        token: state.token,
      }));
      state.accounts = Array.isArray(data.list) ? data.list : [];
      renderAccounts();
      el["account-empty"].hidden = state.accounts.length > 0;

      const requestedBiz = query.get("biz");
      const requested = requestedBiz
        ? state.accounts.find((account) => account.biz === requestedBiz)
        : null;
      if (state.source === "mp" && requested) {
        await selectAccount(requested);
      }
    } catch (error) {
      state.accounts = [];
      renderAccounts();
      el["account-empty"].hidden = false;
      showNotice(`公众号列表载入失败：${friendlyError(error)}`, "error");
    } finally {
      el["account-list"].removeAttribute("aria-busy");
    }
  }

  function renderAccounts() {
    const keyword = el["account-search"].value.trim().toLowerCase();
    el["account-list"].replaceChildren();
    state.accounts
      .filter((account) => {
        return !keyword ||
          String(account.nickname || "").toLowerCase().includes(keyword) ||
          String(account.biz || "").toLowerCase().includes(keyword);
      })
      .forEach((account) => {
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
        subtitle.textContent = account.is_effective ? "凭证有效" : "需要在微信中重新打开";
        text.append(title, subtitle);
        button.append(avatar, text);
        button.addEventListener("click", () => selectAccount(account));
        el["account-list"].appendChild(button);
      });
  }

  async function selectAccount(account) {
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

  function flattenOfficialMessages(messages) {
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
          author: decodeText(article.author) || state.selectedSource.name,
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

  function flattenChannelObjects(objects) {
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
          author: (object.contact && object.contact.nickname) || state.selectedSource.name,
          cover,
          url: object.source_url || "",
          createdAt: Number(object.createtime || 0),
          tags: unique([...state.profileTags, ...hashtags(description)]),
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
    state.loading = true;
    el["load-more"].disabled = true;
    el["load-more"].textContent = "正在载入…";
    try {
      if (state.source === "mp") {
        const data = await request(apiQuery("/api/mp/msg/list", {
          biz: state.selectedSource.id,
          offset: state.mpOffset,
          token: state.token,
        }));
        let parsed = { list: [] };
        if (data.general_msg_list) {
          parsed = typeof data.general_msg_list === "string"
            ? JSON.parse(data.general_msg_list)
            : data.general_msg_list;
        }
        const messages = Array.isArray(parsed.list) ? parsed.list : [];
        appendUniqueItems(flattenOfficialMessages(messages));
        state.mpOffset = Number.isFinite(Number(data.next_offset))
          ? Number(data.next_offset)
          : state.mpOffset + messages.length;
        state.hasMore = Boolean(Number(data.can_msg_continue)) && messages.length > 0;
      } else {
        const response = await request(apiQuery("/api/channels/contact/feed/list", {
          username: state.selectedSource.id,
          next_marker: state.channelMarker,
        }));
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
        state.profileTags = unique([...(data.userTags || []), ...topics]);
        const objects = Array.isArray(data.object) ? data.object : [];
        appendUniqueItems(flattenChannelObjects(objects));
        state.channelMarker = data.lastBuffer || "";
        state.hasMore = Boolean(data.continueFlag) && objects.length > 0 && Boolean(state.channelMarker);
      }
      rebuildTagFilter();
      renderContent();
      if (state.items.length === 0) {
        showNotice("当前账号没有返回可下载内容，或微信页面连接已经失效。");
      }
    } catch (error) {
      state.hasMore = false;
      showNotice(
        `${state.source === "mp" ? "公众号推送" : "视频号作品"}载入失败：${friendlyError(error)}`,
        "error",
      );
    } finally {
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
      showNotice("任务已加入下载队列。可点击右上角“下载任务”查看进度。");
    }
  }

  async function refreshCurrent() {
    await checkConnection();
    if (state.source === "mp") {
      const selectedID = state.selectedSource && state.selectedSource.id;
      await loadAccounts();
      if (selectedID) {
        const account = state.accounts.find((item) => item.biz === selectedID);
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
    el["account-search"].addEventListener("input", renderAccounts);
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
    await Promise.all([checkConnection(), loadAccounts()]);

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
