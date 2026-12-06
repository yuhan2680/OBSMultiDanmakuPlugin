type Platform = "youtube" | "bilibili" | "twitch";
const platforms: Platform[] = ["youtube", "bilibili", "twitch"];
const names = { youtube: "YouTube", bilibili: "哔哩哔哩", twitch: "Twitch" };
const marks = { youtube: "YT", bilibili: "BL", twitch: "TW" };
type Target = {
  id: Platform;
  label: string;
  enabled: boolean;
  room: string;
  clientID: string;
  appID: string;
  approved: boolean;
  has?: Record<string, boolean>;
  secrets?: Record<string, string>;
};
type Config = {
  version: number;
  port: number;
  targets: Target[];
  sessionOnly?: boolean;
};
type Output = {
  state: string;
  bitrate: number;
  bytesSent: number;
  retries: number;
  error?: string;
  plainRTMP?: boolean;
};
type ChatStatus = { state: string; detail?: string };
type Status = {
  csrf: string;
  armed: boolean;
  obsURL: string;
  input: {
    state: string;
    error: string;
    bitrate: number;
    uptime: number;
    codec: string;
  };
  outputs: Partial<Record<Platform, Output>>;
  chats: Partial<Record<Platform, ChatStatus>>;
};
type ChatEvent = {
  platform: Platform;
  roomID?: string;
  kind: string;
  authorName?: string;
  text: string;
  receivedAt: string;
};
const stateLabels: Record<string, string> = {
  IDLE: "未启动",
  LISTENING: "等待 OBS 接入",
  RECEIVING: "正在接收",
  WAITING_FOR_INPUT: "等待输入",
  DISABLED: "已停用",
  CONNECTING: "连接中",
  PUBLISHING: "正在推流",
  RETRY_WAIT: "等待重连",
  ACTION_REQUIRED: "需要处理",
  STOPPING: "正在停止",
  DISCONNECTED: "未连接",
  CONNECTED: "已连接",
  AUTHORIZING: "正在授权",
  ENDED: "已结束",
  STOPPED: "已停止",
};
const el = <T extends HTMLElement = HTMLElement>(id: string) =>
  document.getElementById(id) as T;
function node<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  cls = "",
  content = "",
): HTMLElementTagNameMap[K] {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  n.textContent = content;
  return n;
}
const form = el<HTMLFormElement>("settings-form"),
  dialog = el<HTMLDialogElement>("settings");
let csrf = "",
  cfg: Config,
  statusData: Status,
  source: EventSource | undefined;
let editing: Platform | "obs" = "obs",
  paused = false,
  sessionOnly = false;
