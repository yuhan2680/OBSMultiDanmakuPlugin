type Platform = "youtube" | "bilibili" | "twitch";
const platforms: Platform[] = ["youtube", "bilibili", "twitch"];
const names = {
  youtube: "YouTube",
  bilibili: I18n.t("哔哩哔哩"),
  twitch: "Twitch",
};
const marks = { youtube: "YT", bilibili: "BL", twitch: "TW" };
type Target = {
  secretRevision?: string;
  recipient: string;
  id: Platform;
  label: string;
  enabled: boolean;
  room: string;
  clientID: string;
  appID: string;
  approved: boolean;
  directReadApproved?: boolean;
  protocols: { id: string; label: string }[];
  mode?: string;
  autoLive?: boolean;
  restFallback?: boolean;
  sendEnabled?: boolean;
  ingestAccess?: boolean;
  publicAPIKey?: boolean;
  has?: Record<string, boolean>;
  oauthIngest?: Record<string, boolean>;
  secrets?: Record<string, string>;
};
type Config = {
  destinations?: Destinations.TargetInfo[];
  obsRevision?: string;
  revision?: string;
  expectedRooms?: Record<string, string>;
  profileID: string;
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
  statusSerial?: number;
  twitcasting?: CreatorTools.State;
  chzzk?: CreatorTools.State;
  cime?: CreatorTools.State;
  vklive?: CreatorTools.State;
  kickOutput?: KickOutput.State;
  liveCheck?: LiveCheck.Report;
  configRevision?: string;
  extraRooms?: Record<string, string>;
  setups?: Partial<Record<Platform, RoomSetup.Progress>>;
  biliLive?: BiliLive.Status;
  biliProjectCheck?: string;
  extraModes?: Record<string, string>;
  extraReady?: Record<string, boolean>;
  rooms?: Partial<Record<Platform, string>>;
  youtubeMixCandidate?: ChatViews.MixCandidate;
  emoteSession?: string;
  emoteRevision?: number;
  youtubeMixSession?: string;
  youtubeMixUntil?: string;
  profileID: string;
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
type ChatEvent<P extends string = Platform> = {
  updated?: boolean;
  mixSession?: string;
  platform: P;
  roomID?: string;
  eventID?: string;
  kind: string;
  protocol?: string;
  authorName?: string;
  amount?: { decimal: string; currency: string };
  sourceUnits?: string;
  relatedID?: string;
  badges?: string;
  emotes?: string;
  icons?: { id: string; offset?: number; length?: number }[];
  text: string;
  receivedAt: string;
  publishedAt?: string;
};

// The event stream is shared by the main lanes and the extra rooms.
type RoomEvent = ChatEvent<string>;
function validRoomEvent(e: RoomEvent): boolean {
  return (
    !!e &&
    typeof e.platform === "string" &&
    typeof e.receivedAt === "string" &&
    typeof e.kind === "string"
  );
}
function primaryEvent(e: RoomEvent): e is ChatEvent {
  return validRoomEvent(e) && platforms.some((p) => p === e.platform);
}

// A cumulative gift update can only amend a known row. It cannot
// introduce a new item after the row was cleared or scrolled out.
function updateGift<T extends RoomEvent>(items: T[], e: T) {
  if (!e.eventID || e.kind !== "gift" || !e.sourceUnits) return;
  const prior = items.find(
    (v) =>
      v.kind === "gift" &&
      v.platform === e.platform &&
      v.protocol === e.protocol &&
      v.roomID === e.roomID &&
      v.eventID === e.eventID &&
      v.mixSession === e.mixSession &&
      v.receivedAt === e.receivedAt,
  );
  if (prior) prior.sourceUnits = e.sourceUnits;
  return prior;
}

const stateLabels: Record<string, string> = {
  IDLE: I18n.t("未启动"),
  LISTENING: I18n.t("等待 OBS 接入"),
  RECEIVING: I18n.t("正在接收"),
  WAITING_FOR_INPUT: I18n.t("等待输入"),
  DISABLED: I18n.t("已停用"),
  CONNECTING: I18n.t("连接中"),
  PUBLISHING: I18n.t("正在推流"),
  RETRY_WAIT: I18n.t("等待重连"),
  ACTION_REQUIRED: I18n.t("需要处理"),
  STOPPING: I18n.t("正在停止"),
  DISCONNECTED: I18n.t("未连接"),
  CONNECTED: I18n.t("已连接"),
  AUTHORIZING: I18n.t("正在授权"),
  ENDED: I18n.t("已结束"),
  STOPPED: I18n.t("已停止"),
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
function icon(name: string) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("class", "ui-icon");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  const use = document.createElementNS(ns, "use");
  use.setAttribute("href", "#ic-" + name);
  svg.append(use);
  return svg;
}
function platformMark(p: Platform) {
  const mark = node("span", "source-mark " + p);
  mark.append(icon(p));
  return mark;
}
const form = el<HTMLFormElement>("settings-form"),
  dialog = el<HTMLDialogElement>("settings");
let csrf = "",
  cfg: Config,
  statusData: Status,
  source: EventSource | undefined;
let editing: Platform | "obs" = "obs",
  sessionOnly = false;
let settingsGeneration = 0;
let openedRoom = "";
let openedRevision: string | undefined;
let dirtyForm = false;
let savingForm = false;
let syncingConfig = false;
form.addEventListener("input", () => {
  dirtyForm = true;
});
form.addEventListener("change", () => {
  dirtyForm = true;
});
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
    err instanceof Error ? err.message : I18n.t("操作失败，请检查连接后重试。");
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
    if (path.startsWith("/api/emotes/"))
      headers["X-Emote-Session"] = EmotePacks.session;
    headers["Content-Type"] =
      payload instanceof Blob ? payload.type : "application/json";
    if (csrf) headers["X-CSRF-Token"] = csrf;
    if (cfg) headers["X-Profile-ID"] = cfg.profileID;
    const inSettings =
      dialog.open &&
      (path.startsWith("/api/auth/") ||
        path.startsWith("/api/secrets/") ||
        path === "/api/platform/setup" ||
        path === "/api/platform/ingest" ||
        path === "/api/ingest/rotate");
    const revision = inSettings ? openedRevision : cfg?.revision;
    if (
      revision &&
      (inSettings ||
        path.startsWith("/api/targets/") ||
        path.startsWith("/api/destinations/") ||
        path === "/api/chat/export" ||
        path === "/api/chat/bilibili/resume" ||
        path === "/api/platform/setup" ||
        path === "/api/session/start" ||
        path === "/api/rooms/twitcasting" ||
        path === "/api/rooms/chzzk" ||
        path === "/api/rooms/cime" ||
        path === "/api/rooms/vklive" ||
        path === "/api/rooms/obs17" ||
        path === "/api/rooms/approved-web" ||
        path === "/api/rooms/kick")
    )
      headers["X-Config-Revision"] = revision;
  }
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: "same-origin",
      cache: "no-store",
      headers,
      body:
        method === "GET"
          ? undefined
          : payload instanceof Blob
            ? payload
            : JSON.stringify(payload ?? {}),
    });
  } catch {
    throw new Error(I18n.t("无法连接本地直播台，请检查应用是否正在运行。"));
  }
  const raw = await resp.text();
  let result;
  try {
    result = raw ? JSON.parse(raw) : {};
  } catch {
    throw new Error(I18n.t("本地服务返回了无效响应。"));
  }
  if (
    !resp.ok &&
    dialog.open &&
    result.error === "设置已更新，请载入最新设置后再操作。"
  )
    throw settingsStale();
  if (!resp.ok)
    throw new Error(
      I18n.t(result.error || "") ||
        (resp.status === 401
          ? I18n.t("会话已过期，请从应用重新打开控制台。")
          : I18n.f("操作失败（HTTP {0}）", resp.status)),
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
  const outer = node("div", "source-name");
  outer.append(platformMark(p));
  if (full) {
    const words = node("div");
    words.append(
      idNode("span", p + "-label", "name"),
      idNode("small", p + "-configured"),
      idNode("small", p + "-setup", "detail"),
    );
    outer.append(words);
  } else outer.append(node("h3", "", names[p]));
  return outer;
}
function createRows() {
  for (const p of platforms) {
    const settings = async () => {
      closeNavigation();
      await refresh();
      openSettings(p);
    };
    const account = button("", settings);
    account.className = "nav-item platform-nav-item";
    account.setAttribute("aria-label", names[p] + I18n.t(" 设置"));
    const state = node("span", "nav-source-state");
    state.id = p + "-nav-state";
    account.append(platformMark(p), node("span", "", names[p]), state);
    el("platform-nav").append(account);
    const light = platformMark(p);
    light.id = p + "-summary-light";
    el("account-lights").append(light);
    const row = node("div", "dest-row dest-grid " + p);
    const output = node("div");
    output.append(
      idNode("span", p + "-output"),
      idNode("small", p + "-retry", "detail"),
      idNode("small", p + "-media-error", "dest-warning"),
    );
    const actions = node("div", "dest-actions");
    actions.append(
      button(I18n.t("设置"), settings),
      button(
        I18n.t("启用"),
        async () => {
          const target = cfg.targets.find((x) => x.id === p)!;
          if (p === "bilibili" && statusData.biliLive?.revision) {
            await BiliLive.toggle(statusData.biliLive);
            return;
          }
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
const inputSamples: { second: number; rate: number }[] = [];
function traceInput(rate: number) {
  const second = Math.floor(Date.now() / 1000);
  const previous = inputSamples[inputSamples.length - 1];
  if (previous && previous.second === second) previous.rate = rate;
  else inputSamples.push({ second, rate });
  while (inputSamples.length && inputSamples[0].second < second - 45)
    inputSamples.shift();
  const chart = document.getElementById("input-trace")!;
  const max = Math.max(0, ...inputSamples.map((p) => p.rate));
  chart.toggleAttribute("hidden", !max || inputSamples.length < 2);
  if (max && inputSamples.length >= 2) {
    const start = inputSamples[0].second,
      elapsed = Math.max(1, second - start);
    chart
      .querySelector("polyline")!
      .setAttribute(
        "points",
        inputSamples
          .map(
            (p) =>
              (((p.second - start) * 82) / elapsed + 1).toFixed(1) +
              "," +
              (24 - (21 * p.rate) / max).toFixed(1),
          )
          .join(" "),
      );
  }
}
function render(s: Status) {
  // Ignore delayed snapshots, especially a pre-pairing DISCONNECTED
  // status that would otherwise clear the current browser session.
  if (
    s.statusSerial !== undefined &&
    statusData?.statusSerial !== undefined &&
    s.statusSerial < statusData.statusSerial
  )
    return;
  if (cfg && cfg.profileID !== s.profileID) {
    EmotePacks.reset("");
    ChatViews.snapshot([]);
    location.reload();
    return;
  }
  statusData = s;
  if (s.csrf) csrf = s.csrf;
  if (s.liveCheck) LiveCheck.update(s.liveCheck);
  const input = s.input;
  el("input-state").textContent = labelState(input.state || "IDLE");
  el("input-error").textContent = I18n.t(input.error || "");
  el("input-codec").textContent = input.codec || "—";
  el("input-rate").textContent = bitrate(input.bitrate);
  traceInput(input.bitrate || 0);
  el("input-uptime").textContent = duration(input.uptime);
  const session = el<HTMLButtonElement>("session");
  session.disabled = false;
  session.classList.toggle("armed", s.armed);
  session
    .querySelector("use")
    ?.setAttribute("href", s.armed ? "#ic-stop" : "#ic-play");
  el("session-label").textContent = s.armed
    ? I18n.t("停止转推")
    : I18n.t("启动转推");
  let enabled =
    Destinations.enabledCount() +
    Number(!!s.twitcasting?.enabled) +
    Number(!!s.chzzk?.enabled) +
    Number(!!s.cime?.enabled) +
    Number(!!s.vklive?.enabled) +
    Number(!!s.kickOutput?.enabled);
  for (const t of cfg.targets) {
    const p = t.id;
    if (!platforms.includes(p)) continue;
    const partner =
      p === "bilibili" && s.biliLive?.revision ? s.biliLive : undefined;
    const targetOn = partner ? partner.enabled : t.enabled;
    if (targetOn) enabled++;
    const out = s.outputs?.[p],
      chat = s.chats?.[p];
    const defaultLabel = {
      youtube: "YouTube Live",
      bilibili: "哔哩哔哩直播",
      twitch: "Twitch",
    }[p];
    el(p + "-label").textContent =
      t.label && t.label !== defaultLabel ? t.label : I18n.t(defaultLabel);
    const configured = partner
      ? I18n.t(BiliLive.caption(partner))
      : s.setups?.[p]?.ingestSaved || (t.has?.ingestURL && t.has?.streamKey)
        ? I18n.t("推流地址和密钥已保存")
        : t.has?.ingestURL
          ? I18n.t("推流地址已保存")
          : I18n.t("待设置推流地址");
    el(p + "-configured").textContent =
      (t.label && t.label !== defaultLabel ? names[p] + " · " : "") +
      configured;
    pill(el(p + "-output"), out?.state ?? "DISABLED");
    el(p + "-retry").textContent = out?.retries
      ? I18n.f("已重试 {0} 次", out.retries)
      : "";
    el(p + "-media-error").textContent = [
      I18n.t(out?.error || ""),
      out?.plainRTMP ? I18n.t("明文 RTMP 连接") : "",
    ]
      .filter(Boolean)
      .join(" · ");
    el(p + "-rate").textContent = bitrate(out?.bitrate);
    el(p + "-bytes").textContent = bytes(out?.bytesSent ?? 0);
    const toggle = el<HTMLButtonElement>(p + "-toggle");
    toggle.disabled =
      !!partner &&
      (partner.stage !== "live" || (!partner.enabled && !!partner.detail));
    toggle.textContent = targetOn ? I18n.t("停用") : I18n.t("启用");
    const ch = chat?.state || "DISCONNECTED";
    const navState = el(p + "-nav-state");
    navState.dataset.state = ch;
    navState.title = labelState(ch);
    const light = el(p + "-summary-light");
    light.dataset.state = ch;
    light.title = names[p] + " · " + labelState(ch);
    if (dialog.open && editing === p) {
      const authState = el("auth-status");
      if (authState)
        authState.textContent = [labelState(ch), I18n.t(chat?.detail || "")]
          .filter(Boolean)
          .join(" · ");
    }
  }
  el("uplink").textContent =
    input.bitrate > 0 && enabled > 0
      ? I18n.f(
          "{0} 路输出预计占用 {1} 上行，建议可用上行至少 {2}。",
          enabled,
          bitrate(input.bitrate * enabled),
          bitrate(input.bitrate * enabled * 1.3),
        )
      : I18n.t(
          "6 Mbps × 3 路输出约需 18 Mbps 上行，建议预留至 24 Mbps。各平台的开播状态请在创作中心确认。",
        );
  ChatViews.emoteSession(s.emoteSession, s.emoteRevision);
  const connected = Object.values(s.chats ?? {}).filter(
    (v) => v?.state === "CONNECTED",
  ).length;
  const available = new Set([...platforms, ...Object.keys(s.extraRooms ?? {})])
    .size;
  el("chat-connected").textContent = String(connected);
  el("chat-total").textContent = "/ " + available;
  el("chat-summary").textContent = connected
    ? I18n.t("正在接收聊天")
    : I18n.t("等待房间连接");
  const outputs = Object.values(s.outputs ?? {});
  el("outputs-live").textContent = String(
    outputs.filter((v) => v?.state === "PUBLISHING").length,
  );
  const sum = outputs.reduce((total, o) => total + (o?.bitrate || 0), 0);
  el("aggregate-rate").textContent = sum > 0 ? bitrate(sum) : "";
  el("aggregate-rate").title = I18n.t("总发送速率");
  el("output-summary").textContent = I18n.f("已启用 {0} 个推流目标", enabled);
  // Recognize the dedicated Twitch target only. Keep private ingest
  // addresses out of the browser and never infer a service from its label.
  const reminder = el<HTMLDetailsElement>("twitch-simulcast");
  reminder.hidden = !(
    enabled > 1 && cfg.targets.some((t) => t.id === "twitch" && t.enabled)
  );
  if (reminder.hidden) reminder.open = false;
  ChatViews.mixCapability(s.youtubeMixSession, s.youtubeMixUntil);
  ChatViews.mixSource(s.youtubeMixCandidate);
  ChatViews.status(s.chats);
  OperatorControls.update(s);
  Destinations.status(s.outputs);
  RoomSetup.update(s);
  BiliLive.update(s.biliLive);
  ExtraRooms.update(s);
}
async function refresh() {
  const [c, s] = await Promise.all([
    http<Config>("/api/config"),
    http<Status>("/api/status"),
  ]);
  if (cfg && cfg.profileID !== c.profileID) {
    ChatViews.snapshot([]);
    location.reload();
    return;
  }
  cfg = c;
  if (typeof c.sessionOnly === "boolean") sessionOnly = c.sessionOnly;
  render(s);
}
function listen() {
  source = new EventSource("/api/events");
  source.onopen = () => {
    el("ui-connection").className = "connection online";
    el("ui-connection").textContent = I18n.t("本机已连接");
  };
  source.onerror = () => {
    ChatViews.transportLost();
    el("ui-connection").className = "connection stale";
    el("ui-connection").textContent = I18n.t("连接中断 · 等待重连");
  };
  source.addEventListener("snapshot", (e) => {
    const history = JSON.parse(e.data) as RoomEvent[];
    if (Array.isArray(history)) {
      ChatViews.snapshot(history);
      ExtraRooms.history(history);
    }
  });
  source.addEventListener("chat", (e) => {
    const item: RoomEvent = JSON.parse(e.data);
    if (!validRoomEvent(item)) return;
    if (primaryEvent(item)) ChatViews.append(item);
    else ExtraRooms.push(item);
  });
  source.addEventListener("status", (e) => {
    const status: Status = JSON.parse(e.data);
    render(status);
    if (status.configRevision && cfg?.revision !== status.configRevision)
      void syncConfig();
  });
}

function settingsStale() {
  el("reload-settings").hidden = false;
  // A key produced here may have been replaced from another window.
  const key = form.querySelector<HTMLInputElement>("#generated-obs-key");
  if (key) {
    key.value = "";
    const copy = key.parentElement?.querySelector("button");
    if (copy) copy.disabled = true;
  }
  return new Error(I18n.t("设置已更新，请载入最新设置后再操作。"));
}

async function syncConfig() {
  if (syncingConfig || savingForm || !cfg) return;
  const previous = cfg;
  syncingConfig = true;
  try {
    const next = await http<Config>("/api/config");
    if (
      savingForm ||
      cfg !== previous ||
      !next.revision ||
      previous.revision === next.revision
    )
      return;
    if (previous.profileID !== next.profileID) {
      location.reload();
      return;
    }
    cfg = next;
    if (dialog.open && openedRevision !== next.revision) {
      const edited = (c: Config) =>
        editing === "obs"
          ? [c.port, c.obsRevision]
          : c.targets.find((t) => t.id === editing);
      // An edit to an unrelated platform should not disturb this form.
      if (
        openedRevision === previous.revision &&
        JSON.stringify(edited(previous)) === JSON.stringify(edited(next))
      ) {
        openedRevision = next.revision;
      } else if (!dirtyForm) {
        const scroll = dialog.scrollTop;
        openSettings(editing);
        dialog.scrollTop = scroll;
      } else {
        problem(settingsStale());
      }
    }
    render(statusData);
  } catch (err) {
    problem(err);
  } finally {
    syncingConfig = false;
  }
}

function youtubeChatPopout(raw: string): string {
  const valid = (value: string) => /^[a-zA-Z0-9_-]{11}$/.test(value);
  let id = raw.trim();
  if (!valid(id)) {
    let url: URL;
    try {
      url = new URL(id);
    } catch {
      return "";
    }
    if (url.protocol !== "https:" || url.username || url.password || url.port)
      return "";
    const path = url.pathname.replace(/^\/|\/$/g, "");
    const ids = url.searchParams.getAll("v");
    if (ids.length > 1) return "";
    if (url.hostname === "youtu.be") id = path;
    else if (
      [
        "www.youtube.com",
        "youtube.com",
        "m.youtube.com",
        "music.youtube.com",
      ].includes(url.hostname)
    ) {
      if (path === "watch" || path === "live_chat") id = ids[0] ?? "";
      else if (/^(live|embed|shorts)\//.test(path))
        id = path.slice(path.indexOf("/") + 1);
      else return "";
    } else return "";
    if (ids.length && id !== ids[0]) return "";
  }
  return valid(id)
    ? "https://www.youtube.com/live_chat?is_popout=1&v=" + id
    : "";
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
    notify(I18n.t("已复制到剪贴板。"), true);
  } catch {
    throw new Error(I18n.t("浏览器未允许复制，请选中内容后手动复制。"));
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
  const b = button(I18n.t("复制"), async () => {
    await copy(field.value);
    b.textContent = I18n.t("已复制");
  });
  b.disabled = !value;
  row.append(field, b);
  lab.append(row);
  root.append(lab);
  return { field, b };
}
function buildOBS(root: HTMLElement) {
  el("dialog-title").textContent = I18n.t("OBS 接入设置");
  root.append(
    node(
      "p",
      "help",
      I18n.t(
        "在 OBS 的「设置 → 直播」选择「自定义」服务，使用下方服务器和本地推流密钥。视频选择 H.264，音频选择 AAC-LC，建议关键帧间隔 2 秒。",
      ),
    ),
  );
  copyRow(root, I18n.t("服务器"), statusData.obsURL);
  const { field: key, b } = copyRow(root, I18n.t("本地推流密钥"), "", true);
  key.id = "generated-obs-key";
  key.placeholder = I18n.t("已隐藏，重新生成后可复制");
  const generate = button(I18n.t("生成并替换密钥"), async () => {
    if (!confirm(I18n.t("生成新密钥后，OBS 需更新推流密钥。继续生成？")))
      return;
    if (savingForm) throw new Error(I18n.t("请等待设置保存完成。"));
    const generation = settingsGeneration;
    savingForm = true;
    let r: { key: string; revision: string };
    try {
      r = await http<typeof r>("/api/ingest/rotate", "POST", {
        sessionOnly: input("sessionOnly").checked,
      });
    } finally {
      savingForm = false;
    }
    if (!dialog.open || generation !== settingsGeneration) return;
    cfg = { ...cfg, revision: r.revision, obsRevision: r.revision };
    openedRevision = r.revision;
    key.value = r.key;
    b.disabled = false;
    b.textContent = I18n.t("复制");
    key.placeholder = "";
    generate.textContent = I18n.t("重新生成密钥");
  });
  root.append(
    generate,
    node("p", "help", I18n.t("新密钥仅在本次打开设置时可复制。")),
  );
  const port = field(
    root,
    "port",
    I18n.t("本地接入端口"),
    String(cfg.port),
    I18n.t("修改端口前请停止转推。"),
    "number",
  );
  port.min = "1";
  port.max = "65535";
  port.required = true;
  checkbox(root, "sessionOnly", I18n.t("新密钥仅用于本次运行"), sessionOnly);
}
const secrets: Record<Platform, string[]> = {
  youtube: ["ingestURL", "streamKey", "clientSecret", "apiKey"],
  twitch: ["ingestURL", "streamKey"],
  bilibili: [
    "ingestURL",
    "streamKey",
    "accessKey",
    "accessSecret",
    "identityCode",
    "webToken",
    "webEndpoint",
    "sessdata",
    "buvid3",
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
  f.placeholder = t.has?.[key]
    ? t.oauthIngest?.[key]
      ? I18n.t("授权取得 · 留空保留原值")
      : I18n.t("已保存 · 留空保留原值")
    : I18n.t("尚未设置");
  return f;
}
function confirmAccountChange(t?: Target) {
  return (
    !t?.oauthIngest ||
    !Object.values(t.oauthIngest).some(Boolean) ||
    confirm(
      I18n.t(
        "更改应用 ID 或成功重新授权会清除旧授权取得的推流信息，并停用该路转推。请重新核对频道后再启用。继续吗？",
      ),
    )
  );
}
async function saveSettings(newGrant = false) {
  if (savingForm) throw new Error(I18n.t("请等待设置保存完成。"));
  savingForm = true;
  try {
    await commitSettings(newGrant);
  } finally {
    savingForm = false;
  }
}
async function commitSettings(newGrant: boolean) {
  const generation = settingsGeneration;
  const checkDialog = () => {
    if (settingsGeneration !== generation || !dialog.open)
      throw new Error(I18n.t("设置窗口已更改，请重新执行此操作。"));
  };
  const latest = await http<Config>("/api/config");
  checkDialog();
  if (cfg.profileID !== latest.profileID) {
    location.reload();
    throw new Error(I18n.t("当前直播方案已更改，请重新打开设置"));
  }
  if (openedRevision && latest.revision !== openedRevision)
    throw settingsStale();
  sessionOnly = input("sessionOnly").checked;
  latest.expectedRooms = Object.fromEntries(
    latest.targets.map((t) => [t.id, t.room]),
  );
  latest.sessionOnly = sessionOnly;
  if (editing === "obs") latest.port = Number(input("port").value);
  else {
    const t = latest.targets.find((x) => x.id === editing)!;
    if (t.room !== openedRoom)
      throw new Error(I18n.t("直播间已更改，请重新打开平台设置。"));
    t.label = input("label").value.trim();
    t.enabled = input("enabled").checked;
    t.room = input("room").value.trim();
    t.mode = el<HTMLSelectElement>("protocol-mode")?.value || "official";
    t.autoLive =
      input("autoLive").checked && !(editing === "youtube" && t.mode === "web");
    if (editing !== "youtube")
      t.directReadApproved = input("directReadApproved").checked;
    if (editing !== "bilibili") {
      t.sendEnabled = input("sendEnabled").checked;
      t.ingestAccess = input("ingestAccess").checked;
    }
    if (editing === "youtube") {
      t.restFallback = input("restFallback").checked;
      t.publicAPIKey = input("publicAPIKey").checked;
    }
    if (editing === "bilibili") {
      t.appID = input("appID").value.trim();
      t.approved = input("approved").checked;
    } else {
      const clientID = input("clientID").value.trim();
      if ((newGrant || t.clientID !== clientID) && !confirmAccountChange(t))
        throw new Error(I18n.t("已取消保存，授权与推流信息保持不变。"));
      t.clientID = clientID;
    }
    t.secrets = {};
    for (const name of secrets[editing]) {
      const box = input(name);
      if (box?.value && !box.disabled && !box.closest("[hidden]"))
        t.secrets[name] = box.value;
    }
  }
  const saved = await http<{ revision: string }>("/api/config", "PUT", latest);
  checkDialog();
  if (editing !== "obs") {
    openedRoom = latest.targets.find((t) => t.id === editing)!.room;
    for (const name of secrets[editing]) {
      const box = input(name);
      if (box?.value) {
        box.value = "";
        box.placeholder = I18n.t("已保存 · 留空保留原值");
      }
    }
  }
  await refresh();
  checkDialog();
  if (saved.revision && saved.revision !== cfg.revision) throw settingsStale();
  openedRevision = cfg.revision;
  dirtyForm = false;
  // Use the normalized ID after saving a pasted URL in the settings dialog.
  if (editing !== "obs") {
    const canonical = cfg.targets.find((t) => t.id === editing)!.room;
    if (input("room").value.trim() === openedRoom)
      input("room").value = canonical;
    openedRoom = canonical;
  }
}
async function authorizeDevice(p: Platform) {
  await saveSettings(true);
  await http(`/api/auth/${p}/device`, "POST", { sessionOnly });
  el("auth-info").textContent = I18n.t("请在系统浏览器中完成平台授权。");
}
function buildTarget(root: HTMLElement, p: Platform) {
  const t = cfg.targets.find((x) => x.id === p)!;
  el("dialog-title").textContent = names[p] + I18n.t(" 设置");
  const media = group(root, I18n.t("推流"));
  field(media, "label", I18n.t("显示名称"), t.label || names[p]);
  checkbox(media, "enabled", I18n.t("启动转推时启用此目标"), t.enabled);
  secretField(
    media,
    t,
    "ingestURL",
    I18n.t("平台推流地址"),
    I18n.t("从该平台创作中心复制 RTMP 或 RTMPS 地址。"),
  );
  secretField(media, t, "streamKey", I18n.t("平台推流密钥"));
  Destinations.bindPaste(p, input("ingestURL"), input("streamKey"));
  if (p === "bilibili") {
    media.append(
      node(
        "p",
        "help",
        I18n.t("自动取流需平台合作接入。请粘贴创作中心的推流地址。"),
      ),
    );
    const center = node("a", "help", I18n.t("打开哔哩哔哩直播中心"));
    center.href = "https://link.bilibili.com/p/center/index";
    center.target = "_blank";
    center.rel = "noopener noreferrer";
    media.append(center);
    BiliLive.mount(media);
  } else {
    const setup = button(
      I18n.t("授权并获取推流码"),
      () => RoomSetup.authorize(p, true),
      "authorize-ingest",
    );
    setup.className = "save";
    media.append(setup);
  }
  const progress = idNode("div", "setup-progress", "help");
  progress.setAttribute("role", "status");
  media.append(progress);
  const chat = group(root, I18n.t("弹幕与聊天"));
  const mode = node("select");
  mode.id = "protocol-mode";
  for (const protocol of t.protocols) {
    const op = node("option", "", I18n.t(protocol.label));
    op.value = protocol.id;
    mode.append(op);
  }
  mode.value = t.mode || "official";
  const modeField = node("label", "field", I18n.t("接入协议"));
  modeField.append(mode);
  chat.append(modeField);
  const protocolHint = node(
    "p",
    "help",
    I18n.t(
      "只读直连可见的字段取决于房间权限。平台拒绝连接时，请核对授权或手动选择官方协议。",
    ),
  );
  chat.append(protocolHint);
  const syncProtocol = () => {
    protocolHint.hidden = mode.value === "official";
  };
  mode.addEventListener("change", syncProtocol);
  checkbox(
    chat,
    "autoLive",
    I18n.t("自动等待自己频道开播并连接聊天"),
    !!t.autoLive,
  );
  if (p !== "youtube") {
    const direct = checkbox(
      chat,
      "directReadApproved",
      p === "twitch"
        ? I18n.t(
            "访客 IRC：我已取得 Twitch 对此客户端匿名读取该频道的事先书面许可。",
          )
        : I18n.t(
            "Web 直连或开播查询：我已取得哔哩哔哩对本客户端读取该房间数据的书面许可。",
          ),
      !!t.directReadApproved,
    );
    const showDirect = () => {
      direct.parentElement!.hidden = mode.value === "official";
    };
    mode.addEventListener("change", showDirect);
    chat.addEventListener("input", (e) => {
      if ((e.target as HTMLInputElement).name === "room")
        direct.checked = false;
    });
    showDirect();
  }
  syncProtocol();
  if (p === "bilibili") {
    field(
      chat,
      "room",
      I18n.t("直播间号"),
      t.room,
      I18n.t("选填。填写后将核对主播身份码授权的直播间。"),
    );
    field(chat, "appID", I18n.t("开放平台应用 ID"), t.appID);
    secretField(chat, t, "accessKey", "Access Key ID");
    secretField(chat, t, "accessSecret", "Access Key Secret");
    secretField(chat, t, "identityCode", I18n.t("主播身份码"));
    secretField(chat, t, "webEndpoint", I18n.t("获准直连的 WSS 地址（可选）"));
    secretField(chat, t, "webToken", I18n.t("配套的短期房间令牌（可选）"));
    const getCode = node("a", "help", I18n.t("去哔哩哔哩获取主播身份码"));
    getCode.href = "https://play-live.bilibili.com/";
    getCode.target = "_blank";
    getCode.rel = "noreferrer";
    chat.append(getCode);
    const approved = checkbox(
      chat,
      "approved",
      I18n.t("我的开放平台应用已获准在个人客户端接入该主播的直播间。"),
      t.approved,
    );
    secretField(
      chat,
      t,
      "sessdata",
      "SESSDATA",
      I18n.t("可选。仅使用你本人用于此直播间的账号 Cookie。"),
    );
    secretField(
      chat,
      t,
      "buvid3",
      "buvid3",
      I18n.t("可选。使用同一浏览器会话中的设备 Cookie。"),
    );
    const showOfficial = () => {
      const web = mode.value === "web";
      for (const key of [
        "appID",
        "accessKey",
        "accessSecret",
        "identityCode",
        "approved",
      ])
        input(key).parentElement!.hidden = web;
      for (const key of ["webEndpoint", "webToken", "sessdata", "buvid3"])
        input(key).parentElement!.hidden = !web;
      getCode.hidden = web;
      const roomHint =
        input("room").parentElement?.querySelector<HTMLElement>(".field-hint");
      if (roomHint) roomHint.hidden = web;
    };
    mode.addEventListener("change", showOfficial);
    showOfficial();
  } else {
    const room = field(
      chat,
      "room",
      p === "youtube"
        ? I18n.t("直播视频 ID 或链接")
        : I18n.t("自己的 Twitch 频道"),
      t.room,
    );
    field(
      chat,
      "clientID",
      p === "youtube"
        ? I18n.t("Google 桌面应用客户端 ID")
        : I18n.t("Twitch 公开客户端 ID"),
      t.clientID,
      p === "twitch"
        ? I18n.f(
            "在 Twitch 开发者控制台登记此回调地址：{0}",
            `http://localhost:${location.port || "80"}/oauth/twitch`,
          )
        : "",
    );
    if (p === "youtube")
      secretField(
        chat,
        t,
        "clientSecret",
        I18n.t("Google 桌面应用客户端密钥"),
        I18n.t("如 Google 项目提供客户端密钥，请在此填写。"),
      );
    checkbox(
      chat,
      "sendEnabled",
      I18n.t("允许我主动发送聊天（需重新授权）"),
      !!t.sendEnabled,
    );
    checkbox(
      chat,
      "ingestAccess",
      I18n.t("允许读取本频道的推流接入点与密钥"),
      !!t.ingestAccess,
    );
    if (p === "youtube") {
      const popout = node("a", "", I18n.t("在 YouTube 打开原生聊天"));
      popout.target = "_blank";
      popout.rel = "noopener noreferrer";
      popout.referrerPolicy = "no-referrer";
      const updatePopout = () => {
        const url = youtubeChatPopout(room.value);
        if (url) popout.href = url;
        else popout.removeAttribute("href");
        popout.hidden = !url;
      };
      room.addEventListener("input", updatePopout);
      updatePopout();
      chat.append(popout);
      checkbox(
        chat,
        "restFallback",
        I18n.t("gRPC 不可用时改用官方 REST 轮询"),
        !!t.restFallback,
      );
      checkbox(
        chat,
        "publicAPIKey",
        I18n.t("公开自有直播使用项目 API Key 读取（仍核对 OAuth 归属）"),
        !!t.publicAPIKey,
      );
      secretField(chat, t, "apiKey", "Google API Key");
      chat.append(
        button(I18n.t("查找我的直播场次"), async () => {
          await saveSettings();
          const list = await http<
            { id: string; title: string; status: string }[]
          >("/api/youtube/broadcasts", "POST");
          if (!list?.length)
            throw new Error(I18n.t("没有找到正在直播或预约的场次"));
          chat.querySelector(".broadcast-picker")?.remove();
          const picker = node("div", "broadcast-picker"),
            box = node("select");
          for (const show of list) {
            const o = node("option", "", show.title + " · " + show.status);
            o.value = show.id;
            box.append(o);
          }
          picker.append(
            box,
            button(I18n.t("使用此场次"), async () => {
              room.value = box.value;
              updatePopout();
              await saveSettings();
              picker.remove();
            }),
          );
          chat.append(picker);
        }),
      );
    }
    chat.append(
      button(I18n.t("从平台读取推流信息"), async () => {
        if (!input("ingestAccess").checked)
          throw new Error(I18n.t("请先勾选允许读取推流信息"));
        if (
          !confirm(
            I18n.t(
              "确认替换已保存的推流地址和密钥？正在运行的转推不会自动换台，请停用后再启用以使用新设置。",
            ),
          )
        )
          return;
        await saveSettings();
        await http("/api/platform/ingest", "POST", {
          platform: p,
          video: input("room").value,
          sessionOnly,
        });
        await refresh();
        openSettings(p);
      }),
    );
  }
  checkbox(
    root,
    "sessionOnly",
    I18n.t("新输入的凭据和授权令牌仅用于本次运行"),
    sessionOnly,
  );
  const actions = node("div", "setting-actions");
  const privacy = node(
    "a",
    "help platform-privacy",
    I18n.t("本机数据使用与撤销授权"),
  );
  privacy.href = "/privacy";
  privacy.target = "_blank";
  privacy.rel = "noreferrer";
  chat.append(privacy);
  if (p !== "bilibili") {
    actions.append(
      button(I18n.t("保存并授权"), () => RoomSetup.authorize(p, false)),
    );
    if (p === "twitch")
      actions.append(
        button(I18n.t("设备码授权"), async () => authorizeDevice(p)),
      );
    actions.append(
      button(I18n.t("撤销授权"), async () => {
        if (
          !confirm(
            I18n.t(
              "撤销此平台授权？将断开聊天并清除本机消息。如有自动取得的推流信息，会立即停用该路转推并清除自动取得的字段，即使平台暂时无法确认。手填值与旧版未标记的值会保留。",
            ),
          )
        )
          return;
        await http(`/api/auth/${p}/revoke`, "POST");
        await refresh();
        openSettings(p);
      }),
    );
  }
  actions.append(
    button(I18n.t("清除此平台凭据"), async () => {
      if (!confirm(I18n.t("清除此平台已保存的推流和聊天凭据？"))) return;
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
  if (p === "youtube") {
    const webHint = node(
      "p",
      "help",
      I18n.t(
        "网页模式只读公开直播聊天，无需 OAuth 或 API Key。可填写直播视频 ID、@频道、channel/UC…、c/名称或 user/名称。",
      ),
    );
    modeField.after(webHint);
    const roomLabel = input("room").parentElement!;
    const syncYouTube = () => {
      const web = mode.value === "web";
      webHint.hidden = !web;
      protocolHint.hidden = true;
      roomLabel.firstChild!.textContent = web
        ? I18n.t("直播视频 ID 或频道")
        : I18n.t("直播视频 ID 或链接");
      for (const key of [
        "clientID",
        "clientSecret",
        "apiKey",
        "publicAPIKey",
        "restFallback",
        "autoLive",
        "sendEnabled",
        "ingestAccess",
      ])
        input(key).parentElement!.hidden = web;
      for (const target of chat.querySelectorAll<HTMLElement>(
        "button,.broadcast-picker",
      ))
        target.hidden = web;
      for (const b of [...actions.querySelectorAll("button")].slice(0, -1))
        b.hidden = web;
      el("authorize-ingest").hidden = web;
    };
    mode.addEventListener("change", syncYouTube);
    syncYouTube();
  }
}
function openSettings(which: Platform | "obs") {
  ++settingsGeneration;
  editing = which;
  dirtyForm = false;
  openedRevision = cfg.revision;
  el("reload-settings").hidden = true;
  openedRoom = cfg.targets.find((t) => t.id === which)?.room || "";
  const body = el("settings-body");
  body.replaceChildren();
  el("settings-error").textContent = "";
  el("settings-error").hidden = true;
  if (which === "obs") buildOBS(body);
  else buildTarget(body, which);
  if (statusData?.liveCheck) {
    input("sessionOnly").checked = true;
    input("sessionOnly").disabled = true;
  }
  if (!dialog.open) dialog.showModal();
  el("save-settings").textContent =
    which !== "obs" && RoomSetup.continuing(which)
      ? I18n.t("保存并连接聊天")
      : I18n.t("保存设置");
  if (statusData) RoomSetup.update(statusData);
}
dialog.addEventListener("close", () => {
  ++settingsGeneration;
  RoomSetup.closed();
  el("settings-body").replaceChildren();
});
el("close-settings").addEventListener("click", () => dialog.close());
el("reload-settings").addEventListener("click", async () => {
  if (
    dirtyForm &&
    !confirm(I18n.t("载入最新设置将放弃当前未保存的修改。继续吗？"))
  )
    return;
  const generation = settingsGeneration;
  try {
    await refresh();
    if (dialog.open && generation === settingsGeneration) openSettings(editing);
  } catch (err) {
    problem(err);
  }
});
form.addEventListener("submit", async (e) => {
  e.preventDefault();
  const b = el<HTMLButtonElement>("save-settings");
  b.disabled = true;
  try {
    await saveSettings();
    if (!(await RoomSetup.saved())) return;
    dialog.close();
    notify(I18n.t("设置已保存。"), true);
  } catch (err) {
    problem(err);
  } finally {
    b.disabled = false;
  }
});
function closeNavigation() {
  const drawer = el<HTMLDialogElement>("nav-drawer");
  if (drawer.open) drawer.close();
}
function showWorkspace(section: "chat" | "destinations") {
  closeNavigation();
  for (const id of ["chat", "destinations"] as const) {
    el("workspace-" + id).hidden = section !== id;
    const entry = document.querySelector(`[data-workspace="${id}"]`)!;
    if (section === id) entry.setAttribute("aria-current", "page");
    else entry.removeAttribute("aria-current");
  }
  const title = el("workspace-title");
  title.textContent =
    section === "chat" ? I18n.t("直播工作台") : I18n.t("推流目标");
  window.scrollTo(0, 0);
  title.focus({ preventScroll: true });
}
function mountNavigation() {
  const drawer = el<HTMLDialogElement>("nav-drawer"),
    nav = el("nav-body");
  const toggle = el<HTMLButtonElement>("nav-open");
  const narrow = matchMedia("(max-width: 920px)");
  const position = () => {
    if (!narrow.matches) closeNavigation();
    (narrow.matches ? drawer : el("desktop-nav")).append(nav);
  };
  narrow.addEventListener("change", position);
  position();
  const compactTools = matchMedia("(max-width: 1120px)");
  const fitTools = () => {
    el<HTMLDetailsElement>("chat-controls").open = !compactTools.matches;
  };
  compactTools.addEventListener("change", fitTools);
  fitTools();
  toggle.addEventListener("click", () => {
    drawer.showModal();
    toggle.setAttribute("aria-expanded", "true");
    el("nav-close").focus();
  });
  drawer.addEventListener("close", () =>
    toggle.setAttribute("aria-expanded", "false"),
  );
  drawer.addEventListener("click", (event) => {
    if (event.target !== drawer) return;
    const rect = drawer.getBoundingClientRect();
    if (
      event.clientX > rect.right ||
      event.clientX < rect.left ||
      event.clientY < rect.top ||
      event.clientY > rect.bottom
    )
      closeNavigation();
  });
  el("nav-close").addEventListener("click", closeNavigation);
  for (const section of ["chat", "destinations"] as const)
    document
      .querySelector(`[data-workspace="${section}"]`)
      ?.addEventListener("click", () => showWorkspace(section));
  el("output-jump").addEventListener("click", () =>
    showWorkspace("destinations"),
  );
  const preferences = el<HTMLDialogElement>("preferences");
  el("preferences-open").addEventListener("click", () => {
    closeNavigation();
    preferences.showModal();
  });
  el("preferences-close").addEventListener("click", () => preferences.close());
}
async function boot() {
  mountNavigation();
  const fragment = new URLSearchParams(location.hash.slice(1));
  const token = fragment.get("token");
  if (location.hash) history.replaceState(null, "", location.pathname);
  if (token) {
    try {
      csrf = (await http<{ csrf: string }>("/api/bootstrap", "POST", { token }))
        .csrf;
    } catch (e) {
      dockPairing();
      throw e;
    }
  } else {
    const auth = await fetch("/api/status", {
      credentials: "same-origin",
      cache: "no-store",
    });
    if (auth.status === 401) {
      dockPairing();
      return;
    }
    if (!auth.ok) throw new Error(I18n.t("本机控制台暂时不可用"));
  }
  createRows();
  RoomSetup.mount();
  ChatViews.mount(
    el("chat-lanes"),
    document.querySelector<HTMLElement>(".chat-tools")!,
    async (id, op) => {
      const check =
        id === "bilibili" && op === "connect" && statusData.biliProjectCheck;
      if (check) {
        if (
          confirm(
            I18n.t(
              "已经在哔哩哔哩开放平台确认上次互动场次已结束，继续连接吗？",
            ),
          )
        ) {
          await http("/api/chat/bilibili/resume", "POST", {
            biliProjectCheck: check,
          });
        }
        return;
      }
      await http(`/api/chat/${id}/${op}`, "POST", { sessionOnly });
    },
    refresh,
    problem,
  );
  await refresh();
  listen();
  action(el<HTMLButtonElement>("setup-obs"), async () => openSettings("obs"));
  action(el<HTMLButtonElement>("session"), async () => {
    await http(`/api/session/${statusData.armed ? "stop" : "start"}`, "POST");
    await refresh();
  });
  action(el<HTMLButtonElement>("exit"), async () => {
    if (!confirm(I18n.t("退出直播台并停止所有转推和弹幕连接？"))) return;
    await http("/api/exit", "POST");
    source?.close();
    document
      .querySelectorAll("button,select")
      .forEach((n) => ((n as HTMLButtonElement).disabled = true));
    el("ui-connection").textContent = I18n.t("已退出");
    el("ui-connection").className = "connection";
    notify(I18n.t("直播台已退出，可以关闭此页面。"), true);
  });
  OperatorControls.mount();
  Destinations.init();
}
function dockPairing() {
  if (el("dock-pair")) return;
  const box = node("form", "group");
  box.id = "dock-pair";
  const text = field(
    box,
    "ticket",
    I18n.t("本机控制台配对链接"),
    "",
    I18n.t("在已登录的直播工具 → OBS 联动中复制一次性配对链接。"),
    "password",
  );
  const submit = node("button", "save", I18n.t("配对此窗口"));
  submit.type = "submit";
  box.append(submit);
  document.querySelector("main")?.prepend(box);
  box.onsubmit = async (e) => {
    e.preventDefault();
    try {
      const url = new URL(text.value);
      if (url.origin !== location.origin || url.pathname !== "/")
        throw new Error(I18n.t("请使用本机控制台生成的配对链接"));
      const value = new URLSearchParams(url.hash.slice(1)).get("token");
      text.value = "";
      if (!value) throw new Error(I18n.t("链接缺少一次性配对码"));
      await http("/api/bootstrap", "POST", { token: value });
      location.reload();
    } catch (err) {
      problem(err);
    }
  };
}
boot().catch(problem);
