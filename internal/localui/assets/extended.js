"use strict";
var ExtraRooms;
(function (ExtraRooms) {
    const sites = new Map(), cards = new Map();
    const buffer = new Map();
    const cap = 500;
    let latest;
    function text(cn, en, tw) {
        const lang = document.documentElement.lang;
        return lang === "en" ? en : lang === "zh-TW" ? tw : cn;
    }
    ExtraRooms.text = text;
    function name(id) {
        return I18n.t(sites.get(id)?.name || names[id] || id);
    }
    ExtraRooms.name = name;
    function url(site, room) {
        if (site.id === "showroom" && /^id_[0-9]+$/.test(room))
            return ("https://www.showroom-live.com/room/profile?room_id=" + room.slice(3));
        return (site.prefix +
            room +
            (site.id === "showlive"
                ? "&webhost=showlive"
                : site.id === "tiktok"
                    ? "/live"
                    : ""));
    }
    function link(label, href) {
        const a = node("a", "", label);
        a.href = href;
        a.target = "_blank";
        a.rel = "noopener noreferrer";
        return a;
    }
    function nav(label, fn) {
        const b = node("button", "nav-item");
        b.type = "button";
        b.append(icon("chat"), node("span", "", label));
        b.addEventListener("click", fn);
        el("extended-source-nav").append(b);
        return b;
    }
    const guide = () => link(text("扩展安装说明", "Extension setup", "擴充功能安裝說明"), "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/tree/main/extras/browser-chat");
    async function mount() {
        for (const site of await http("/api/rooms/sites"))
            sites.set(site.id, site);
        const title = text("更多平台", "More platforms", "更多平台");
        const picker = node("dialog", "extra-picker");
        picker.setAttribute("aria-label", title);
        const head = node("div", "extra-head");
        head.append(node("h2", "", title), button(I18n.t("关闭"), async () => picker.close()));
        picker.append(head, node("p", "help", text("选择平台后，把示例中的房间号换成你的。也可以直接粘贴完整链接。", "Replace the sample ID with yours, or paste a full room link.", "選擇平台後，將範例中的房間號換成你的。也可直接貼上完整連結。")));
        for (const browser of [false, true]) {
            const row = node("div", "site-list");
            const label = node("h3", "", browser
                ? text("浏览器扩展 · 公开评论", "Browser extension · public comments", "瀏覽器擴充功能 · 公開留言")
                : text("只读直连", "Read-only chat", "唯讀直連"));
            picker.append(label, row);
            for (const site of sites.values()) {
                if (!!site.browser !== browser)
                    continue;
                const sample = url(site, site.example);
                const b = button(name(site.id), async () => {
                    picker.close();
                    showWorkspace("chat");
                    const field = el("room-link");
                    field.value = sample;
                    field.dispatchEvent(new Event("input"));
                    field.focus();
                    field.setSelectionRange(site.prefix.length, site.prefix.length + site.example.length);
                });
                b.title = sample;
                b.append(node("small", "", sample.slice(8)));
                row.append(b);
            }
        }
        const hint = node("p", "help", text("仅在有权读取时使用。网页协议可能随平台变更而中断。", "Read only with permission. Site changes may interrupt web chat.", "僅在有權讀取時使用。網頁協定可能因平台變更而中斷。"));
        hint.append(" ", guide());
        picker.append(hint);
        document.body.append(picker);
        const more = nav(title, () => {
            closeNavigation();
            picker.showModal();
        });
        more.id = "more-platforms";
        more.firstElementChild?.replaceWith(icon("grid"));
        if (latest)
            update(latest);
        window.addEventListener("message", receive);
        window.setInterval(() => {
            for (const card of cards.values())
                if (card.session)
                    void forward(card, []);
        }, 30000);
    }
    ExtraRooms.mount = mount;
    function receive(e) {
        if (e.source !== window ||
            e.origin !== location.origin ||
            e.data?.type !== "multistream-public-chat")
            return;
        const { platform, room, entries } = e.data, card = cards.get(platform);
        if (!card?.site.browser ||
            !card.session ||
            room !== card.room ||
            !Array.isArray(entries) ||
            entries.length > 24)
            return;
        if (entries.some((v) => typeof v?.text !== "string" ||
            typeof v?.author !== "string" ||
            v.text.length > 2048 ||
            v.author.length > 160))
            return;
        void forward(card, entries.map(({ author, text }) => ({ author, text })));
    }
    async function forward(card, entries) {
        const session = card.session;
        try {
            // Keep even fully JSON-escaped Unicode batches below the local API's 96 KiB cap.
            for (let i = 0; i === 0 || i < entries.length; i += 6) {
                if (!session ||
                    card.session !== session ||
                    cards.get(card.site.id) !== card)
                    return;
                await http("/api/rooms/browser", "POST", {
                    platform: card.site.id,
                    room: card.room,
                    session,
                    entries: entries.slice(i, i + 6),
                });
            }
        }
        catch (err) {
            if (session === card.session && cards.get(card.site.id) === card) {
                card.session = "";
                problem(err);
            }
        }
    }
    let query = "", selected = "";
    function search(value) {
        query = value.toLocaleLowerCase().trim();
        for (const card of cards.values())
            redraw(card);
    }
    ExtraRooms.search = search;
    function filter(platform) {
        selected = platform;
        for (const card of cards.values())
            card.root.hidden = !!platform && platform !== card.site.id;
    }
    ExtraRooms.filter = filter;
    function matches(e) {
        return (!query ||
            [e.authorName, e.text, e.badges].some((v) => v?.toLocaleLowerCase().includes(query)));
    }
    function focus(id) {
        const card = cards.get(id);
        if (!card)
            return;
        showWorkspace("chat");
        if (selected && selected !== id) {
            const select = el("filter");
            select.value = "all";
            select.dispatchEvent(new Event("change"));
        }
        card.root.focus({ preventScroll: true });
        card.root.scrollIntoView({ block: "nearest" });
    }
    ExtraRooms.focus = focus;
    async function download(id, format) {
        if (!confirm(text("将本次聊天记录保存到本机？文件中可能包含用户名和评论。", "Save chat locally? The file may contain names and comments.", "將本次聊天記錄儲存到本機？檔案可能包含使用者名稱和留言。")))
            return;
        const response = await fetch("/api/chat/export", {
            method: "POST",
            headers: {
                "Content-Type": "application/json",
                "X-CSRF-Token": csrf,
                "X-Profile-ID": cfg.profileID,
            },
            body: JSON.stringify({ platform: id, format, confirm: true }),
        });
        if (!response.ok)
            throw new Error(I18n.t("导出失败"));
        const a = node("a");
        a.download = id + "-chat." + format;
        a.href = URL.createObjectURL(await response.blob());
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 10000);
    }
    function create(site, room) {
        const id = site.id, root = node("article", "extra-card"), head = node("div", "extra-head"), tools = node("div", "extra-tools"), list = node("div", "extra-msgs");
        root.id = "extra-" + id;
        root.tabIndex = -1;
        list.tabIndex = 0;
        list.setAttribute("role", "log");
        list.setAttribute("aria-label", name(id));
        list.dataset.empty = I18n.t("暂无消息");
        const state = node("p", "help"), entry = nav(name(id), () => focus(id));
        entry.append(node("span", "nav-source-state"));
        const command = async (action) => {
            await http("/api/rooms/action", "POST", { platform: id, room, action });
            if (action !== "clear")
                card.session = "";
            await refresh();
        };
        const toggle = button("", async () => {
            if (card.active)
                return command("disconnect");
            if (!site.browser)
                return command("connect");
            if (!confirm(text("只接收你有权读取的公开评论。请勿选择私聊、付费或包含个人资料的区域。继续吗？", "Receive authorized public comments only. Exclude private messages, paid content and personal details. Continue?", "只接收有權讀取的公開留言。請勿選擇私聊、付費或含有個人資料的區域。繼續嗎？")))
                return;
            const r = await http("/api/rooms/browser", "POST", {
                platform: id,
                room,
            });
            card.session = r.session;
            await refresh();
        });
        const card = {
            site,
            room,
            root,
            list,
            state,
            toggle,
            nav: entry,
            session: "",
            active: false,
            paused: false,
            pending: 0,
            queue: [],
        };
        head.append(node("h3", "", name(id)), link(room, url(site, room)), toggle);
        root.append(head, state);
        if (site.browser) {
            const hint = node("p", "extra-how", text("点击开启接收，再打开上方房间链接，在扩展中选取公开评论。保持此页开启。", "Enable reception, open the room link and select public comments in the extension. Keep this console open.", "開啟接收後點上方房間連結，在擴充功能中選取公開留言。請保持此頁開啟。"));
            hint.append(" ", guide());
            root.append(hint);
        }
        const pause = button(I18n.t("暂停"), async () => {
            card.paused = !card.paused;
            pause.textContent = card.paused ? I18n.t("继续") : I18n.t("暂停");
            if (!card.paused)
                redraw(card);
        });
        const open = button(I18n.t("悬浮窗"), async () => {
            const data = await http("/api/overlay");
            if (!data.supported)
                throw new Error(text("桌面悬浮窗需要 Windows", "Desktop overlays require Windows", "桌面懸浮窗需要 Windows"));
            await http("/api/overlay/" + id, "POST", {
                open: !data.windows[id]?.open,
                allowCapture: false,
                style: ChatViews.overlayStyle(),
            });
        });
        const options = node("details", "extra-options"), format = node("select");
        options.append(node("summary", "", I18n.t("更多")));
        format.setAttribute("aria-label", I18n.t("导出格式"));
        for (const f of ["txt", "csv", "json"])
            format.add(new Option(f.toUpperCase(), f));
        const group = node("div", "extra-tools");
        group.append(format, button(I18n.t("导出"), () => download(id, format.value)), button(I18n.t("清空"), async () => {
            if (confirm(text("清空本房间的聊天记录？", "Clear this chat history?", "清空本房間的聊天記錄？")))
                await command("clear");
        }), button(I18n.t("添加推流目标"), async () => Destinations.addPlatform(name(id))), button(text("移除房间", "Remove room", "移除房間"), async () => {
            if (confirm(text("断开并移除此房间和聊天记录？", "Disconnect and remove this room and chat history?", "中斷連線並移除此房間和聊天記錄？")))
                await command("remove");
        }));
        options.append(group);
        tools.append(pause, open, options);
        root.append(list, tools);
        el("extended-chat-lanes").append(root);
        cards.set(id, card);
        root.hidden = !!selected && selected !== id;
        redraw(card);
        return card;
    }
    function message(e) {
        const line = node("div", "extra-message");
        const date = new Date(e.publishedAt || e.receivedAt);
        line.append(node("time", "", date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })));
        if (e.badges)
            line.append(node("small", "", e.badges));
        if (e.authorName)
            line.append(node("b", "", e.authorName));
        line.append(node("span", "", e.text));
        for (const v of [
            e.amount && e.amount.decimal + " " + e.amount.currency,
            e.sourceUnits,
        ])
            if (v)
                line.append(node("strong", "", v));
        return line;
    }
    function draw(card) {
        card.pending = 0;
        const list = card.list, follow = list.scrollHeight - list.clientHeight - list.scrollTop < 60;
        const nodes = card.queue.splice(0).map(message);
        if (card.paused || !list.isConnected)
            return;
        list.append(...nodes);
        while (list.childElementCount > cap)
            list.firstElementChild.remove();
        if (follow)
            list.scrollTop = list.scrollHeight;
    }
    function redraw(card) {
        card.queue = [];
        card.list.replaceChildren();
        for (const e of buffer.get(card.site.id) ?? [])
            if (e.roomID === card.room && matches(e))
                card.list.append(message(e));
        card.list.scrollTop = card.list.scrollHeight;
    }
    function remember(e) {
        if (platforms.includes(e.platform) || e.kind === "redacted")
            return false;
        const items = buffer.get(e.platform) ?? [];
        items.push(e);
        if (items.length > cap)
            items.shift();
        buffer.set(e.platform, items);
        return true;
    }
    function history(events) {
        buffer.clear();
        events.forEach(remember);
        for (const c of cards.values())
            redraw(c);
    }
    ExtraRooms.history = history;
    function push(e) {
        if (!remember(e))
            return;
        const c = cards.get(e.platform);
        if (!c || c.room !== e.roomID || c.paused || !matches(e))
            return;
        c.queue.push(e);
        if (c.queue.length > cap)
            c.queue.shift();
        if (!c.pending)
            c.pending = requestAnimationFrame(() => draw(c));
    }
    ExtraRooms.push = push;
    function update(s) {
        latest = s;
        const rooms = s.extraRooms ?? {};
        for (const [id, c] of cards)
            if (c.room !== rooms[id]) {
                c.session = "";
                c.root.remove();
                c.nav.remove();
                cards.delete(id);
                if (!rooms[id])
                    buffer.delete(id);
            }
        for (const [id, room] of Object.entries(rooms)) {
            const site = sites.get(id);
            if (!site)
                continue;
            const c = cards.get(id) ?? create(site, room);
            const chat = s.chats[id], code = chat?.state ?? "DISCONNECTED";
            c.active = ["CONNECTED", "CONNECTING", "RETRY_WAIT"].includes(code);
            if (!c.active)
                c.session = "";
            const status = [labelState(code), I18n.t(chat?.detail || "")]
                .filter(Boolean)
                .join(" · ");
            if (status !== c.state.textContent)
                c.state.textContent = status;
            c.state.dataset.state = code;
            c.nav.lastElementChild.setAttribute("data-state", code);
            const label = c.active
                ? I18n.t("断开")
                : site.browser
                    ? text("开启接收", "Enable", "開啟接收")
                    : I18n.t("连接");
            if (c.toggle.textContent !== label)
                c.toggle.textContent = label;
        }
    }
    ExtraRooms.update = update;
})(ExtraRooms || (ExtraRooms = {}));