let noticeTimer: number | undefined;
function notify(message: string, ok = false) {
  const n = el("notice");
  n.classList.toggle("ok", ok);
  n.textContent = message;
  n.hidden = false;
  window.clearTimeout(noticeTimer);
  if (ok)
    noticeTimer = window.setTimeout(() => {
      n.hidden = true;
    }, 7000);
}
function problem(err: unknown) {
  const msg =
    err instanceof Error ? err.message : "操作失败，请检查连接后重试。";
  if (dialog.open) {
    const p = el("settings-error");
    p.hidden = false;
    p.textContent = msg;
  } else notify(msg);
}
async function http<T>(
  path: string,
  method = "GET",
  payload?: unknown,
): Promise<T> {
  const headers: Record<string, string> = {};
  if (method !== "GET") {
    headers["Content-Type"] = "application/json";
    if (csrf) headers["X-CSRF-Token"] = csrf;
  }
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: "same-origin",
      cache: "no-store",
      headers,
      body: method === "GET" ? undefined : JSON.stringify(payload ?? {}),
    });
  } catch {
    throw new Error("无法连接本地直播台，请检查应用是否正在运行。");
  }
  const raw = await resp.text();
  let result;
  try {
    result = raw ? JSON.parse(raw) : {};
  } catch {
    throw new Error("本地服务返回了无效响应。");
  }
  if (!resp.ok)
    throw new Error(
      result.error ||
        (resp.status === 401
          ? "会话已过期，请从应用重新打开控制台。"
          : `操作失败（HTTP ${resp.status}）`),
    );
  return result as T;
}
function action(b: HTMLButtonElement, fn: () => Promise<void>) {
  b.addEventListener("click", async () => {
    if (b.disabled) return;
    b.disabled = true;
    try {
      await fn();
    } catch (err) {
      problem(err);
    } finally {
      b.disabled = false;
    }
  });
}
function button(text: string, fn: () => Promise<void>, id = "") {
  const b = node("button", "", text);
  b.type = "button";
  if (id) b.id = id;
  action(b, fn);
  return b;
}
const labelState = (value: string) => stateLabels[value.toUpperCase()] ?? value;
function pill(node: HTMLElement, state: string) {
  const name = state.toUpperCase();
  node.className =
    "state-pill" +
    (["CONNECTED", "PUBLISHING", "RECEIVING"].includes(name)
      ? " good"
      : ["ACTION_REQUIRED", "RETRY_WAIT", "ENDED"].includes(name)
        ? " warn"
        : "");
  node.textContent = labelState(state);
}
const bitrate = (b: number | undefined) =>
  b && b > 0
    ? b >= 1e6
      ? (b / 1e6).toFixed(2) + " Mbps"
      : (b / 1000).toFixed(0) + " kbps"
    : "—";
