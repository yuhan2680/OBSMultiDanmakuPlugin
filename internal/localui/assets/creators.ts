namespace CreatorTools {
  export type State = {
    room?: string;
    revision?: string;
    expires?: number;
    ready: boolean;
    canReadKey?: boolean;
    enabled: boolean;
    plain: boolean;
    publicServer?: string;
  };
  const t = ExtraRooms.text;
  type Operation =
    | "authorize"
    | "fetch"
    | "start"
    | "stop"
    | "forget"
    | "revoke";
  const names = {
    twitcasting: "TwitCasting",
    chzzk: "CHZZK",
    cime: "CiMe",
    vklive: "VK Video Live",
  } as const;
  type ID = keyof typeof names;
  const destinations = new Map<ID, HTMLElement>();
  const panels = new Map<HTMLElement, (s: Status) => void>();
  function room(s: Status, id: ID) {
    return (s.extraModes?.[id] || (id === "vklive" ? "official" : "")) ===
      "official"
      ? s.extraRooms?.[id]
      : undefined;
  }
  function creatorControls(id: ID, channel: string, compact: boolean) {
    const cz = id === "chzzk",
      ci = id === "cime",
      vk = id === "vklive",
      owner = cz || ci || vk;
    const name = names[id];
    const box = node("div", "tc-control" + (compact ? " tc-output" : ""));
    box.dataset.creatorPlatform = id;
    const title = node(
      "strong",
      "",
      name + t(" 主播工具", " creator", " 主播工具"),
    );
    const help = node(
      "p",
      "help",
      vk
        ? t(
            "使用你的 VK Video Live 应用授权读取公开聊天。取码仅限频道主播。授权在退出或到期后失效。",
            "Use your VK Video Live app to read public chat. Only the channel owner can fetch the stream key. Access ends on exit or expiry.",
            "使用你的 VK Video Live 應用程式授權讀取公開聊天。只有頻道實況主可以取碼。授權在結束程式或到期後失效。",
          )
        : ci
          ? t(
              "主播授权后可接收聊天。打赏、订阅和取码需要对应的读取权限。服务器地址请从 CiMe 工作室复制。",
              "Sign in as the creator. Donations, subscriptions and the key need separate read permissions. Copy the server address from CiMe Studio.",
              "實況主授權後可接收聊天。贊助、訂閱和取碼需要對應的讀取權限。伺服器網址請從 CiMe 工作室複製。",
            )
          : cz
            ? t(
                "仅频道主播可授权官方聊天、赞助和订阅。取码需要额外的直播权限。OBS 默认地址使用明文 RTMP。",
                "Only the channel owner can authorize chat, donations and subscriptions. Stream key access requires a separate permission. The OBS default uses unencrypted RTMP.",
                "只有頻道實況主可授權官方聊天、贊助和訂閱。取碼需要額外直播權限。OBS 預設網址使用明文 RTMP。",
              )
            : t(
                "评论可直接连接。仅主播本人的礼物需要浏览器授权。取流还需 Broadcast 权限。授权与推流信息只在本次运行有效。",
                "Connect directly for comments. Only the channel owner can authorize gifts. Fetching a stream key also requires Broadcast access. The grant and ingest details last for this session.",
                "留言可直接連線。只有主播本人的禮物需要瀏覽器授權。取流另需 Broadcast 權限。授權與推流資訊僅在本次執行有效。",
              ),
    );
    const redirect = node(
      "code",
      "tc-redirect",
      (cz ? "http://localhost:" : "http://127.0.0.1:") +
        (location.port || "80") +
        "/oauth/" +
        id,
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
    const server = node("input");
    const host = node("label", "ci-server");
    host.hidden = true;
    if (ci) {
      server.type = "url";
      server.autocomplete = "off";
      server.spellcheck = false;
      server.placeholder = "rtmps://…/app";
      server.maxLength = 512;
      host.append(
        node(
          "span",
          "",
          t(
            "CiMe 推流服务器（不含密钥）",
            "CiMe ingest server (without the stream key)",
            "CiMe 串流伺服器（不含金鑰）",
          ),
        ),
        server,
      );
      box.append(host);
    }
    const withKey =
      vk && !compact
        ? checkbox(
            box,
            "vklive-ingest",
            t(
              "我是本频道主播，同时申请读取推流码",
              "I own this channel. Also request stream key access.",
              "我是本頻道實況主，同時申請讀取串流金鑰",
            ),
            false,
          )
        : null;
    box.append(status, actions);
    let state: State | undefined;
    let busy = false;
    async function run(action: Operation) {
      if (busy || !box.isConnected || room(statusData, id) !== channel) return;
      const current = state;
      const withIngest = action === "authorize" && !!withKey?.checked;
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
            withIngest
              ? t(
                  "将申请读取当前频道的聊天和推流码。请用频道主播账号授权。继续吗？",
                  "Request chat and stream key access for this channel? Sign in as the channel owner.",
                  "將申請讀取目前頻道的聊天和串流金鑰。請用頻道實況主帳號授權。繼續嗎？",
                )
              : owner
                ? t(
                    "打开浏览器授权当前频道并接收聊天互动？请核对账号和应用。",
                    "Open your browser to authorize this channel and receive chat activity? Check the account and app.",
                    "開啟瀏覽器授權目前頻道並接收聊天互動？請核對帳戶和應用程式。",
                  )
                : t(
                    "打开浏览器授权当前频道并重连评论和礼物？只在本机临时保留令牌。",
                    "Authorize this channel in your browser and reconnect for comments and gifts? The token stays in memory.",
                    "開啟瀏覽器授權目前頻道，並重新連線接收留言和禮物？權杖只在本機暫存。",
                  ),
          )
        )
          return;
      }
      if (action === "fetch" && ci && !server.value.trim()) {
        server.focus();
        throw new Error(
          t(
            "请从 CiMe 工作室复制服务器地址，无需填写推流码。",
            "Copy the server address from CiMe Studio. Leave out the stream key.",
            "請從 CiMe 工作室複製伺服器網址，無需填寫串流金鑰。",
          ),
        );
      }
      if (
        action === "revoke" &&
        !confirm(
          t(
            "向 CiMe 撤销本应用的授权并清除本机聊天和推流信息？再次使用需重新授权。",
            "Revoke this app’s access on CiMe and clear local chat and stream details? You will need to sign in again.",
            "向 CiMe 撤銷本應用程式的授權並清除本機聊天和串流資訊？再次使用需重新授權。",
          ),
        )
      )
        return;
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
            "清除本机临时授权、聊天记录和推流信息，并停用此路转推？平台授权请在平台账号后台解除。",
            "Stop this output and clear the local grant, chat history and ingest details? Revoke provider access in your provider account.",
            "清除本機暫時授權、聊天記錄和推流資訊，並停用本路轉推？平台授權請在平台帳戶後台解除。",
          ),
        )
      )
        return;
      if (action === "start") {
        const notice = current?.plain
          ? t(
              "将通过明文 RTMP 发送推流码和音视频。",
              "The key and media will be sent over unencrypted RTMP. ",
              "將透過未加密的 RTMP 傳送串流金鑰和影音。",
            )
          : "";
        if (
          !confirm(
            name +
              " · " +
              channel +
              "\n" +
              (current?.publicServer ? current.publicServer + "\n" : "") +
              notice +
              t(
                "启用该路转推？OBS 已在推流时可能立即开播。请核对账号、码率和可见范围。",
                "Enable this output? An active OBS feed may go live immediately. Verify the channel, bitrate and visibility.",
                "啟用這一路轉推？OBS 已在推流時可能立即開播。請核對帳號、位元速率及可見範圍。",
              ),
          )
        )
          return;
      }
      busy = true;
      actions.setAttribute("aria-busy", "true");
      try {
        await http("/api/rooms/" + id, "POST", {
          action,
          room: channel,
          withIngest: withIngest || undefined,
          server: ci && action === "fetch" ? server.value.trim() : undefined,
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
      control.hidden = true;
      control.dataset.creator = action;
      actions.append(control);
      return control;
    }
    const auth = add(
      owner
        ? t("授权连接", "Sign in and connect", "授權連線")
        : t("授权接收礼物", "Authorize gifts", "授權接收禮物"),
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
    const revoke = ci
      ? add(
          t("撤销 CiMe 授权", "Revoke CiMe access", "撤銷 CiMe 授權"),
          "revoke",
        )
      : null;
    panels.set(box, (s) => {
      const next =
        s[id]?.room === channel && room(s, id) === channel ? s[id] : undefined;
      state = next;
      const granted = !!next?.revision;
      const pending =
        (s.chats as Record<string, ChatStatus>)[id]?.state === "AUTHORIZING";
      const output = (s.outputs as Record<string, Output>)[id];
      const ready = !!next?.ready;
      const active = !!next?.enabled;
      const saved = !!s.extraReady?.[id];
      auth.hidden = granted || pending || !saved || compact;
      if (withKey) {
        withKey.parentElement!.hidden = auth.hidden;
        if (granted) withKey.checked = false;
      }
      fetchKey.hidden = !granted || active || (vk && !next?.canReadKey);
      start.hidden = !ready || active;
      stop.hidden = !active;
      forget.hidden = !granted || compact;
      if (revoke) revoke.hidden = !granted || compact || active;
      host.hidden = !ci || !granted || active;
      if (!granted) server.value = "";
      const description = !saved
        ? t(
            "请先在接入协议里保存应用凭据。",
            "Save your app credentials in the connection settings.",
            "請先在接入協定中儲存應用程式憑證。",
          )
        : pending
          ? I18n.t("正在授权")
          : !granted
            ? vk
              ? t(
                  "等待浏览器授权。默认只读聊天。",
                  "Waiting for browser sign-in. Chat only by default.",
                  "等待瀏覽器授權。預設僅讀取聊天。",
                )
              : owner
                ? t(
                    "请用主播账号完成浏览器授权。",
                    "Authorize with your creator account.",
                    "請使用實況主帳號完成瀏覽器授權。",
                  )
                : t(
                    "已设置应用，可读取公开评论。",
                    "App configured for public comments.",
                    "已設定應用程式，可讀取公開留言。",
                  )
            : vk && !next?.canReadKey
              ? t(
                  "已授权只读聊天。如需取码，请先清除本机授权，再勾选取码并重新授权。",
                  "Chat access granted. To fetch a key, forget the local grant and sign in again with stream key access selected.",
                  "已授權唯讀聊天。如需取碼，請先清除本機授權，再勾選取碼並重新授權。",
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
        ready ? next?.publicServer : "",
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
  export function panel(id: ID, channel: string) {
    return creatorControls(id, channel, false);
  }
  export function update(s: Status) {
    for (const id of Object.keys(names) as ID[]) {
      const channel = room(s, id);
      const granted =
        !!channel &&
        !!s[id]?.revision &&
        s[id]?.room === channel &&
        (id !== "vklive" || !!s[id]?.canReadKey);
      const prior = destinations.get(id);
      if (prior && (!granted || prior.dataset.room !== channel)) {
        prior.remove();
        destinations.delete(id);
      }
      if (channel && granted && !destinations.has(id)) {
        const list = document.querySelector(".custom-destinations");
        if (list) {
          const destination = creatorControls(id, channel, true);
          destination.dataset.room = channel;
          list.before(destination);
          destinations.set(id, destination);
        }
      }
    }
    for (const [element, sync] of panels) {
      if (element.isConnected) sync(s);
      else panels.delete(element);
    }
  }
}
