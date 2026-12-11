(() => {
  if (globalThis.multistreamPublicCapture) return;
  globalThis.multistreamPublicCapture = true;
  let session = null;
  let settings = null;
  let status = "已停止";
  const protectedNodes = 'form, input, textarea, select, [contenteditable]:not([contenteditable="false"]), [hidden], [aria-hidden="true"], script, style, dialog';

  function stop(reason) {
    if (session) {
      session.observer.disconnect();
      clearInterval(session.timer);
      session.pending.clear();
      session = null;
    }
    status = reason;
  }

  function visibleText(node, limit) {
    if (!(node instanceof HTMLElement) || node.closest(protectedNodes) || !node.getClientRects().length ||
        (node.checkVisibility && !node.checkVisibility({checkOpacity: true, checkVisibilityCSS: true}))) return "";
    // The selection must be a text label. Ignore rows that contain forms or hidden UI.
    if (node.querySelector(protectedNodes)) return "";
    return node.innerText.trim().slice(0, limit);
  }

  function consider(s, row) {
    if (!row || row === s.root || !s.root.contains(row) || s.seen.has(row)) return;
    if (s.pending.size >= 256 && !s.pending.has(row)) {
      stop("评论增长过快，已停止。请缩小选择范围后重新启用。");
      return;
    }
    s.pending.add(row);
  }

  function changes(s, records) {
    if (s !== session) return;
    for (const record of records) {
      for (const added of record.addedNodes) {
        if (s !== session) return;
        const el = added.nodeType === Node.ELEMENT_NODE ? added : added.parentElement;
        if (!el) continue;
        if (s.directRow) {
          let candidate = el;
          while (candidate && candidate.parentElement !== s.root) candidate = candidate.parentElement;
          if (candidate?.matches(s.directRow)) consider(s, candidate);
          continue;
        }
        const containingRow = el.closest(s.fields.row);
        if (containingRow) consider(s, containingRow);
        if (el === added) {
          for (const row of el.querySelectorAll(s.fields.row)) {
            if (s !== session) return;
            consider(s, row);
          }
        }
      }
    }
  }

  async function flush(s) {
    if (session !== s) return;
    if (!s.root.isConnected || location.pathname + location.search !== s.page) {
      stop("页面或评论区已更换，请重新选择。");
      return;
    }
    if (s.sending) return;
    const entries = [];
    for (const row of s.pending) {
      s.pending.delete(row);
      if (!s.root.contains(row)) continue;
      const textNode = s.fields.body === ":scope" ? row : row.querySelector(s.fields.body);
      const text = visibleText(textNode, 2048);
      if (!text) continue;
      const author = s.fields.author ? visibleText(row.querySelector(s.fields.author), 160) : "";
      entries.push({author, text});
      s.seen.add(row);
      if (entries.length === 24) break;
    }
    if (!entries.length) return;
    s.sending = true;
    const message = {kind: "batch", platform: s.platform, room: s.room, target: s.target, origin: s.origin, entries};
    try {
      const response = await chrome.runtime.sendMessage(message);
      if (s === session && !response?.ok) stop("连接已断开，请检查接收控制台后重新启用。");
    } catch {
      if (s === session) stop("连接已断开，请检查接收控制台后重新启用。");
    } finally {
      s.sending = false;
    }
  }

  function start(config) {
    stop("已停止");
    const {fields} = config;
    if (!config.authorized || !fields.container || !fields.row || !fields.body) {
      throw new Error("请填写评论区、评论行和正文选择器，并确认已获许可。");
    }
    let root;
    let baseline;
    try {
      const roots = document.querySelectorAll(fields.container);
      if (roots.length === 1) root = roots[0];
      const probe = document.createElement("div");
      probe.matches(fields.row);
      probe.querySelector(fields.body);
      if (fields.author) probe.querySelector(fields.author);
      baseline = root?.querySelectorAll(fields.row);
    } catch {
      throw new Error("CSS 选择器格式有误，请逐项检查。");
    }
    if (!root || root === document.documentElement || root === document.body || root.closest(protectedNodes)) {
      throw new Error("请选择一个独立的公开评论区容器，选择器必须只匹配一个元素。");
    }
    const s = {
      fields,
      root,
      target: config.target,
      origin: config.origin,
      platform: config.platform,
      room: config.room,
      page: location.pathname + location.search,
      pending: new Set(),
      seen: new WeakSet(baseline),
      directRow: /^:scope\s*>\s*([-\w.\p{L}\p{M}\p{N}#]+)$/u.exec(fields.row)?.[1],
      sending: false
    };
    s.observer = new MutationObserver(records => changes(s, records));
    s.observer.observe(root, {subtree: true, childList: true});
    s.timer = setInterval(() => flush(s), 600);
    session = s;
    settings = {target: s.target, fields};
    status = "正在导入新增评论";
  }

  chrome.runtime.onMessage.addListener((message, sender, respond) => {
    if (sender.id !== chrome.runtime.id || sender.tab || !message) return;
    if (message.kind === "capture-start") {
      try {
        start(message);
      } catch (error) {
        respond({ok: false, status: error.message});
        return;
      }
    } else if (message.kind === "capture-stop") {
      stop("已停止");
    } else if (message.kind !== "capture-status") {
      return;
    }
    respond({ok: true, active: !!session, status, settings});
  });
  window.addEventListener("pagehide", () => stop("页面已关闭，导入已停止。"));
})();