function duration(seconds: number) {
  if (!seconds || seconds < 0) return "—";
  return [
    Math.floor(seconds / 3600),
    Math.floor((seconds % 3600) / 60),
    Math.floor(seconds % 60),
  ]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
}
function bytes(n: number) {
  return n >= 1e9
    ? (n / 1e9).toFixed(2) + " GB"
    : n >= 1e6
      ? (n / 1e6).toFixed(1) + " MB"
      : n > 0
        ? Math.ceil(n / 1000) + " kB"
        : "—";
}
function idNode(tag: "div" | "span" | "small", id: string, cls = "") {
  const n = node(tag, cls);
  n.id = id;
  return n;
}
function sourceName(p: Platform, full: boolean) {
  const outer = node("div", "source-name"),
    mark = node("span", "source-mark", marks[p]);
  mark.setAttribute("aria-hidden", "true");
  outer.append(mark);
  if (full) {
    const words = node("div");
    words.append(
      idNode("span", p + "-label", "name"),
      idNode("small", p + "-configured"),
    );
    outer.append(words);
  } else outer.append(node("h3", "", names[p]));
  return outer;
}
function createRows() {
  for (const p of platforms) {
    const row = node("div", "dest-row dest-grid " + p);
    const output = node("div");
    output.append(
      idNode("span", p + "-output"),
      idNode("small", p + "-retry", "detail"),
      idNode("small", p + "-media-error", "dest-warning"),
    );
    const actions = node("div", "dest-actions");
    actions.append(
      button("设置", async () => openSettings(p)),
      button(
        "启用",
        async () => {
          const target = cfg.targets.find((x) => x.id === p)!;
          await http(
            `/api/targets/${p}/${target.enabled ? "stop" : "start"}`,
            "POST",
          );
          await refresh();
        },
        p + "-toggle",
      ),
    );
    row.append(
      sourceName(p, true),
      output,
      idNode("span", p + "-rate", "metric dst-rate"),
      idNode("span", p + "-bytes", "metric dst-bytes"),
      actions,
    );
    el("dest-list").append(row);
    const lane = node("article", "lane " + p);
    lane.id = p + "-lane";
    const header = node("div", "lane-head");
    header.append(sourceName(p, false), idNode("span", p + "-chat"));
    const messages = idNode("div", p + "-messages", "messages");
    messages.tabIndex = 0;
    messages.setAttribute("aria-label", names[p] + "聊天消息");
    const controls = node("div", "lane-actions");
    controls.append(
      button(
        "连接聊天",
        async () => {
          const s =
            statusData.chats?.[p]?.state?.toUpperCase() ?? "DISCONNECTED";
          await http(
            `/api/chat/${p}/${canConnect(s) ? "connect" : "disconnect"}`,
            "POST",
            { sessionOnly },
          );
          await refresh();
        },
        p + "-connect",
      ),
      button("清空消息", async () => {
        await http(`/api/chat/${p}/clear`, "POST");
        messages.replaceChildren();
      }),
    );
    lane.append(
      header,
      idNode("div", p + "-chat-detail", "detail"),
      messages,
      controls,
    );
    el("chat-lanes").append(lane);
  }
}
function canConnect(s: string) {
  return [
    "DISCONNECTED",
    "ENDED",
    "ACTION_REQUIRED",
    "IDLE",
    "STOPPED",
    "DISABLED",
  ].includes(s);
}
function render(s: Status) {
  statusData = s;
  if (s.csrf) csrf = s.csrf;
  const input = s.input;
  el("input-state").textContent = labelState(input.state || "IDLE");
  el("input-error").textContent = input.error || "";
  el("input-codec").textContent = input.codec || "—";
  el("input-rate").textContent = bitrate(input.bitrate);
  el("input-uptime").textContent = duration(input.uptime);
  const session = el<HTMLButtonElement>("session");
  session.disabled = false;
  session.textContent = s.armed ? "停止转推" : "启动转推";
  let enabled = 0;
  for (const t of cfg.targets) {
    const p = t.id;
    if (!platforms.includes(p)) continue;
    if (t.enabled) enabled++;
    const out = s.outputs?.[p],
      chat = s.chats?.[p];
    el(p + "-label").textContent = t.label || names[p];
    const configured = t.has?.ingestURL ? "推流地址已保存" : "待设置推流地址";
    el(p + "-configured").textContent =
      (t.label && t.label !== names[p] ? names[p] + " · " : "") + configured;
    pill(el(p + "-output"), out?.state ?? "DISABLED");
    el(p + "-retry").textContent = out?.retries
      ? `已重试 ${out.retries} 次`
      : "";
    el(p + "-media-error").textContent = [
      out?.error,
      out?.plainRTMP ? "明文 RTMP 连接" : "",
    ]
      .filter(Boolean)
      .join(" · ");
    el(p + "-rate").textContent = bitrate(out?.bitrate);
    el(p + "-bytes").textContent = bytes(out?.bytesSent ?? 0);
    el(p + "-toggle").textContent = t.enabled ? "停用" : "启用";
    const ch = chat?.state || "DISCONNECTED";
    pill(el(p + "-chat"), ch);
    el(p + "-chat-detail").textContent = chat?.detail || "";
    el(p + "-connect").textContent = canConnect(ch.toUpperCase())
      ? "连接聊天"
      : "断开聊天";
    if (dialog.open && editing === p) {
      const authState = el("auth-status");
      if (authState)
        authState.textContent = [labelState(ch), chat?.detail]
          .filter(Boolean)
          .join(" · ");
    }
  }
  el("uplink").textContent =
    input.bitrate > 0 && enabled > 0
      ? `${enabled} 路输出预计占用 ${bitrate(input.bitrate * enabled)} 上行，建议可用上行至少 ${bitrate(input.bitrate * enabled * 1.3)}。`
      : "6 Mbps × 3 路输出约需 18 Mbps 上行，建议预留至 24 Mbps。各平台的开播状态请在创作中心确认。";
}
async function refresh() {
  const [c, s] = await Promise.all([
    http<Config>("/api/config"),
    http<Status>("/api/status"),
  ]);
  cfg = c;
  render(s);
}
const clock = new Intl.DateTimeFormat(undefined, {
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hour12: false,
});
function appendEvent(e: ChatEvent) {
  if (!platforms.includes(e.platform)) return;
  const list = el(e.platform + "-messages"),
    row = node("div", "chat-msg"),
    meta = node("div", "message-meta");
  const ts = new Date(e.receivedAt),
    time = node("time", "", isNaN(ts.valueOf()) ? "" : clock.format(ts));
  time.dateTime = e.receivedAt;
  time.title = e.receivedAt;
  meta.append(node("span", "", e.roomID || names[e.platform]), time);
  const text = node("div");
  text.append(
    node("span", "author", e.authorName || "匿名"),
    document.createTextNode(e.text || ""),
  );
  row.append(meta, text);
  list.append(row);
  if (list.childElementCount > 1666) list.firstElementChild?.remove();
  if (!paused) scheduleScroll();
}
let scrollPending = false;
function scheduleScroll() {
  if (scrollPending) return;
  scrollPending = true;
  requestAnimationFrame(() => {
    scrollPending = false;
    if (paused) return;
    for (const p of platforms) {
      const n = el(p + "-messages");
      n.scrollTop = n.scrollHeight;
    }
  });
}
function listen() {
  source = new EventSource("/api/events");
  source.onopen = () => {
    el("ui-connection").className = "connection online";
    el("ui-connection").textContent = "本机已连接";
  };
  source.onerror = () => {
    el("ui-connection").className = "connection stale";
    el("ui-connection").textContent = "连接中断 · 等待重连";
  };
  source.addEventListener("snapshot", (e) => {
    const history = JSON.parse(e.data) as ChatEvent[];
    for (const p of platforms) el(p + "-messages").replaceChildren();
    if (Array.isArray(history)) history.forEach(appendEvent);
  });
  source.addEventListener("chat", (e) => appendEvent(JSON.parse(e.data)));
  source.addEventListener("status", (e) => render(JSON.parse(e.data)));
}

