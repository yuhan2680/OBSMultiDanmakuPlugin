namespace BiliLive {
  export type Status = {
    revision: string;
    stage: string;
    area?: number;
    account?: string;
    enabled: boolean;
    detail?: string;
  };
  const hints: Record<string, string> = {
    connecting: "正在连接合作服务器…",
    authorizing: "请在系统浏览器中确认哔哩哔哩账号。",
    scanning: "用哔哩哔哩手机客户端扫码确认本场，切勿分享二维码。",
    ready: "扫码成功。请核对账号和分区，确认后平台会立即开播。",
    starting: "正在向平台申请开播，请勿重复操作。",
    live: "本场推流码仅在内存中保留。停止转推不会下播，结束本场或退出程序会请求下播。",
    stopping: "正在结束本场…",
    failed: "授权未完成",
    unknown: "请检查直播中心",
    unreachable: "请检查直播中心",
  };
  function current() {
    const v = statusData?.biliLive;
    return v?.revision ? v : undefined;
  }
  export function caption(v?: Status) {
    return v?.stage === "live" && !v.detail
      ? "合作开播 · 本场推流码已就绪"
      : "合作开播 · 请打开设置查看";
  }
  async function command(v: Status, action: string, confirm = false) {
    if (current()?.revision !== v.revision)
      throw new Error(I18n.t("本场直播状态已更改，请查看最新状态后重试"));
    await http("/api/bili-live", "POST", {
      action,
      revision: v.revision,
      confirm,
    });
    await refresh();
  }
  export async function toggle(v: Status) {
    if (
      !v.enabled &&
      !window.confirm(
        I18n.f("启用本场哔哩哔哩输出？OBS 画面和声音将转发至 {0}。", v.account),
      )
    )
      return;
    await command(v, v.enabled ? "pause" : "enable");
  }
  export function mount(root: HTMLElement) {
    const details = node("details", "partner-panel");
    details.id = "partner-panel";
    details.append(node("summary", "", I18n.t("合作应用开播")));
    const formPanel = idNode("div", "partner-form", "partner-section");
    formPanel.append(
      node(
        "p",
        "help",
        I18n.t(
          "仅适用于获得专项批准的合作应用。请使用自己的服务器，普通主播可直接粘贴上方推流地址。",
        ),
      ),
    );
    const host = field(
      formPanel,
      "partnerHost",
      I18n.t("合作服务器"),
      "",
      "",
      "text",
    );
    host.autocomplete = "off";
    host.placeholder = "https://live.example.com";
    host.maxLength = 300;
    const pair = field(
      formPanel,
      "partnerPair",
      I18n.t("服务器配对密钥"),
      "",
      I18n.t("只用于本次配对，请勿填写 B 站应用密钥。"),
      "password",
    );
    pair.maxLength = 64;
    const approve = checkbox(
      formPanel,
      "partnerApproved",
      I18n.t("我已取得本应用的专项开播许可，并信任此服务器。"),
      false,
    );
    formPanel.append(
      button(
        I18n.t("在浏览器授权"),
        async () => {
          if (!approve.checked || !pair.value.trim())
            throw new Error(I18n.t("请确认应用已获批，并填写服务器配对密钥"));
          const payload = {
            action: "begin",
            origin: host.value.trim(),
            pairKey: pair.value.trim(),
            confirm: true,
          };
          pair.value = "";
          await http("/api/bili-live", "POST", payload);
          approve.checked = false;
          await refresh();
        },
        "partner-begin",
      ),
    );
    const session = idNode("div", "partner-session", "partner-section");
    session.hidden = true;
    details.append(formPanel, session);
    root.append(details);
    update(current());
  }

  export function update(v?: Status) {
    const panel = el<HTMLDetailsElement>("partner-panel");
    if (!panel) return;
    const session = el("partner-session");
    const active = !!v?.revision;
    for (const name of ["enabled", "ingestURL", "streamKey"]) {
      const f = input(name);
      f.disabled = active;
    }
    if (active) input("enabled").checked = false;
    el("partner-form").hidden = active;
    session.hidden = !active;
    const signature = JSON.stringify(v);
    if (panel.dataset.state === signature) return;
    panel.dataset.state = signature;
    session.replaceChildren();
    if (!active || !v) return;
    panel.open = true;
    if (v.account)
      session.append(
        node(
          "b",
          "partner-account",
          I18n.f("{0} · 分区 {1}", v.account, v.area),
        ),
      );
    const hint = node("p", "help", I18n.t(hints[v.stage] || ""));
    hint.setAttribute("role", "status");
    session.append(hint);
    if (v.detail) session.append(node("p", "dest-warning", I18n.t(v.detail)));
    if (v.stage === "scanning") {
      const qr = node("img", "partner-qr");
      qr.alt = I18n.t("本场开播二维码");
      qr.src = "/api/bili-live/qr?revision=" + encodeURIComponent(v.revision);
      session.append(qr);
    }
    if (v.stage === "ready" && !v.detail) {
      const start = button(
        I18n.t("确认开播并取得推流码"),
        async () => {
          if (
            window.confirm(
              I18n.f(
                "立即在账号 {0}、分区 {1} 开播？取得推流码后仍需单独启用输出。",
                v.account,
                v.area,
              ),
            )
          )
            await command(v, "start", true);
        },
        "partner-start",
      );
      start.className = "save";
      session.append(start);
    }
    if (v.stage === "live" && (v.enabled || !v.detail)) {
      session.append(
        button(
          I18n.t(v.enabled ? "暂停本场输出" : "启用本场输出"),
          () => toggle(v),
          "partner-enable",
        ),
      );
    }
    if (!["starting", "stopping", "unknown"].includes(v.stage)) {
      const on = ["live", "unreachable"].includes(v.stage);
      session.append(
        button(
          I18n.t(on ? "结束本场并下播" : "取消本场授权"),
          async () => {
            if (
              !on ||
              window.confirm(I18n.t("停止本机哔哩哔哩输出并请求平台下播？"))
            )
              await command(v, "end", true);
          },
          "partner-end",
        ),
      );
    }
    if (["unreachable", "unknown"].includes(v.stage)) {
      session.append(
        button(
          I18n.t("移除本场记录"),
          async () => {
            if (
              window.confirm(
                I18n.t("请先在直播中心确认已下播。仅移除合作记录，继续？"),
              )
            )
              await command(v, "forget", true);
          },
          "partner-forget",
        ),
      );
    }
  }
}
