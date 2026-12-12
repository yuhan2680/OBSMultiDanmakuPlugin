"use strict";
var EmotePacks;
(function (EmotePacks) {
    const providers = {
        twitch: "Twitch",
        "7tv": "7TV",
        bttv: "BetterTTV",
        ffz: "FrankerFaceZ",
    };
    const packs = new Map();
    const destinations = {
        twitch: ["twitch"],
        "7tv": ["twitch", "kick", "youtube"],
        bttv: ["twitch", "youtube"],
        ffz: ["twitch"],
    };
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
        count = 0;
        for (const item of items) {
            if (!(Object.prototype.hasOwnProperty.call(providers, item.provider)
                ? destinations[item.provider].includes(item.platform || "twitch")
                : /^[a-z][a-z0-9]{0,31}-local$/.test(item.provider)) ||
                !/^[A-Za-z0-9_-]{1,96}$/.test(item.id) ||
                !item.name ||
                /\s/.test(item.name))
                continue;
            const entries = packs.get(item.name) || [];
            entries.push(item);
            packs.set(item.name, entries);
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
    function render(e) {
        const text = e.text || "";
        if (!count)
            return document.createTextNode(text);
        const fragment = document.createDocumentFragment();
        // Source metadata distinguishes native Twitch emotes from identical
        // third-party codes. Only self-delimiting local codes can occur inline.
        const native = new Set((e.emotes ?? "").split(/[,/]/).map((s) => {
            const match = /\(([A-Za-z0-9_-]+)\)$/.exec(s.trim()) ??
                /^([A-Za-z0-9_-]+):/.exec(s.trim());
            return match?.[1];
        }));
        let last = 0, placed = 0;
        const place = (code, index, inline) => {
            const item = packs
                .get(code)
                ?.find((v) => v.provider.endsWith("-local")
                ? v.provider === e.platform + "-local"
                : !inline &&
                    e.platform === (v.platform || "twitch") &&
                    (v.provider !== "twitch" || native.has(v.id)));
            if (!item)
                return false;
            fragment.append(text.slice(last, index));
            const img = document.createElement("img");
            img.alt = code;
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
                    item.provider +
                    "/" +
                    item.id;
            img.onerror = () => img.replaceWith(document.createTextNode(code));
            fragment.append(img);
            last = index + code.length;
            placed++;
            return true;
        };
        for (const word of text.matchAll(/\S+/gu)) {
            const value = word[0];
            if (!place(value, word.index, false) &&
                value.includes("[") &&
                !value.includes("://")) {
                for (const code of value.matchAll(/\[[^\[\]\s]{1,94}\]/gu)) {
                    place(code[0], word.index + code.index, true);
                    if (placed === 32)
                        break;
                }
            }
            if (placed === 32)
                break;
        }
        fragment.append(text.slice(last));
        return fragment;
    }
    EmotePacks.render = render;
    function settings(parent, repaint) {
        const expected = EmotePacks.session;
        const section = group(parent, I18n.t("表情包"));
        section.append(node("p", "help", I18n.t("只在手动加载时连接所选服务，图片保存在本次运行内存中。")));
        const source = node("select");
        for (const [key, name] of Object.entries(providers))
            source.add(new Option(name, key));
        source.setAttribute("aria-label", I18n.t("表情包"));
        const target = node("select");
        target.setAttribute("aria-label", I18n.t("适用平台"));
        const selectProvider = () => {
            const before = target.value;
            target.replaceChildren();
            const ids = destinations[source.value];
            for (const id of ids)
                target.add(new Option(ExtraRooms.name(id), id));
            if (ids.includes(before))
                target.value = before;
            target.disabled = ids.length === 1;
        };
        source.addEventListener("change", selectProvider);
        selectProvider();
        const status = node("p", "help");
        status.setAttribute("role", "status");
        const update = (skipped) => {
            status.textContent = count
                ? I18n.f("已缓存 {0} 个表情，{1} 个未载入。", count, skipped)
                : I18n.t("本机表情缓存为空");
        };
        const sync = node("button", "", I18n.t("加载公共表情包")), clear = node("button", "", I18n.t("清除本机表情包"));
        sync.type = clear.type = "button";
        const add = node("button", "", I18n.t("导入本机表情"));
        add.type = "button";
        const run = async (op) => {
            sync.disabled = clear.disabled = add.disabled = true;
            try {
                if (!expected || expected !== EmotePacks.session)
                    throw Error(I18n.t("当前直播方案已更改，请重新打开设置"));
                await op();
            }
            catch (err) {
                status.textContent = err instanceof Error ? err.message : String(err);
            }
            finally {
                sync.disabled = clear.disabled = add.disabled = false;
            }
        };
        sync.onclick = () => void run(async () => {
            const provider = source.value, platform = target.value;
            if (!confirm(I18n.f("为 {1} 加载 {0} 公共表情包？有缓存时会复用本机图片。", providers[provider], ExtraRooms.name(platform))))
                return;
            const pack = await http("/api/emotes/sync", "POST", { provider, platform, confirm: true });
            if (EmotePacks.session !== expected)
                return;
            await init(repaint);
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
        actions.append(source, target, sync, clear);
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
        section.append(actions, local, status);
    }
    EmotePacks.settings = settings;
})(EmotePacks || (EmotePacks = {}));
