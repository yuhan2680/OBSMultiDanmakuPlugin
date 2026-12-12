"use strict";
var KickOutput;
(function (KickOutput) {
    const t = ExtraRooms.text;
    const panels = new Map();
    let destination;
    function controls(room, compact) {
        const box = node("div", "tc-control" + (compact ? " tc-output" : ""));
        box.dataset.kickRoom = room;
        const header = node("div", "tc-head");
        header.append(node("strong", "", "Kick · RTMPS"), node("span", "tc-room", room));
        const inputs = node("div", "kick-credentials");
        const callback = node("code", "tc-redirect", "http://localhost:" + (location.port || "80") + "/oauth/kick");
        const guide = node("a", "", t("接入说明", "Setup guide", "接入說明"));
        guide.href =
            "https://github.com/yuhan2680/OBSMultiDanmakuPlugin/blob/main/docs/kick-ingest.md";
        guide.target = "_blank";
        guide.rel = "noreferrer noopener";
        const help = node("p", "help", t("仅主播取码时需要。请使用自己的 Kick 应用，登记下方回调地址。应用密钥和令牌不保存。取码不会自动开播。", "For creators only. Register this callback with your own Kick app. Your client secret and tokens are not saved. Getting the key leaves the output off.", "只有實況主取碼時需要。請使用自己的 Kick 應用程式，登記下方回呼網址。應用程式密鑰和權杖不會儲存。取碼不會自動開播。"));
        help.append(" ", guide);
        inputs.append(help, callback);
        function field(title, secret = false) {
            const label = node("label", "field", title);
            const input = node("input");
            input.type = secret ? "password" : "text";
            input.autocomplete = "off";
            input.autocapitalize = "none";
            input.spellcheck = false;
            input.maxLength = secret ? 2048 : 300;
            label.append(input);
            inputs.append(label);
            return input;
        }
        const client = field("Client ID"), secret = field("Client Secret", true);
        const status = node("p", "tc-result");
        status.setAttribute("role", "status");
        const buttons = node("div", "tc-buttons");
        box.append(header);
        if (!compact)
            box.append(inputs);
        box.append(status, buttons);
        let busy = false, current;
        async function run(action) {
            if (busy || !box.isConnected || statusData.extraRooms?.kick !== room)
                return;
            const revision = current?.revision || "";
            const body = { action, room, revision, client: "", secret: "" };
            if (action === "authorize") {
                body.client = client.value.trim();
                body.secret = secret.value.trim();
                if (!body.client || !body.secret) {
                    (body.client ? secret : client).focus();
                    throw Error(I18n.t("请先填写有效的 Kick Client ID 和 Client Secret。"));
                }
                secret.value = "";
            }
            if (action === "start" &&
                !confirm(t("启用 Kick 转推？如果 OBS 正在推流，可能立即开播。请核对频道和可见范围。", "Enable the Kick output? An active OBS feed may go live immediately. Check the channel and visibility.", "啟用 Kick 轉推？若 OBS 正在推流，可能立即開播。請核對頻道和可見範圍。") +
                    "\n" +
                    room))
                return;
            if (action === "forget" &&
                current?.ready &&
                !confirm(t("清除本机的 Kick 推流信息并停止该路转推？聊天连接将保留。", "Remove the temporary Kick key and stop this output? Chat will remain connected.", "清除本機的 Kick 串流資訊並停止這一路轉推？聊天連線將保留。")))
                return;
            busy = true;
            buttons.setAttribute("aria-busy", "true");
            try {
                await http("/api/rooms/kick", "POST", body);
                await refresh();
            }
            finally {
                body.secret = "";
                busy = false;
                buttons.removeAttribute("aria-busy");
            }
        }
        const add = (title, action) => {
            const b = button(title, () => run(action));
            b.hidden = true;
            b.dataset.kick = action;
            buttons.append(b);
            return b;
        };
        const auth = add(t("授权并获取推流码", "Authorize and fetch key", "授權並取得串流金鑰"), "authorize");
        const start = add(t("启用转推", "Enable output", "啟用轉推"), "start");
        const stop = add(t("停用转推", "Disable output", "停用轉推"), "stop");
        const forget = add("", "forget");
        panels.set(box, (s) => {
            current = s.kickOutput?.room === room ? s.kickOutput : undefined;
            const enabled = !!current?.enabled;
            const ready = !!current?.ready;
            const pending = !!current?.authorizing;
            inputs.hidden = auth.hidden = compact || pending || ready;
            if (inputs.hidden)
                secret.value = "";
            start.hidden = !ready || enabled;
            stop.hidden = !enabled;
            forget.hidden = compact || !(ready || pending);
            forget.textContent = pending
                ? t("取消授权", "Cancel sign-in", "取消授權")
                : t("清除推流信息", "Forget stream key", "清除串流資訊");
            const output = s.outputs.kick;
            const description = current?.error
                ? I18n.t(current.error)
                : pending
                    ? I18n.t("正在授权")
                    : enabled
                        ? [
                            labelState(output?.state || "WAITING_FOR_INPUT"),
                            bitrate(output?.bitrate),
                            I18n.t(output?.error || ""),
                        ]
                            .filter(Boolean)
                            .join(" · ")
                        : ready
                            ? t("推流码已就绪 · 本次运行有效 · 尚未启用", "Session key ready · Output off", "串流金鑰已就緒 · 本次執行有效 · 尚未啟用")
                            : "";
            status.dataset.error = String(!!current?.error);
            status.hidden = !description;
            if (status.textContent !== description)
                status.textContent = description;
        });
        return box;
    }
    function panel(room) {
        const detail = node("details", "source-method kick-creator");
        detail.append(node("summary", "", t("Kick 主播取码", "Kick stream key", "Kick 實況主取碼")), controls(room, false));
        return detail;
    }
    KickOutput.panel = panel;
    function update(s) {
        const room = s.extraRooms?.kick;
        if (destination &&
            (!room ||
                !s.kickOutput?.ready ||
                s.kickOutput.room !== room ||
                destination.dataset.kickRoom !== room)) {
            destination.remove();
            destination = undefined;
        }
        if (!destination &&
            room &&
            s.kickOutput?.room === room &&
            s.kickOutput?.ready) {
            const list = document.querySelector(".custom-destinations");
            if (list) {
                destination = controls(room, true);
                list.before(destination);
            }
        }
        for (const [element, sync] of panels) {
            if (element.isConnected)
                sync(s);
            else
                panels.delete(element);
        }
    }
    KickOutput.update = update;
})(KickOutput || (KickOutput = {}));