function field(
  root: HTMLElement,
  name: string,
  title: string,
  value = "",
  hint = "",
  type = "text",
) {
  const lab = node("label", "field", title),
    input = node("input");
  input.name = name;
  input.value = value;
  input.type = type;
  input.maxLength = 8192;
  if (type === "password") input.autocomplete = "new-password";
  lab.append(input);
  if (hint) lab.append(node("span", "field-hint", hint));
  root.append(lab);
  return input;
}
function checkbox(
  root: HTMLElement,
  name: string,
  title: string,
  checked: boolean,
) {
  const lab = node("label", "check"),
    input = node("input");
  input.type = "checkbox";
  input.name = name;
  input.checked = checked;
  lab.append(input, document.createTextNode(title));
  root.append(lab);
  return input;
}
function group(parent: HTMLElement, title: string) {
  const block = node("fieldset", "group");
  block.append(node("legend", "", title));
  parent.append(block);
  return block;
}
function input(name: string) {
  return form.elements.namedItem(name) as HTMLInputElement;
}
async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value);
    notify("已复制到剪贴板。", true);
  } catch {
    throw new Error("浏览器未允许复制，请选中内容后手动复制。");
  }
}
function copyRow(
  root: HTMLElement,
  title: string,
  value: string,
  masked = false,
) {
  const lab = node("label", "field", title),
    row = node("div", "copy-row"),
    field = node("input");
  field.type = masked ? "password" : "text";
  field.readOnly = true;
  field.value = value;
  const b = button("复制", async () => {
    await copy(field.value);
    b.textContent = "已复制";
  });
  b.disabled = !value;
  row.append(field, b);
  lab.append(row);
  root.append(lab);
  return { field, b };
}
function buildOBS(root: HTMLElement) {
  el("dialog-title").textContent = "OBS 接入设置";
  root.append(
    node(
      "p",
      "help",
      "在 OBS 的「设置 → 直播」选择「自定义」服务，使用下方服务器和本地推流密钥。视频选择 H.264，音频选择 AAC-LC，建议关键帧间隔 2 秒。",
    ),
  );
  copyRow(root, "服务器", statusData.obsURL);
  const { field: key, b } = copyRow(root, "本地推流密钥", "", true);
  key.placeholder = "已隐藏，重新生成后可复制";
  const generate = button("生成并替换密钥", async () => {
    if (!confirm("生成新密钥后，OBS 需更新推流密钥。继续生成？")) return;
    const r = await http<{ key: string }>("/api/ingest/rotate", "POST", {
      sessionOnly: input("sessionOnly").checked,
    });
    key.value = r.key;
    b.disabled = false;
    b.textContent = "复制";
    key.placeholder = "";
    generate.textContent = "重新生成密钥";
  });
  root.append(generate, node("p", "help", "新密钥仅在本次打开设置时可复制。"));
  const port = field(
    root,
    "port",
    "本地接入端口",
    String(cfg.port),
    "修改端口前请停止转推。",
    "number",
  );
  port.min = "1";
  port.max = "65535";
  port.required = true;
  checkbox(root, "sessionOnly", "新密钥仅用于本次运行", sessionOnly);
}
const secrets: Record<Platform, string[]> = {
  youtube: ["ingestURL", "streamKey", "clientSecret"],
  twitch: ["ingestURL", "streamKey"],
  bilibili: [
    "ingestURL",
    "streamKey",
    "accessKey",
    "accessSecret",
    "identityCode",
  ],
};
function secretField(
  block: HTMLElement,
  t: Target,
  key: string,
  title: string,
  hint = "",
) {
  const f = field(block, key, title, "", hint, "password");
  f.placeholder = t.has?.[key] ? "已保存 · 留空保留原值" : "尚未设置";
}
async function saveSettings() {
  const latest = await http<Config>("/api/config");
  sessionOnly = input("sessionOnly").checked;
  latest.sessionOnly = sessionOnly;
  if (editing === "obs") latest.port = Number(input("port").value);
  else {
    const t = latest.targets.find((x) => x.id === editing)!;
    t.label = input("label").value.trim();
    t.enabled = input("enabled").checked;
    t.room = input("room").value.trim();
    if (editing === "bilibili") {
      t.appID = input("appID").value.trim();
      t.approved = input("approved").checked;
    } else t.clientID = input("clientID").value.trim();
    t.secrets = {};
    for (const name of secrets[editing]) {
      const value = input(name).value;
      if (value) t.secrets[name] = value;
    }
  }
  await http("/api/config", "PUT", latest);
  await refresh();
}
async function authorize(p: Platform, device = false) {
  await saveSettings();
  // Remove submitted passwords from the form after saving, including when the OAuth flow fails.
  for (const name of secrets[p]) input(name).value = "";
  await http(`/api/auth/${p}/${device ? "device" : "begin"}`, "POST", {
    sessionOnly,
  });
  el("auth-info").textContent = "请在系统浏览器中完成平台授权。";
}
function buildTarget(root: HTMLElement, p: Platform) {
  const t = cfg.targets.find((x) => x.id === p)!;
  el("dialog-title").textContent = names[p] + " 设置";
  const media = group(root, "推流");
  field(media, "label", "显示名称", t.label || names[p]);
  checkbox(media, "enabled", "启动转推时启用此目标", t.enabled);
  secretField(
    media,
    t,
    "ingestURL",
    "平台推流地址",
    "从该平台创作中心复制 RTMP 或 RTMPS 地址。",
  );
  secretField(media, t, "streamKey", "平台推流密钥");
  const chat = group(root, "弹幕与聊天");
  if (p === "bilibili") {
    field(
      chat,
      "room",
      "直播间号",
      t.room,
      "选填。填写后将核对主播身份码授权的直播间。",
    );
    field(chat, "appID", "开放平台应用 ID", t.appID);
    secretField(chat, t, "accessKey", "Access Key ID");
    secretField(chat, t, "accessSecret", "Access Key Secret");
    secretField(chat, t, "identityCode", "主播身份码");
    const getCode = node("a", "help", "去哔哩哔哩获取主播身份码");
    getCode.href = "https://play-live.bilibili.com/";
    getCode.target = "_blank";
    getCode.rel = "noreferrer";
    chat.append(getCode);
    checkbox(
      chat,
      "approved",
      "我已获哔哩哔哩批准以客户端模式使用此个人项目的凭据并接收弹幕。",
      t.approved,
    );
  } else {
    field(
      chat,
      "room",
      p === "youtube" ? "直播视频 ID 或链接" : "自己的 Twitch 频道",
      t.room,
    );
    field(
      chat,
      "clientID",
      p === "youtube" ? "Google 桌面应用客户端 ID" : "Twitch 公开客户端 ID",
      t.clientID,
    );
    if (p === "youtube")
      secretField(chat, t, "clientSecret", "Google 桌面应用客户端密钥");
  }
  checkbox(
    root,
    "sessionOnly",
    "新输入的凭据和授权令牌仅用于本次运行",
    sessionOnly,
  );
  const actions = node("div", "setting-actions");
  if (p !== "bilibili") {
    actions.append(button("保存并授权", async () => authorize(p)));
    if (p === "twitch")
      actions.append(button("设备码授权", async () => authorize(p, true)));
    actions.append(
      button("撤销授权", async () => {
        if (!confirm("撤销此平台的聊天授权？")) return;
        await http(`/api/auth/${p}/revoke`, "POST");
        await refresh();
        openSettings(p);
      }),
    );
  }
  actions.append(
    button("清除此平台凭据", async () => {
      if (!confirm("清除此平台已保存的推流和聊天凭据？")) return;
      await http(`/api/secrets/${p}/clear`, "POST");
      await refresh();
      openSettings(p);
    }),
  );
  root.append(
    actions,
    idNode("div", "auth-info", "help"),
    idNode("div", "auth-status", "help"),
  );
}
function openSettings(which: Platform | "obs") {
  editing = which;
  const body = el("settings-body");
  body.replaceChildren();
  el("settings-error").textContent = "";
  el("settings-error").hidden = true;
  if (which === "obs") buildOBS(body);
  else buildTarget(body, which);
  if (!dialog.open) dialog.showModal();
}
dialog.addEventListener("close", () => {
  el("settings-body").replaceChildren();
});
el("close-settings").addEventListener("click", () => dialog.close());
form.addEventListener("submit", async (e) => {
  e.preventDefault();
  const b = el<HTMLButtonElement>("save-settings");
  b.disabled = true;
  try {
    await saveSettings();
    dialog.close();
    notify("设置已保存。", true);
  } catch (err) {
    problem(err);
  } finally {
    b.disabled = false;
  }
});
el<HTMLSelectElement>("filter").addEventListener("change", (e) => {
  const filter = (e.target as HTMLSelectElement).value;
  for (const p of platforms)
    el(p + "-lane").hidden = filter !== "all" && p !== filter;
  if (!paused) scheduleScroll();
});
el("pause").addEventListener("click", () => {
  paused = !paused;
  el("pause").setAttribute("aria-pressed", String(paused));
  el("pause").textContent = paused ? "恢复滚动" : "暂停滚动";
  if (!paused) scheduleScroll();
});
async function boot() {
  const fragment = new URLSearchParams(location.hash.slice(1));
  const token = fragment.get("token");
  if (location.hash) history.replaceState(null, "", location.pathname);
  if (token)
    csrf = (await http<{ csrf: string }>("/api/bootstrap", "POST", { token }))
      .csrf;
  createRows();
  await refresh();
  listen();
  action(el<HTMLButtonElement>("setup-obs"), async () => openSettings("obs"));
  action(el<HTMLButtonElement>("session"), async () => {
    await http(`/api/session/${statusData.armed ? "stop" : "start"}`, "POST");
    await refresh();
  });
  action(el<HTMLButtonElement>("exit"), async () => {
    if (!confirm("退出直播台并停止所有转推和弹幕连接？")) return;
    await http("/api/exit", "POST");
    source?.close();
    document
      .querySelectorAll("button,select")
      .forEach((n) => ((n as HTMLButtonElement).disabled = true));
    el("ui-connection").textContent = "已退出";
    el("ui-connection").className = "connection";
    notify("直播台已退出，可以关闭此页面。", true);
  });
}
boot().catch(problem);
