namespace OperatorControls {
  type Floating = {
    open: boolean;
    editable: boolean;
    allowCapture: boolean;
    monitor: number;
    theme: string;
    opacity: number;
    fontSize: number;
    hotkeyAvailable?: boolean;
    raiseAvailable?: boolean;
    style?: ReturnType<typeof ChatViews.overlayStyle>;
  };
  type OverlayState = {
    supported: boolean;
    youtubeMix: boolean;
    windows: Record<string, Floating>;
    monitors: { id: number; name: string }[];
  };
  type Studio = {
    connected: boolean;
    linked: boolean;
    port?: number;
    detail?: string;
  };
  type Prefs = {
    armOnLaunch: boolean;
    chatOnArm: boolean;
    chatOnInput: boolean;
  };
  type Tab = "obs" | "overlay" | "tools" | "profiles" | "chat";
  type ReleaseInfo = { current: string; latest: string; url: string };
  const releaseWatchKey = "multistream.release-notices";

  function releaseWatchEnabled(): boolean {
    try {
      return localStorage.getItem(releaseWatchKey) === "on";
    } catch {
      return false;
    }
  }

  async function checkReleaseOnOpen() {
    if (!releaseWatchEnabled()) return;
    try {
      const now = Date.now();
      const lastCheck = Number(localStorage.getItem(releaseWatchKey + ".time"));
      if (lastCheck <= now && now - lastCheck < 24 * 60 * 60 * 1000) return;
      localStorage.setItem(releaseWatchKey + ".time", String(now));
      const r = await http<ReleaseInfo>("/api/release/check", "POST");
      const lastTag = localStorage.getItem(releaseWatchKey + ".tag");
      if (!releaseWatchEnabled()) return;
      localStorage.setItem(releaseWatchKey + ".tag", r.latest);
      if (r.latest === lastTag || r.latest === r.current) return;
      notify(I18n.f("GitHub 最新发布 {0}。 ", r.latest), true);
      const link = node("a", "", I18n.t("查看发布说明"));
      link.href = r.url;
      link.target = "_blank";
      link.rel = "noreferrer";
      el("notice").append(link);
    } catch {
      // A background check is optional. The manual check reports errors.
    }
  }
  let studio: Studio = { connected: false, linked: false };
  let available = false;
  let panel: HTMLDialogElement, body: HTMLElement, message: HTMLElement;
  let statusLine: HTMLElement | undefined;
  let revision = 0;
  const sources: Record<string, string> = {
    youtube: "YouTube",
    bilibili: I18n.t("哔哩哔哩"),
    twitch: "Twitch",
    "bili-twitch": I18n.t("哔哩哔哩 + Twitch"),
  };
  const privateGroups: Record<string, string> = {
    "youtube-bilibili": "YouTube + " + sources.bilibili,
    "youtube-twitch": "YouTube + Twitch",
    "youtube-bilibili-twitch": "YouTube + " + sources["bili-twitch"],
  };
  const defaults: Floating = {
    open: false,
    editable: false,
    allowCapture: false,
    monitor: 0,
    theme: "dark",
    opacity: 86,
    fontSize: 16,
  };
  export const overlaySupported = () => available;
  export function update(s: Status) {
    studio = (s as Status & { studio?: Studio }).studio ?? studio;
    if (statusLine)
      statusLine.textContent = studio.connected
        ? I18n.f(
            "已绑定本机 OBS · 端口 {0}{1}",
            studio.port,
            studio.linked ? I18n.t(" · 推流联动已开启") : "",
          )
        : I18n.t(studio.detail || "") || I18n.t("尚未绑定 OBS");
  }
  function command(label: string, run: () => Promise<void>) {
    return button(label, async () => {
      message.textContent = "";
      try {
        await run();
      } catch (e) {
        message.textContent =
          e instanceof Error ? e.message : I18n.t("操作失败");
      }
    });
  }
  function field(label: string, control: HTMLElement) {
    const row = node("label", "field");
    row.append(node("span", "", label), control);
    return row;
  }
  function inputBox(type: string, value = "") {
    const el = node("input");
    el.type = type;
    el.value = value;
    if (type === "password") el.autocomplete = "new-password";
    return el;
  }
  function check(parent: HTMLElement, label: string, checked: boolean) {
    const el = inputBox("checkbox");
    el.checked = checked;
    const l = node("label", "check");
    l.append(el, document.createTextNode(label));
    parent.append(l);
    return el;
  }
  function selectBox(entries: [string, string][], value: string) {
    const box = node("select");
    for (const [k, v] of entries) {
      const o = node("option", "", v);
      o.value = k;
      box.append(o);
    }
    box.value = value;
    return box;
  }
  function actions(parent: HTMLElement, ...children: HTMLElement[]) {
    const row = node("div", "setting-actions");
    row.append(...children);
    parent.append(row);
  }
  export async function openOverlay(ids: Platform[]) {
    const sorted: Platform[] = ["youtube", "bilibili", "twitch"];
    const id =
      ids.length === 1
        ? ids[0]
        : ids.includes("youtube")
          ? sorted.filter((p) => ids.includes(p)).join("-")
          : ids.length === 2
            ? "bili-twitch"
            : "";
    if (!id || !available) throw new Error(I18n.t("该分组暂不支持桌面悬浮窗"));
    const s = await http<OverlayState>("/api/overlay");
    // Quick-open always requests the private default; capture opt-in is explicit in settings.
    const old = s.windows[id] ?? defaults;
    const { editable, monitor, theme, opacity, fontSize } = old;
    await http("/api/overlay/" + id, "POST", {
      open: true,
      editable,
      allowCapture: false,
      monitor,
      theme,
      opacity,
      fontSize,
      style: ChatViews.overlayStyle(),
    });
    const current = await http<OverlayState>("/api/overlay");
    notify(
      current.windows[id]?.hotkeyAvailable
        ? I18n.t("已打开桌面悬浮窗。Ctrl+Alt+F8 切换点击穿透与编辑。")
        : I18n.t("系统快捷键已被占用，可在这里切换编辑模式。"),
      true,
    );
  }
  function buildStudio() {
    const box = group(body, I18n.t("绑定本机 OBS"));
    statusLine = node("p", "help");
    box.append(statusLine);
    update(statusData);
    box.append(
      node(
        "p",
        "help",
        I18n.t(
          "在 OBS 的「工具 → WebSocket 服务器设置」启用服务器。绑定期间，密码只保存在本次连接使用的内存中。",
        ),
      ),
    );
    const port = inputBox("number", String(studio.port || 4455));
    port.min = "1";
    port.max = "65535";
    const password = inputBox("password");
    box.append(
      field(I18n.t("WebSocket 端口"), port),
      field(I18n.t("WebSocket 密码"), password),
    );
    const pairing = inputBox("password");
    box.append(
      field(I18n.t("或粘贴 OBS 连接二维码内容（obsws://…）"), pairing),
    );
    const picture = inputBox("file");
    picture.accept = "image/png,image/jpeg";
    box.append(field(I18n.t("选择 OBS 连接二维码图片（本机读取）"), picture));
    picture.onchange = async () => {
      const file = picture.files?.[0];
      if (!file) return;
      try {
        if (file.size > 4 * 1024 * 1024)
          throw new Error(I18n.t("二维码图片须小于等于 4 MiB"));
        const found = await http<{ port: number; password: string }>(
          "/api/obs/qr",
          "POST",
          file,
        );
        port.value = String(found.port);
        password.value = found.password;
        pairing.value = "";
        message.textContent = I18n.t(
          "已从图片填入端口与密码。请确认后绑定 OBS。",
        );
      } catch (e) {
        message.textContent =
          e instanceof Error ? e.message : I18n.t("操作失败");
      } finally {
        picture.value = "";
      }
    };
    const link = check(
      box,
      I18n.t("绑定时开启本机转推待命，并跟随 OBS 推流启停"),
      studio.linked,
    );
    actions(
      box,
      command(I18n.t("绑定 OBS"), async () => {
        await http("/api/obs/pair", "POST", {
          port: Number(port.value),
          password: password.value,
          pairing: pairing.value.trim(),
          link: link.checked,
        });
        password.value = "";
        pairing.value = "";
        await refresh();
        message.textContent = I18n.t("已连接本机 OBS。");
      }),
      command(I18n.t("解除绑定"), async () => {
        await http("/api/obs/unpair", "POST");
        await refresh();
      }),
    );
    actions(
      box,
      command(I18n.t("检查编码设置"), async () => {
        const r = await http<{
          videoEncoder?: string;
          audioEncoder?: string;
          keyframeSeconds?: number;
          warnings?: string[];
        }>("/api/obs/inspect", "POST");
        message.textContent = [
          I18n.f(
            "视频 {0}，音频 {1}，关键帧间隔 {2} 秒。",
            r.videoEncoder || I18n.t("未知"),
            r.audioEncoder || I18n.t("未知"),
            r.keyframeSeconds ?? I18n.t("未知"),
          ),
          ...(r.warnings ?? []).map(I18n.t),
        ].join("\n");
      }),
      command(I18n.t("写入 OBS 推流设置"), async () => {
        if (!confirm(I18n.t("将当前 OBS 推流服务替换为本机转推地址与密钥？")))
          return;
        await http("/api/obs/configure", "POST");
        message.textContent = I18n.t("已将本机服务器和密钥写入当前 OBS。");
      }),
    );
    const off = group(body, I18n.t("OBS 已关闭时"));
    off.append(
      node(
        "p",
        "help",
        I18n.t("Windows 标准安装可先预览当前配置，再备份并写入推流设置。"),
      ),
    );
    actions(
      off,
      command(I18n.t("预览当前 OBS Profile"), async () => {
        const profile = await http<{ id: string; name: string }>(
          "/api/obs/profile/preview",
          "POST",
        );
        if (
          !confirm(
            I18n.f(
              "当前 Profile 为「{0}」。备份原配置后写入本机推流地址和密钥？",
              profile.name,
            ),
          )
        )
          return;
        const r = await http<{ backup: string }>(
          "/api/obs/profile/write",
          "POST",
          { id: profile.id },
        );
        message.textContent = I18n.t("已写入。备份文件：") + r.backup;
      }),
    );
    const dock = group(body, I18n.t("OBS 浏览器停靠窗口"));
    dock.append(
      node(
        "p",
        "help",
        I18n.t(
          "在 OBS 的「停靠窗口 → 自定义浏览器停靠窗口」中添加本机控制台地址。首次打开时粘贴一次性配对链接。",
        ),
      ),
    );
    actions(
      dock,
      command(I18n.t("复制本机控制台地址"), () => copy(location.origin + "/")),
      command(I18n.t("复制一次性配对链接"), async () => {
        const v = await http<{ url: string }>("/api/dock/ticket", "POST");
        await copy(v.url);
      }),
    );
  }
  async function buildOverlay(version: number) {
    const data = await http<OverlayState>("/api/overlay");
    if (version !== revision) return;
    available = data.supported;
    if (!available) {
      body.append(
        node(
          "p",
          "help",
          I18n.t("桌面悬浮窗目前支持 Windows，其他系统可使用浏览器聊天视图。"),
        ),
      );
      return;
    }
    const groups = group(body, I18n.t("哔哩哔哩 + Twitch"));
    async function switchGroups(mode: string) {
      await http("/api/overlay/groups", "POST", {
        mode,
        style: ChatViews.overlayStyle(),
      });
      Object.assign(data, await http<OverlayState>("/api/overlay"));
      id.value =
        mode === "merged"
          ? "bili-twitch"
          : mode === "split"
            ? "bilibili"
            : mode;
      draw();
    }
    actions(
      groups,
      command(I18n.t("合并为一个私有悬浮窗"), () => switchGroups("merged")),
      command(I18n.t("按平台拆为两个私有悬浮窗"), () => switchGroups("split")),
    );
    if (data.youtubeMix) {
      const choices = group(body, "YouTube");
      actions(
        choices,
        ...Object.entries(privateGroups).map(([key, label]) =>
          command(label, () => switchGroups(key)),
        ),
      );
    }
    const extraRooms = statusData.extraRooms ?? {};
    const id = selectBox(
      [
        ...Object.entries(
          data.youtubeMix ? { ...sources, ...privateGroups } : sources,
        ),
        ...Object.keys(extraRooms).map(
          (key) => [key, ExtraRooms.name(key)] as [string, string],
        ),
      ],
      "youtube",
    );
    body.append(field(I18n.t("聊天来源"), id));
    const selected = node("div");
    body.append(selected);
    function draw() {
      selected.replaceChildren();
      const old = data.windows[id.value] ?? defaults;
      const editable = check(
        selected,
        I18n.t("编辑模式（可拖动、缩放、滚动）"),
        old.editable,
      );
      const capture = check(
        selected,
        I18n.t("允许捕获此窗口（可能出现在直播或录屏中）"),
        old.allowCapture,
      );
      capture.disabled = id.value.startsWith("youtube-");
      const useStyle = check(
        selected,
        I18n.t("应用当前聊天视图样式（含透明背景和飞屏）"),
        !!old.style,
      );
      const theme = selectBox(
        [
          ["dark", I18n.t("暗色半透")],
          ["light", I18n.t("浅色阅读")],
          ["contrast", I18n.t("高对比")],
        ],
        old.theme || "dark",
      );
      const monitor = selectBox(
        [
          ["0", I18n.t("恢复上次位置")],
          ...(data.monitors ?? []).map(
            (m) => [String(m.id), m.name] as [string, string],
          ),
        ],
        String(old.monitor || 0),
      );
      const opacity = inputBox("number", String(old.opacity || 86));
      opacity.min = "20";
      opacity.max = "100";
      const font = inputBox("number", String(old.fontSize || 16));
      font.min = "10";
      font.max = "40";
      const toggleStyle = () => {
        theme.disabled = opacity.disabled = font.disabled = useStyle.checked;
      };
      useStyle.onchange = toggleStyle;
      toggleStyle();
      selected.append(
        field(I18n.t("显示器"), monitor),
        field(I18n.t("主题"), theme),
        field(I18n.t("窗口不透明度（20–100%）"), opacity),
        field(I18n.t("字号（10–40）"), font),
      );
      if (old.open)
        selected.append(
          node(
            "p",
            "help",
            I18n.t(
              old.raiseAvailable
                ? "点击穿透时自动恢复置顶。按 Ctrl+Alt+F9 可手动恢复，独占全屏建议改为无边框。"
                : "置顶快捷键不可用。点击穿透时会自动恢复置顶，也可重新应用设置。",
            ),
          ),
        );
      if (old.open && old.hotkeyAvailable === false)
        selected.append(
          node(
            "p",
            "help",
            I18n.t("系统快捷键已被占用，可在这里切换编辑模式。"),
          ),
        );
      selected.append(
        node(
          "p",
          "help",
          I18n.t(
            "默认请求 Windows 将窗口排除在捕获之外。开播前请核对 OBS 预览。Ctrl+Alt+F8 切换编辑模式。",
          ),
        ),
      );
      const save = async (open: boolean) => {
        const consent = open && capture.checked && !old.allowCapture;
        if (
          consent &&
          !confirm(
            I18n.t(
              !el("twitch-simulcast").hidden && id.value !== "twitch"
                ? "允许捕获可能让其他平台的聊天出现在 Twitch 画面中。请先检查 OBS 采集范围。仍要允许捕获吗？"
                : "观众可能看到私有聊天。确认允许捕获这个窗口？",
            ),
          )
        ) {
          capture.checked = false;
          return;
        }
        const opts = {
          open,
          editable: editable.checked,
          allowCapture: capture.checked,
          confirmCapture: consent,
          monitor: Number(monitor.value),
          theme: theme.value,
          opacity: Number(opacity.value),
          fontSize: Number(font.value),
          style: useStyle.checked ? ChatViews.overlayStyle() : undefined,
        };
        const target = id.value;
        await http("/api/overlay/" + target, "POST", opts);
        Object.assign(data, await http<OverlayState>("/api/overlay"));
        draw();
        message.textContent = open
          ? I18n.t("已应用悬浮窗设置。")
          : I18n.t("悬浮窗已关闭。");
      };
      actions(
        selected,
        command(old.open ? I18n.t("应用设置") : I18n.t("打开悬浮窗"), () =>
          save(true),
        ),
        command(I18n.t("关闭此窗口"), () => save(false)),
      );
    }
    id.onchange = draw;
    draw();
  }
  async function buildTools(version: number) {
    const cfg = await http<{ automation?: Prefs }>("/api/config");
    if (version !== revision) return;
    const prefs = cfg.automation;
    const box = group(body, I18n.t("启动与聊天"));
    const arm = check(
      box,
      I18n.t("启动应用时自动进入转推待命"),
      !!prefs?.armOnLaunch,
    );
    const start = check(
      box,
      I18n.t("启动转推时连接已启用目标的聊天"),
      !!prefs?.chatOnArm,
    );
    const input = check(
      box,
      I18n.t("收到 OBS 音视频时连接已启用目标的聊天"),
      !!prefs?.chatOnInput,
    );
    actions(
      box,
      command(I18n.t("保存自动化选项"), async () => {
        await http("/api/automation", "POST", {
          armOnLaunch: arm.checked,
          chatOnArm: start.checked,
          chatOnInput: input.checked,
        });
        message.textContent = I18n.t("自动化选项已保存。");
      }),
    );
    const diag = group(body, I18n.t("运行诊断"));
    diag.append(
      node(
        "p",
        "help",
        I18n.t("导出的 JSON 仅含软件环境、连接状态、吞吐与重试次数。"),
      ),
    );
    const download = node("a", "", I18n.t("下载脱敏诊断"));
    download.href = "/api/diagnostics";
    download.download = "multistream-diagnostics.json";
    diag.append(download);
    const help = node("details");
    help.append(node("summary", "", I18n.t("常见故障排查")));
    for (const tip of [
      I18n.t(
        "端口占用时，先停止转推，再在 OBS 接入设置中更换端口，并同步更新 OBS。",
      ),
      I18n.t(
        "凭据保存失败时，解锁系统凭据库，或勾选仅用于本次运行后重新输入。",
      ),
      I18n.t(
        "OAuth 回调失败时，核对平台注册的回调地址、端口和平台路径，再从此控制台重新授权。",
      ),
      I18n.t(
        "YouTube 配额用尽时，在 Google Cloud 检查当前项目的配额和重置时间。REST 和 gRPC 共用项目配额。",
      ),
    ])
      help.append(node("p", "help", tip));
    diag.append(help);
    const desktop = await http<{ enabled: boolean; supported: boolean }>(
      "/api/desktop/startup",
    );
    if (version !== revision) return;
    const software = group(body, I18n.t("桌面与版本"));
    if (desktop.supported) {
      const startup = check(
        software,
        I18n.t("Windows 登录后最小化启动本程序"),
        desktop.enabled,
      );
      startup.onchange = async () => {
        try {
          await http("/api/desktop/startup", "POST", {
            enabled: startup.checked,
          });
        } catch (e) {
          startup.checked = !startup.checked;
          message.textContent = (e as Error).message;
        }
      };
    }
    const watch = check(
      software,
      I18n.t("每天首次打开控制台时检查 GitHub 新发布"),
      releaseWatchEnabled(),
    );
    watch.onchange = () => {
      try {
        if (watch.checked) localStorage.setItem(releaseWatchKey, "on");
        else localStorage.removeItem(releaseWatchKey);
        if (watch.checked) void checkReleaseOnOpen();
      } catch {
        watch.checked = false;
      }
    };
    actions(
      software,
      command(I18n.t("检查 GitHub 新版本"), async () => {
        const r = await http<ReleaseInfo>("/api/release/check", "POST");
        message.replaceChildren(
          document.createTextNode(
            I18n.f("当前 {0}，最新发布 {1}。 ", r.current, r.latest),
          ),
        );
        const link = node("a", "", I18n.t("查看发布说明"));
        link.href = r.url;
        link.target = "_blank";
        link.rel = "noreferrer";
        message.append(link);
      }),
    );
  }
  async function buildProfiles(version: number) {
    const data = await http<{
      active: string;
      items: { id: string; name: string }[];
    }>("/api/profiles");
    if (version !== revision) return;
    const choose = group(body, I18n.t("直播方案"));
    const selector = selectBox(
      data.items.map((p) => [
        p.id,
        p.id === "default" ? I18n.t(p.name) : p.name,
      ]),
      data.active,
    );
    choose.append(field(I18n.t("当前方案"), selector));
    actions(
      choose,
      command(I18n.t("切换方案"), async () => {
        if (selector.value === data.active) return;
        if (
          !confirm(
            I18n.t("切换会断开当前聊天与 OBS 绑定，并清空当前会话消息。继续？"),
          )
        )
          return;
        await http("/api/profiles/select", "POST", { id: selector.value });
        location.reload();
      }),
    );
    const create = group(body, I18n.t("新建或导入方案")),
      name = inputBox("text");
    name.maxLength = 60;
    const file = inputBox("file");
    file.accept = "application/json,.json";
    create.append(
      field(I18n.t("新方案名称"), name),
      field(I18n.t("从非敏感设置 JSON 导入（可选）"), file),
      node(
        "p",
        "help",
        I18n.t("新方案使用独立凭据。导入后需要重新确认平台访问与发送权限。"),
      ),
    );
    actions(
      create,
      command(I18n.t("创建方案"), async () => {
        if (!name.value.trim()) throw new Error(I18n.t("请填写方案名称"));
        const f = file.files?.[0];
        if (f && f.size > 64 * 1024)
          throw new Error(I18n.t("设置文件超过 64 KiB"));
        const settings = f ? JSON.parse(await f.text()) : undefined;
        await http("/api/profiles/new", "POST", {
          name: name.value.trim(),
          settings,
        });
        await page("profiles");
        message.textContent = I18n.t("新方案已创建。");
      }),
    );
    const download = node("a", "", I18n.t("导出当前方案（不含凭据）"));
    download.href = "/api/profiles/export";
    download.download = "multistream-profile.json";
    choose.append(download);
  }
  function buildChat() {
    const write = group(body, I18n.t("发送到自己的频道"));
    const profileID = cfg.profileID;
    const targets = cfg.targets.filter(
      (t) =>
        t.sendEnabled &&
        t.has?.token &&
        t.id !== "bilibili" &&
        !(t.id === "youtube" && t.mode === "web"),
    );
    if (!targets.length) {
      write.append(
        node("p", "help", I18n.t("先在平台设置中启用发送权限并重新授权。")),
      );
    } else {
      const to = selectBox(
        [
          ...targets.map((t) => [t.id, names[t.id]] as [string, string]),
          ...(targets.length > 1
            ? [["all", I18n.t("所有已连接且授权的平台")] as [string, string]]
            : []),
        ],
        targets[0].id,
      );
      const text = node("textarea");
      text.maxLength = 500;
      const reply = inputBox("text");
      reply.id = "operator-reply-id";
      to.id = "operator-send-target";
      text.id = "operator-send-text";
      write.append(
        field(I18n.t("发送目标"), to),
        field(I18n.t("消息"), text),
        field(I18n.t("回复的 Twitch 消息 ID（可选）"), reply),
      );
      actions(
        write,
        command(I18n.t("发送消息"), async () => {
          const onlyConnected = to.value === "all";
          const ids = onlyConnected
            ? targets
                .filter((t) => statusData.chats[t.id]?.state === "CONNECTED")
                .map((t) => t.id)
            : [to.value as Platform];
          if (!ids.length) throw new Error(I18n.t("聊天已断开，消息未发送"));
          if (!text.value.trim()) throw new Error(I18n.t("请填写消息"));
          if (
            !confirm(
              I18n.f(
                "确认将这条消息发送到 {0}？",
                ids.map((id) => names[id]).join("、"),
              ),
            )
          )
            return;
          const results = await Promise.allSettled(
            ids.map((platform) =>
              http("/api/platform/send", "POST", {
                profileID,
                recipient: targets.find((t) => t.id === platform)!.recipient,
                platform,
                text: text.value,
                onlyConnected,
                replyID: platform === "twitch" ? reply.value.trim() : "",
              }),
            ),
          );
          message.textContent = results
            .map(
              (r, i) =>
                names[ids[i]] +
                " · " +
                (r.status === "fulfilled"
                  ? I18n.t("已发送")
                  : String(r.reason?.message || I18n.t("发送失败"))),
            )
            .join(" / ");
          // Never leave a successful multi-send ready to be accidentally retried.
          if (results.some((r) => r.status === "fulfilled")) text.value = "";
        }),
      );
    }
    const box = group(body, I18n.t("导出本场聊天"));
    const selectedRevision = cfg.revision;
    const rooms =
      statusData?.configRevision === selectedRevision
        ? statusData?.extraRooms
        : undefined;
    const sources = [
      ...platforms,
      ...ExtraRooms.availableIDs().filter(
        (id) => id !== "picarto" && rooms?.[id],
      ),
    ];
    const platform = selectBox(
      sources.map((id) => [
        id,
        ExtraRooms.name(id) + (rooms?.[id] ? " · " + rooms[id] : ""),
      ]),
      "youtube",
    );
    const format = selectBox(
      [
        ["json", "JSON"],
        ["csv", "CSV"],
        ["txt", "TXT"],
      ],
      "json",
    );
    platform.id = "export-platform";
    format.id = "export-format";
    const hint = node("p", "help");
    hint.id = "export-notice";
    hint.setAttribute("aria-live", "polite");
    box.append(
      field(I18n.t("平台"), platform),
      field(I18n.t("格式"), format),
      hint,
    );
    const consent = check(
      box,
      I18n.t("我有权在本地保存该频道当前保留的消息"),
      false,
    );
    consent.id = "export-consent";
    consent.setAttribute("aria-describedby", hint.id);
    const reset = () => {
      consent.checked = false;
      hint.textContent =
        platform.value === "kick"
          ? I18n.t(
              "Kick 聊天约 23 小时后从内存清除。仅在拥有内容权利或获得 Kick 书面许可时保存，按许可期限删除文件。",
            )
          : platform.value === "twitch"
            ? I18n.t(
                "Twitch 聊天会在约 23 小时后从内存清除。导出的文件需自行保管并按许可期限删除。",
              )
            : "";
      hint.hidden = !hint.textContent;
    };
    reset();
    platform.addEventListener("change", reset);
    format.addEventListener("change", reset);
    const save = command(I18n.t("下载聊天文件"), async () => {
      if (!consent.checked) throw new Error(I18n.t("请先确认保存权限"));
      consent.checked = false;
      platform.disabled = format.disabled = consent.disabled = true;
      try {
        await downloadChat(
          platform.value,
          format.value,
          profileID,
          selectedRevision,
          () => panel.open && save.isConnected,
        );
      } finally {
        platform.disabled = format.disabled = consent.disabled = false;
      }
    });
    save.id = "export-download";
    actions(box, save);
  }

