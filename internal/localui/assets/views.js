"use strict";
// Presentation preferences are local to this browser. Only visual settings
// are exported. Chat contents, filters and credentials are never serialized.
var ChatViews;
(function (ChatViews) {
    const fonts = [
        "系统默认",
        "Microsoft YaHei UI",
        "Segoe UI",
        "SimHei",
        "Consolas",
    ];
    const light = {
        font: "系统默认",
        size: 14,
        weight: 400,
        line: 1.5,
        gap: 8,
        text: "#272e42",
        author: "#42456c",
        time: "#657088",
        background: "#ffffff",
        youtube: "#ad3448",
        bilibili: "#106b91",
        twitch: "#6d46aa",
        opacity: 100,
        backgroundAlpha: 100,
        radius: 10,
        border: "solid",
        shadow: false,
        outline: false,
        textShadow: false,
        align: "left",
        compact: false,
        showRoom: true,
        showTime: true,
        showHeader: true,
        showActions: true,
        limit: 350,
        stay: 0,
        animate: false,
        mode: "list",
        speed: 100,
        rows: 5,
        area: 85,
    };
    const themes = {
        light,
        dark: {
            ...light,
            text: "#eef0f8",
            author: "#cccbef",
            time: "#abb4c9",
            background: "#202534",
            youtube: "#ffb0b7",
            bilibili: "#8ed2ec",
            twitch: "#d2b3ff",
            backgroundAlpha: 100,
        },
        contrast: {
            ...light,
            text: "#ffffff",
            author: "#ffdf56",
            time: "#dddddd",
            background: "#000000",
            youtube: "#ffadad",
            bilibili: "#ffbaeb",
            twitch: "#d4b5ff",
            size: 18,
            weight: 700,
            compact: true,
        },
    };
    const ranges = {
        size: [10, 48],
        weight: [100, 900],
        line: [1, 2.5],
        gap: [0, 24],
        opacity: [25, 100],
        backgroundAlpha: [0, 100],
        radius: [0, 30],
        limit: [1, 1500],
        stay: [0, 600],
        speed: [30, 350],
        rows: [1, 12],
        area: [15, 100],
    };
    const colorKeys = [
        "text",
        "author",
        "time",
        "background",
        "youtube",
        "bilibili",
        "twitch",
    ];
    const choices = {
        border: ["none", "solid", "dashed"],
        align: ["left", "center", "right"],
        mode: ["list", "fly"],
    };
    const storageKey = "multistream.chat.views.v1";
    let layout, style;
    let followConsole = true;
    const consoleStyle = () => document.documentElement.dataset.theme === "dark"
        ? themes.dark
        : themes.light;
    function overlayStyle() {
        return { ...(style ?? light) };
    }
    ChatViews.overlayStyle = overlayStyle;
    let host, tools, settings;
    let command, reload, onError;
    let states = {};
    let history = [];
    // Links can name a channel or a short alias. Only display the resolved
    // room/video ID from the most recent uninterrupted chat history.
    function iconRoom(platform) {
        let room = "";
        let protocol = "";
        for (let i = history.length - 1; i >= 0; i--) {
            const e = history[i];
            if (e.platform !== platform || e.kind === "redacted")
                continue;
            if (!e.roomID ||
                (room && room !== e.roomID) ||
                (protocol && e.protocol !== protocol) ||
                (e.protocol !== "web" &&
                    !(platform === "bilibili" && e.protocol === "official")))
                return "";
            room = e.roomID;
            protocol = e.protocol;
            if (e.icons?.length)
                return room;
        }
        return "";
    }
    ChatViews.iconRoom = iconRoom;
    const gifts = new WeakMap();
    let search = "", block = "", highlight = "", sound = false, speak = false, fold = false;
    let quickSource = "all";
    const muted = new Set(), emphasis = new Set(), paused = new Set();
    let lanes = [];
    let mixedSession = "", mixedUntil = 0, approvedGroup = "";
    let grouping;
    let candidate, permission, ownerDialog;
    let acceptedSurface = "";
    function mixSource(value) {
        const next = value?.connection ? value : undefined;
        if (candidate?.connection !== next?.connection)
            ownerDialog?.close();
        candidate = next;
        if (permission) {
            permission.hidden = !candidate;
            permission.textContent = validSession()
                ? I18n.t("结束 YouTube 私有合组许可")
                : I18n.t("确认 YouTube 私有合组许可");
        }
    }
    ChatViews.mixSource = mixSource;
    async function privateViewPermission() {
        const source = candidate;
        if (!source)
            return;
        if (validSession()) {
            await http("/api/youtube/private-mix", "POST", {
                endSession: mixedSession,
            });
            await reload();
            return;
        }
        if (ownerDialog?.open)
            return;
        const box = node("dialog", "operator-settings");
        ownerDialog = box;
        box.setAttribute("aria-label", I18n.t("确认 YouTube 私有合组许可"));
        const content = node("div", "settings-body");
        content.append(node("h2", "", I18n.t("确认 YouTube 私有合组许可")), node("p", "", I18n.f("YouTube 频道 {0} · OAuth 客户端 {1}", source.channel, source.client)));
        const policy = node("a", "", "YouTube API Developer Policies");
        policy.href =
            "https://developers.google.com/youtube/terms/developer-policies";
        policy.target = "_blank";
        policy.rel = "noopener noreferrer";
        content.append(policy);
        const owner = check(content, I18n.t("我是 YouTube 根据内容许可协议认可的同一内容所有者，该协议涵盖此频道在本客户端的私有聊天合组。"), false, () => { });
        const privacy = check(content, I18n.t("只有我本人查看。控制台和混合悬浮窗已排除在推流、录屏和屏幕共享之外。"), false, () => { });
        const cancel = commandButton(I18n.t("取消"), () => box.close());
        const error = node("p", "error");
        error.setAttribute("role", "alert");
        const accept = commandButton(I18n.t("核对频道并启用一小时"), async () => {
            if (accept.disabled ||
                !owner.checked ||
                !privacy.checked ||
                source.connection !== candidate?.connection)
                return;
            accept.disabled =
                owner.disabled =
                    privacy.disabled =
                        cancel.disabled =
                            true;
            try {
                await http("/api/youtube/private-mix", "POST", {
                    candidate: source,
                    ownerAgreement: owner.checked,
                    privateUse: privacy.checked,
                });
                box.close();
                await reload();
                if (candidate?.connection === source.connection && validSession())
                    acceptedSurface = mixedSession;
            }
            catch (e) {
                error.textContent = e instanceof Error ? e.message : String(e);
            }
            finally {
                accept.disabled =
                    owner.disabled =
                        privacy.disabled =
                            cancel.disabled =
                                false;
            }
        });
        accept.disabled = true;
        owner.onchange = privacy.onchange = () => {
            accept.disabled = !(owner.checked && privacy.checked);
        };
        const buttons = node("div", "setting-actions");
        buttons.append(cancel, accept);
        content.append(error, buttons);
        box.append(content);
        box.onclose = () => {
            box.remove();
            if (ownerDialog === box)
                ownerDialog = undefined;
        };
        box.oncancel = (e) => {
            if (accept.disabled && owner.disabled)
                e.preventDefault();
        };
        document.body.append(box);
        box.showModal();
    }
    const mixedSources = {
        "youtube-bilibili": ["youtube", "bilibili"],
        "youtube-twitch": ["youtube", "twitch"],
        "youtube-bilibili-twitch": ["youtube", "bilibili", "twitch"],
    };
    function validSession() {
        return mixedSession !== "" && Date.now() < mixedUntil;
    }
    function mixCapability(session, expires) {
        const limit = Date.parse(expires || "");
        const next = session && /^[a-f0-9]{32}$/.test(session) && Date.now() < limit
            ? session
            : "";
        if (next === mixedSession)
            return;
        mixedSession = next;
        acceptedSurface = "";
        mixedUntil = next ? limit : 0;
        approvedGroup = "";
        history = history.filter((e) => !e.mixSession || e.mixSession === next);
        if (!grouping)
            return;
        for (const option of Array.from(grouping.options))
            if (option.dataset.approved)
                option.remove();
        if (next)
            for (const [key, ids] of Object.entries(mixedSources)) {
                const option = new Option(ids.map((id) => names[id]).join(" + "), key);
                option.dataset.approved = "true";
                grouping.add(option);
            }
        grouping.value = layout.combine ? "mixed" : "split";
        renderLayout();
    }
    ChatViews.mixCapability = mixCapability;
    function allowedIn(l, e) {
        return (l.ids.includes(e.platform) &&
            (e.platform !== "youtube" ||
                (l.ids.length === 1 && !e.mixSession) ||
                (validSession() && e.mixSession === mixedSession)));
    }
    function transportLost() {
        mixSource();
        const hadMixed = !!mixedSession;
        history = history.filter((e) => e.platform !== "youtube");
        if (speak && "speechSynthesis" in window)
            speechSynthesis.cancel();
        if (hadMixed)
            mixCapability();
        else
            paintHistory();
    }
    ChatViews.transportLost = transportLost;
    let lastAlert = -Infinity, audio;
    let spoken;
    let controlsBusy = false;
    const clock = new Intl.DateTimeFormat(undefined, {
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hour12: false,
    });
    function own(o) {
        return typeof o === "object" && o !== null && !Array.isArray(o);
    }
    function styleFrom(raw) {
        if (!own(raw) || Object.keys(raw).length !== Object.keys(light).length)
            throw Error(I18n.t("样式字段数量不匹配"));
        for (const key of Object.keys(light)) {
            const value = raw[key];
            if (!(key in raw) || typeof value !== typeof light[key])
                throw Error(I18n.t("样式字段缺失或类型不符"));
            if (key in ranges) {
                const [lo, hi] = ranges[key];
                if (typeof value !== "number" ||
                    !Number.isFinite(value) ||
                    value < lo ||
                    value > hi ||
                    (key !== "line" && !Number.isInteger(value)))
                    throw Error(I18n.t("样式数值超出可选范围"));
            }
            else if (colorKeys.includes(key)) {
                if (typeof value !== "string" || !/^#[0-9a-f]{6}$/i.test(value))
                    throw Error(I18n.t("颜色需使用六位十六进制值"));
            }
            else if (key in choices &&
                !choices[key].includes(String(value))) {
                throw Error(I18n.t("样式选项无效"));
            }
            else if (key === "font" &&
                !(typeof value === "string" && /^[\p{L}\p{N} _-]{1,64}$/u.test(value))) {
                throw Error(I18n.t("请输入本机字体名称，最多 64 个字符"));
            }
        }
        return { ...raw };
    }
    function loadPrefs() {
        layout = {
            order: [...platforms],
            visible: [...platforms],
            widths: { youtube: 1, bilibili: 1, twitch: 1 },
            combine: false,
        };
        style = { ...consoleStyle() };
        try {
            const s = JSON.parse(localStorage.getItem(storageKey) || "null");
            if (!own(s) || s.version !== 1)
                return;
            const savedStyle = styleFrom(s.style);
            followConsole = s.followConsole === true;
            style = followConsole ? { ...consoleStyle() } : savedStyle;
            const l = s.layout;
            const validIDs = (v) => Array.isArray(v) &&
                v.length <= 3 &&
                new Set(v).size === v.length &&
                v.every((id) => platforms.includes(id));
            if (own(l) &&
                validIDs(l.order) &&
                l.order.length === 3 &&
                validIDs(l.visible) &&
                l.visible.length &&
                typeof l.combine === "boolean" &&
                own(l.widths)) {
                const widths = l.widths;
                if (platforms.every((id) => [1, 2, 3, 4].includes(Number(widths[id])) &&
                    typeof widths[id] === "number")) {
                    layout = {
                        order: l.order,
                        visible: l.visible,
                        widths: widths,
                        combine: l.combine,
                    };
                }
            }
        }
        catch {
            /* A disabled store or an older schema retains safe defaults. */
        }
    }
    function persist() {
        try {
            localStorage.setItem(storageKey, JSON.stringify({ version: 1, layout, style, followConsole }));
        }
        catch {
            /* Embedded/private browsers may disable local storage. */
        }
    }
    function applyStyle(n) {
        const p = n.style;
        p.setProperty("--cv-font", style.font === "系统默认" ? "inherit" : `"${style.font}", sans-serif`);
        for (const key of colorKeys)
            p.setProperty("--cv-" + key, style[key]);
        p.setProperty("--cv-surface", style.background +
            Math.round((255 * style.backgroundAlpha) / 100)
                .toString(16)
                .padStart(2, "0"));
        for (const key of ["size", "radius", "gap"])
            p.setProperty("--cv-" + key, style[key] + "px");
        p.setProperty("--cv-opacity", String(style.opacity / 100));
        p.setProperty("--cv-weight", String(style.weight));
        p.setProperty("--cv-line", String(style.line));
        p.setProperty("--cv-border", style.border);
        p.setProperty("--cv-align", style.align);
        p.setProperty("--cv-area", style.area + "%");
        for (const key of [
            "shadow",
            "outline",
            "textShadow",
            "compact",
            "animate",
        ])
            n.classList.toggle("cv-" + key, style[key]);
        for (const key of [
            "showRoom",
            "showTime",
            "showHeader",
            "showActions",
        ])
            n.classList.toggle("cv-hide-" + key, !style[key]);
        n.classList.toggle("cv-flying", style.mode === "fly");
    }
    function commandButton(label, fn, id = "") {
        const b = node("button", "", label);
        b.type = "button";
        if (id)
            b.id = id;
        b.addEventListener("click", () => {
            Promise.resolve().then(fn).catch(onError);
        });
        return b;
    }
    function select(items, value, change) {
        const s = node("select");
        for (const [v, title] of items)
            s.add(new Option(title, v));
        s.value = value;
        s.onchange = () => change(s.value);
        return s;
    }
    function label(parent, title, ctrl) {
        const l = node("label", "cv-field");
        l.append(node("span", "", title), ctrl);
        parent.append(l);
    }
    function check(parent, title, value, change) {
        const ctrl = node("input");
        ctrl.type = "checkbox";
        ctrl.checked = value;
        ctrl.onchange = () => change(ctrl.checked);
        const l = node("label", "cv-check");
        l.append(ctrl, document.createTextNode(title));
        parent.append(l);
        return ctrl;
    }
    function fieldset(parent, title) {
        const block = node("fieldset", "cv-fields");
        block.append(node("legend", "", title));
        parent.append(block);
        return block;
    }
    function groups() {
        const selected = layout.order.filter((id) => layout.visible.includes(id) &&
            (quickSource === "all" || quickSource === id));
        const result = [];
        const merge = approvedGroup && validSession()
            ? mixedSources[approvedGroup]
            : layout.combine
                ? ["bilibili", "twitch"]
                : [];
        for (const id of selected) {
            if (!merge.includes(id))
                result.push([id]);
            else if (!result.some((g) => g.includes(id)))
                result.push(selected.filter((p) => merge.includes(p)));
        }
        return result;
    }
    function statusFor(id) {
        return states[id]?.state?.toUpperCase() || "DISCONNECTED";
    }
    async function run(ids, op) {
        if (controlsBusy)
            return;
        const chosen = ids.filter((p) => op === "clear" || (op === "connect") === canConnect(statusFor(p)));
        if (!chosen.length)
            return;
        if (op === "clear" &&
            !confirm(I18n.t("清空") +
                chosen.map((id) => names[id]).join("、") +
                I18n.t("的本场聊天记录？")))
            return;
        controlsBusy = true;
        updateStatus();
        try {
            const results = await Promise.allSettled(chosen.map((id) => command(id, op)));
            // Clear successful rooms immediately; the SSE reconnect supplies the authoritative snapshot.
            if (op === "clear") {
                const cleared = new Set(chosen.filter((_, i) => results[i].status === "fulfilled"));
                history = history.filter((e) => !cleared.has(e.platform));
                paintHistory();
            }
            await reload();
            const failures = results.flatMap((r, i) => r.status === "rejected"
                ? [
                    names[chosen[i]] +
                        " · " +
                        (r.reason instanceof Error
                            ? r.reason.message
                            : I18n.t("操作失败")),
                ]
                : []);
            if (failures.length)
                throw Error(failures.join("；"));
        }
        finally {
            controlsBusy = false;
            updateStatus();
        }
    }
    // Only these Twitch units are assembled by this client. The name of a
    // charity, an upstream price label or a user's message must pass through.
    const localUnits = new Set([
        "subscription",
        "raid",
        "milestone",
        "power_up",
        "reward",
    ]);
    function valueLabel(e) {
        let units = e.sourceUnits;
        if (units && e.platform === "twitch" && localUnits.has(e.kind)) {
            units = units
                .split(" · ")
                .map((part) => {
                const number = part.match(/[0-9]+/);
                return number
                    ? I18n.f(part.replace(number[0], "{0}"), number[0])
                    : I18n.t(part);
            })
                .join(" · ");
        }
        return [e.amount && `${e.amount.decimal} ${e.amount.currency}`, units]
            .filter(Boolean)
            .join(" · ");
    }
    const eventLabel = {
        gift: "礼物",
        paid: "醒目留言",
        paid_message: "醒目留言",
        super_chat: "醒目留言",
        membership: "会员",
        subscription: "订阅",
        cheer: "Cheer",
        charity: "公益捐款",
        reward: "频道奖励",
        power_up: "互动特效",
        milestone: "里程碑",
        super_sticker: "超级贴纸",
    };
    function contentRow(e) {
        const row = node("div", "chat-msg cv-msg " + e.platform), meta = node("div", "message-meta");
        const badge = node("span", "cv-source", names[e.platform]);
        badge.title = names[e.platform];
        badge.setAttribute("aria-label", names[e.platform]);
        const room = node("span", "cv-room", e.roomID || "");
        const receive = Date.parse(e.receivedAt);
        const time = node("time", "", Number.isFinite(receive) ? clock.format(receive) : "");
        time.dateTime = e.receivedAt;
        time.title =
            I18n.t("本机接收 ") +
                e.receivedAt +
                (e.publishedAt ? I18n.t(" · 平台发送 ") + e.publishedAt : "");
        meta.append(badge, room, time);
        const value = valueLabel(e);
        if (value)
            meta.append(node("span", "cv-value", value));
        if (eventLabel[e.kind])
            meta.append(node("span", "cv-kind", I18n.t(eventLabel[e.kind])));
        if (e.platform === "twitch" &&
            e.eventID &&
            e.kind !== "deletion" &&
            cfg?.targets.some((t) => t.id === "twitch" && t.sendEnabled)) {
            const id = e.eventID;
            meta.append(commandButton(I18n.t("回复"), () => OperatorControls.replyTwitch(id)));
        }
        const body = node("div", "cv-body");
        const count = node("span", "cv-count");
        count.hidden = true;
        const author = node("span", "author", e.authorName || I18n.t("匿名"));
        if (e.badges)
            author.title = I18n.t("平台徽章 ") + e.badges;
        if (e.emotes)
            body.title = I18n.t("平台表情 ") + e.emotes;
        const text = node("span", "cv-text");
        text.append(EmotePacks.render(e), count);
        body.append(author, text);
        if (e.roomID &&
            e.roomID ===
                (statusData?.rooms?.[e.platform] ??
                    cfg?.targets.find((t) => t.id === e.platform)?.room))
            room.classList.add("current-room");
        if (highlighted(e))
            row.classList.add("cv-highlight");
        row.append(meta, body);
        return { row, count };
    }
    function highlighted(e) {
        return (emphasis.has(e.platform) ||
            important(e) ||
            e.kind === "power_up" ||
            e.kind === "reward");
    }
    function important(e) {
        return (!!(highlight && (e.text || "").toLocaleLowerCase().includes(highlight)) ||
            [
                "gift",
                "cheer",
                "charity",
                "paid",
                "paid_message",
                "super_chat",
                "membership",
                "subscription",
                "super_sticker",
            ].includes(e.kind.toLowerCase()));
    }
    function visible(e) {
        if (muted.has(e.platform))
            return false;
        const content = ((e.authorName || "") +
            " " +
            (e.text || "")).toLocaleLowerCase();
        return ((!search || content.includes(search)) &&
            (!block || !content.includes(block)) &&
            (!pattern ||
                pattern.test(e.authorName || "") ||
                pattern.test(e.text || "")));
    }
    function current(e) {
        return (!style.stay || Date.now() - Date.parse(e.receivedAt) < style.stay * 1000);
    }
    function addRow(l, e) {
        const last = l.last;
        if (fold &&
            (e.kind === "text" || e.kind === "message") &&
            last?.row.isConnected &&
            last.e.platform === e.platform &&
            last.e.roomID === e.roomID &&
            last.e.authorName === e.authorName &&
            last.e.text === e.text &&
            last.e.kind === e.kind &&
            Date.parse(e.receivedAt) - Date.parse(last.e.receivedAt) <= 5000) {
            last.e = e;
            last.count++;
            last.badge.hidden = false;
            last.badge.textContent = "×" + last.count;
            last.row.dataset.received = e.receivedAt;
            return;
        }
        const { row, count } = contentRow(e);
        if (e.kind === "gift")
            gifts.set(row, e);
        row.dataset.received = e.receivedAt;
        l.last = { e, row, badge: count, count: 1 };
        l.list.append(row);
        while (l.list.childElementCount > style.limit)
            l.list.firstElementChild?.remove();
        if (!paused.has(l.key) && !l.scrollScheduled) {
            l.scrollScheduled = true;
            requestAnimationFrame(() => {
                l.scrollScheduled = false;
                if (!paused.has(l.key))
                    l.list.scrollTop = l.list.scrollHeight;
            });
        }
    }
    function stopFly(l) {
        clearTimeout(l.flyTimer);
        l.flyTimer = 0;
        l.pending = [];
        l.nextTrack = [];
        for (const a of l.stage.getAnimations({ subtree: true }))
            a.cancel();
        l.stage.replaceChildren();
    }
    function pump(l) {
        if (paused.has(l.key) ||
            l.flyTimer ||
            !l.pending.length ||
            !l.stage.isConnected)
            return;
        const width = l.stage.clientWidth, height = l.stage.clientHeight;
        if (!width || !height) {
            l.pending = [];
            return;
        }
        const rowHeight = Math.ceil(style.size * style.line + 8);
        const tracks = Math.max(1, Math.min(style.rows, Math.floor((height * style.area) / 100 / rowHeight)));
        for (let i = 0; i < tracks && l.pending.length; i++) {
            const now = performance.now();
            if ((l.nextTrack[i] || 0) > now)
                continue;
            let e = l.pending.shift();
            while (e && (!current(e) || !allowedIn(l, e)))
                e = l.pending.shift();
            if (!e)
                break;
            const item = node("div", "cv-fly-item " + e.platform);
            const mark = node("span", "cv-source", e.platform === "youtube" ? "YouTube" : marks[e.platform]);
            const detail = [e.kind === "charity" && I18n.t("公益捐款"), valueLabel(e)]
                .filter(Boolean)
                .join(" · ");
            item.append(mark, node("span", "author", e.authorName || I18n.t("匿名")), detail ? detail + " · " : "", EmotePacks.render(e));
            if (highlighted(e))
                item.classList.add("cv-highlight");
            item.style.top = i * rowHeight + "px";
            l.stage.append(item);
            const size = Math.ceil(item.getBoundingClientRect().width);
            // Equal pixel speed for every item; a track becomes free only once
            // the previous item's trailing edge has cleared the right boundary.
            l.nextTrack[i] = now + (1000 * (size + 20)) / style.speed;
            const motion = item.animate([
                { transform: `translateX(${width}px)` },
                { transform: `translateX(-${size}px)` },
            ], {
                duration: (1000 * (width + size)) / style.speed,
                easing: "linear",
                fill: "both",
            });
            motion.onfinish = () => item.remove();
        }
        if (l.pending.length) {
            const wait = Math.max(16, Math.min(...l.nextTrack.slice(0, tracks)) - performance.now());
            l.flyTimer = window.setTimeout(() => {
                l.flyTimer = 0;
                pump(l);
            }, wait);
        }
    }
    function display(l, e, live) {
        if (!allowedIn(l, e) || !visible(e) || !current(e))
            return;
        if (style.mode === "list") {
            addRow(l, e);
            return;
        }
        if (!live || paused.has(l.key))
            return;
        if (l.pending.length >= Math.min(style.limit, 64))
            l.pending.shift();
        l.pending.push(e);
        pump(l);
    }
    function emoteSession(session, revision = 0) {
        if (!session)
            return;
        if (EmotePacks.session !== session) {
            EmotePacks.reset(session);
            paintHistory();
            if (editor?.childElementCount)
                buildEditor();
        }
        if (revision > EmotePacks.revision) {
            void EmotePacks.init(paintHistory, revision).catch(onError);
        }
    }
    ChatViews.emoteSession = emoteSession;
    function paintHistory() {
        if (!host)
            return;
        for (const l of lanes) {
            l.list.replaceChildren();
            l.last = undefined;
            stopFly(l);
            if (style.mode !== "list")
                continue;
            const items = history
                .slice(-5000)
                .filter((e) => allowedIn(l, e) && visible(e) && current(e));
            for (const e of items.slice(-style.limit))
                addRow(l, e);
        }
    }
    function alertFor(e) {
        if (!important(e) ||
            (!sound && !speak) ||
            performance.now() - lastAlert < 1800)
            return;
        lastAlert = performance.now();
        if (sound && audio?.state === "running") {
            const osc = audio.createOscillator(), gain = audio.createGain();
            gain.gain.setValueAtTime(0.05, audio.currentTime);
            gain.gain.exponentialRampToValueAtTime(0.001, audio.currentTime + 0.12);
            osc.frequency.value = 700;
            osc.connect(gain).connect(audio.destination);
            osc.start();
            osc.stop(audio.currentTime + 0.12);
        }
        if (speak && "speechSynthesis" in window && !speechSynthesis.speaking) {
            const voices = speechSynthesis.getVoices().filter((v) => v.localService);
            const voice = voices.find((v) => v.lang.startsWith("zh")) || voices[0];
            if (voice) {
                const u = new SpeechSynthesisUtterance((e.authorName || "") + " " + (e.text || "").slice(0, 120));
                u.voice = voice;
                spoken = e;
                u.onend = u.onerror = () => {
                    if (spoken === e)
                        spoken = undefined;
                };
                speechSynthesis.speak(u);
            }
        }
    }
    function append(e) {
        if (!primaryEvent(e))
            return;
        if (e.updated) {
            const prior = updateGift(history, e);
            if (!prior)
                return;
            // Pending flying messages share the object. An in-flight message
            // keeps its measured width and won't be played a second time.
            for (const lane of lanes) {
                for (const row of Array.from(lane.list.children)) {
                    if (gifts.get(row) !== prior)
                        continue;
                    const label = valueLabel(prior);
                    const value = row.querySelector(".cv-value");
                    if (value)
                        value.textContent = label;
                    else
                        row
                            .querySelector(".cv-kind")
                            ?.before(node("span", "cv-value", label));
                }
            }
            return;
        }
        history.push(e);
        if (history.length > 5000)
            history.shift();
        const l = lanes.find((l) => l.ids.includes(e.platform));
        if (!l)
            return;
        display(l, e, true);
        if (allowedIn(l, e) && visible(e))
            alertFor(e);
    }
    ChatViews.append = append;
    function snapshot(items) {
        history = items.filter(primaryEvent).slice(-5000);
        const wasSpeaking = spoken;
        if (wasSpeaking &&
            !history.some((e) => e.platform === wasSpeaking.platform &&
                e.roomID === wasSpeaking.roomID &&
                e.eventID === wasSpeaking.eventID &&
                e.receivedAt === wasSpeaking.receivedAt &&
                e.text === wasSpeaking.text)) {
            spoken = undefined;
            speechSynthesis.cancel();
        }
        paintHistory();
    }
    ChatViews.snapshot = snapshot;
    function updateStatus() {
        for (const l of lanes) {
            const rows = [];
            if (l.ids.length === 1) {
                const id = l.ids[0], current = statusData?.rooms?.[id] ??
                    cfg?.targets.find((t) => t.id === id)?.room ??
                    "";
                const field = l.root.querySelector(".lane-room");
                if (field) {
                    field.textContent = current;
                    field.title = current;
                }
            }
            for (const id of l.ids) {
                const badge = l.badges.get(id);
                pill(badge, statusFor(id));
                if (l.ids.length > 1)
                    badge.textContent = marks[id] + " " + badge.textContent;
                const msg = states[id]?.detail;
                if (msg)
                    rows.push(names[id] + " · " + I18n.t(msg));
            }
            l.details.textContent = rows.join(" / ");
            const connectLabel = l.ids.some((id) => !canConnect(statusFor(id)))
                ? I18n.t("断开聊天")
                : I18n.t("连接聊天");
            if (l.connect.textContent !== connectLabel)
                l.connect.replaceChildren(icon("link"), node("span", "", connectLabel));
            l.connect.disabled = controlsBusy;
            l.pop.hidden = !OperatorControls.overlaySupported();
        }
    }
    function status(s) {
        states = s || {};
        updateStatus();
    }
    ChatViews.status = status;
    function pause(l) {
        if (paused.has(l.key)) {
            paused.delete(l.key);
            l.list.scrollTop = l.list.scrollHeight;
            if (l.pausedAt !== undefined) {
                const spent = performance.now() - l.pausedAt;
                l.nextTrack = l.nextTrack.map((ts) => ts + spent);
                l.pausedAt = undefined;
            }
            for (const a of l.stage.getAnimations({ subtree: true }))
                a.play();
            pump(l);
        }
        else {
            paused.add(l.key);
            if (style.mode === "fly") {
                l.pausedAt = performance.now();
                clearTimeout(l.flyTimer);
                l.flyTimer = 0;
                for (const a of l.stage.getAnimations({ subtree: true }))
                    a.pause();
            }
        }
        const label = paused.has(l.key) ? I18n.t("恢复滚动") : I18n.t("暂停滚动");
        l.pause.replaceChildren(icon(paused.has(l.key) ? "play" : "pause"), node("span", "tool-label", label));
        l.pause.title = label;
        l.pause.setAttribute("aria-label", label);
        l.pause.setAttribute("aria-pressed", String(paused.has(l.key)));
    }
    function renderLayout() {
        for (const l of lanes)
            stopFly(l);
        lanes = [];
        host.replaceChildren();
        applyStyle(host);
        for (const ids of groups()) {
            const key = ids.join("-"), root = node("article", "lane cv-lane");
            root.id = key + "-lane";
            root.classList.toggle("single-source", ids.length === 1);
            root.style.flexGrow = String(layout.widths[ids[0]]);
            const head = node("div", "lane-head"), title = node("h3", "", ids.map((p) => names[p]).join(" + ")), chips = node("div", "cv-chips");
            const badges = new Map();
            for (const id of ids) {
                const chip = node("span");
                chip.id = id + "-chat";
                badges.set(id, chip);
                chips.append(chip);
            }
            const name = node("div", "source-name");
            if (ids.length === 1)
                name.append(platformMark(ids[0]));
            else
                name.append(icon("layers"));
            const labels = node("div", "lane-labels");
            labels.append(title);
            if (ids.length === 1)
                labels.append(node("small", "lane-room"));
            name.append(labels);
            head.append(name, chips);
            const details = node("div", "detail");
            if (ids.length === 1)
                details.id = key + "-chat-detail";
            const list = node("div", "messages"), stage = node("div", "messages cv-stage");
            list.id = key + "-messages";
            list.tabIndex = 0;
            list.setAttribute("aria-label", title.textContent + I18n.t("聊天记录"));
            stage.setAttribute("aria-label", title.textContent + I18n.t("实时飞屏"));
            stage.setAttribute("role", "log");
            const actions = node("div", "lane-actions");
            const connect = commandButton(I18n.t("连接聊天"), () => run(ids, ids.some((id) => !canConnect(statusFor(id)))
                ? "disconnect"
                : "connect"), key + "-connect");
            connect.prepend(icon("link"));
            const tool = (title, image, fn) => {
                const label = I18n.t(title), b = commandButton("", fn);
                b.title = label;
                b.setAttribute("aria-label", label);
                b.append(icon(image), node("span", "tool-label", label));
                return b;
            };
            const pauseBtn = tool(paused.has(key) ? "恢复滚动" : "暂停滚动", paused.has(key) ? "play" : "pause", () => pause(l));
            pauseBtn.setAttribute("aria-pressed", String(paused.has(key)));
            const pop = tool("悬浮窗", "layers", () => OperatorControls.openOverlay([...ids]));
            const l = {
                key,
                ids,
                root,
                list,
                stage,
                details,
                badges,
                connect,
                pause: pauseBtn,
                pop,
                nextTrack: [],
                pending: [],
                flyTimer: 0,
                scrollScheduled: false,
            };
            actions.append(connect, pauseBtn, tool("清空", "trash", () => run(ids, "clear")), pop);
            const stream = node("div", "cv-scroll"), empty = node("div", "cv-empty");
            empty.append(icon("chat"), node("span", "", I18n.t("暂无消息")));
            stream.append(list, empty, stage);
            root.append(head, details, stream, actions);
            if (ids.includes("youtube") && ids.length > 1)
                root.prepend(node("p", "cv-attribution", I18n.f("私有混合视图。{0} 的消息由本机直播台单独标注。", ids
                    .filter((id) => id !== "youtube")
                    .map((id) => names[id])
                    .join(" / "))));
            host.append(root);
            lanes.push(l);
        }
        paintHistory();
        updateStatus();
        persist();
    }
    let preview, editor, editorError;
    function styled(follow = false) {
        followConsole = follow;
        applyStyle(host);
        applyStyle(preview);
        paintHistory();
        persist();
    }
    function buildEditor() {
        editor.replaceChildren();
        const layoutBox = fieldset(editor, I18n.t("分栏与来源"));
        const laneTable = node("div", "cv-layout-table");
        const drawLayout = () => {
            laneTable.replaceChildren();
            for (const [i, id] of layout.order.entries()) {
                const row = node("div", "cv-layout-row");
                const shown = check(row, names[id], layout.visible.includes(id), (v) => {
                    if (!v && layout.visible.length === 1) {
                        shown.checked = true;
                        editorError.textContent = I18n.t("至少保留一个来源");
                        return;
                    }
                    layout.visible = v
                        ? [...layout.visible, id]
                        : layout.visible.filter((p) => p !== id);
                    if (quickSource !== "all" &&
                        !layout.visible.includes(quickSource)) {
                        quickSource = "all";
                        document.getElementById("filter").value =
                            "all";
                    }
                    renderLayout();
                });
                const width = select([
                    ["1", I18n.t("1 份")],
                    ["2", I18n.t("2 份")],
                    ["3", I18n.t("3 份")],
                    ["4", I18n.t("4 份")],
                ], String(layout.widths[id]), (v) => {
                    layout.widths[id] = Number(v);
                    renderLayout();
                });
                width.setAttribute("aria-label", names[id] + I18n.t("列宽"));
                row.append(width);
                const move = (by) => {
                    const j = i + by;
                    [layout.order[i], layout.order[j]] = [
                        layout.order[j],
                        layout.order[i],
                    ];
                    drawLayout();
                    renderLayout();
                };
                for (const [by, title] of [
                    [-1, I18n.t("上移")],
                    [1, I18n.t("下移")],
                ]) {
                    const b = commandButton(title, () => move(by));
                    b.disabled = i + by < 0 || i + by >= layout.order.length;
                    b.setAttribute("aria-label", title + names[id]);
                    row.append(b);
                }
                check(row, I18n.t("静音"), muted.has(id), (v) => {
                    if (v)
                        muted.add(id);
                    else
                        muted.delete(id);
                    paintHistory();
                });
                check(row, I18n.t("高亮"), emphasis.has(id), (v) => {
                    if (v)
                        emphasis.add(id);
                    else
                        emphasis.delete(id);
                    paintHistory();
                });
                laneTable.append(row);
            }
        };
        drawLayout();
        layoutBox.append(laneTable);
        const filters = fieldset(editor, I18n.t("本次筛选与提醒"));
        const textInput = (title, current, change) => {
            const input = node("input");
            input.type = "search";
            input.value = current;
            input.maxLength = 100;
            input.autocomplete = "off";
            input.addEventListener("input", () => change(input.value));
            label(filters, title, input);
            return input;
        };
        textInput(I18n.t("屏蔽词或用户名"), block, (s) => {
            block = s.trim().toLocaleLowerCase();
            paintHistory();
        });
        textInput(I18n.t("高亮关键词"), highlight, (s) => {
            highlight = s.trim().toLocaleLowerCase();
            paintHistory();
        });
        const patternBox = textInput(I18n.t("匹配正则（支持字符类、点、首尾锚点，无重复量词）"), patternText, (s) => {
            try {
                const next = compilePattern(s);
                pattern = next;
                patternText = s;
                patternBox.setCustomValidity("");
                editorError.textContent = "";
                paintHistory();
            }
            catch {
                patternBox.setCustomValidity(I18n.t("该表达式不在支持范围内"));
                editorError.textContent = I18n.t("正则可用字符类、点和首尾锚点；请检查语法并移除量词、分组或分支。");
            }
        });
        check(filters, I18n.t("折叠连续相同消息"), fold, (v) => {
            fold = v;
            paintHistory();
        });
        const soundBox = check(filters, I18n.t("高亮或付费消息播放提示音"), sound, (v) => {
            sound = v;
            if (v) {
                try {
                    audio ?? (audio = new AudioContext());
                    void audio.resume().catch(() => {
                        sound = false;
                        soundBox.checked = false;
                        editorError.textContent = I18n.t("此浏览器无法播放提示音");
                    });
                }
                catch {
                    sound = false;
                    soundBox.checked = false;
                    editorError.textContent = I18n.t("此浏览器不支持声音提醒");
                }
            }
        });
        const speakBox = check(filters, I18n.t("使用系统本地语音朗读高亮或付费消息"), speak, (v) => {
            if (!("speechSynthesis" in window) ||
                !speechSynthesis.getVoices().some((voice) => voice.localService)) {
                speak = false;
                speakBox.checked = false;
                editorError.textContent =
                    I18n.t("需要安装并启用支持本地合成的系统语音");
                return;
            }
            speak = v;
            if (!v)
                speechSynthesis.cancel();
        });
        EmotePacks.settings(editor, paintHistory);
        const styles = fieldset(editor, I18n.t("样式与预览"));
        const presets = node("div", "cv-buttons");
        presets.append(commandButton(I18n.t("跟随控制台"), () => {
            style = { ...consoleStyle() };
            styled(true);
            buildEditor();
        }));
        for (const [id, title] of [
            ["light", I18n.t("浅色阅读")],
            ["dark", I18n.t("暗黑半透")],
            ["contrast", I18n.t("游戏高对比")],
        ]) {
            const b = commandButton(title, () => {
                style = { ...themes[id] };
                styled();
                buildEditor();
            });
            presets.append(b);
        }
        styles.append(presets);
        preview = node("div", "cv-preview");
        const sample = contentRow({
            platform: "bilibili",
            kind: "text",
            roomID: I18n.t("预览"),
            authorName: I18n.t("主播"),
            text: I18n.t("欢迎来到直播间"),
            receivedAt: new Date().toISOString(),
        });
        preview.append(sample.row);
        styles.append(preview);
        applyStyle(preview);
        const advanced = node("details", "cv-advanced");
        advanced.append(node("summary", "", I18n.t("字体、颜色与消息布局")));
        styles.append(advanced);
        const grid = node("div", "cv-style-grid");
        advanced.append(grid);
        const font = node("input");
        font.value = style.font;
        font.maxLength = 64;
        font.setAttribute("list", "cv-fonts");
        const fontList = node("datalist");
        fontList.id = "cv-fonts";
        for (const name of fonts)
            fontList.append(new Option(name));
        font.onchange = () => {
            try {
                const next = styleFrom({ ...style, font: font.value.trim() });
                style = next;
                styled();
                editorError.textContent = "";
            }
            catch {
                font.value = style.font;
                editorError.textContent = I18n.t("请输入 1 至 64 个字符的本机字体名称");
            }
        };
        label(grid, I18n.t("本机字体"), font);
        grid.append(fontList);
        const numeric = {
            size: I18n.t("字号（px）"),
            weight: I18n.t("字重"),
            line: I18n.t("行高"),
            gap: I18n.t("消息间距（px）"),
            opacity: I18n.t("整体不透明度（%）"),
            backgroundAlpha: I18n.t("背景不透明度（%）"),
            radius: I18n.t("圆角（px）"),
            limit: I18n.t("每组可见条数"),
            stay: I18n.t("停留秒数（0 为常驻）"),
            speed: I18n.t("飞屏速度（px/s）"),
            rows: I18n.t("最多轨道数"),
            area: I18n.t("飞屏区域高度（%）"),
        };
        for (const key of Object.keys(ranges)) {
            const n = node("input");
            n.type = "number";
            n.min = String(ranges[key][0]);
            n.max = String(ranges[key][1]);
            n.step = key === "line" ? "0.1" : "1";
            n.value = String(style[key]);
            n.onchange = () => {
                if (!n.reportValidity() || !n.value) {
                    n.value = String(style[key]);
                    return;
                }
                style[key] = Number(n.value);
                styled();
            };
            label(grid, numeric[key], n);
        }
        const colorLabels = {
            text: I18n.t("正文色"),
            author: I18n.t("用户名色"),
            time: I18n.t("时间戳色"),
            background: I18n.t("背景色"),
            youtube: I18n.t("YouTube 标识"),
            bilibili: I18n.t("哔哩哔哩标识"),
            twitch: I18n.t("Twitch 标识"),
        };
        for (const key of colorKeys) {
            const c = node("input");
            c.type = "color";
            c.value = style[key];
            c.oninput = () => {
                style[key] = c.value;
                styled();
            };
            label(grid, colorLabels[key], c);
        }
        label(grid, I18n.t("展示模式"), select([
            ["list", I18n.t("消息列表")],
            ["fly", I18n.t("实时滚屏弹幕")],
        ], style.mode, (v) => {
            style.mode = v;
            styled();
        }));
        label(grid, I18n.t("文字对齐"), select([
            ["left", I18n.t("靠左")],
            ["center", I18n.t("居中")],
            ["right", I18n.t("靠右")],
        ], style.align, (v) => {
            style.align = v;
            styled();
        }));
        label(grid, I18n.t("边框"), select([
            ["none", I18n.t("无")],
            ["solid", I18n.t("实线")],
            ["dashed", I18n.t("虚线")],
        ], style.border, (v) => {
            style.border = v;
            styled();
        }));
        const switches = {
            compact: I18n.t("紧凑间距"),
            showRoom: I18n.t("显示房间"),
            showTime: I18n.t("显示时间"),
            showHeader: I18n.t("显示栏标题"),
            showActions: I18n.t("显示栏内操作"),
            shadow: I18n.t("栏阴影"),
            outline: I18n.t("文字描边"),
            textShadow: I18n.t("文字阴影"),
            animate: I18n.t("消息进入动效"),
        };
        for (const key of Object.keys(switches))
            check(grid, switches[key], style[key], (v) => {
                style[key] = v;
                styled();
            });
        const io = node("div", "cv-buttons");
        const file = node("input");
        file.type = "file";
        file.accept = ".json,application/json";
        file.hidden = true;
        file.onchange = async () => {
            const f = file.files?.[0];
            if (!f)
                return;
            try {
                if (f.size > 16384)
                    throw Error(I18n.t("样式文件不能超过 16 KiB"));
                const raw = JSON.parse(await f.text());
                if (!own(raw) || raw.version !== 1 || Object.keys(raw).length !== 2)
                    throw Error(I18n.t("请选择版本 1 的直播台样式 JSON"));
                style = styleFrom(raw.style);
                styled();
                editorError.textContent = I18n.t("样式已导入");
                buildEditor();
            }
            catch (e) {
                editorError.textContent =
                    e instanceof Error ? e.message : I18n.t("无法读取样式文件");
            }
            file.value = "";
        };
        io.append(commandButton(I18n.t("导出样式"), () => {
            const blob = new Blob([JSON.stringify({ version: 1, style }, null, 2)], { type: "application/json" });
            const u = URL.createObjectURL(blob);
            const a = node("a");
            a.download = "chat-style.json";
            a.href = u;
            a.click();
            setTimeout(() => URL.revokeObjectURL(u), 1000);
        }), commandButton(I18n.t("导入样式"), () => file.click()), file);
        styles.append(io);
    }
    // Fixed-width expressions bound per-message matching work, even for input
    // controlled by a remote user. Accepted syntax is documented beside the field.
    let patternText = "", pattern;
    function compilePattern(s) {
        if (!s)
            return undefined;
        if (s.length > 64 || /[(){}*+?|\\]/.test(s))
            throw Error(I18n.t("不支持该正则语法"));
        return new RegExp(s, "iu");
    }
    function mount(root, toolbar, invoke, refresh, error) {
        host = root;
        tools = toolbar;
        command = invoke;
        reload = refresh;
        onError = error;
        loadPrefs();
        document.addEventListener("console-theme-changed", () => {
            if (!followConsole)
                return;
            style = { ...consoleStyle() };
            applyStyle(host);
            if (preview)
                applyStyle(preview);
            paintHistory();
        });
        void EmotePacks.init(paintHistory).catch(onError);
        if ("speechSynthesis" in window)
            speechSynthesis.getVoices();
        host.classList.add("cv-lanes");
        tools.replaceChildren();
        const filter = select([
            ["all", I18n.t("全部平台")],
            ...platforms.map((p) => [p, names[p]]),
        ], "all", (v) => {
            quickSource = v;
            ExtraRooms.filter(quickSource === "all" ? "" : quickSource);
            if (quickSource !== "all" && !layout.visible.includes(quickSource))
                layout.visible.push(quickSource);
            renderLayout();
        });
        filter.id = "filter";
        filter.setAttribute("aria-label", I18n.t("筛选平台"));
        grouping = select([
            ["split", I18n.t("分栏")],
            ["mixed", I18n.t("合并哔哩哔哩与 Twitch")],
        ], layout.combine ? "mixed" : "split", (v) => {
            approvedGroup = "";
            if (Object.prototype.hasOwnProperty.call(mixedSources, v) &&
                validSession()) {
                if (acceptedSurface === mixedSession ||
                    confirm(I18n.t("仅限已授权内容所有者私下查看。请确认控制台不在推流或录屏采集范围内。"))) {
                    approvedGroup = v;
                    acceptedSurface = mixedSession;
                }
            }
            layout.combine = v === "mixed";
            if (grouping)
                grouping.value =
                    approvedGroup || (layout.combine ? "mixed" : "split");
            renderLayout();
        });
        grouping.id = "cv-grouping";
        grouping.setAttribute("aria-label", I18n.t("聊天分组"));
        const find = node("input");
        find.type = "search";
        find.placeholder = I18n.t("搜索消息或用户名");
        find.maxLength = 100;
        find.setAttribute("aria-label", find.placeholder);
        find.addEventListener("input", () => {
            search = find.value.trim().toLocaleLowerCase();
            ExtraRooms.search(find.value);
            paintHistory();
        });
        settings = node("dialog", "cv-settings");
        settings.setAttribute("aria-labelledby", "cv-settings-title");
        const title = node("h2", "", I18n.t("聊天视图设置"));
        title.id = "cv-settings-title";
        const head = node("div", "dialog-head");
        head.append(title, commandButton(I18n.t("关闭"), () => settings.close()));
        editor = node("div");
        editorError = node("p", "error");
        editorError.setAttribute("role", "status");
        settings.append(head, editorError, editor);
        document.body.append(settings);
        const edit = commandButton(I18n.t("视图设置"), () => {
            editorError.textContent = "";
            buildEditor();
            settings.showModal();
        }, "cv-settings-open");
        const batch = node("details", "cv-batch");
        batch.append(node("summary", "", I18n.t("全部操作")));
        const menu = node("div", "cv-batch-menu");
        batch.append(menu);
        for (const [op, title] of [
            ["connect", I18n.t("连接全部")],
            ["disconnect", I18n.t("断开全部")],
            ["clear", I18n.t("清空全部")],
        ]) {
            menu.append(commandButton(title, async () => {
                batch.open = false;
                await run([...platforms], op);
            }));
        }
        permission = commandButton(I18n.t("确认 YouTube 私有合组许可"), privateViewPermission);
        permission.id = "cv-private-license";
        mixSource();
        const searchField = node("label", "chat-search");
        searchField.append(icon("search"), find);
        edit.prepend(icon("sliders"));
        tools.append(filter, grouping, permission, searchField, edit, batch);
        renderLayout();
        // Bound transient nodes in a quiet room as well as during active traffic.
        window.setInterval(() => {
            if (mixedSession && !validSession())
                mixCapability();
            if (!style.stay || style.mode !== "list")
                return;
            const cutoff = Date.now() - style.stay * 1000;
            for (const l of lanes) {
                for (const row of Array.from(l.list.children)) {
                    const received = Date.parse(row.dataset.received || "");
                    if (received <= cutoff)
                        row.remove();
                    else if (received < cutoff + 500)
                        row.classList.add("cv-expiring");
                    else
                        break;
                }
            }
        }, 500);
    }
    ChatViews.mount = mount;
})(ChatViews || (ChatViews = {}));
