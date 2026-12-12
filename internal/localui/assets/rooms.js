"use strict";
var RoomSetup;
(function (RoomSetup) {
    let editGeneration = 0;
    let previewTimer;
    let choice;
    function previewMode(room) {
        choice = undefined;
        const root = el("room-protocol");
        root.hidden = true;
        root.replaceChildren();
        if (!room)
            return;
        const site = ExtraRooms.lookup(room.platform);
        if (!site || site.protocols.length < 2)
            return;
        const expected = statusData?.extraModes?.[site.id] || site.defaultMode;
        const label = node("label", "", ExtraRooms.text("接入协议", "Chat protocol", "接入協定"));
        const select = node("select");
        label.htmlFor = select.id = "room-protocol-mode";
        for (const p of site.protocols)
            select.add(new Option(I18n.t(p.label), p.id));
        select.value = expected;
        const note = node("span", "help");
        const sync = () => {
            choice = {
                platform: room.platform,
                room: room.room,
                expected,
                mode: select.value,
            };
            const local = select.value === "tikfinity"
                ? ExtraRooms.tikHint()
                : ExtraRooms.localHint(select.value);
            if (local) {
                note.textContent = local;
                return;
            }
            if (select.value === "official" && site.accountKind === "token") {
                note.textContent = ExtraRooms.text("仅限主播，需要本频道的访问令牌。切换频道后会清除令牌。", "Channel owners only. This access token is cleared on channel change.", "僅限實況主，需要本頻道的存取權杖。切換頻道後會清除權杖。");
                return;
            }
            if (select.value === "official" && site.id === "huya") {
                note.textContent = ExtraRooms.text("需已获准的虎牙主播小程序和发言人授权", "Requires an approved broadcaster mini app and viewer consent", "需已核准的虎牙主播小程式和發言人授權");
                return;
            }
            if (select.value === "official" &&
                ["douyin", "kuaishou"].includes(site.id)) {
                note.textContent = ExtraRooms.text("仅限已获准的直播玩法，评论只含匹配的指令", "For approved live games only. Comments are limited to matching commands.", "僅限已核准的直播玩法，留言只含符合條件的指令");
                return;
            }
            note.textContent =
                select.value === "official"
                    ? statusData?.extraReady?.[site.id]
                        ? ExtraRooms.text("使用本方案的官方凭据", "Uses this profile's saved credentials", "使用本方案的官方憑證")
                        : ExtraRooms.text("连接时设置官方凭据", "Enter credentials at setup", "連線時設定官方憑證")
                    : select.value === "browser"
                        ? ExtraRooms.text("需手动选取公开评论区", "Select public comments in the browser", "需手動選取公開留言區")
                        : ExtraRooms.text("非官方只读连接，请确认读取权限和平台规则。", "Unofficial read-only chat. Check permissions and site rules.", "非官方唯讀連線，請確認讀取權限和平台規則。");
        };
        sync();
        select.addEventListener("change", sync);
        root.append(label, select, note);
        root.hidden = false;
    }
    let waiting;
    let tracked;
    let selectingBroadcast;
    let busy = false;
    const linkField = () => el("room-link");
    const submit = () => el("room-connect");
    const description = (room, status) => I18n.f("{0} · 房间 {1} · {2}", ExtraRooms.name(room.platform), room.room, status);
    function show(text) {
        if (el("room-result").textContent !== text)
            el("room-result").textContent = text;
    }
    function stageText(step) {
        const labels = {
            authorizing: "请在系统浏览器中完成平台授权。",
            fetching: "正在读取推流地址和密钥…",
            connecting: "正在连接聊天…",
            done: "授权操作已完成。",
            error: "平台设置未完成。",
        };
        return [
            I18n.t(labels[step.stage]),
            step.ingestSaved ? I18n.t("推流地址和密钥已保存") : "",
            step.detail ? I18n.t(step.detail) : "",
        ]
            .filter(Boolean)
            .join(" · ");
    }
    function setBusy(working) {
        busy = working;
        linkField().readOnly = working;
        const mode = el("room-protocol").querySelector("select");
        if (mode)
            mode.disabled = working;
        submit().disabled = working || !linkField().value.trim();
    }
    function mount() {
        const field = linkField();
        field.placeholder = ExtraRooms.text("粘贴直播链接，如 YouTube、B 站、Kick、AcFun…", "Paste a live link from YouTube, Bilibili, Kick, AcFun…", "貼上直播連結，如 YouTube、B 站、Kick、AcFun…");
        ExtraRooms.mount().catch(problem);
        // A single-line input removes CR/LF on paste. Keep separators so that
        // text on the next line cannot become part of the channel name or ID.
        field.addEventListener("paste", (event) => {
            if (busy || field.readOnly)
                return;
            const value = event.clipboardData?.getData("text/plain");
            if (!value)
                return;
            const start = field.selectionStart ?? field.value.length;
            const end = field.selectionEnd ?? start;
            const text = value.replace(/[\r\n]+/g, " ");
            if (field.value.length - (end - start) + text.length > field.maxLength) {
                event.preventDefault();
                field.value = "";
                field.dispatchEvent(new Event("input", { bubbles: true }));
                field.setAttribute("aria-invalid", "true");
                show(ExtraRooms.text("分享内容太长，请只复制直播间网址。", "The shared text is too long. Copy just the live room URL.", "分享內容太長，請只複製直播間網址。"));
                return;
            }
            if (text === value)
                return;
            event.preventDefault();
            field.setRangeText(text, start, end, "end");
            field.dispatchEvent(new Event("input", { bubbles: true }));
        });
        field.addEventListener("input", () => {
            window.clearTimeout(previewTimer);
            const generation = ++editGeneration;
            waiting = undefined;
            tracked = undefined;
            field.removeAttribute("aria-invalid");
            show("");
            previewMode();
            const link = field.value.trim();
            submit().disabled = !link || busy;
            if (!link)
                return;
            previewTimer = window.setTimeout(async () => {
                try {
                    const room = await http("/api/rooms/resolve", "POST", { link });
                    if (generation === editGeneration) {
                        previewMode(room);
                        show(description(room, I18n.t("已识别")));
                    }
                }
                catch (err) {
                    if (generation !== editGeneration)
                        return;
                    field.setAttribute("aria-invalid", "true");
                    show(err instanceof Error ? err.message : I18n.t("无法识别直播间链接"));
                }
            }, 300);
        });
        el("room-connect-form").addEventListener("submit", async (event) => {
            event.preventDefault();
            const link = field.value.trim();
            if (!link || busy)
                return;
            window.clearTimeout(previewTimer);
            ++editGeneration;
            waiting = undefined;
            tracked = undefined;
            field.removeAttribute("aria-invalid");
            setBusy(true);
            show(I18n.t("正在连接聊天…"));
            try {
                await connect(link);
            }
            catch (err) {
                show(err instanceof Error
                    ? err.message
                    : I18n.t("操作失败，请检查连接后重试。"));
            }
            finally {
                setBusy(false);
            }
        });
    }
    RoomSetup.mount = mount;
    async function connect(link, web = false) {
        const room = await http("/api/rooms/connect", "POST", {
            link,
            web,
            choice,
            sessionOnly,
        });
        linkField().value = room.url;
        previewMode();
        if (room.next === "choose-web") {
            if (!web &&
                confirm(ExtraRooms.text("频道链接需要 YouTube 网页只读模式。请确认有权读取此公开聊天。切换后无法发送消息。继续吗？", "Use read-only YouTube web chat for this channel? Only continue if you have permission. Sending will be disabled.", "頻道連結需使用 YouTube 網頁唯讀模式。請確認有權讀取公開聊天。切換後無法傳送訊息。繼續嗎？")))
                return connect(room.url, true);
            show(description(room, I18n.t("已取消连接")));
            return false;
        }
        if (!platforms.includes(room.platform)) {
            await refresh();
            ExtraRooms.focus(room.platform, room.next === "credentials");
            show(description(room, room.next === "desktop"
                ? I18n.t(room.detail || "核对并连接")
                : room.next === "credentials"
                    ? I18n.t(room.detail || "请配置本平台的官方接口凭据")
                    : room.next === "browser"
                        ? ExtraRooms.text("等待浏览器接入", "Waiting for browser", "等待瀏覽器接入")
                        : I18n.t("已识别")));
            return true;
        }
        const platform = room.platform;
        if (room.next === "configure") {
            await refresh();
            if (cfg.targets.find((t) => t.id === room.platform)?.room !== room.room)
                throw new Error(I18n.t("直播间已更改，请重新打开平台设置。"));
            waiting = room;
            const guide = room.detail
                ? I18n.t(room.detail)
                : I18n.t("请补充平台设置后继续连接。");
            show(description(room, guide));
            openSettings(platform);
            const body = el("settings-body");
            const [media, chat] = body.querySelectorAll("fieldset");
            body.insertBefore(chat, media);
            body.prepend(node("p", "help room-guide", description(room, guide)));
            const first = room.platform === "bilibili"
                ? input(el("protocol-mode").value === "web"
                    ? "directReadApproved"
                    : "appID")
                : input("clientID");
            if (first && (!first.value || first.type === "checkbox"))
                first.focus({ preventScroll: true });
            dialog.scrollTop = 0;
            return false;
        }
        waiting = undefined;
        if (room.next === "authorize") {
            // Resolving a new room may have committed a new configuration.
            await refresh();
            if (cfg.targets.find((t) => t.id === platform)?.room !== room.room)
                throw new Error(I18n.t("直播间已更改，请重新打开平台设置。"));
            if (!confirmAccountChange(cfg.targets.find((t) => t.id === platform))) {
                show(I18n.t("已取消授权。"));
                return false;
            }
            await begin(platform, room.room, false, true);
        }
        tracked = { room, setup: room.next === "authorize" };
        show(description(room, I18n.t("正在连接聊天…")));
        await refresh();
        return true;
    }
    function continuing(platform) {
        return (waiting?.platform === platform &&
            input("room")?.value.trim() === waiting.room);
    }
    RoomSetup.continuing = continuing;
    function closed() {
        selectingBroadcast = undefined;
        if (waiting)
            show(description(waiting, I18n.t("已取消连接")));
        waiting = undefined;
    }
    RoomSetup.closed = closed;
    async function saved() {
        if (editing === "obs" || !continuing(editing) || !waiting)
            return true;
        return connect(waiting.url);
    }
    RoomSetup.saved = saved;
    async function begin(platform, room, ingest, connect) {
        await http("/api/platform/setup", "POST", {
            platform,
            room,
            ingest,
            connect,
            sessionOnly,
        });
    }
    async function authorize(platform, ingest) {
        const pending = continuing(platform) ? waiting : undefined;
        let expectedRoom = pending?.room ?? input("room").value.trim();
        if (ingest) {
            const target = cfg.targets.find((t) => t.id === platform);
            if ((target?.has?.ingestURL ||
                target?.has?.streamKey ||
                statusData.setups?.[platform]?.ingestSaved) &&
                !confirm(I18n.t("确认替换已保存的推流地址和密钥？正在运行的转推不会自动换台。如果需要重新授权，成功后会停用使用旧授权推流信息的目标，请核对后再启用。")))
                return;
            input("ingestAccess").checked = true;
        }
        await saveSettings(!ingest);
        if (!pending)
            expectedRoom = openedRoom;
        if (!ingest && !pending) {
            await http(`/api/auth/${platform}/begin`, "POST", { sessionOnly });
            el("auth-info").textContent = I18n.t("请在系统浏览器中完成平台授权。");
            return;
        }
        selectingBroadcast = ingest && !expectedRoom ? platform : undefined;
        try {
            await begin(platform, expectedRoom, ingest, !!pending);
        }
        catch (err) {
            selectingBroadcast = undefined;
            throw err;
        }
        if (pending) {
            tracked = { room: pending, setup: true };
            waiting = undefined;
        }
        await refresh();
    }
    RoomSetup.authorize = authorize;
    function update(s) {
        const intended = waiting ?? tracked?.room;
        if (intended &&
            (s.rooms?.[intended.platform] ??
                cfg.targets.find((t) => t.id === intended.platform)?.room) !==
                intended.room) {
            waiting = undefined;
            tracked = undefined;
            show(I18n.t("直播间已更改，请重新打开平台设置。"));
            if (dialog.open)
                el("save-settings").textContent = I18n.t("保存设置");
        }
        for (const p of platforms) {
            const marker = el(p + "-setup");
            const step = s.setups?.[p];
            if (marker) {
                const text = step && step.stage !== "done" ? stageText(step) : "";
                if (marker.textContent !== text)
                    marker.textContent = text;
            }
        }
        if (dialog.open && editing !== "obs") {
            const step = s.setups?.[editing];
            const chosen = s.rooms?.[editing];
            if (editing === selectingBroadcast &&
                step?.ingestSaved &&
                chosen &&
                !openedRoom &&
                !input("room").value) {
                openedRoom = chosen;
                input("room").value = chosen;
                input("room").dispatchEvent(new Event("input"));
                selectingBroadcast = undefined;
            }
            const out = el("setup-progress");
            if (out) {
                const status = step ? stageText(step) : "";
                if (out.textContent !== status)
                    out.textContent = status;
            }
            if (step?.ingestSaved) {
                for (const key of ["ingestURL", "streamKey"]) {
                    const box = input(key);
                    const t = cfg.targets.find((t) => t.id === editing);
                    if (box && !t?.oauthIngest?.[key])
                        box.placeholder = I18n.t("已保存 · 留空保留原值");
                }
            }
        }
        if (!tracked || !linkField())
            return;
        const p = tracked.room.platform;
        const step = tracked.setup ? s.setups?.[p] : undefined;
        const chat = s.chats?.[p];
        const message = step && step.stage !== "done"
            ? stageText(step)
            : [labelState(chat?.state || "CONNECTING"), I18n.t(chat?.detail || "")]
                .filter(Boolean)
                .join(" · ");
        show(description(tracked.room, message));
    }
    RoomSetup.update = update;
})(RoomSetup || (RoomSetup = {}));