  export async function downloadChat(
    platform: string,
    format: string,
    profileID: string,
    expected?: string,
    active: () => boolean = () => true,
  ) {
    const stale = () =>
      !expected ||
      cfg.profileID !== profileID ||
      cfg.revision !== expected ||
      (!!statusData?.configRevision && statusData.configRevision !== expected);
    const changed = I18n.t("设置已变化，请重新核对聊天来源和保存权限");
    if (stale()) throw Error(changed);
    const res = await fetch("/api/chat/export", {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        "X-CSRF-Token": csrf,
        "X-Profile-ID": profileID,
        "X-Config-Revision": expected!,
      },
      body: JSON.stringify({ platform, format, confirm: true }),
    });
    if (!active()) return;
    if (!res.ok) throw Error(I18n.t("无法导出当前消息") + " " + changed);
    const blob = await res.blob();
    if (!active()) return;
    if (stale()) throw Error(changed);
    const url = URL.createObjectURL(blob),
      link = node("a");
    link.href = url;
    link.download = platform + "-chat." + format;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
  }
  async function page(which: Tab) {
    const version = ++revision;
    statusLine = undefined;
    body.replaceChildren();
    message.textContent = "";
    for (const b of panel.querySelectorAll<HTMLElement>("[data-tab]"))
      b.setAttribute("aria-pressed", String(b.dataset.tab === which));
    if (which === "obs") buildStudio();
    else if (which === "overlay") await buildOverlay(version);
    else if (which === "profiles") await buildProfiles(version);
    else if (which === "chat") {
      const current = await http<Config>("/api/config");
      if (version !== revision) return;
      if (current.profileID !== cfg.profileID) {
        location.reload();
        return;
      }
      cfg = current;
      buildChat();
    } else await buildTools(version);
  }
  export async function open(which: Tab) {
    if (!panel.open) panel.showModal();
    await page(which);
  }
  // Reuse the same per-download permission check for room shortcuts.
  export async function reviewExport(id: string, room: string, format: string) {
    const version = revision + 1,
      expected = cfg.revision;
    await open("chat");
    if (!panel.open || revision !== version) return;
    const source = el<HTMLSelectElement>("export-platform");
    const file = el<HTMLSelectElement>("export-format");
    source.value = id;
    file.value = format;
    if (
      !expected ||
      cfg.revision !== expected ||
      statusData?.extraRooms?.[id] !== room ||
      source.value !== id ||
      file.value !== format
    ) {
      body.replaceChildren();
      message.textContent = I18n.t("设置已变化，请重新核对聊天来源和保存权限");
      return;
    }
    source.dispatchEvent(new Event("change"));
    const consent = el<HTMLInputElement>("export-consent");
    consent.scrollIntoView({ block: "center" });
    consent.focus({ preventScroll: true });
  }
  export async function replyTwitch(id: string) {
    await open("chat");
    const reply = document.getElementById(
      "operator-reply-id",
    ) as HTMLInputElement | null;
    if (
      !reply ||
      !el<HTMLSelectElement>("operator-send-target").querySelector(
        'option[value="twitch"]',
      )
    ) {
      body.replaceChildren();
      message.textContent = I18n.t(
        "请先启用 Twitch 发送权限并完成授权，再回复此消息。",
      );
      return;
    }
    el<HTMLSelectElement>("operator-send-target").value = "twitch";
    reply.value = id;
    el<HTMLTextAreaElement>("operator-send-text").focus();
  }
  export function mount() {
    void checkReleaseOnOpen();
    panel = node("dialog", "operator-settings");
    panel.setAttribute("aria-label", I18n.t("直播工具"));
    const header = node("header", "dialog-head");
    header.append(
      node("h2", "", I18n.t("直播工具")),
      button(I18n.t("关闭"), async () => panel.close()),
    );
    const tabs = node("div", "setting-actions operator-tabs");
    for (const [id, label] of [
      ["obs", I18n.t("OBS 联动")],
      ["overlay", I18n.t("桌面悬浮窗")],
      ["tools", I18n.t("自动化与诊断")],
      ["profiles", I18n.t("直播方案")],
      ["chat", I18n.t("聊天操作")],
    ] as const) {
      const tab = button(label, () => page(id));
      tab.dataset.tab = id;
      tabs.append(tab);
    }
    body = node("div");
    message = node("p", "help");
    message.setAttribute("role", "status");
    panel.append(header, tabs, body, message);
    document.body.append(panel);
    panel.addEventListener("close", () => {
      ++revision;
      body.replaceChildren();
      statusLine = undefined;
    });
    for (const id of ["obs", "overlay", "tools", "profiles", "chat"] as const) {
      const entry = document.querySelector<HTMLButtonElement>(
        `[data-tool="${id}"]`,
      );
      if (entry)
        action(entry, async () => {
          closeNavigation();
          await open(id);
        });
    }
    void http<OverlayState>("/api/overlay")
      .then((s) => {
        available = s.supported;
      })
      .catch(() => {});
  }
}
