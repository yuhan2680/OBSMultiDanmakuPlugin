"use strict";
var EmotePacks;
(function (EmotePacks) {
    const providers = {
        twitch: "Twitch",
        youtube: "YouTube",
        "7tv": "7TV",
        bttv: "BetterTTV",
        ffz: "FrankerFaceZ",
        altstream: "Altstream",
        owncast: "Owncast",
        kick: "Kick",
        acfun: "AcFun",
        douyu: I18n.t("斗鱼"),
        chzzk: "CHZZK",
        showroom: "SHOWROOM",
        bilibili: I18n.t("哔哩哔哩"),
    };
    const packs = new Map();
    const positioned = (id) => id === "acfun" || id === "chzzk" || id === "youtube";
    const giftImages = new Map();
    const positionedImages = new Map();
    const destinations = {
        twitch: ["twitch"],
        youtube: ["youtube"],
        "7tv": ["twitch", "kick", "youtube"],
        bttv: ["twitch", "youtube"],
        ffz: ["twitch"],
        altstream: ["altstream"],
        owncast: ["owncast"],
        kick: ["kick"],
        acfun: ["acfun"],
        douyu: ["douyu"],
        chzzk: ["chzzk"],
        showroom: ["showroom"],
        bilibili: ["bilibili"],
    };
    const channelOnlySource = (id) => id === "altstream" ||
        id === "owncast" ||
        id === "kick" ||
        id === "showroom" ||
        id === "douyu" ||
        positioned(id) ||
        id === "bilibili";
    function applicable(provider, channel) {
        if (channelOnlySource(provider) && !channel)
            return [];
        if (provider === "ffz" && channel)
            return ["twitch", "youtube"];
        return destinations[provider];
    }
    let count = 0;
    EmotePacks.session = "";
    EmotePacks.revision = 0;
    let generation = 0, requested = 0;
    function reset(next) {
        generation++;
        EmotePacks.revision = requested = 0;
        EmotePacks.session = next;
        setItems([]);
    }
    EmotePacks.reset = reset;
    function setItems(items) {
        packs.clear();
        positionedImages.clear();
        giftImages.clear();
        count = 0;
        for (const item of items) {
            if (!(Object.prototype.hasOwnProperty.call(providers, item.provider)
                ? applicable(item.provider, !!item.channel).includes(item.platform || "twitch")
                : /^[a-z][a-z0-9]{0,31}-local$/.test(item.provider)) ||
                !/^[A-Za-z0-9_-]{1,96}$/.test(item.id) ||
                !item.name ||
                (!item.gift && /\s/.test(item.name)))
                continue;
            if (item.gift) {
                if (!item.channel ||
                    !item.roomID ||
                    !["showroom", "douyu", "acfun", "bilibili"].includes(item.provider))
                    continue;
                giftImages.set(item.provider + "/" + item.id, item);
                count++;
                continue;
            }
            const entries = packs.get(item.name) || [];
            entries.push(item);
            packs.set(item.name, entries);
            if (positioned(item.provider) || item.provider === "twitch")
                positionedImages.set(item.provider + "/" + item.id, item);
            count++;
        }
        ExtraRooms.refreshEmotes();
    }
    EmotePacks.setItems = setItems;
    async function init(repaint, expected = 0) {
        if (expected && expected <= requested)
            return;
        const before = EmotePacks.session, current = ++generation;
        requested = expected;
        try {
            const data = await http("/api/emotes");
            if (current !== generation ||
                before !== EmotePacks.session ||
                (before && data.session !== before) ||
                data.revision < Math.max(expected, EmotePacks.revision))
                return;
            const hadItems = count > 0;
            EmotePacks.session = data.session;
            EmotePacks.revision = data.revision;
            setItems(data.items);
            if (hadItems || count)
                repaint();
        }
        finally {
            if (current === generation)
                requested = 0;
        }
    }
    EmotePacks.init = init;
    function giftMatches(platform, name, text) {
        if (name === text)
            return true;
        if (platform !== "bilibili" || !text.startsWith(name + " ×"))
            return false;
        const count = text.slice(name.length + 2);
        return (/^[1-9][0-9]{0,18}$/.test(count) &&
            (count.length < 19 || count <= "9223372036854775807"));
    }
    function render(e) {
        const text = e.text || "";
        if (!count)
            return document.createTextNode(text);
        const fragment = document.createDocumentFragment();
        const image = (item, code, decorative = false) => {
            const img = document.createElement("img");
            img.alt = decorative ? "" : code;
            img.title =
                (providers[item.provider] ?? ExtraRooms.name(e.platform)) +
                    " · " +
                    code;
            img.className = "cv-emote";
            img.decoding = "async";
            img.src =
                "/api/emotes/image/" +
                    encodeURIComponent(EmotePacks.session) +
                    "/" +
                    (item.channel
                        ? item.provider + "-channel-" + item.platform
                        : item.provider) +
                    "/" +
                    item.id;
            img.onerror = () => decorative
                ? img.remove()
                : img.replaceWith(document.createTextNode(code));
            return img;
        };
        // A gift label may include spaces or match a normal chat message.
        // Decorate only the exact gift. Keep its text when the image loads.
        if ((e.platform === "showroom" ||
            e.platform === "acfun" ||
            e.platform === "douyu" ||
            e.platform === "bilibili") &&
            e.kind === "gift" &&
            (e.protocol === "web" ||
                (e.platform === "bilibili" && e.protocol === "official")) &&
            e.roomID &&
            e.icons?.length === 1) {
            const art = giftImages.get(e.platform + "/" + e.icons[0].id);
            if (art &&
                art.roomID === e.roomID &&
                giftMatches(e.platform, art.name, text) &&
                !e.icons[0].offset) {
                fragment.append(image(art, text, true), " ", text);
                return fragment;
            }
        }
        const kickIDs = new Set(e.platform === "kick"
            ? (e.emotes ?? "").split(",").map((s) => /\(([0-9]+)\)$/.exec(s)?.[1])
            : []);
        let last = 0, placed = 0;
        const place = (code, index, inline, imageID) => {
            const item = packs
                .get(code)
                ?.find((v) => v.provider.endsWith("-local")
                ? v.provider === e.platform + "-local"
                : v.provider === "twitch"
                    ? e.platform === "twitch" && v.id === imageID
                    : (!inline || channelOnlySource(v.provider)) &&
                        e.platform === (v.platform || "twitch") &&
                        (!positioned(v.provider) || v.id === imageID) &&
                        ((v.provider !== "kick" && v.provider !== "bilibili") ||
                            (!!v.roomID &&
                                v.roomID === e.roomID &&
                                (v.provider === "kick"
                                    ? kickIDs.has(v.id)
                                    : e.icons?.some((icon) => icon.id === v.id)) &&
                                (e.protocol === "official" || e.protocol === "web"))));
            if (!item)
                return false;
            fragment.append(text.slice(last, index));
            fragment.append(image(item, code));
            last = index + code.length;
            placed++;
            return true;
        };
        const renderRange = (start, end) => {
            if (placed >= 32 || start === end)
                return;
            for (const word of text.slice(start, end).matchAll(/\S+/gu)) {
                const value = word[0];
                if (!place(value, start + word.index, false) &&
                    (value.includes("[") ||
                        (channelOnlySource(e.platform) && value.includes(":"))) &&
                    !value.includes("://")) {
                    const tokens = channelOnlySource(e.platform)
                        ? /\[[^\[\]\s]{1,94}\]|:[A-Za-z0-9_+-]{1,54}:/gu
                        : /\[[^\[\]\s]{1,94}\]/gu;
                    for (const code of value.matchAll(tokens)) {
                        place(code[0], start + word.index + code.index, true);
                        if (placed === 32)
                            break;
                    }
                }
                if (placed === 32)
                    break;
            }
        };
        // Rich text may have two different images with an identical label
        // glued to a word. Match the exact UTF-16 offset in this message.
        let start = 0;
        const twitch = e.platform === "twitch" &&
            (e.protocol === "irc" || e.protocol === "official");
        const scoped = positioned(e.platform) &&
            (e.protocol === "web" ||
                (e.platform === "chzzk" && e.protocol === "official"));
        if ((twitch || scoped) && e.roomID && e.icons) {
            for (const icon of e.icons) {
                const image = positionedImages.get(e.platform + "/" + icon.id), at = icon.offset ?? 0;
                if (!image ||
                    (twitch
                        ? icon.length !== image.name.length
                        : image.roomID !== e.roomID) ||
                    !Number.isInteger(at) ||
                    at < start ||
                    !text.startsWith(image.name, at) ||
                    /:\/\/\S*$/u.test(text.slice(0, at)))
                    continue;
                renderRange(start, at);
                if (placed >= 32)
                    break;
                if (place(image.name, at, true, icon.id))
                    start = at + image.name.length;
            }
        }
        renderRange(start, text.length);
        fragment.append(text.slice(last));
        return fragment;
    }
    EmotePacks.render = render;
    function settings(parent, repaint) {
        const expected = EmotePacks.session;
        const section = group(parent, I18n.t("表情包"));
        section.append(node("p", "help", I18n.t("手动加载后，图片保存在本次运行的内存里。Windows 私有悬浮窗会显示静态表情，允许采集时保留文字。")));
        const source = node("select");
        for (const [key, name] of Object.entries(providers))
            source.add(new Option(name, key));
        source.setAttribute("aria-label", I18n.t("表情包"));
        const target = node("select");
        target.setAttribute("aria-label", I18n.t("适用平台"));
        const scope = node("select");
        source.id = "emote-provider";
        target.id = "emote-platform";
        scope.id = "emote-scope";
        scope.setAttribute("aria-label", I18n.t("表情目录"));
        scope.add(new Option(I18n.t("公共表情包"), "global"));
        scope.add(new Option(I18n.t("频道或指定集合"), "channel"));
        const refBox = node("label", "field"), refLabel = node("span"), reference = node("input");
        reference.id = "emote-reference";
        reference.maxLength = 256;
        reference.autocomplete = "off";
        reference.spellcheck = false;
        refBox.append(refLabel, reference);
        const sync = node("button", "", I18n.t("加载公共表情包")), clear = node("button", "", I18n.t("清除本机表情包"));
        sync.id = "emote-sync";
        const showReference = () => {
            reference.value = "";
            const channel = scope.value === "channel";
            refBox.hidden = !channel || source.value === "twitch";
            sync.textContent = I18n.t(channel ? "加载指定表情" : "加载公共表情包");
            if (refBox.hidden)
                return;
            // Altstream accepts a public channel URL even before connecting.
            reference.readOnly =
                channelOnlySource(source.value) && source.value !== "altstream";
            if (source.value === "bilibili") {
                refLabel.textContent = I18n.t("当前哔哩哔哩房间");
                reference.value = ChatViews.iconRoom("bilibili");
                reference.placeholder = I18n.t("请先接收当前哔哩哔哩房间的表情弹幕或带图礼物");
            }
            else if (source.value === "youtube") {
                refLabel.textContent = I18n.t("当前 YouTube 直播");
                reference.value = ChatViews.iconRoom("youtube");
                reference.placeholder = I18n.t("请先在本场 YouTube 网页聊天中接收自定义表情");
            }
            else if (source.value === "acfun") {
                refLabel.textContent = I18n.t("当前 AcFun 直播间");
                reference.value = statusData?.extraRooms?.acfun || "";
                reference.placeholder = I18n.t("请先接收当前 AcFun 直播间的富文本表情或带图礼物");
            }
            else if (source.value === "douyu") {
                refLabel.textContent = I18n.t("当前斗鱼直播间");
                reference.value = statusData?.extraRooms?.douyu || "";
                reference.placeholder = I18n.t("请先在当前斗鱼直播间收到带图礼物");
            }
            else if (source.value === "showroom") {
                refLabel.textContent = I18n.t("当前 SHOWROOM 房间");
                reference.value = statusData?.extraRooms?.showroom || "";
                reference.placeholder = I18n.t("请先在当前 SHOWROOM 房间收到带图礼物");
            }
            else if (source.value === "chzzk") {
                refLabel.textContent = I18n.t("当前 CHZZK 频道");
                reference.value = statusData?.extraRooms?.chzzk || "";
                reference.placeholder = I18n.t("请先接收当前 CHZZK 频道的原生表情");
            }
            else if (source.value === "kick") {
                refLabel.textContent = I18n.t("当前 Kick 频道");
                reference.value = statusData?.extraRooms?.kick || "";
                reference.placeholder = I18n.t("请先添加对应的 Kick 频道");
            }
            else if (reference.readOnly) {
                refLabel.textContent = I18n.t("当前 Owncast 房间");
                reference.value = statusData?.extraRooms?.owncast || "";
                reference.placeholder = I18n.t("请先添加对应的 Owncast 房间");
            }
            else if (source.value === "altstream") {
                refLabel.textContent = I18n.t("Altstream 公开频道链接或名称");
                reference.placeholder = "https://altstream.online/channel";
            }
            else if (source.value === "7tv") {
                refLabel.textContent = I18n.t("7TV 公开表情集链接或编号");
                reference.placeholder = "https://7tv.app/emote-sets/…";
            }
            else if (target.value === "youtube") {
                refLabel.textContent = I18n.t("YouTube 公开频道 ID");
                reference.placeholder = "UC…";
            }
            else if (source.value === "ffz") {
                refLabel.textContent = I18n.t("FFZ 频道页面或登录名");
                reference.placeholder = "https://www.frankerfacez.com/channel/…";
            }
            else {
                refLabel.textContent = I18n.t("BetterTTV 关联的 Twitch 数字编号");
                reference.placeholder = "12345678";
            }
        };
        const selectProvider = () => {
            const before = target.value;
            const channelOnly = channelOnlySource(source.value);
            if (channelOnly)
                scope.value = "channel";
            scope.disabled = channelOnly;
            target.replaceChildren();
            const ids = applicable(source.value, scope.value === "channel");
            for (const id of ids)
                target.add(new Option(ExtraRooms.name(id), id));
            if (ids.includes(before))
                target.value = before;
            target.disabled = ids.length === 1;
            showReference();
        };
        scope.addEventListener("change", selectProvider);
        target.addEventListener("change", showReference);
        source.addEventListener("change", selectProvider);
        selectProvider();
        const status = node("p", "help");
        status.setAttribute("role", "status");
        const update = (skipped) => {
            status.textContent = count
                ? I18n.f("已缓存 {0} 个表情，{1} 个未载入。", count, skipped)
                : I18n.t("本机表情缓存为空");
        };
        sync.type = clear.type = "button";
        const add = node("button", "", I18n.t("导入本机表情"));
        add.type = "button";
        const run = async (op) => {
            sync.disabled =
                clear.disabled =
                    add.disabled =
                        source.disabled =
                            scope.disabled =
                                target.disabled =
                                    reference.disabled =
                                        true;
            try {
                if (!expected || expected !== EmotePacks.session)
                    throw Error(I18n.t("当前直播方案已更改，请重新打开设置"));
                await op();
            }
            catch (err) {
                status.textContent = err instanceof Error ? err.message : String(err);
            }
            finally {
                sync.disabled =
                    clear.disabled =
                        add.disabled =
                            source.disabled =
                                scope.disabled =
                                    reference.disabled =
                                        false;
                target.disabled = target.options.length === 1;
                scope.disabled = channelOnlySource(source.value);
            }
        };
        sync.onclick = () => void run(async () => {
            const provider = source.value, platform = target.value;
            const channel = scope.value === "channel", shareReference = channel && provider !== "twitch";
            if (provider === "bilibili") {
                reference.value = ChatViews.iconRoom("bilibili");
                if (!reference.value)
                    throw new Error(I18n.t("请先接收当前哔哩哔哩房间的表情弹幕或带图礼物"));
            }
            else if (provider === "youtube") {
                reference.value = ChatViews.iconRoom("youtube");
                if (!reference.value)
                    throw new Error(I18n.t("请先在本场 YouTube 网页聊天中接收自定义表情"));
            }
            const value = shareReference ? reference.value.trim() : "";
            if (provider === "owncast" &&
                (!value || statusData?.extraRooms?.owncast !== value))
                throw new Error(I18n.t("请先添加对应的 Owncast 房间"));
            if (provider === "kick" &&
                (!value || statusData?.extraRooms?.kick !== value))
                throw new Error(I18n.t("请先添加对应的 Kick 频道"));
            if (provider === "acfun" &&
                (!value ||
                    statusData?.extraRooms?.acfun !== value ||
                    (statusData?.extraModes?.acfun || "web") !== "web"))
                throw new Error(I18n.t("请先接收当前 AcFun 直播间的富文本表情或带图礼物"));
            if (provider === "douyu" &&
                (!value ||
                    statusData?.extraRooms?.douyu !== value ||
                    (statusData?.extraModes?.douyu || "web") !== "web"))
                throw new Error(I18n.t("请先在当前斗鱼直播间收到带图礼物"));
            if (provider === "chzzk" &&
                (!value ||
                    statusData?.extraRooms?.chzzk !== value ||
                    !["official", "web"].includes(statusData?.extraModes?.chzzk || "web")))
                throw new Error(I18n.t("请先接收当前 CHZZK 频道的原生表情"));
            if (provider === "showroom" &&
                (!value ||
                    statusData?.extraRooms?.showroom !== value ||
                    (statusData?.extraModes?.showroom || "web") !== "web"))
                throw new Error(I18n.t("请先在当前 SHOWROOM 房间收到带图礼物"));
            if (shareReference && (!value || /[?#%\\\s]/.test(value)))
                throw Error(I18n.t("表情集链接或公开编号不正确"));
            let notice;
            if (provider === "bilibili")
                notice = I18n.f("加载哔哩哔哩房间「{0}」最近出现的表情和礼物图？最多向哔哩哔哩图片服务发送 24 个图片编号，不会发送房间号、弹幕或凭据。", value);
            else if (provider === "youtube")
                notice = I18n.f("加载 YouTube 直播「{0}」的自定义表情？仅在获准时继续。最多向 YouTube 图片服务请求 24 张图片，不发送视频编号、聊天内容或账号凭据。", value);
            else if (provider === "douyu")
                notice = I18n.f("加载斗鱼直播间「{0}」最近收到的礼物图？仅在获准时继续。最多向斗鱼图片服务请求 24 张公开图片，不发送房间号、评论或登录凭据。", value);
            else if (provider === "showroom")
                notice = I18n.f("加载 SHOWROOM 房间「{0}」最近收到的礼物图？仅在获准时继续。最多向 SHOWROOM 图片服务请求 24 张公开图片，不发送房间号、评论或登录凭据。", value);
            else if (provider === "chzzk")
                notice = I18n.f("加载 CHZZK 频道「{0}」最近出现的表情？仅在获准时继续。最多向 Naver 图片服务请求 24 张图片，订阅表情的路径包含频道编号。不会发送聊天或登录凭据。", value);
            else if (provider === "acfun")
                notice = I18n.f("加载 AcFun 直播间「{0}」最近的富文本表情和礼物图？仅在获准时继续。合计最多请求 24 张公开图片，不发送房间号、弹幕或登录凭据。", value);
            else if (provider === "kick")
                notice = I18n.f("从 Kick 加载频道「{0}」最近出现的原生表情？最多向 Kick 图片服务发送 24 个表情编号，不会发送频道名、评论或凭据。", value);
            else if (shareReference)
                notice = I18n.f("允许向 {0} 查询「{1}」，仅用于 {2} 的本机显示？只填写你有权提供的公开资料。不会发送聊天或登录凭据。", providers[provider], value, ExtraRooms.name(platform));
            else
                notice = channel
                    ? I18n.t("使用当前 Twitch 授权核对本人频道并加载频道表情？")
                    : I18n.f("为 {1} 加载 {0} 公共表情包？有缓存时会复用本机图片。", providers[provider], ExtraRooms.name(platform));
            if (!confirm(notice) || expected !== EmotePacks.session)
                return;
            status.textContent = I18n.t("正在加载表情，请稍候…");
            const pack = await http("/api/emotes/sync", "POST", {
                provider,
                platform,
                channel,
                reference: value,
                shareReference,
                confirm: true,
            });
            if (EmotePacks.session !== expected)
                return;
            await init(repaint);
            if (!reference.readOnly)
                reference.value = "";
            update(pack.skipped);
        });
        clear.onclick = () => void run(async () => {
            await http("/api/emotes/clear", "POST", {});
            if (EmotePacks.session !== expected)
                return;
            await init(repaint);
            update(0);
        });
        update(0);
        const actions = node("div", "setting-actions");
        const choice = node("div", "setting-actions");
        choice.append(source, scope, target);
        actions.append(sync, clear);
        const local = node("details", "cv-advanced");
        local.append(node("summary", "", I18n.t("导入本机表情")));
        const destination = node("select");
        for (const id of [...platforms, ...ExtraRooms.availableIDs()])
            destination.add(new Option(ExtraRooms.name(id), id));
        const code = node("input");
        code.maxLength = 96;
        const file = node("input");
        file.type = "file";
        file.accept = "image/png,image/jpeg,image/gif,image/webp";
        for (const [control, title] of [
            [destination, I18n.t("平台")],
            [code, I18n.t("原始表情代码")],
            [file, I18n.t("本机图片（最多 64 KiB）")],
        ]) {
            const label = node("label", "field", title);
            label.append(control);
            local.append(label);
        }
        add.onclick = () => void run(async () => {
            const f = file.files?.[0], name = code.value.trim();
            if (!f || !name || f.size > 64 * 1024)
                throw Error(I18n.t("本机表情须使用有效代码和 64 KiB 以内的位图"));
            const bytes = new Uint8Array(await f.arrayBuffer());
            if (EmotePacks.session !== expected)
                return;
            let data = "";
            for (const b of bytes)
                data += String.fromCharCode(b);
            await http("/api/emotes/import", "POST", {
                platform: destination.value,
                name,
                data: btoa(data),
            });
            if (EmotePacks.session !== expected)
                return;
            await init(repaint);
            file.value = "";
            code.value = "";
            update(0);
        });
        local.append(add);
        section.append(choice, refBox, actions, status, local);
    }
    EmotePacks.settings = settings;
})(EmotePacks || (EmotePacks = {}));
