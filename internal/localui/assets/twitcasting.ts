namespace TwitCasting {
  export type State = {
    revision?: string;
    expires?: number;
    ready: boolean;
    enabled: boolean;
    plain: boolean;
  };
  const t = ExtraRooms.text;
  type Operation = "authorize" | "fetch" | "start" | "stop" | "forget";
  let destination: HTMLElement | undefined;
  const panels = new Map<HTMLElement, (s: Status) => void>();
  function room(s: Status) {
    return s.extraModes?.twitcasting === "official"
      ? s.extraRooms?.twitcasting
      : undefined;
  }
  function creatorControls(channel: string, compact: boolean) {
    const box = node("div", "tc-control" + (compact ? " tc-output" : ""));
    const title = node(
      "strong",
      "",
      t("TwitCasting 主播工具", "TwitCasting creator", "TwitCasting 主播工具"),
    );
    const help = node(
      "p",
      "help",
      t(
        "评论可直接连接。仅主播本人的礼物需要浏览器授权。取流还需 Broadcast 权限。授权与推流信息只在本次运行有效。",
        "Connect directly for comments. Only the channel owner can authorize gifts. Fetching a stream key also requires Broadcast access. The grant and ingest details last for this session.",
        "留言可直接連線。只有主播本人的禮物需要瀏覽器授權。取流另需 Broadcast 權限。授權與推流資訊僅在本次執行有效。",
      ),
    );
    const redirect = node(
      "code",
      "tc-redirect",
      "http://127.0.0.1:" + (location.port || "80") + "/oauth/twitcasting",
    );
    const status = node("p", "tc-result");
    const actions = node("div", "tc-buttons");
    const target = node("span", "tc-room", channel);
    const header = node("div", "tc-head");
    header.append(title, target);
    box.append(header);
    if (!compact)
      box.append(
        help,
        node(
          "span",
          "help",
          t(
            "登记应用回调地址",
            "Register this callback URL",
            "登記應用程式回呼網址",
          ),
        ),
        redirect,
      );
    box.append(status, actions);
    let state: State | undefined;
    let busy = false;
    async function run(action: Operation) {
      if (busy || !box.isConnected || room(statusData) !== channel) return;
      const current = state;
      if (action === "authorize") {
        const panel = box.closest(".extra-card");
        if (
          panel &&
          [
            ...panel.querySelectorAll<HTMLInputElement>(
              '.source-inputs input:not([type="checkbox"])',
            ),
          ].some((i) => i.value)
        ) {
          throw Error(
            t(
              "请先应用上方的接口设置。",
              "Apply the API settings above first.",
              "請先套用上方的介面設定。",
            ),
          );
        }
        if (
          !confirm(
            t(
              "打开浏览器授权当前频道并重连评论和礼物？只在本机临时保留令牌。",
              "Authorize this channel in your browser and reconnect for comments and gifts? The token stays in memory.",
              "開啟瀏覽器授權目前頻道，並重新連線接收留言和禮物？權杖只在本機暫存。",
            ),
          )
        )
          return;
      }
      if (
        action === "fetch" &&
        !confirm(
          t(
            "用当前主播授权读取本场推流信息？获取后仍需单独启用。",
            "Fetch this creator's ingest details? The output will stay off until enabled.",
            "以目前主播授權讀取本場推流資訊？取得後仍需單獨啟用。",
          ),
        )
      )
        return;
      if (
        action === "forget" &&
        !confirm(
          t(
            "清除本机临时授权、聊天记录和推流信息，并停用此路转推？平台授权请在 TwitCasting 账号后台解除。",
            "Stop this output and clear the local grant, chat history and ingest details? Revoke provider access in your TwitCasting account.",
            "清除本機暫時授權、聊天記錄和推流資訊，並停用本路轉推？平台授權請在 TwitCasting 帳戶後台解除。",
          ),
        )
      )
        return;
      if (action === "start") {
        const notice = current?.plain
          ? t(
              "平台返回明文 RTMP，传输未加密。",
              "This provider returned unencrypted RTMP. ",
              "平台回傳明文 RTMP，傳輸未加密。",
            )
          : "";
        if (
          !confirm(
            notice +
              t(
                "启用 TwitCasting 转推？OBS 已在推流时可能立即开播。请核对账号、码率和可见范围。",
                "Enable TwitCasting? An active OBS feed may go live immediately. Verify the channel, bitrate and visibility.",
                "啟用 TwitCasting 轉推？OBS 已在推流時可能立即開播。請核對帳號、位元速率及可見範圍。",
              ),
          )
        )
          return;
      }
      busy = true;
      actions.setAttribute("aria-busy", "true");
      try {
        await http("/api/rooms/twitcasting", "POST", {
          action,
          room: channel,
          revision: current?.revision || "",
          allowPlain: action === "start" && !!current?.plain,
        });
        await refresh();
      } finally {
        busy = false;
        actions.removeAttribute("aria-busy");
      }
    }
    function add(title: string, action: Operation) {
      const control = button(title, () => run(action));
      control.dataset.twit = action;
      actions.append(control);
      return control;
    }
    const auth = add(
      t("授权接收礼物", "Authorize gifts", "授權接收禮物"),
      "authorize",
    );
    const fetchKey = add(
      t("获取推流码", "Fetch stream key", "取得串流金鑰"),
      "fetch",
    );
    const start = add(t("启用转推", "Enable output", "啟用轉推"), "start");
    const stop = add(t("停用转推", "Disable output", "停用轉推"), "stop");
    const forget = add(
      t("清除本机授权", "Forget local grant", "清除本機授權"),
      "forget",
    );
    panels.set(box, (s) => {
      const next = s.twitcasting;
      state = next;
      const granted = !!next?.revision;
      const pending =
        (s.chats as Record<string, ChatStatus>).twitcasting?.state ===
        "AUTHORIZING";
      const output = (s.outputs as Record<string, Output>).twitcasting;
      const ready = !!next?.ready;
      const active = !!next?.enabled;
      const saved = !!s.extraReady?.twitcasting;
      auth.hidden = granted || pending || !saved || compact;
      fetchKey.hidden = !granted || active;
      start.hidden = !ready || active;
      stop.hidden = !active;
      forget.hidden = !granted || compact;
      const description = !saved
        ? t(
            "请先在接入协议里保存应用凭据。",
            "Save your app credentials in the connection settings.",
            "請先在接入協定中儲存應用程式憑證。",
          )
        : pending
          ? I18n.t("正在授权")
          : !granted
            ? t(
                "已设置应用，可读取公开评论。",
                "App configured for public comments.",
                "已設定應用程式，可讀取公開留言。",
              )
            : active
              ? labelState(output?.state || "WAITING_FOR_INPUT")
              : ready
                ? t(
                    "已取得推流信息 · 尚未启用",
                    "Stream key ready · Output off",
                    "已取得推流資訊 · 尚未啟用",
                  )
                : t(
                    "已核对主播频道",
                    "Creator channel verified",
                    "已核對主播頻道",
                  );
      const info = [
        description,
        ready ? (next?.plain ? I18n.t("明文 RTMP") : "RTMPS") : "",
        active ? bitrate(output?.bitrate) : "",
        active ? I18n.t(output?.error || "") : "",
      ]
        .filter(Boolean)
        .join(" · ");
      if (status.textContent !== info) status.textContent = info;
    });
    return box;
  }
  export function panel(channel: string) {
    return creatorControls(channel, false);
  }
  export function update(s: Status) {
    const channel = room(s);
    if (
      destination &&
      (!channel ||
        !s.twitcasting?.revision ||
        destination.dataset.room !== channel)
    ) {
      destination.remove();
      destination = undefined;
    }
    if (channel && s.twitcasting?.revision && !destination) {
      const list = document.querySelector(".custom-destinations");
      if (list) {
        destination = creatorControls(channel, true);
        destination.dataset.room = channel;
        list.before(destination);
      }
    }
    for (const [element, sync] of panels) {
      if (element.isConnected) sync(s);
      else panels.delete(element);
    }
  }
}
