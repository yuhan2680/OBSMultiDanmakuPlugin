(() => {
  if (globalThis.multistreamCommentPicker) return;
  globalThis.multistreamCommentPicker = true;
  let closePicker;
  let draft;
  const page = () => location.pathname + location.search;
  const blocked = 'form, input, textarea, select, button, [contenteditable]:not([contenteditable="false"]), [hidden], [aria-hidden="true"], dialog';

  function part(el, peer) {
    const shared = Array.from(el.classList).filter(name => /^(?:[_\p{L}]|-[_\p{L}-])[-_\p{L}\p{M}\p{N}]*$/u.test(name) &&
      (!peer || peer.classList.contains(name))).slice(0, 3);
    return el.localName + shared.map(name => "." + CSS.escape(name)).join("");
  }

  function uniquePath(el) {
    const path = [];
    for (let p = el; p && p !== document.documentElement; p = p.parentElement) {
      const id = p.id && "#" + CSS.escape(p.id);
      if (id && document.querySelectorAll(id).length === 1) return [id, ...path].join(" > ");
      let segment = part(p);
      const selector = [segment, ...path].join(" > ");
      if (document.querySelectorAll(selector).length === 1) return selector;
      const siblings = Array.from(p.parentElement.children).filter(node => node.localName === p.localName);
      segment += ":nth-of-type(" + (siblings.indexOf(p) + 1) + ")";
      path.unshift(segment);
    }
    return ["html", ...path].join(" > ");
  }

  function branch(parent, el) {
    while (el && el.parentElement !== parent) el = el.parentElement;
    return el;
  }

  // Prefer a shared semantic class, then a verified structural path. A pair of
  // differently styled inline fragments can still belong to matching text labels.
  function relativePath(row, target, otherRow, otherTarget) {
    for (let el = target; el && el !== row; el = el.parentElement) {
      const path = [];
      for (let p = el; p !== row; p = p.parentElement) {
        const label = part(p);
        if (row.querySelectorAll(label).length === 1) {
          const selector = [label, ...path].join(" > ");
          const other = otherRow.querySelectorAll(selector);
          if (other.length === 1 && (!otherTarget || other[0].contains(otherTarget))) return selector;
        }
        const siblings = Array.from(p.parentElement.children).filter(n => n.localName === p.localName);
        path.unshift(p.localName + ":nth-of-type(" + (siblings.indexOf(p) + 1) + ")");
      }
      const selector = ":scope > " + path.join(" > ");
      const other = otherRow.querySelector(selector);
      if (other && (!otherTarget || other.contains(otherTarget))) return selector;
      if (!otherTarget) break;
    }
    if (target === row && (!otherTarget || otherRow === otherTarget)) return ":scope";
    return "";
  }

  function infer(a, b) {
    if (!a.isConnected || !b.isConnected) throw Error("第一条评论已滚出列表，请重新点选。");
    if (a.contains(b) || b.contains(a)) throw Error("请选择另一条评论的正文。");
    let root = a.parentElement;
    while (root && !root.contains(b)) root = root.parentElement;
    if (!root || root === document.body || root === document.documentElement || root.closest(blocked)) {
      throw Error("两条评论相距太远，请在同一个公开评论列表中选择。");
    }
    const first = branch(root, a);
    const second = branch(root, b);
    if (first.localName !== second.localName) throw Error("请点击两条布局相同的评论正文。");
    const fields = {container: uniquePath(root), row: ":scope > " + part(first, second), body: "", author: ""};
    fields.body = relativePath(first, a, second, b);
    if (!fields.body) throw Error("正文位置不同，请点击两条评论中位置相同的文字。");
    if (Object.values(fields).some(v => v.length > 512)) throw Error("页面结构过深，请缩小范围或手动填写 CSS。");
    return {root, first, second, fields};
  }

  function openPicker(config) {
    closePicker?.();
    const originalPage = page();
    let firstBody, selection;
    let step = "first";
    const host = document.createElement("div");
    Object.assign(host.style, {position:"fixed", inset:"0", pointerEvents:"none", zIndex:"2147483647"});
    const shadow = host.attachShadow({mode:"closed"});
    const panel = document.createElement("section");
    Object.assign(panel.style, {
      position:"absolute", bottom:"12px", left:"12px", maxWidth:"min(450px, 88vw)", maxHeight:"65vh",
      overflow:"auto", border:"2px solid #63dbc2", borderRadius:"8px", background:"#142b30", color:"#fff",
      padding:"12px", pointerEvents:"auto", font:'15px/1.5 system-ui, sans-serif', textAlign:"left",
      boxShadow:"0 2px 12px #0008"
    });
    panel.setAttribute("aria-label", "公开评论选择");
    const prompt = document.createElement("div");
    prompt.setAttribute("role", "status");
    const preview = document.createElement("pre");
    Object.assign(preview.style, {whiteSpace:"pre-wrap", overflowWrap:"anywhere", fontSize:"12px"});
    const buttons = document.createElement("div");
    Object.assign(buttons.style, {display:"flex", flexWrap:"wrap", gap:"5px", marginTop:"8px"});
    const outline = document.createElement("div");
    Object.assign(outline.style, {position:"fixed", pointerEvents:"none", border:"2px solid #15a990", boxSizing:"border-box"});
    outline.hidden = true;
    shadow.append(outline, panel);
    panel.append(prompt, preview, buttons);
    (document.fullscreenElement || document.documentElement).append(host);

    function button(text, run) {
      const el = document.createElement("button");
      el.type = "button";
      el.textContent = text;
      Object.assign(el.style, {padding:"4px 9px", cursor:"pointer", color:"#112327", background:"#fff", border:"1px solid #b0cac9", borderRadius:"4px", font:"inherit"});
      el.addEventListener("click", run);
      buttons.append(el);
    }
    function leave() {
      document.removeEventListener("click", choose, true);
      document.removeEventListener("pointermove", hover, true);
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("pagehide", leave);
      window.removeEventListener("scroll", markSelection, true);
      window.removeEventListener("resize", markSelection);
      host.remove();
      closePicker = undefined;
    }
    function reset() {
      firstBody = selection = undefined;
      step = "first";
      render();
    }
    function render(note) {
      outline.hidden = true;
      const lines = {
        first: "1/2 · 请点击第一条公开评论的正文。只选择已获许可的公开评论区。",
        second: "2/2 · 在同一列表再点击另一条公开评论的正文。",
        author: "请点击刚才两条评论中任意一条的作者名称。",
        review: "青框内应只有公开评论。核对范围和正文后，使用这些选择器，或先补选作者。",
        done: "选择器已就绪。请重新打开浏览器工具栏的扩展，核对后点击「开始导入」。"
      };
      prompt.textContent = (note ? note + " " : "") + lines[step];
      preview.textContent = "";
      buttons.replaceChildren();
      if (step === "review") {
        const f = selection.fields;
        markSelection();
        preview.textContent = ["当前匹配 " + selection.root.querySelectorAll(f.row).length + " 行", "评论区  " + f.container, "评论行  " + f.row, "正文  " + f.body, "作者  " + (f.author || "未选择")].join("\n");
        button("使用这些选择器", () => {
          if (originalPage !== page() || !selection.root.isConnected) { leave(); return; }
          draft = {page:originalPage, fields:{...f}, target:config.target, authorized:true};
          step = "done";
          render();
        });
        button("点选作者", () => { step = "author"; render(); });
      }
      if (step === "done") {
        button("关闭提示", leave);
        return;
      }
      if (step !== "first") button("重新点选", reset);
      button("移动提示", () => {
        const atBottom = panel.style.bottom !== "";
        panel.style.bottom = atBottom ? "" : "12px";
        panel.style.top = atBottom ? "12px" : "";
      });
      button("取消 (Esc)", leave);
    }
    function outside(event) {
      return (step === "first" || step === "second" || step === "author") && !event.composedPath().includes(host);
    }
    function allowed(el) {
      return el instanceof HTMLElement && el !== document.body && el !== document.documentElement &&
        !el.closest(blocked) && el.getClientRects().length && (!el.checkVisibility || el.checkVisibility({checkOpacity:true, checkVisibilityCSS:true}));
    }
    function mark(el) {
      const rect = el.getBoundingClientRect();
      Object.assign(outline.style, {left:rect.x + "px", top:rect.y + "px", width:rect.width + "px", height:rect.height + "px"});
      outline.hidden = false;
    }
    function markSelection() {
      if (step === "review" && selection) mark(selection.root);
    }
    function hover(e) {
      if (step === "review") return;
      if (!outside(e) || !allowed(e.target)) { outline.hidden = true; return; }
      mark(e.target);
    }
    function choose(e) {
      if (!outside(e)) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      if (originalPage !== page()) { leave(); return; }
      const target = e.target;
      if (!allowed(target)) { render("不能选择这个元素。"); return; }
      if (!target.innerText?.trim()) { render("请点击可见的文字。"); return; }
      if (step === "first") {
        firstBody = target;
        step = "second";
      } else if (step === "second") {
        try { selection = infer(firstBody, target); }
        catch (error) { if (!firstBody.isConnected) step = "first"; render(error.message); return; }
        step = "review";
      } else {
        let row = selection.first, other = selection.second;
        if (other.contains(target)) [row, other] = [other, row];
        const body = selection.fields.body === ":scope" ? row : row.querySelector(selection.fields.body);
        if (row === target || !row.contains(target) || !body || body.contains(target) || target.contains(body)) {
          render("请选择作者文字，与所选正文分开。"); return;
        }
        const author = relativePath(row, target, other);
        if (!author || author.length > 512) { render("未找到另一行中对应的作者元素。"); return; }
        selection.fields.author = author;
        step = "review";
      }
      render();
    }
    function key(e) {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopImmediatePropagation();
      leave();
    }
    closePicker = leave;
    document.addEventListener("pointermove", hover, true);
    document.addEventListener("click", choose, true);
    window.addEventListener("keydown", key, true);
    window.addEventListener("pagehide", leave);
    window.addEventListener("scroll", markSelection, true);
    window.addEventListener("resize", markSelection);
    render();
  }

  chrome.runtime.onMessage.addListener((message, sender, respond) => {
    if (sender.id !== chrome.runtime.id || sender.tab) return;
    if (message?.kind === "picker-start" && message.authorized) {
      openPicker(message);
      respond({ok:true});
    } else if (message?.kind === "picker-status") {
      const selected = draft?.page === page() ? {fields:draft.fields, target:draft.target, authorized:draft.authorized} : null;
      respond({draft:selected});
    } else if (message?.kind === "picker-clear") {
      draft = undefined;
      closePicker?.();
      respond({ok:true});
    }
  });
})();
