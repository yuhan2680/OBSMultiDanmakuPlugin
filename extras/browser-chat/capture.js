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

  function marker(row, selector) {
    if (!selector) return false;
    const node = row.matches(selector) ? row : row.querySelector(selector);
    return node instanceof HTMLElement && !node.closest(protectedNodes) && node.getClientRects().length > 0 &&
      (!node.checkVisibility || node.checkVisibility({checkOpacity:true, checkVisibilityCSS:true}));
  }

  function publicReference(row, selector) {
    if (!selector) return "";
    const id = visibleText(selector === ":scope" ? row : row.querySelector(selector), 65);
    // Never truncate a reference and risk retracting a different message.
    return id.length <= 64 ? id : "";
  }

  function remember(s, id, state) {
    if (!id) return;
    s.history.set(id, state);
    if (s.history.size > 4096) s.history.delete(s.history.keys().next().value);
  }

  function entryFor(s,row) {
    const fields=s.fields;
    const read=(key,limit) => fields[key] ? visibleText(fields[key] === ":scope" ? row : row.querySelector(fields[key]), limit) : "";
    const publicID=publicReference(row, fields.eventID);
    const previous=s.ids.get(row);
    if (publicID && previous && publicID !== previous && s.publicRows.has(row)) {
      // Some lists update a row in place. A visible ID change, not an edit
      // to the body, binds that element to a different public message.
      s.seen.delete(row);
      s.withdrawn.delete(row);
      s.ids.delete(row);
      s.publicRows.delete(row);
    }
    if (marker(row,fields.deletion)) {
      const relatedID=publicID || s.ids.get(row);
      if (!relatedID || s.withdrawn.has(row) || ["initial","removed"].includes(s.history.get(relatedID))) return null;
      remember(s,relatedID,"removed");
      if (publicID) {
        s.ids.set(row,publicID);
        s.publicRows.add(row);
      }
      s.withdrawn.add(row);
      return {author:"",text:"",kind:"deletion",relatedID};
    }
    if (s.seen.has(row)) return null;
    if (publicID && s.history.has(publicID)) {
      s.ids.set(row,publicID);
      s.publicRows.add(row);
      s.seen.add(row);
      return null;
    }
    const entry={author:read("author",160), text:read("body",2048)};
    for (const kind of ["super_chat","super_sticker","cheer","subscription","membership","gift","follow","like","share"]) {
      if (marker(row,fields[kind])) {entry.kind=kind; break;}
    }
    for (const [k,max] of [["badges",128],["sourceUnits",64],["emotes",128]]) {
      const v=read(k,max);
      if (v) entry[k]=v;
    }
    const decimal=read("decimal",64), currency=read("currency",16);
    if (decimal && currency && /^[0-9]{1,32}([.][0-9]{1,16})?$/.test(decimal) && new TextEncoder().encode(currency).length<=16) {
      entry.amount={decimal,currency};
    } else if (decimal || currency) {
      entry.sourceUnits=[entry.sourceUnits,decimal,currency].filter(Boolean).join(" ").slice(0,64);
    }
    if (!entry.text && !entry.emotes && !entry.sourceUnits && !entry.amount) return null;
    if (publicID || fields.deletion) {
      entry.eventID=publicID || crypto.randomUUID();
      s.ids.set(row,entry.eventID);
      if (publicID) {
        s.publicRows.add(row);
        remember(s,publicID,"sent");
      }
    }
    return entry;
  }

  function consider(s, row) {
    if (!row || row === s.root || !s.root.contains(row)) return;
    if (s.seen.has(row) && !s.publicRows.has(row) &&
        (!s.ids.has(row) || !s.fields.deletion || s.withdrawn.has(row))) return;
    if (s.pending.size >= 256 && !s.pending.has(row)) {
      stop("评论增长过快，已停止。请缩小选择范围后重新启用。");
      return;
    }
    s.pending.add(row);
  }

  function current(s) {
    if (s !== session) return false;
    if (s.root.isConnected && location.pathname + location.search === s.page) return true;
    settings = null;
    stop("页面或评论区已更换，请重新选择。");
    return false;
  }

  function changes(s, records) {
    if (!current(s)) return;
    for (const record of records) {
      if ((s.fields.deletion || s.fields.eventID) && record.target) {
        let changed=record.target.nodeType===Node.ELEMENT_NODE ? record.target : record.target.parentElement;
        while (changed && changed!==s.root) {
          if (s.ids.has(changed)) {consider(s,changed); break;}
          changed=changed.parentElement;
        }
      }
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
    if (!current(s)) return;
    if (s.sending) return;
    const entries = [];
    for (const row of s.pending) {
      s.pending.delete(row);
      if (!s.root.contains(row)) continue;
      const next=entryFor(s,row);
      if (!next) continue;
      entries.push(next);
      s.seen.add(row);
      if (entries.length === 24) break;
    }
    if (!entries.length) return;
    s.sending = true;
    const message = {kind: "batch", platform: s.platform, room: s.room, target: s.target, origin: s.origin, binding:s.binding, entries};
    if (s.surface) message.surface=s.surface;
    try {
      const response = await chrome.runtime.sendMessage(message);
      if (s !== session) return;
      if (!response?.ok) stop("连接已断开，请检查接收控制台后重新启用。");
      else {
        s.delivered += entries.length;
        status = "工作台已接收 " + s.delivered + " 条互动。";
      }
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
      for (const css of Object.values(fields)) if (css) probe.querySelector(css);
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
      binding: config.binding,
      platform: config.platform,
      surface: config.surface,
      room: config.room,
      page: location.pathname + location.search,
      pending: new Set(),
      seen: new WeakSet(baseline),
      ids: new WeakMap(),
      publicRows: new WeakSet(),
      history: new Map(),
      delivered: 0,
      withdrawn: new WeakSet(),
      directRow: /^:scope\s*>\s*([-\w.\p{L}\p{M}\p{N}#]+)$/u.exec(fields.row)?.[1],
      sending: false
    };
    if (fields.eventID) {
      for (const row of baseline) {
        const id=publicReference(row,fields.eventID);
        if (!id) continue;
        s.publicRows.add(row);
        s.ids.set(row,id);
        remember(s,id,"initial");
      }
    }
    s.observer = new MutationObserver(records => changes(s, records));
    s.observer.observe(root, {subtree: true, childList: true,
      ...(fields.deletion || fields.eventID ? {attributes:true, attributeFilter:["class","hidden","aria-hidden"], characterData:true} : {})});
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
    if (session) current(session);
    respond({ok: true, active: !!session, status, settings});
  });
  window.addEventListener("pagehide", () => stop("页面已关闭，导入已停止。"));
})();
