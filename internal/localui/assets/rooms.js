"use strict";
var RoomSetup;
(function (RoomSetup) {
    let editGeneration = 0;
    let previewTimer;
    let choice;
    function targetHint(target, mode, room) {
        const text = ExtraRooms.text;
        if (target.id === "youtube") {
            if (mode === "web")
                return text("公开网页只读，不能发送或自动等待开播。请先核对平台规则，改版或限流可能影响连接。", "Public web chat. No sending or automatic live detection. Check site rules. Changes or rate limits can interrupt chat.", "公開網頁唯讀，無法傳送或自動等待開播。請先確認平台規則，改版或限流可能影響連線。");
            if (room.includes("/") || room.startsWith("@"))
                return I18n.t("频道主页需使用网页只读模式，也可以粘贴本场视频链接。");
            return text("使用本场视频链接和 Google 授权，受 YouTube 接口配额限制。", "Use a live video URL and Google authorization. YouTube API quotas apply.", "使用本場影片連結和 Google 授權，受 YouTube API 配額限制。");
        }
        if (target.id === "bilibili")
            return mode === "official"
                ? text("需获批的开放平台应用与主播身份码。", "Requires an approved application and the broadcaster’s identity code.", "需要已核准的開放平台應用程式和實況主身分碼。")
                : text("直连前需确认已获平台对本房间的书面许可。", "Direct access requires written permission for this room.", "直連前須確認已取得平台對此房間的書面許可。");
        if (target.has?.token && mode !== (target.mode || "official"))
            return text("切换协议需要重新授权 Twitch。", "Changing protocols requires a new Twitch authorization.", "切換協定需要重新授權 Twitch。");
        return mode === "irc"
            ? text("本人频道可登录读取。访客 IRC 需要事先取得书面许可。", "Sign in for your own channel. Guest IRC requires prior written permission.", "本人頻道可登入讀取。訪客 IRC 需要事先取得書面許可。")
            : text("需要 Twitch 应用 Client ID 和本人频道授权。", "Requires a Twitch client ID and authorization for your own channel.", "需要 Twitch 應用程式 Client ID 和本人頻道授權。");
    }
    function previewMode(room) {
        choice = undefined;
        const root = el("room-protocol");
        root.hidden = true;
        root.replaceChildren();
        if (!room)
            return;
        const site = ExtraRooms.lookup(room.platform);
        const widget = ExtraRooms.acFunWidget(room);
        const target = cfg.targets.find((t) => t.id === room.platform);
        const protocols = site?.protocols ?? target?.protocols;
        if (!protocols || protocols.length < 2)
            return;
        const expected = site
            ? statusData?.extraModes?.[site.id] || site.defaultMode
            : target?.mode || "official";
        // Keep the revision from preview, even if another window updates cfg
        // while the operator is deciding which protocol to use.
        const revision = site
            ? statusData?.configRevision || cfg.revision
            : cfg.revision;
        const label = node("label", "", ExtraRooms.text("接入协议", "Chat protocol", "接入協定"));
        const select = node("select");
        select.disabled = busy;
        label.htmlFor = select.id = "room-protocol-mode";
        for (const p of protocols) {
            if (!widget || p.id === "browser")
                select.add(new Option(I18n.t(p.label), p.id));
        }
        select.value = widget
            ? "browser"
            : target?.id === "bilibili" && !target.mode && !target.approved
                ? "web"
                : expected;
        const note = node("span", "help");
        note.id = "room-protocol-hint";
        select.setAttribute("aria-describedby", note.id);
        const sync = () => {
            choice = {
                platform: room.platform,
                room: room.room,
                expected,
                mode: select.value,
                revision,
            };
            if (!site) {
                if (target)
                    note.textContent = targetHint(target, select.value, room.room);
                return;
            }
            if (widget) {
                note.textContent = ExtraRooms.acFunHint(widget === "acfun-obs-club");
                return;
            }
            const local = select.value === "tikfinity"
                ? ExtraRooms.tikHint()
                : ExtraRooms.localHint(select.value, site.id);
            if (local) {
                note.textContent = local;
                return;
            }
            if (site.id === "altstream" &&
                ["official", "poll"].includes(select.value)) {
                note.textContent = ExtraRooms.altstreamHint(select.value === "poll");
                return;
            }
            if (select.value === "official" && site.id === "vklive") {
                note.textContent = ExtraRooms.vkHint();
                return;
            }
            if (select.value === "official" && site.id === "rumble") {
                note.textContent = ExtraRooms.rumbleHint();
                return;
            }
            if (select.value === "official" && site.id === "picarto") {
                note.textContent = ExtraRooms.text("仅限自己的公开频道。连接后按提示获取机器人令牌，仅供实时显示。", "Your public channel only. Connect for bot token instructions. Live display only.", "僅限自己的公開頻道。連線後依提示取得機器人權杖，僅供即時顯示。");
                return;
            }
            if (select.value === "official" && site.accountKind === "token") {
                note.textContent = ExtraRooms.text("仅限主播，需要本频道的访问令牌。切换频道后会清除令牌。", "Channel owners only. This access token is cleared on channel change.", "僅限實況主，需要本頻道的存取權杖。切換頻道後會清除權杖。");
                return;
            }
            if (site.webApproval && select.value === "web") {
                note.textContent = ExtraRooms.approvedWebHint(site.id);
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
                        : ExtraRooms.text("非官方只读，先核对平台许可。改版或限流可能影响连接。", "Unofficial read-only chat. Check permissions and site rules. Changes or rate limits can interrupt chat.", "非官方唯讀，先確認平台許可。改版或限流可能影響連線。");
        };
        sync();
        select.addEventListener("change", sync);
        root.append(label, select, note);
        root.hidden = false;
    }
    let waiting;
    let pastedRoom;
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
        el("room-auto-connect").disabled = working;
        el("room-connect-form").setAttribute("aria-busy", String(working));
        const picker = document.querySelector("#more-platforms");
        if (picker)
            picker.disabled = working;
        const mode = el("room-protocol").querySelector("select");
        if (mode)
            mode.disabled = working;
        submit().disabled = working || !linkField().value.trim();
    }
    function mount() {
        const field = linkField();
        const auto = el("room-auto-connect");
        const hint = el("room-auto-hint");
        let pasteIntent = 0;
        // Returning to a field or tab must not revive a pending automatic join.
        const cancelPaste = () => {
            ++pasteIntent;
        };
        field.addEventListener("blur", cancelPaste);
        window.addEventListener("blur", cancelPaste);
        document.addEventListener("visibilitychange", () => {
            if (document.hidden)
                cancelPaste();
        });
        auto.checked = false;
        auto.addEventListener("change", () => {
            cancelPaste();
            hint.hidden = !auto.checked;
        });
        window.addEventListener("pagehide", () => {
            cancelPaste();
            auto.checked = false;
            hint.hidden = true;
        });
        field.placeholder = ExtraRooms.text("粘贴直播链接，如 YouTube、B 站、Kick、AcFun…", "Paste a live link from YouTube, Bilibili, Kick, AcFun…", "貼上直播連結，如 YouTube、B 站、Kick、AcFun…");
        ExtraRooms.mount().catch(problem);
        function rejectGrant(value) {
            if (!/rumble\.com(?::443)?\/-livestream-api\/get-data\b/i.test(value))
                return false;
            window.clearTimeout(previewTimer);
            ++editGeneration;
            pastedRoom = waiting = tracked = undefined;
            field.value = "";
            field.setAttribute("aria-invalid", "true");
            previewMode();
            submit().disabled = true;
            show(ExtraRooms.text("已清除含密钥的 Rumble API 网址。这里请粘贴观看链接，再到「接入协议」填写 API 网址。", "Private Rumble API URL cleared. Paste a public viewing link here, then enter the private URL under Connection method.", "已清除含金鑰的 Rumble API 網址。請先貼上觀看連結，再到「接入協定」填寫 API 網址。"));
            return true;
        }
        // A single-line input removes CR/LF on paste. Keep separators so that
        // text on the next line cannot become part of the channel name or ID.
        field.addEventListener("paste", (event) => {
            if (busy || field.readOnly)
                return;
            const value = event.clipboardData?.getData("text/plain");
            if (value && rejectGrant(value)) {
                event.preventDefault();
                return;
            }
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
            // Only a full paste may connect. Typing, sample links, selection
            // edits and input events generated by the UI are previews only.
            const whole = auto.checked && start === 0 && end === field.value.length;
            if (text === value && !whole)
                return;
            event.preventDefault();
            field.setRangeText(text, start, end, "end");
            preview(whole);
        });
        field.addEventListener("input", () => preview(false));
        function preview(fromPaste) {
            window.clearTimeout(previewTimer);
            const generation = ++editGeneration;
            const intent = pasteIntent;
            const revision = statusData?.configRevision;
            pastedRoom = undefined;
            waiting = undefined;
            tracked = undefined;
            field.removeAttribute("aria-invalid");
            show("");
            previewMode();
            const link = field.value.trim();
            if (rejectGrant(link))
                return;
            submit().disabled = !link || busy;
            if (!link)
                return;
            previewTimer = window.setTimeout(async () => {
                try {
                    const room = await http("/api/rooms/resolve", "POST", { link });
                    if (generation !== editGeneration || field.value.trim() !== link)
                        return;
                    previewMode(room);
                    const automatic = fromPaste && auto.checked && pasteIntent === intent;
                    if (automatic &&
                        !busy &&
                        !document.hidden &&
                        document.activeElement === field &&
                        !el("workspace-chat").hidden &&
                        revision &&
                        revision === statusData?.configRevision &&
                        choice?.revision === revision &&
                        choice.expected === choice.mode &&
                        ExtraRooms.lookup(room.platform)?.pasteConnect &&
                        !ExtraRooms.acFunWidget(room) &&
                        !statusData?.extraRooms?.[room.platform]) {
                        await submitRoom(room.url, { ...choice, fromPaste: true });
                        return;
                    }
                    show(description(room, I18n.t(automatic ? "请核对房间和接入协议后手动连接" : "已识别")));
                }
                catch (err) {
                    if (generation !== editGeneration)
                        return;
                    field.setAttribute("aria-invalid", "true");
                    show(err instanceof Error ? err.message : I18n.t("无法识别直播间链接"));
                }
            }, 300);
        }
        el("room-connect-form").addEventListener("submit", async (event) => {
            event.preventDefault();
            await submitRoom(field.value.trim(), choice);
        });
        async function submitRoom(link, selected) {
            if (!link || busy || rejectGrant(link))
                return;
            window.clearTimeout(previewTimer);
            ++editGeneration;
            waiting = undefined;
            tracked = undefined;
            pastedRoom = undefined;
            field.removeAttribute("aria-invalid");
            setBusy(true);
            show(I18n.t("正在连接聊天…"));
            try {
                if ((await connect(link, false, selected)) &&
                    selected?.fromPaste &&
                    document.activeElement === field)
                    field.select();
            }
            catch (err) {
                show(err instanceof Error
                    ? err.message
                    : I18n.t("操作失败，请检查连接后重试。"));
            }
            finally {
                setBusy(false);
            }
        }
    }
    RoomSetup.mount = mount;
    async function connect(link, web = false, selected = choice) {
        if (selected && selected.expected !== selected.mode) {
            const target = cfg.targets.find((t) => t.id === selected?.platform);
            if (target?.id === "twitch" && target.has?.token) {
                if (!confirm(ExtraRooms.text("切换 Twitch 聊天协议会断开当前聊天并清除本机的 Twitch 登录授权，接下来需要重新登录。继续吗？", "Changing Twitch chat protocols disconnects chat and removes the local Twitch login. You will need to sign in again. Continue?", "切換 Twitch 聊天協定會中斷目前聊天並清除本機的 Twitch 登入授權，接著需要重新登入。繼續嗎？"))) {
                    show(I18n.t("已取消连接"));
                    return false;
                }
                selected = { ...selected, reauthorize: true };
            }
            if (target?.id === "youtube" &&
                selected.mode === "web" &&
                !web &&
                !confirm(ExtraRooms.text("确认有权读取此公开聊天并切换到网页只读模式？切换后无法发送消息或自动等待开播。", "Do you have permission to read this public chat? Switching to web chat disables sending and automatic live detection.", "確認有權讀取此公開聊天室並切換至網頁唯讀模式？切換後無法傳送訊息或自動等待開播。"))) {
                show(I18n.t("已取消连接"));
                return false;
            }
        }
        const room = await http("/api/rooms/connect", "POST", {
            link,
            web: web && !selected,
            choice: selected,
            sessionOnly,
        });
        linkField().value = room.url;
        previewMode();
        if (room.next === "choose-web") {
            if (!web &&
                confirm(ExtraRooms.text("频道链接需要 YouTube 网页只读模式。请确认有权读取此公开聊天。切换后无法发送消息。继续吗？", "Use read-only YouTube web chat for this channel? Only continue if you have permission. Sending will be disabled.", "頻道連結需使用 YouTube 網頁唯讀模式。請確認有權讀取公開聊天。切換後無法傳送訊息。繼續嗎？")))
                return connect(room.url, true, selected ? { ...selected, mode: "web" } : undefined);
            previewMode(room);
            show(description(room, I18n.t("已取消连接")));
            return false;
        }
        if (!platforms.includes(room.platform)) {
            await refresh();
            if (selected?.fromPaste && room.next === "connecting") {
                pastedRoom = room;
                show(description(room, I18n.t("正在连接聊天…")));
                if (statusData)
                    updatePastedRoom(statusData);
                return true;
            }
            ExtraRooms.bindAcFunPage(room);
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
                previewMode(room);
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
        if (waiting) {
            if (linkField().value === waiting.url)
                previewMode(waiting);
            show(description(waiting, I18n.t("已取消连接")));
        }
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
    function updatePastedRoom(s) {
        if (!pastedRoom || pastedRoom.url !== linkField().value)
            return;
        const id = pastedRoom.platform;
        if (s.extraRooms?.[id] !== pastedRoom.room) {
            pastedRoom = undefined;
            show(I18n.t("直播间已更改，请重新打开平台设置。"));
            return;
        }
        const state = s.chats?.[id];
        show(description(pastedRoom, [labelState(state?.state || "CONNECTING"), I18n.t(state?.detail || "")]
            .filter(Boolean)
            .join(" · ")));
    }
    function update(s) {
        updatePastedRoom(s);
        const intended = waiting ?? tracked?.room;
        if (intended &&
            (s.rooms?.[intended.platform] ??
                cfg.targets.find((t) => t.id === intended.platform)?.room) !==
                intended.room) {
            waiting = undefined;
            tracked = undefined;
            previewMode();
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
        // Keep the error visible and offer the registered choices. Do not
        // overwrite a manual selection on subsequent status snapshots.
        if (!choice &&
            linkField().value === tracked.room.url &&
            (step?.stage === "error" || chat?.state === "ACTION_REQUIRED") &&
            (!s.configRevision || cfg.revision === s.configRevision))
            previewMode(tracked.room);
        const message = step && step.stage !== "done"
            ? stageText(step)
            : [labelState(chat?.state || "CONNECTING"), I18n.t(chat?.detail || "")]
                .filter(Boolean)
                .join(" · ");
        show(description(tracked.room, message));
    }
    RoomSetup.update = update;
})(RoomSetup || (RoomSetup = {}));
