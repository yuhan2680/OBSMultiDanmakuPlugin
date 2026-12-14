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
    function lookup(id) {
        return sites.get(id);
    }
    ExtraRooms.lookup = lookup;
    function availableIDs() {
        return Array.from(sites.keys());
    }
    ExtraRooms.availableIDs = availableIDs;
    function tikHint() {
        return text("先在本机 TikFinity 连接同一主播。此方式需要手动核对频道。", "Connect the same streamer in TikFinity Desktop and verify the channel manually.", "先在本機 TikFinity 連接同一主播。此方式需要手動核對頻道。");
    }
    ExtraRooms.tikHint = tikHint;
    function vkHint() {
        return text("只需应用的 Client ID。浏览器授权后每 5 秒检查最新 200 条消息，跳过连接前的历史和私信。请勿输入应用密钥或令牌。", "Only the app’s Client ID is needed. After sign-in the latest 200 messages are checked every 5 seconds. History and private messages are skipped. Never enter secrets or tokens.", "只需應用程式的 Client ID。瀏覽器授權後每 5 秒檢查最新 200 則訊息，略過連線前的歷史和私訊。請勿輸入應用程式密鑰或權杖。");
    }
    ExtraRooms.vkHint = vkHint;
    function rumbleHint() {
        return text("仅限主播自己的公开直播。粘贴完整的直播 API 网址，约每 10 秒读取一次新留言。网址含密钥，仅在本次运行使用，切换场次后清除。", "For your own public broadcast. Paste the entire private Live Stream API URL to check for new messages every 10 seconds. It is cleared on exit or stream change.", "僅限實況主自己的公開直播。貼上完整的直播 API 網址，約每 10 秒讀取一次新留言。網址含金鑰，僅在本次執行使用，切換場次後清除。");
    }
    ExtraRooms.rumbleHint = rumbleHint;
    function altstreamHint(poll) {
        return poll
            ? text("免登录。每三秒读取公开频道最近的评论，消息密集时可能漏收。", "No sign-in. Checks recent public messages every three seconds. Busy rooms may skip messages.", "免登入。每三秒讀取公開頻道最近的留言，訊息密集時可能漏收。")
            : text("免登录。实时接收本频道的新消息和互动。首次连接可能需等待一次心跳。", "No sign-in. Receive new chat and events from this channel. The first connection may wait for a heartbeat.", "免登入。即時接收本頻道的新訊息與互動。首次連線可能需等候一次心跳。");
    }
    ExtraRooms.altstreamHint = altstreamHint;
    function approvedWebHint(id) {
        if (id === "owncast")
            return text("仅连接自己管理或已获站主书面许可的公开聊天室。每次确认后创建一个匿名访客，可能显示进出房提示。", "For your own public chat or with written permission from its owner. Each connection creates an anonymous guest and may show join and leave notices.", "僅連線至自己管理或已獲站主書面許可的公開聊天室。每次確認後建立一名匿名訪客，可能顯示進出房提示。");
        return text("非官方只读直连。仅用于平台已书面许可的本场公开直播，平台规则或协议变化可能导致中断。", "Unofficial read-only connection. Requires the platform’s written permission for this public broadcast. Platform rules or protocol changes may interrupt it.", "非官方唯讀直連。僅用於平台已書面許可的本場公開直播，平台規則或協定變更可能導致中斷。");
    }
    ExtraRooms.approvedWebHint = approvedWebHint;
    function localHint(mode, id) {
        if (id === "owncast" && mode === "official")
            return text("Owncast 0.3.0 起支持签名回调。在同一台电脑运行服务，连接后复制本场回调地址和密钥。", "Signed webhooks require Owncast 0.3.0 or later on this computer. Connect to copy the callback URL and secret.", "Owncast 0.3.0 起支援簽章回呼。請在同一台電腦執行服務，連線後複製本場回呼網址及密鑰。");
        if (mode === "obs17")
            return text("需在同一台电脑打开 17LIVE 官方 OBS 插件 1.3.1 的聊天窗口，再核对本场地址。", "Open chat in the official 17LIVE OBS plugin 1.3.1 on this computer and verify this session’s address.", "需在同一台電腦開啟 17LIVE 官方 OBS 外掛程式 1.3.1 的聊天室，再確認本場網址。");
        if (mode === "nair")
            return text("需要在本机 N Air 里绑定本场节目", "Pair this program with N Air on this computer", "需在本機 N Air 綁定本場節目");
        if (mode === "local")
            return text("仅供你自己的授权程序推送消息，需另行配对", "Pair a local app that is authorized to provide these events", "僅供你自己的授權程式傳送訊息，需另行配對");
        return "";
    }
    ExtraRooms.localHint = localHint;
    function refreshEmotes() {
        for (const card of cards.values()) {
            // A paused card still needs to drop cleared or expired pictures.
            // redraw uses the existing pause keys and filters for membership.
            const top = card.list.scrollTop;
            const follow = !card.paused &&
                card.list.scrollHeight - card.list.clientHeight - top < 60;
            redraw(card);
            if (!follow)
                card.list.scrollTop = top;
        }
    }
    ExtraRooms.refreshEmotes = refreshEmotes;
    function name(id) {
        return I18n.t(sites.get(id)?.name || names[id] || id);
    }
    ExtraRooms.name = name;
    function url(site, room) {
        if (site.id === "owncast")
            return site.prefix + room + "/embed/chat/readonly";
        if (site.id === "showroom" && /^id_[0-9]+$/.test(room))
            return ("https://www.showroom-live.com/room/profile?room_id=" + room.slice(3));
        return (site.prefix +
            room +
            (site.id === "showlive"
                ? "&webhost=showlive"
                : site.id === "tiktok" || site.id === "cime"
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
        const count = node("span", "site-count");
        count.setAttribute("role", "status");
        const heading = node("h2", "", title);
        heading.append(count);
        head.append(heading, button(I18n.t("关闭"), async () => picker.close()));
        const search = node("input", "site-search");
        search.type = "search";
        search.autocomplete = "off";
        search.maxLength = 120;
        search.placeholder = text("搜索平台名称或域名", "Search by platform or domain", "搜尋平台名稱或網域");
        search.setAttribute("aria-label", search.placeholder);
        const filters = node("div", "site-filters");
        filters.setAttribute("role", "group");
        filters.setAttribute("aria-label", text("按功能筛选", "Filter by feature", "依功能篩選"));
        const grid = node("div", "site-list");
        const empty = node("p", "site-empty", text("没有匹配的平台。试试其他名称或取消筛选。", "No match. Try another name or clear the filter.", "沒有符合的平台。請嘗試其他名稱或取消篩選。"));
        const list = node("div", "site-options");
        list.append(grid, empty);
        const note = node("p", "help site-note");
        const hint = node("p", "help site-foot", text("仅在有权读取时使用。选好平台后，将示例中的房间号换成你的。", "Only read authorized chat. Select a platform, then replace the sample room ID.", "僅在有權讀取時使用。選好平台後，將範例中的房間號換成你的。"));
        hint.append(" ", guide());
        const tools = node("div", "site-tools");
        const searchBox = node("label");
        searchBox.append(icon("search"), search);
        tools.append(searchBox, filters);
        picker.append(head, tools, note, list, hint);
        const aliases = {
            acfun: "A站",
            niconico: "ニコ生 nico生放送 n站",
            showlive: "showlive",
            live17: "17直播 17live OBS",
            soop: "afreecatv",
            picarto: "PMI",
            owncast: "自托管 自架 自建 self hosted webhook",
            rumble: "Rants",
            tiktok: "抖音国际版",
            twitcasting: "ツイキャス",
            vklive: "VK Play Live VKPlay VK Video Live ВК Видео Live live.vkplay.ru vkplay.live",
        };
        const normalized = (s) => s
            .normalize("NFKC")
            .toLowerCase()
            .replace(/[\s.·-]/g, "");
        const has = (s, mode) => s.protocols.some((p) => p.id === mode);
        const supportsAPI = (s) => has(s, "official");
        const direct = (s) => has(s, "web") || (supportsAPI(s) && !s.accountKind);
        const ingest = (s) => !!s.canFetchIngest;
        const categories = [
            {
                id: "all",
                label: text("全部", "All", "全部"),
                match: (_s) => true,
                hint: text("下方展示可用方式。选择平台不会更改已保存的协议。", "Options shown below. Picking a platform keeps your saved protocol.", "下方顯示可用方式。選擇平台不會變更已儲存的協定。"),
            },
            {
                id: "web",
                label: text("可直连", "Direct", "可直連"),
                match: direct,
                hint: text("通过网页或公开接口读取。站点改版、访问权限或地区限制可能影响连接。", "Read via the web or a public API. Changes, access rules or regional restrictions can interrupt chat.", "透過網頁或公開介面讀取。網站改版、存取權限或地區限制可能影響連線。"),
            },
            {
                id: "official",
                label: text("官方接入", "Official", "官方接入"),
                match: supportsAPI,
                hint: text("部分平台需要申请权限。抖音和快手只接收获批玩法的互动。", "Some services require approval. Douyin and Kuaishou support approved game events only.", "部分平台需申請權限。抖音和快手只接收獲准玩法的互動。"),
            },
            {
                id: "desktop",
                label: text("工具联动", "Desktop", "工具聯動"),
                match: (site) => ["obs17", "nair", "tikfinity"].some((mode) => has(site, mode)),
                hint: text("需在本机运行对应工具，连接前核对当前房间和场次。", "Open the matching desktop tool and verify the channel and session before connecting.", "需在本機執行對應工具，連線前核對目前房間和場次。"),
            },
            {
                id: "ingest",
                label: text("授权取码", "Stream keys", "授權取碼"),
                match: ingest,
                hint: text("需主播授权并具备取码权限。取码后仍需手动启用推流。", "Channel owners need stream key access. Enable the output separately.", "需實況主授權並具備取碼權限。取碼後仍需手動啟用推流。"),
            },
        ];
        const choose = (site) => {
            picker.close();
            showWorkspace("chat");
            const field = el("room-link");
            if (field.readOnly)
                return;
            field.value = url(site, site.example);
            field.dispatchEvent(new Event("input"));
            field.focus();
            field.setSelectionRange(site.prefix.length, site.prefix.length + site.example.length);
        };
        const tiles = Array.from(sites.values(), (site) => {
            const sample = url(site, site.example);
            const item = node("button", "site-tile");
            item.type = "button";
            item.dataset.site = site.id;
            item.title = sample;
            item.addEventListener("click", () => choose(site));
            const tags = node("span", "site-features");
            const tag = (s, kind = "") => tags.append(node("span", kind, s));
            tag(site.webApproval && direct(site)
                ? text("直连需许可", "Permission required", "直連需許可")
                : direct(site)
                    ? text("直连", "Direct", "直連")
                    : text("扩展", "Extension", "擴充"));
            if (supportsAPI(site)) {
                tag(["douyin", "kuaishou"].includes(site.id)
                    ? text("官方玩法", "Game API", "官方玩法")
                    : site.id === "huya"
                        ? text("小程序", "Mini app", "小程式")
                        : text("官方", "Official", "官方"));
            }
            if (has(site, "nair"))
                tag("N Air");
            if (has(site, "obs17"))
                tag("OBS");
            if (has(site, "tikfinity"))
                tag("TikFinity");
            if (has(site, "poll"))
                tag(text("轮询", "Polling", "輪詢"));
            if (ingest(site))
                tag(text("可取码", "Key", "可取碼"), "has-ingest");
            item.append(node("strong", "", name(site.id)), node("small", "", new URL(sample).hostname.replace(/^www\./, "")), tags);
            grid.append(item);
            const key = [
                site.id,
                site.name,
                name(site.id),
                aliases[site.id] || "",
                new URL(sample).hostname,
            ].map(normalized);
            return { site, item, key };
        });
        let active = categories[0];
        const updateResults = () => {
            const q = normalized(search.value);
            let matches = 0;
            for (const t of tiles) {
                t.item.hidden =
                    !active.match(t.site) || !t.key.some((k) => k.includes(q));
                if (!t.item.hidden)
                    matches++;
            }
            for (const b of filters.querySelectorAll("button"))
                b.setAttribute("aria-pressed", String(b.dataset.filter === active.id));
            count.textContent = matches + " / " + tiles.length;
            empty.hidden = matches !== 0;
            note.textContent = active.hint;
            list.scrollTop = 0;
        };
        for (const category of categories) {
            const b = node("button", "", category.label);
            b.type = "button";
            b.dataset.filter = category.id;
            b.addEventListener("click", () => {
                active = category;
                updateResults();
            });
            filters.append(b);
        }
        search.addEventListener("input", updateResults);
        search.addEventListener("keydown", (event) => {
            if (event.key !== "Enter" || event.isComposing)
                return;
            event.preventDefault();
            const visible = tiles.filter((t) => !t.item.hidden);
            if (visible.length === 1)
                choose(visible[0].site);
        });
        document.body.append(picker);
        const more = nav(title, () => {
            closeNavigation();
            active = categories[0];
            search.value = "";
            updateResults();
            picker.showModal();
            search.focus();
        });
        picker.addEventListener("close", () => {
            if (!picker.open)
                search.value = "";
        });
        more.id = "more-platforms";
        more.disabled = el("room-link").readOnly;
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
    async function receive(e) {
        if (e.source !== window ||
            e.origin !== location.origin ||
            !["multistream-public-chat", "multistream-public-chat-pair"].includes(e.data?.type))
            return;
        const { platform, room, entries, ticket, binding } = e.data, card = cards.get(platform);
        const respond = (ok, paired) => {
            if (typeof ticket === "string" && /^[a-f0-9-]{36}$/.test(ticket))
                window.postMessage({ type: "multistream-public-chat-ack", ticket, ok, binding: paired }, location.origin);
        };
        const pairing = e.data.type === "multistream-public-chat-pair";
        // SOOP appends the current broadcast number after a channel page loads.
        // Only a fresh pairing can pin it. A new broadcast needs a new session.
        const pinBroadcast = pairing &&
            platform === "soop" &&
            card &&
            !card.browserRoom &&
            typeof room === "string" &&
            !card.room.includes("/") &&
            room.startsWith(card.room + "/") &&
            /^[1-9][0-9]{0,17}$/.test(room.slice(card.room.length + 1));
        if (card?.mode !== "browser" ||
            e.data.surface !== card.browserSurface ||
            card.openingBrowser ||
            !card.session ||
            (!pinBroadcast && room !== (card.browserRoom || card.room)) ||
            !card.binding)
            return respond(false);
        if (pairing) {
            if (pinBroadcast &&
                typeof ticket === "string" &&
                /^[a-f0-9-]{36}$/.test(ticket))
                card.browserRoom = room;
            return respond(true, card.binding);
        }
        // Older extensions sent no delivery ticket. All acknowledged batches
        // must match the exact receiver instance established at startup.
        if (((card.browserSurface || ticket !== undefined || binding !== undefined) &&
            binding !== card.binding) ||
            !Array.isArray(entries) ||
            !entries.length ||
            entries.length > 24)
            return respond(false);
        if (entries.some((v) => typeof v?.text !== "string" ||
            typeof v?.author !== "string" ||
            v.text.length > 2048 ||
            v.author.length > 160 ||
            (v.kind !== undefined &&
                ![
                    "text",
                    "gift",
                    "super_chat",
                    "super_sticker",
                    "membership",
                    "subscription",
                    "cheer",
                    "follow",
                    "like",
                    "share",
                    "deletion",
                ].includes(v.kind)) ||
            (v.kind === "deletion" ? !v.relatedID : !!v.relatedID) ||
            Object.entries({
                eventID: 64,
                relatedID: 64,
                badges: 128,
                emotes: 128,
                sourceUnits: 64,
            }).some(([k, max]) => v[k] !== undefined &&
                (typeof v[k] !== "string" || v[k].length > max)) ||
            (v.amount !== undefined &&
                (typeof v.amount?.decimal !== "string" ||
                    !/^[0-9]{1,32}([.][0-9]{1,16})?$/.test(v.amount.decimal) ||
                    typeof v.amount.currency !== "string" ||
                    !v.amount.currency.trim() ||
                    new TextEncoder().encode(v.amount.currency).length > 16))))
            return respond(false);
        const accepted = await forward(card, entries.map(({ author, text, kind, eventID, relatedID, badges, emotes, sourceUnits, amount, }) => ({
            author,
            text,
            kind,
            eventID,
            relatedID,
            badges,
            emotes,
            sourceUnits,
            amount: amount && {
                decimal: amount.decimal,
                currency: amount.currency,
            },
        })));
        respond(accepted);
    }
    async function forward(card, entries) {
        const session = card.session;
        try {
            // Keep even fully JSON-escaped Unicode batches below the local API's 96 KiB cap.
            for (let i = 0; i === 0 || i < entries.length; i += 4) {
                if (!session ||
                    card.session !== session ||
                    cards.get(card.site.id) !== card)
                    return false;
                await http("/api/rooms/browser", "POST", {
                    platform: card.site.id,
                    room: card.browserRoom || card.room,
                    session,
                    entries: entries.slice(i, i + 4),
                });
            }
            return session === card.session && cards.get(card.site.id) === card;
        }
        catch (err) {
            if (session === card.session && cards.get(card.site.id) === card) {
                card.session = "";
                problem(err);
            }
            return false;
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
    // Store the view choice by platform only. Never persist room IDs,
    // chat content, or the set of events visible when pause was pressed.
    function messageFilter(id, mode) {
        const menu = node("select", "extra-filter");
        menu.setAttribute("aria-label", name(id) + " · " + text("显示消息", "Show messages", "顯示訊息"));
        menu.title = text("只影响此聊天列表，悬浮窗和导出不变", "Filters this list only. Overlays and exports are unchanged.", "只影響此聊天列表，懸浮窗與匯出不變");
        const choices = [
            ["all", text("全部消息", "All messages", "所有訊息")],
            ["quiet", text("隐藏进房等动态", "Hide activity", "隱藏進房等動態")],
            ["chat", text("只看聊天", "Chat only", "只看聊天")],
            ["support", text("礼物与会员", "Gifts & members", "禮物與會員")],
        ];
        if ((id === "kick" && (mode === "web" || mode === "official")) ||
            (id === "cime" && mode === "official") ||
            (id === "altstream" && (mode === "official" || mode === "poll")))
            choices.push(["reward", text("只看奖励", "Rewards only", "只看獎勵")]);
        for (const [value, label] of choices)
            menu.add(new Option(label, value));
        const key = "multistream.extra.messages." + id;
        try {
            const stored = localStorage.getItem(key);
            if (stored && choices.some(([value]) => value === stored))
                menu.value = stored;
        }
        catch {
            /* Storage is optional in private windows. */
        }
        menu.onchange = () => {
            try {
                if (menu.value === "all")
                    localStorage.removeItem(key);
                else
                    localStorage.setItem(key, menu.value);
            }
            catch {
                /* Keep the in-memory selection. */
            }
            const card = cards.get(id);
            if (card?.show === menu)
                redraw(card);
        };
        return menu;
    }
    function pauseKey(e) {
        // ReceivedAt is assigned on the local server, including for events
        // that lack an upstream ID. It is stable across a new SSE snapshot.
        return e.receivedAt + "|" + e.kind + "|" + (e.eventID || "");
    }
    const activity = new Set([
        "join",
        "like",
        "follow",
        "share",
        "level_up",
        "stream_start",
    ]);
    const comments = new Set([
        "text",
        "message",
        "super_chat",
        "paid_message",
        "emotion",
    ]);
    const support = new Set([
        "gift",
        "gift_notice",
        "cheer",
        "membership",
        "subscription",
        "super_chat",
        "super_sticker",
        "paid",
        "paid_message",
        "promotion",
    ]);
    function unitsLabel(e) {
        const units = e.sourceUnits;
        if (!units || (e.protocol !== "web" && e.protocol !== "official"))
            return units;
        if (e.platform === "kick" &&
            e.kind === "reward" &&
            /^\d+ 频道积分$/.test(units))
            return I18n.f("{0} 频道积分", units.split(" ")[0]);
        if (e.platform === "kick" &&
            e.kind === "subscription" &&
            /^\d+ 个月$/.test(units))
            return I18n.f("{0} 个月", units.split(" ")[0]);
        if (e.platform === "cime" &&
            e.kind === "reward" &&
            /^\d+ 人获奖$/.test(units))
            return I18n.f("{0} 人获奖", units.split(" ")[0]);
        return units;
    }
    function matches(card, e) {
        if (card.paused && !card.paused.has(pauseKey(e)))
            return false;
        switch (card.show.value) {
            case "quiet":
                if (activity.has(e.kind))
                    return false;
                break;
            case "chat":
                if (!comments.has(e.kind))
                    return false;
                break;
            case "reward":
                if (e.kind !== "reward")
                    return false;
                break;
            case "support":
                if (!support.has(e.kind))
                    return false;
                break;
        }
        return (!query ||
            [
                e.authorName,
                e.text,
                e.badges,
                e.emotes,
                e.sourceUnits,
                unitsLabel(e),
                e.amount?.currency,
                e.amount?.decimal,
                eventLabel(e.kind),
            ].some((v) => v?.toLocaleLowerCase().includes(query)));
    }
    function acFunWidget(room) {
        if (room.platform !== "acfun")
            return;
        const address = new URL(room.url);
        if (address.origin !== "https://live.acfun.cn" ||
            address.pathname !== "/room/" + room.room)
            return;
        return address.searchParams.get("showAuthorclubOnly") === "true"
            ? "acfun-obs-club"
            : "acfun-obs";
    }
    ExtraRooms.acFunWidget = acFunWidget;
    function acFunHint(club) {
        return club
            ? text("AcFun 官方 OBS 弹幕页 · 仅粉丝团。用扩展选择该页的公开评论区。", "Official AcFun OBS page · Fan club only. Select its public comments with the extension.", "AcFun 官方 OBS 彈幕頁 · 僅粉絲團。用擴充功能選取該頁的公開留言區。")
            : text("AcFun 官方 OBS 弹幕页。用扩展选择该页的公开评论区。", "Official AcFun OBS page. Select its public comments with the extension.", "AcFun 官方 OBS 彈幕頁。用擴充功能選取該頁的公開留言區。");
    }
    ExtraRooms.acFunHint = acFunHint;
    // Keep the widget's display options in this tab only. They are never
    // sent to the extension or written into the user's saved room ID.
    function bindAcFunPage(room) {
        if (room.platform !== "acfun")
            return;
        const card = cards.get("acfun");
        if (!card || card.room !== room.room || card.mode !== "browser")
            return;
        card.session = "";
        card.binding = undefined;
        card.browserSurface = acFunWidget(room);
        const link = card.root.querySelector(".extra-head a");
        if (link)
            link.href = card.browserSurface ? room.url : url(card.site, card.room);
        const detail = card.root.querySelector(".acfun-page");
        if (detail) {
            detail.hidden = !card.browserSurface;
            detail.textContent = card.browserSurface
                ? acFunHint(card.browserSurface === "acfun-obs-club")
                : "";
        }
    }
    ExtraRooms.bindAcFunPage = bindAcFunPage;
    function focus(id, setup = false) {
        const card = cards.get(id);
        if (!card)
            return;
        showWorkspace("chat");
        if (selected && selected !== id) {
            const select = el("filter");
            select.value = "all";
            select.dispatchEvent(new Event("change"));
        }
        if (setup) {
            const panel = card.root.querySelector(".source-method");
            if (panel)
                panel.open = true;
        }
        card.root.focus({ preventScroll: true });
        card.root.scrollIntoView({ block: "nearest" });
    }
    ExtraRooms.focus = focus;
    function protocolPanel(card) {
        const { site, room } = card;
        const panel = node("details", "source-method");
        const current = site.protocols.find((p) => p.id === card.mode);
        panel.append(node("summary", "", I18n.t("接入协议") + " · " + I18n.t(current?.label || card.mode)));
        const content = node("div", "source-method-body");
        const select = node("select");
        select.setAttribute("aria-label", I18n.t("接入协议"));
        for (const p of site.protocols)
            select.add(new Option(I18n.t(p.label), p.id));
        select.value = card.mode;
        const hint = node("p", "help");
        const inputs = node("div", "source-inputs");
        const callback = site.accountKind === "partner";
        const tokenOnly = site.accountKind === "token";
        const picarto = site.id === "picarto";
        const rumble = site.id === "rumble";
        if (rumble)
            inputs.append(link(text("管理 Rumble 直播 API", "Manage Rumble Live Stream API", "管理 Rumble 直播 API"), "https://rumble.com/account/livestream-api"));
        if (picarto)
            inputs.append(link(text("获取 Picarto 机器人令牌", "Get a Picarto bot token", "取得 Picarto 機器人權杖"), "https://oauth.picarto.tv/chat/bot"));
        const account = field(inputs, site.id + "-account", callback
            ? text("合作服务器地址", "Partner server URL", "合作伺服器網址")
            : "Client ID");
        account.autocomplete = "off";
        account.maxLength = 300;
        if (tokenOnly)
            account.closest("label")?.remove();
        const credential = field(inputs, site.id + "-credential", callback
            ? text("服务器配对密钥", "Server pairing key", "伺服器配對金鑰")
            : rumble
                ? text("直播 API 网址", "Live Stream API URL", "直播 API 網址")
                : picarto
                    ? text("机器人令牌", "Bot token", "機器人權杖")
                    : tokenOnly
                        ? "Access Token"
                        : "Client Secret", "", "", "password");
        credential.maxLength = 2048;
        if (site.id === "vklive") {
            credential.closest("label")?.remove();
            account.maxLength = 128;
        }
        const temporary = checkbox(inputs, site.id + "-session", text("仅用于本次运行", "Only for this session", "僅用於本次執行"), true);
        if (statusData?.liveCheck || tokenOnly) {
            temporary.checked = true;
            temporary.disabled = true;
        }
        // Both selecting a method and replacing a secret act on the version
        // shown when this form opened. An SSE refresh must not rebase edits.
        let editingRevision;
        const pinRevision = () => (editingRevision || (editingRevision = latest?.configRevision || cfg.revision));
        const commit = async (clear) => {
            const revision = pinRevision();
            const official = select.value === "official" && !!site.accountKind && !clear;
            const pair = official
                ? [account.value.trim(), credential.value.trim()]
                : ["", ""];
            if (clear &&
                !confirm(text("清除本平台官方接口凭据并断开连接？", "Clear the saved API credentials and disconnect?", "清除本平台官方介面憑證並中斷連線？")))
                return;
            if (card.active &&
                !clear &&
                !confirm(text("应用更改会断开原连接并清空本房间记录。继续吗？", "Applying changes disconnects and clears this room. Continue?", "套用變更會中斷原連線並清空本房間紀錄。繼續嗎？")))
                return;
            // A status update can arrive before the POST resolves. Clear the
            // password field synchronously, including on slow or failed saves.
            credential.value = "";
            await http("/api/rooms/protocol", "POST", {
                revision,
                platform: site.id,
                room,
                expected: card.mode,
                mode: clear ? card.mode : select.value,
                account: pair[0],
                credential: pair[1],
                sessionOnly: temporary.checked,
                clear,
            });
            account.value = credential.value = "";
            panel.open = false;
            await refresh();
            notify(text("已保存。点击房间旁的连接按钮开始接收。", "Saved. Connect next to the room to start receiving.", "已儲存。點選房間旁的連線按鈕開始接收。"), true);
        };
        // A status event can arrive before the POST and refresh finish. Keep
        // credentials, protocol selection and the two actions atomic until then.
        const apply = async (remove) => {
            if (panel.hasAttribute("aria-busy"))
                return;
            panel.setAttribute("aria-busy", "true");
            const controls = [select, account, credential, temporary, save, clear];
            for (const c of controls)
                c.disabled = true;
            try {
                await commit(remove);
            }
            finally {
                panel.removeAttribute("aria-busy");
                for (const c of controls)
                    c.disabled = false;
                if (statusData?.liveCheck || tokenOnly)
                    temporary.disabled = true;
                sync();
            }
        };
        const save = button(text("应用设置", "Apply settings", "套用設定"), () => apply(false));
        const clear = button(text("清除官方凭据", "Remove API credentials", "清除官方憑證"), () => apply(true));
        inputs.append(clear);
        const huya = site.id === "huya";
        const creator = site.id === "vklive" ||
            site.id === "cime" ||
            site.id === "chzzk" ||
            site.id === "twitcasting";
        const scope = node("p", "help", creator
            ? text("请先登记本机回调地址。", "Register the local callback URL first.", "請先登記本機回呼網址。")
            : huya
                ? text("需要已获准的虎牙主播小程序。仅接收发言人同意分享的弹幕。", "Requires an approved Huya broadcaster mini app. Only consenting viewers’ messages are received.", "需要已核准的虎牙主播小程式。僅接收發言人同意分享的彈幕。")
                : text("仅接收已获准玩法的互动和匹配的指令评论。请核对本场绑定。", "Only approved in-game events and matching commands are available. Check this broadcast’s binding.", "僅接收已核准玩法的互動及符合條件的指令留言。請核對本場綁定。"));
        scope.append(" ", link(text("接入说明", "Setup", "接入說明"), creator
            ? "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/docs/" +
                site.id +
                ".md"
            : huya
                ? "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/extras/huya/README.md"
                : "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/docs/interactive.md"));
        const sync = () => {
            const official = select.value === "official";
            scope.hidden =
                !official ||
                    (!creator && !["douyin", "kuaishou", "huya"].includes(site.id));
            inputs.hidden = !official || !site.accountKind;
            const saved = !!statusData?.extraReady?.[site.id];
            clear.hidden = !saved;
            account.placeholder = credential.placeholder = saved
                ? I18n.t("已保存 · 留空保留原值")
                : "";
            if (callback && !saved)
                account.placeholder = "https://example.org";
            const local = select.value === "tikfinity"
                ? tikHint()
                : localHint(select.value, site.id);
            if (site.webApproval && select.value === "web") {
                hint.textContent = approvedWebHint(site.id);
                return;
            }
            if (local) {
                hint.textContent = local;
                return;
            }
            if (site.id === "altstream" && (official || select.value === "poll")) {
                hint.textContent = altstreamHint(select.value === "poll");
                return;
            }
            if (site.id === "vklive" && official) {
                hint.textContent = vkHint();
                return;
            }
            if (rumble && official) {
                hint.textContent = rumbleHint();
                return;
            }
            if (picarto && official) {
                hint.textContent = text("用本频道主播账号获取机器人令牌。只接收已开播、无年龄限制的公开聊天，不能导出。切换频道或退出后清除令牌。请勿填写密码或 Cookie。", "Use the owner's bot token for a live, public channel without age restrictions. Export is disabled. The token is cleared on channel change or exit. Never enter a password or cookie.", "請用本頻道實況主帳號取得機器人權杖。只接收已開播、無年齡限制的公開聊天，無法匯出。切換頻道或結束程式後會清除權杖。請勿填寫密碼或 Cookie。");
                return;
            }
            hint.textContent =
                official && callback
                    ? text("仅使用已登记平台回调的可信 HTTPS 服务器。请勿填写应用密钥或登录密码。", "Use a trusted HTTPS server registered for platform events. Never enter an app secret or login password.", "僅使用已登記平台回呼的可信 HTTPS 伺服器。請勿填寫應用金鑰或登入密碼。")
                    : official && tokenOnly
                        ? text("仅限主播。填入自己的 SOOP 应用为本频道取得的访问令牌。令牌仅在本次运行有效，切换频道后清除。请勿填写登录密码或 Cookie。", "Channel owners only. Use the access token issued to your SOOP app for this channel. It is kept in memory until exit or channel change. Never enter passwords or cookies.", "僅限實況主。請填入自己的 SOOP 應用程式為本頻道取得的存取權杖。權杖僅在本次執行有效，切換頻道後清除。請勿填寫登入密碼或 Cookie。")
                        : official && site.id === "cime"
                            ? text("使用自己的 CiMe 应用，至少需要 READ:USER 和 READ:LIVE_CHAT。请用本频道主播账号授权。", "Use your own CiMe app with READ:USER and READ:LIVE_CHAT. Sign in as the channel owner.", "使用自己的 CiMe 應用程式，至少需要 READ:USER 和 READ:LIVE_CHAT。請用本頻道實況主帳號授權。")
                            : official && site.id === "chzzk"
                                ? text("需要自己的 CHZZK 应用、用户信息和聊天读取权限。请用对应频道的主播账号授权。", "Use your own CHZZK app with user info and chat read access. Authorize as the channel owner.", "需要自己的 CHZZK 應用程式、使用者資訊及聊天讀取權限。請用對應頻道的實況主帳戶授權。")
                                : official
                                    ? text("填写自己注册的应用，读取评论需要 Read 权限。切勿填写账号密码。", "Enter your registered application's details. Comments need Read access. Never use your login password.", "填寫自己註冊的應用程式，讀取留言需要 Read 權限。切勿填寫帳戶密碼。")
                                    : select.value === "browser"
                                        ? text("需要浏览器扩展。接收范围由你在直播页选择。", "Requires the browser extension. Select a public area on the live page.", "需要瀏覽器擴充功能。請在直播頁選取公開區域。")
                                        : text("非官方只读连接，可能受平台规则、风控或协议变化影响。请先确认读取权限。", "Unofficial read-only access. Check platform rules and permission. Site changes or limits may interrupt it.", "非官方唯讀連線，可能受平台規則、風控或協定變更影響。請先確認讀取權限。");
        };
        sync();
        select.addEventListener("change", () => {
            if (select.value !== "official")
                credential.value = "";
            sync();
        });
        panel.addEventListener("input", pinRevision);
        panel.addEventListener("toggle", () => {
            if (panel.open) {
                pinRevision();
                sync();
            }
            else {
                editingRevision = undefined;
                account.value = credential.value = "";
                select.value = card.mode;
            }
        });
        content.append(select, hint, scope, inputs, save);
        panel.append(content);
        return panel;
    }
    function localGuide(card) {
        const nair = card.mode === "nair";
        const owncast = card.site.id === "owncast" && card.mode === "official";
        const root = node("div", "extra-how local-guide");
        const info = node("p", "", owncast
            ? text("在 Owncast 后台添加 Webhook。服务器公开地址须与上方域名一致，选择 CHAT 和 VISIBILITY-UPDATE，分别粘贴 URL 和 Secret。", "Add an Owncast webhook. Match the server URL to the domain above, enable CHAT and VISIBILITY-UPDATE, then paste URL and Secret.", "在 Owncast 後台新增 Webhook。伺服器公開網址須與上方網域一致，選擇 CHAT 及 VISIBILITY-UPDATE，分別貼上 URL 及 Secret。")
            : nair
                ? text("在 N Air 的「設定 → コメント → HTTP連携」选 POST，分别粘贴 URL 和 Body。N Air 不提供节目编号，请核对本场节目。", "In N Air, choose POST under Settings → Comments → HTTP integration, then paste URL and Body. Check the program manually because N Air omits its ID.", "在 N Air 的「設定 → コメント → HTTP連携」選 POST，分別貼上 URL 及 Body。N Air 不提供節目編號，請核對本場節目。")
                : localHint(card.mode));
        const actions = node("div", "extra-tools");
        const send = async (field) => {
            const result = await http("/api/rooms/local-pair", "POST", { platform: card.site.id, room: card.room, mode: card.mode });
            if (cards.get(card.site.id) !== card || !card.active)
                return;
            const content = field === "setup"
                ? JSON.stringify({ url: result.url, ...JSON.parse(result.body) })
                : result[field];
            try {
                await copy(content);
            }
            catch {
                throw new Error(text("未能复制配对信息。请允许此页面访问剪贴板，再次点击复制。", "Could not copy pairing details. Allow clipboard access on this page and try again.", "無法複製配對資訊。請允許這個頁面存取剪貼簿，再次點選複製。"));
            }
        };
        if (nair || owncast)
            actions.append(button(text("复制 URL", "Copy URL", "複製 URL"), () => send("url")), button(owncast
                ? text("复制本场密钥", "Copy secret", "複製本場密鑰")
                : text("复制 Body", "Copy Body", "複製 Body"), () => send("body")));
        else
            actions.append(button(text("复制本场配对信息", "Copy session settings", "複製本場配對資訊"), () => send("setup")));
        actions.append(link(text("接入说明", "Setup", "接入說明"), owncast
            ? "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/docs/owncast.md"
            : "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/docs/local-input.md"));
        root.append(info, actions, node("small", "", owncast
            ? text("请勿分享密钥。断开后删除旧回调，重新连接时更换 URL 和密钥。", "Keep the secret private. Remove the webhook when you disconnect. Each new connection uses a new URL and secret.", "請勿分享密鑰。中斷後刪除舊回呼，重新連線時更換 URL 及密鑰。")
            : text("仅粘贴到可信的本机应用。断开后请重新配对。", "Paste only into a trusted local app. Pair again after disconnecting.", "僅貼至可信的本機應用程式。斷線後請重新配對。")));
        return root;
    }
    // Keep the local Chat URL and the OBS plugin's user ID out of HTTP
    // requests, storage, error strings and exports. Only accept the shape
    // emitted by the official ChatDock for this room.
    function parseDock(raw, room) {
        raw = raw.trim().replace(/^Chat URL:\s*/, "");
        if (raw.length > 2048 ||
            /[\s\\#]/.test(raw) ||
            !/^http:\/\/localhost:\d{5}\/[A-Za-z0-9_-]{1,24}\.html\?/.test(raw))
            return;
        try {
            const u = new URL(raw);
            const query = u.searchParams;
            if (query.size !== 3 ||
                query.get("roomID") !== room ||
                !query.get("userID"))
                return;
            const match = /^ws:\/\/127\.0\.0\.1:(\d{5})\/?$/.exec(query.get("ws") || "");
            if (!match)
                return;
            const http = Number(u.port), socket = Number(match[1]);
            if (http < 32768 || socket < 32768 || socket > 65535 || http === socket)
                return;
            return { http, socket };
        }
        catch {
            return;
        }
    }
    function dockPanel(card) {
        const root = node("div", "extra-how dock17");
        const input = node("input");
        input.autocomplete = "off";
        input.spellcheck = false;
        input.type = "text";
        const label = text("粘贴 OBS 日志中的 Chat URL", "Paste the Chat URL from the OBS log", "貼上 OBS 記錄中的 Chat URL");
        input.setAttribute("aria-label", label);
        const feedback = node("small");
        feedback.setAttribute("role", "status");
        let ports;
        let acceptedRevision;
        const reset = () => {
            ports = undefined;
            acceptedRevision = undefined;
            input.value = "";
            input.placeholder = label;
            input.removeAttribute("aria-invalid");
            feedback.textContent = "";
        };
        reset();
        const accept = (raw) => {
            reset();
            ports = parseDock(raw, card.room);
            if (!ports) {
                input.setAttribute("aria-invalid", "true");
                feedback.textContent = text("请只粘贴与本房间匹配的本机 Chat URL。", "Paste only the local Chat URL for this room.", "請只貼上與此房間相符的本機 Chat URL。");
                return;
            }
            // This card came from the status feed. Its room can be newer than
            // the form if the room was just added and /api/config is in flight.
            acceptedRevision = latest?.configRevision || cfg.revision;
            input.placeholder = text("房号相符，按回车核对", "Room matches. Press Enter to confirm.", "房號相符，按 Enter 核對");
            feedback.textContent = text("只在本次连接使用本机端口。", "Local ports are used only for this connection.", "本機連接埠只用於這次連線。");
        };
        input.addEventListener("paste", (event) => {
            event.preventDefault();
            accept(event.clipboardData?.getData("text/plain") || "");
        });
        input.addEventListener("input", () => accept(input.value));
        input.addEventListener("keydown", (event) => {
            if (event.key === "Enter" && !event.isComposing) {
                event.preventDefault();
                card.toggle.click();
            }
        });
        root.append(node("span", "", localHint("obs17")), input, feedback, link(text("如何获取 Chat URL", "Find the Chat URL", "如何取得 Chat URL"), "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/docs/17live.md"));
        const connect = async () => {
            const checked = ports;
            if (!checked) {
                accept("");
                input.focus();
                return;
            }
            const revision = acceptedRevision;
            reset();
            if (!confirm(text("确认官方插件正在显示自己的 17LIVE 房间 " +
                card.room +
                "，并且有权读取本场公开互动？切换账号或房间前请先断开。", "Is the plugin showing your 17LIVE room " +
                card.room +
                " and do you have permission to read public events? Disconnect before changing accounts or rooms.", "確認官方外掛程式正在顯示自己的 17LIVE 房間 " +
                card.room +
                "，且有權讀取本場公開互動？切換帳號或房間前請先中斷。")))
                return;
            if (cfg.revision !== revision)
                await refresh();
            if (cards.get(card.site.id) !== card || card.active)
                return;
            if (!revision ||
                cfg.revision !== revision ||
                (latest?.configRevision && latest.configRevision !== revision)) {
                feedback.textContent = text("设置已更改，请重新粘贴本场 Chat URL。", "Settings changed. Paste this session’s Chat URL again.", "設定已更改，請重新貼上本場 Chat URL。");
                input.focus();
                return;
            }
            await http("/api/rooms/obs17", "POST", {
                room: card.room,
                ports: checked,
            });
            await refresh();
        };
        return { root, connect, reset };
    }
    function create(site, room, mode) {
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
            if (card.dock)
                return card.dock.connect();
            if (site.webApproval && mode === "web") {
                const revision = latest?.configRevision || cfg.revision;
                if (cfg.revision !== revision)
                    await refresh();
                if (cards.get(id) !== card || card.active)
                    return;
                if (!revision ||
                    cfg.revision !== revision ||
                    (latest?.configRevision && latest.configRevision !== revision))
                    throw new Error(I18n.t("直播间或协议已更改，请重新打开设置"));
                if (!confirm(id === "owncast"
                    ? text("你管理 " +
                        room +
                        " 或已获站主书面许可，允许创建匿名访客并读取公开聊天？站点可能显示进出房提示。", "Do you manage " +
                        room +
                        " or have written permission to create an anonymous guest and read its public chat? The site may show join and leave notices.", "你管理 " +
                        room +
                        " 或已獲站主書面許可，允許建立匿名訪客並讀取公開聊天？站點可能顯示進出房提示。")
                    : I18n.f("已获得 {0} 的书面许可，允许本工具直连房间 {1}，读取本场公开弹幕和礼物？没有许可请取消。", name(id), room)))
                    return;
                await http("/api/rooms/approved-web", "POST", {
                    platform: id,
                    room,
                    writtenPermission: true,
                });
                await refresh();
                return;
            }
            if (mode === "tikfinity") {
                if (confirm(I18n.f("已在本机 TikFinity 连接 @{0} 并获准读取本场互动？若频道不一致，请先在 TikFinity 中切换。", room)))
                    await command("confirm-tikfinity");
                return;
            }
            if (mode === "official" &&
                site.accountKind &&
                !statusData.extraReady?.[id]) {
                root.querySelector(".source-method").open = true;
                return;
            }
            if (mode !== "browser")
                return command("connect");
            if (!confirm(text("只接收你有权读取的公开评论。请勿选择私聊、付费或包含个人资料的区域。继续吗？", "Receive authorized public comments only. Exclude private messages, paid content and personal details. Continue?", "只接收有權讀取的公開留言。請勿選擇私聊、付費或含有個人資料的區域。繼續嗎？")))
                return;
            // The server can send CONNECTING on SSE before this tab has received
            // its HTTP grant. Keep pairing disabled until both are ready.
            card.openingBrowser = true;
            try {
                const r = await http("/api/rooms/browser", "POST", {
                    platform: id,
                    room,
                });
                if (cards.get(id) !== card)
                    return;
                card.session = r.session;
                card.browserRoom = undefined;
                card.binding = crypto.randomUUID();
                await refresh();
            }
            finally {
                card.openingBrowser = false;
                if (latest && cards.get(id) === card)
                    update(latest);
            }
        });
        const card = {
            site,
            mode,
            room,
            root,
            list,
            state,
            toggle,
            nav: entry,
            session: "",
            active: false,
            show: messageFilter(id, mode),
            pending: 0,
            queue: [],
        };
        head.append(node("h3", "", name(id)), link(room, url(site, room)), toggle);
        root.append(head, state);
        if (site.protocols.length > 1)
            root.append(protocolPanel(card));
        if ((id === "vklive" ||
            id === "cime" ||
            id === "chzzk" ||
            id === "twitcasting") &&
            mode === "official")
            root.append(CreatorTools.panel(id, room));
        if (id === "kick")
            root.append(KickOutput.panel(room));
        if (mode === "obs17") {
            card.dock = dockPanel(card);
            root.append(card.dock.root);
        }
        else if (localHint(mode, id))
            root.append(localGuide(card));
        if (mode === "tikfinity" || (site.webApproval && mode === "web")) {
            const how = node("div", "extra-how", mode === "tikfinity" ? tikHint() : approvedWebHint(id));
            how.append(" ", link(text("接入说明", "Setup", "接入說明"), "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/docs/" +
                (mode === "tikfinity"
                    ? "tikfinity"
                    : id === "live17"
                        ? "17live"
                        : id) +
                ".md"));
            root.append(how);
        }
        if (mode === "browser") {
            const hint = node("p", "extra-how", text("点击开启接收，再打开上方房间链接，在扩展中选取公开评论。保持此页开启。", "Enable reception, open the room link and select public comments in the extension. Keep this console open.", "開啟接收後點上方房間連結，在擴充功能中選取公開留言。請保持此頁開啟。"));
            hint.append(" ", guide());
            if (id === "acfun") {
                const detail = node("strong", "acfun-page");
                detail.hidden = true;
                hint.prepend(detail, " ");
                hint.append(" ", link(text("官方弹幕页设置", "Widget settings", "官方彈幕頁設定"), "https://live.acfun.cn/settings/"));
            }
            root.append(hint);
        }
        const pause = button(I18n.t("暂停"), async () => {
            card.paused = card.paused
                ? undefined
                : new Set((buffer.get(id) || [])
                    .filter((e) => belongsTo(card, e))
                    .map(pauseKey));
            pause.setAttribute("aria-pressed", String(!!card.paused));
            pause.textContent = card.paused ? I18n.t("继续") : I18n.t("暂停");
            if (!card.paused)
                redraw(card);
        });
        pause.setAttribute("aria-pressed", "false");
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
        if (id === "picarto")
            group.append(node("p", "help", I18n.t("Picarto 仅供实时显示，无法导出聊天记录")));
        else
            group.append(format, button(I18n.t("导出"), () => OperatorControls.reviewExport(id, room, format.value)));
        group.append(button(I18n.t("清空"), async () => {
            if (confirm(text("清空本房间的聊天记录？", "Clear this chat history?", "清空本房間的聊天記錄？")))
                await command("clear");
        }), button(I18n.t("添加推流目标"), async () => Destinations.addPlatform(name(id))), button(text("移除房间", "Remove room", "移除房間"), async () => {
            if (confirm(text("断开并移除此房间、聊天记录和本平台保存的接口凭据？", "Remove this room, its chat history and its saved API credentials?", "中斷連線並移除此房間、聊天紀錄和已儲存的介面憑證？")))
                await command("remove");
        }));
        options.append(group);
        tools.append(card.show, pause, open, options);
        root.append(list, tools);
        el("extended-chat-lanes").append(root);
        cards.set(id, card);
        root.hidden = !!selected && selected !== id;
        redraw(card);
        return card;
    }
    function eventLabel(kind) {
        const map = {
            gift: text("礼物", "Gift", "禮物"),
            membership: text("会员", "Member", "會員"),
            subscription: text("订阅", "Subscription", "訂閱"),
            super_chat: text("醒目留言", "Super Chat", "醒目留言"),
            super_sticker: text("付费贴图", "Paid sticker", "付費貼圖"),
            cheer: text("打赏", "Cheer", "贊助"),
            deletion: text("撤回", "Deleted", "撤回"),
            follow: text("关注", "Follow", "追蹤"),
            like: text("点赞", "Like", "按讚"),
            share: text("分享", "Share", "分享"),
            join: text("进房", "Joined", "進房"),
            reward: text("奖励", "Reward", "獎勵"),
            purchase: text("周边购买", "Merch purchase", "周邊購買"),
            gift_notice: text("礼物播报", "Gift notice", "禮物播報"),
            stream_start: text("开播", "Live", "開播"),
            promotion: text("应援", "Promotion", "應援"),
            emotion: text("表情", "Emote", "表情"),
            level_up: text("升级", "Level up", "升級"),
            raid: text("组团来访", "Raid", "組團來訪"),
        };
        return Object.hasOwnProperty.call(map, kind) ? map[kind] : "";
    }
    const giftRows = new WeakMap();
    function message(e) {
        const line = node("div", "extra-message");
        const date = new Date(e.publishedAt || e.receivedAt);
        line.append(node("time", "", date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })));
        const tag = eventLabel(e.kind);
        if (tag)
            line.append(node("strong", "extra-kind", tag));
        line.dataset.kind = e.kind;
        if (e.kind === "gift")
            giftRows.set(line, e);
        line.title = [
            name(e.platform),
            e.protocol &&
                I18n.t(sites.get(e.platform)?.protocols.find((p) => p.id === e.protocol)
                    ?.label || e.protocol),
        ]
            .filter(Boolean)
            .join(" · ");
        if (e.protocol === "tikfinity")
            line.append(node("small", "extra-attribution", "TikFinity"));
        if (e.protocol === "obs17")
            line.append(node("small", "extra-attribution", "17LIVE OBS"));
        if (e.protocol === "nair" || e.protocol === "local")
            line.append(node("small", "extra-attribution", e.protocol === "nair"
                ? "N Air"
                : text("自有应用", "Local app", "自有程式")));
        if (e.badges)
            line.append(node("small", "", e.badges));
        if (e.authorName)
            line.append(node("b", "", e.authorName));
        const body = node("span");
        if (e.kind === "deletion")
            body.textContent = I18n.t("消息已撤回");
        else
            body.append(EmotePacks.render(e));
        line.append(body);
        if (e.emotes &&
            !e.emotes.split(/\s+/).every((token) => e.text.includes(token)))
            line.append(node("small", "extra-emotes", e.emotes));
        for (const v of [
            e.amount && e.amount.decimal + " " + e.amount.currency,
            unitsLabel(e),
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
    function belongsTo(card, e) {
        return e.roomID === card.room && (!e.protocol || e.protocol === card.mode);
    }
    function redraw(card) {
        card.queue = [];
        card.list.replaceChildren();
        for (const e of buffer.get(card.site.id) ?? [])
            if (belongsTo(card, e) && matches(card, e))
                card.list.append(message(e));
        card.list.scrollTop = card.list.scrollHeight;
    }
    function remember(e) {
        if (!validRoomEvent(e) || primaryEvent(e) || e.kind === "redacted")
            return false;
        const items = buffer.get(e.platform) ?? [];
        if (e.kind === "deletion" && e.relatedID) {
            const index = items.findIndex((item) => item.roomID === e.roomID &&
                item.protocol === e.protocol &&
                item.eventID === e.relatedID);
            if (index >= 0)
                items.splice(index, 1);
        }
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
        if (e.updated) {
            const prior = updateGift(buffer.get(e.platform) ?? [], e);
            const card = cards.get(e.platform);
            if (!prior || !card || !belongsTo(card, prior))
                return;
            for (const row of Array.from(card.list.children)) {
                if (giftRows.get(row) === prior)
                    row.replaceWith(message(prior));
            }
            return;
        }
        if (!remember(e))
            return;
        const c = cards.get(e.platform);
        if (!c || !belongsTo(c, e))
            return;
        if (e.kind === "deletion" && e.relatedID) {
            redraw(c);
            return;
        }
        if (c.paused || !matches(c, e))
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
            if (c.room !== rooms[id] ||
                c.mode !== (s.extraModes?.[id] || c.site.defaultMode)) {
                c.session = "";
                if (c.pending)
                    cancelAnimationFrame(c.pending);
                c.queue = [];
                c.list.replaceChildren();
                c.root.remove();
                c.nav.remove();
                cards.delete(id);
                // A fresh snapshot may precede its status during reconnection.
                // Keep only rows explicitly attributed to the new source.
                const mode = s.extraModes?.[id] || c.site.defaultMode;
                const fresh = buffer
                    .get(id)
                    ?.filter((e) => e.roomID === rooms[id] && e.protocol === mode);
                if (rooms[id] && fresh?.length)
                    buffer.set(id, fresh);
                else
                    buffer.delete(id);
            }
        for (const [id, room] of Object.entries(rooms)) {
            const site = sites.get(id);
            if (!site)
                continue;
            const c = cards.get(id) ??
                create(site, room, s.extraModes?.[id] || site.defaultMode);
            if (c.openingBrowser) {
                c.state.dataset.state = "PREPARING";
                c.state.textContent = text("正在准备浏览器接收…", "Preparing the browser receiver…", "正在準備瀏覽器接收…");
                continue;
            }
            const chat = s.chats[id], code = chat?.state ?? "DISCONNECTED";
            c.active = [
                "CONNECTED",
                "CONNECTING",
                "RETRY_WAIT",
                "AUTHORIZING",
            ].includes(code);
            const guide = c.root.querySelector(".local-guide");
            if (c.dock) {
                if (c.active)
                    c.dock.reset();
                c.dock.root.hidden = c.active;
            }
            if (guide)
                guide.hidden = !(code === "CONNECTED" ||
                    (code === "CONNECTING" && !!chat?.detail));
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
                : c.mode === "tikfinity" ||
                    c.mode === "obs17" ||
                    (c.site.webApproval && c.mode === "web")
                    ? I18n.t("核对并连接")
                    : c.mode === "browser"
                        ? text("开启接收", "Enable", "開啟接收")
                        : c.mode === "official" && c.site.accountKind && !s.extraReady?.[id]
                            ? I18n.t("设置")
                            : I18n.t("连接");
            if (c.toggle.textContent !== label)
                c.toggle.textContent = label;
        }
        // Site metadata can arrive after the first status. Initialize controls
        // during both this replay and subsequent live status updates.
        CreatorTools.update(s);
        KickOutput.update(s);
    }
    ExtraRooms.update = update;
})(ExtraRooms || (ExtraRooms = {}));
