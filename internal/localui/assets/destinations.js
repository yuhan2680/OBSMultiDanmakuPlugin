"use strict";
var Destinations;
(function (Destinations) {
    let targets = [], latest = {};
    let listing, charts, panel, alerts;
    let editor, section, audio;
    const history = new Map();
    function bindPaste(id, url, key) {
        url.addEventListener("paste", async (event) => {
            const raw = event.clipboardData?.getData("text").trim();
            if (!raw || !/^rtmps?:\/\//i.test(raw))
                return;
            event.preventDefault();
            url.value = raw;
            const previous = key.value;
            try {
                const data = await http("/api/destinations/split", "POST", { id, url: raw });
                if (!url.isConnected || url.value !== raw || key.value !== previous)
                    return;
                url.value = data.base;
                if (data.key)
                    key.value = data.key;
            }
            catch (err) {
                problem(err);
            }
        });
    }
    Destinations.bindPaste = bindPaste;
    function textbox(root, title, password = false) {
        const wrap = node("label", "field", title), input = node("input");
        input.type = password ? "password" : "text";
        input.autocomplete = password ? "new-password" : "off";
        input.maxLength = password ? 8192 : 100;
        wrap.append(input);
        root.append(wrap);
        return input;
    }
    function choice(root, title, checked = false) {
        const wrap = node("label", "check"), input = node("input");
        input.type = "checkbox";
        input.checked = checked;
        wrap.append(input, document.createTextNode(title));
        root.append(wrap);
        return input;
    }
    function addPlatform(label) {
        showWorkspace("destinations");
        edit(undefined, label);
    }
    Destinations.addPlatform = addPlatform;
    // The form keeps its original target even as other windows refresh
    // the list. An unrelated edit can advance the configuration revision
    // without changing this target or either of its secret generations.
    function checkTarget(profile, t) {
        if (profile !== cfg.profileID)
            throw new Error(I18n.t("当前直播方案已更改，请重新打开设置"));
        if (t &&
            JSON.stringify(cfg.destinations?.find((next) => next.id === t.id)) !==
                JSON.stringify(t))
            throw new Error(I18n.t("推流目标已更改，请关闭并重新打开目标设置。"));
    }
    function edit(t, preset = "") {
        const profile = cfg.profileID;
        checkTarget(profile, t);
        const form = node("form", "custom-form"), title = node("h2", "", "" + (t ? I18n.t("编辑推流目标") : I18n.t("添加推流目标")));
        const name = textbox(form, I18n.t("目标名称"));
        name.value = t?.label ?? preset;
        name.required = true;
        const url = textbox(form, I18n.t("公网 RTMP(S) 地址或完整推流 URL"), true), key = textbox(form, I18n.t("推流密钥"), true);
        url.placeholder = t?.hasURL ? I18n.t("已保存 · 留空保留原值") : "rtmps://…";
        key.placeholder = t?.hasKey
            ? I18n.t("已保存 · 留空保留原值")
            : I18n.t("单独填写或从完整 URL 提取");
        bindPaste(t?.id ?? "generic", url, key);
        const enable = choice(form, I18n.t("启用此目标"), t?.enabled), temporary = choice(form, I18n.t("新凭据仅用于本次运行"));
        if (statusData?.liveCheck) {
            temporary.checked = true;
            temporary.disabled = true;
        }
        const message = node("p", "error");
        message.setAttribute("role", "alert");
        const save = node("button", "save", I18n.t("保存"));
        save.type = "submit";
        const close = node("button", "", I18n.t("取消"));
        close.type = "button";
        close.onclick = () => editor.close();
        const bar = node("div", "setting-actions");
        bar.append(save, close);
        form.append(message, bar);
        form.onsubmit = async (event) => {
            event.preventDefault();
            if (save.disabled || !editor.open || !editor.contains(form))
                return;
            save.disabled = true;
            try {
                checkTarget(profile, t);
                await http("/api/destinations/save", "POST", {
                    id: t?.id ?? "",
                    label: name.value.trim(),
                    url: url.value,
                    key: key.value,
                    enabled: enable.checked,
                    sessionOnly: temporary.checked,
                });
                if (editor.contains(form))
                    editor.close();
                await refresh();
            }
            catch (err) {
                message.textContent =
                    err instanceof Error ? err.message : I18n.t("保存失败");
            }
            finally {
                save.disabled = false;
            }
        };
        editor.replaceChildren(title, form);
        editor.showModal();
    }
    function enumerate() {
        listing.replaceChildren();
        const profile = cfg.profileID;
        for (const t of targets) {
            const row = node("div", "custom-row"), title = node("strong", "", t.label);
            const state = node("span", "");
            state.dataset.customState = t.id;
            row.append(title, state, button(t.enabled ? I18n.t("停用") : I18n.t("启用"), async () => {
                checkTarget(profile, t);
                await http("/api/destinations/save", "POST", {
                    id: t.id,
                    label: t.label,
                    enabled: !t.enabled,
                });
                await refresh();
            }), button(I18n.t("设置"), async () => edit(t)), button(I18n.t("删除"), async () => {
                if (!confirm(I18n.t("删除此推流目标及其凭据？")))
                    return;
                checkTarget(profile, t);
                await http("/api/destinations/" + t.id, "DELETE", {});
                await refresh();
            }));
            listing.append(row);
        }
    }
    function addChart(id, label) {
        const article = node("article", "health-card"), legend = node("h4", "", label);
        const canvas = node("canvas", "bitrate-chart");
        canvas.width = 420;
        canvas.height = 48;
        const detail = node("p", "help");
        article.append(legend, canvas, detail);
        if (id !== "twitcasting" &&
            id !== "kick" &&
            id !== "chzzk" &&
            id !== "vklive" &&
            id !== "cime")
            article.append(button(I18n.t("检查接入点"), async () => {
                let r;
                try {
                    r = await http("/api/destinations/" + id + "/probe", "POST", {});
                }
                catch (err) {
                    if (!article.isConnected)
                        return;
                    throw err;
                }
                if (!article.isConnected)
                    return;
                notify((legend.textContent || label) +
                    " · " +
                    (r.tls ? "RTMPS" : "RTMP") +
                    I18n.t(" 握手成功，耗时 ") +
                    r.elapsedMs +
                    " ms。", true);
            }));
        charts.append(article);
        const c = { canvas, legend, detail, samples: [], stamp: 0, alerted: 0 };
        history.set(id, c);
        return c;
    }
    function syncCharts() {
        const list = [
            ...platforms.map((id) => ({ id, label: names[id] })),
            ...targets,
            ...(statusData?.twitcasting?.ready
                ? [{ id: "twitcasting", label: "TwitCasting" }]
                : []),
            ...(statusData?.cime?.ready ? [{ id: "cime", label: "CiMe" }] : []),
            ...(statusData?.vklive?.ready
                ? [{ id: "vklive", label: "VK Video Live" }]
                : []),
            ...(statusData?.chzzk?.ready ? [{ id: "chzzk", label: "CHZZK" }] : []),
            ...(statusData?.kickOutput?.ready ? [{ id: "kick", label: "Kick" }] : []),
        ];
        for (const [id, c] of history) {
            if (!list.some((t) => t.id === id)) {
                c.canvas.parentElement?.remove();
                history.delete(id);
            }
        }
        for (const t of list) {
            const c = history.get(t.id) ?? addChart(t.id, t.label);
            c.legend.textContent = t.label;
            c.canvas.setAttribute("aria-label", t.label + I18n.t("最近输出码率"));
        }
    }
    function syncList() {
        const incoming = cfg.destinations ?? [];
        if (JSON.stringify(targets) === JSON.stringify(incoming))
            return;
        // A changed endpoint has a different bitrate history. Retire its
        // chart, including any outstanding probe that targeted the old URL.
        for (const next of incoming) {
            const old = targets.find((t) => t.id === next.id);
            if (old && old.secretRevision !== next.secretRevision) {
                history.get(next.id)?.canvas.parentElement?.remove();
                history.delete(next.id);
            }
        }
        targets = incoming;
        enumerate();
        syncCharts();
    }
    function trace(chart) {
        const c = chart.canvas.getContext("2d");
        if (!c)
            return;
        const w = chart.canvas.width, h = chart.canvas.height, peak = Math.max(1, ...chart.samples);
        c.clearRect(0, 0, w, h);
        c.beginPath();
        c.lineWidth = 2;
        c.strokeStyle = "#33998d";
        for (let i = 0; i < chart.samples.length; i++) {
            const x = ((120 - chart.samples.length + i) * w) / 119, y = h - 2 - ((h - 4) * chart.samples[i]) / peak;
            if (i === 0)
                c.moveTo(x, y);
            else
                c.lineTo(x, y);
        }
        c.stroke();
        chart.canvas.title = I18n.t("近两分钟峰值 ") + bitrate(peak);
    }
    function alertOperator(label) {
        notify(label + I18n.t(" 推流中断或队列积压，请检查输出状态。"));
        if ("Notification" in window && Notification.permission === "granted") {
            try {
                new Notification(label + I18n.t(" 推流告警"), {
                    body: I18n.t("请在本机直播台查看连接与队列状态。"),
                    tag: "multistream-" + label,
                });
            }
            catch {
                /* Browser may suppress desktop notifications. */
            }
        }
        if (audio?.state === "running") {
            const tone = audio.createOscillator(), gain = audio.createGain();
            gain.gain.value = 0.08;
            tone.frequency.value = 660;
            tone.connect(gain);
            gain.connect(audio.destination);
            tone.start();
            tone.stop(audio.currentTime + 0.12);
        }
    }
    function status(outputs) {
        latest = outputs;
        if (!listing)
            return;
        syncList();
        if (!!statusData?.twitcasting?.ready !== history.has("twitcasting") ||
            !!statusData?.cime?.ready !== history.has("cime") ||
            !!statusData?.vklive?.ready !== history.has("vklive") ||
            !!statusData?.chzzk?.ready !== history.has("chzzk") ||
            !!statusData?.kickOutput?.ready !== history.has("kick"))
            syncCharts();
        for (const badge of listing.querySelectorAll("[data-custom-state]")) {
            const s = outputs[badge.dataset.customState];
            badge.textContent = [
                stateLabels[s?.state ?? "DISABLED"] ?? s?.state,
                bitrate(s?.bitrate),
                s?.plainRTMP ? I18n.t("明文 RTMP") : "",
                I18n.t(s?.error ?? ""),
            ]
                .filter(Boolean)
                .join(" · ");
        }
        const now = Date.now(), sec = Math.floor(now / 1000);
        for (const [id, c] of history) {
            const s = outputs[id];
            if (!s)
                continue;
            if (c.stamp !== sec) {
                c.stamp = sec;
                c.samples.push(s.bitrate ?? 0);
                if (c.samples.length > 120)
                    c.samples.shift();
                if (panel.open)
                    trace(c);
            }
            const last = s.lastRetries?.length;
            c.detail.textContent =
                bitrate(s.bitrate) +
                    I18n.t(" · 队列 ") +
                    bytes(s.queueBytes ?? 0) +
                    I18n.t(" · 积压重置 ") +
                    (s.queueResets ?? 0) +
                    I18n.t(" 次 · 写出 P95 ≤ ") +
                    (s.latencyP95Ms ?? 0) +
                    " ms" +
                    (last
                        ? I18n.t(" · 近期重试 ") +
                            s
                                .lastRetries.map((v) => new Date(v).toLocaleTimeString())
                                .join("、")
                        : "");
            if (alerts.checked && c.last && now - c.alerted > 30000) {
                const disconnected = s.state !== c.last.state &&
                    (s.state === "RETRY_WAIT" || s.state === "ACTION_REQUIRED");
                if (disconnected || (s.queueResets ?? 0) > (c.last.queueResets ?? 0)) {
                    alertOperator(c.legend.textContent ?? id);
                    c.alerted = now;
                }
            }
            c.last = s;
        }
    }
    Destinations.status = status;
    function enabledCount() {
        return cfg.destinations?.filter((t) => t.enabled).length ?? 0;
    }
    Destinations.enabledCount = enabledCount;
    function init() {
        section = document.querySelector(".destinations");
        if (!section || listing)
            return;
        listing = node("div", "custom-destinations");
        const add = button(I18n.t("添加自定义目标"), async () => edit());
        panel = node("details", "media-health");
        panel.append(node("summary", "", I18n.t("推流健康与接入点检查")));
        alerts = choice(panel, I18n.t("推流异常时播放提示音并使用已授权的桌面通知"));
        alerts.onchange = async () => {
            if (!alerts.checked)
                return;
            try {
                audio ?? (audio = new AudioContext());
                await audio.resume();
            }
            catch {
                /* Text alerts remain available. */
            }
            if ("Notification" in window && Notification.permission === "default") {
                try {
                    await Notification.requestPermission();
                }
                catch {
                    /* OS notifications optional. */
                }
            }
        };
        charts = node("div", "health-grid");
        panel.append(charts);
        panel.ontoggle = () => {
            if (panel.open)
                for (const c of history.values())
                    trace(c);
        };
        editor = node("dialog", "destination-editor");
        editor.setAttribute("aria-label", I18n.t("推流目标设置"));
        editor.onclose = () => {
            if (!editor.open)
                editor.replaceChildren();
        };
        section.append(listing, add, panel, editor);
        syncCharts();
        status(latest);
    }
    Destinations.init = init;
})(Destinations || (Destinations = {}));
