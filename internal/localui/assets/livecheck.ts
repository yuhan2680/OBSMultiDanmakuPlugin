namespace LiveCheck {
  type Span = {
    active: boolean;
    currentMs: number;
    longestMs: number;
    totalMs: number;
  };
  type Channel = {
    media: Span;
    audioVideo: Span;
    videoProgress: boolean;
    audioProgress: boolean;
    isolatedRecovery: { automatic: number; reconfigured: number };
    officialChat: Span;
    officialEvents: number;
    retries: number;
    resumptions: number;
    oauthGrants: number;
    oauthRenewals: number;
    refreshTokenRotations: number;
    failedRenewals: number;
    ingestReads: number;
    confirmedRevocations: number;
  };
  export type Report = {
    channels: Record<Platform, Channel>;
    operatorChecks: Record<string, boolean>;
    threeOutputs: Span;
    threeAudioVideo: Span;
    audioVideoAndChats: Span;
    threeOfficialChats: Span;
    outputsAndChats: Span;
    elapsedMs: number;
    bilibiliProject: {
      starts: number;
      heartbeats: number;
      endConfirmed: number;
      startUnconfirmed: number;
      endUnconfirmed: number;
    };
  };
  const checks = new Map<string, HTMLInputElement>();
  const stats = new Map<string, HTMLElement>();
  const t = ExtraRooms.text;
  function clock(ms: number) {
    const seconds = Math.floor(ms / 1000);
    return [
      Math.floor(seconds / 3600),
      Math.floor(seconds / 60) % 60,
      seconds % 60,
    ]
      .map((n) => String(n).padStart(2, "0"))
      .join(":");
  }
  function metric(parent: HTMLElement, id: string, title: string) {
    const group = node("div", "trial-stat");
    const n = node("strong");
    stats.set(id, n);
    group.append(node("span", "", title), n);
    parent.append(group);
  }
  function set(id: string, value: string, active = false) {
    const n = stats.get(id)!;
    if (n.textContent !== value) n.textContent = value;
    n.classList.toggle("active", active);
  }
  function mark(parent: HTMLElement, key: string, title: string) {
    const label = node("label");
    const box = node("input");
    box.type = "checkbox";
    box.dataset.check = key;
    checks.set(key, box);
    label.append(box, node("span", "", title));
    parent.append(label);
    box.onchange = async () => {
      box.disabled = true;
      try {
        await http<Report>("/api/live-check/mark", "POST", {
          key,
          checked: box.checked,
        });
      } catch (err) {
        box.checked = !box.checked;
        problem(err);
      } finally {
        box.disabled = false;
      }
    };
  }
  // Only guide the operator. The server owns the measured spans. No
  // checklist item, authorization or output is changed by this display.
  function nextStep(
    id: Platform,
    channel: Channel,
    status: Status,
    config: Config,
  ) {
    const target = config.targets.find((x) => x.id === id);
    const has = target?.has;
    const chat = status.chats?.[id]?.state;
    const output = status.outputs?.[id];
    const partner =
      id === "bilibili" && status.biliLive?.revision
        ? status.biliLive
        : undefined;
    if (
      !target ||
      (status.configRevision && status.configRevision !== config.revision)
    )
      return t(
        "正在更新频道设置…",
        "Updating channel settings…",
        "正在更新頻道設定…",
      );
    if (id === "bilibili" && status.biliProjectCheck)
      return t(
        "先在开放平台核对上一场是否已结束。",
        "Check the previous session on Bilibili Open Platform first.",
        "先在開放平台確認上一場是否已結束。",
      );
    if (
      partner &&
      (partner.stage === "unknown" || partner.stage === "unreachable")
    )
      return t(
        "合作开播状态未确认，请先核对直播中心。",
        "Check the partner broadcast in the Live Center first.",
        "合作開播狀態未確認，請先核對直播中心。",
      );
    if (
      (target.mode || "official") !== "official" ||
      (id === "youtube" && target.publicAPIKey)
    )
      return id === "youtube"
        ? t(
            "联调计时需要官方 OAuth 聊天。网页和公开 API Key 不计入。",
            "Select official OAuth chat for timing. Web and public API key sessions are excluded.",
            "聯調計時需要官方 OAuth 聊天。網頁和公開 API Key 不會計入。",
          )
        : id === "twitch"
          ? t(
              "请选择 EventSub。IRC 不计入授权聊天时长。",
              "Use EventSub. IRC does not count toward authorized chat time.",
              "請選擇 EventSub。IRC 不計入授權聊天時間。",
            )
          : t(
              "请选择官方开放平台。网页连接不计入授权聊天时长。",
              "Use Open Platform. Web chat does not count toward authorized chat time.",
              "請選擇官方開放平台。網頁連線不計入授權聊天時間。",
            );
    if (!channel.officialChat.active || chat !== "CONNECTED") {
      if (chat === "AUTHORIZING")
        return t(
          "请在系统浏览器完成授权。",
          "Finish sign-in in your browser.",
          "請在系統瀏覽器完成授權。",
        );
      if (id === "bilibili") {
        if (
          !target.approved ||
          !target.appID ||
          !has?.accessKey ||
          !has.accessSecret
        )
          return t(
            "先核对开放平台许可，填写获批应用资料。",
            "Check Open Platform approval and enter your app details.",
            "先核對開放平台許可，填寫已核准的應用程式資料。",
          );
        if (!has.identityCode)
          return t(
            "请填写本场的主播身份码。",
            "Enter the host identity code for this session.",
            "請填寫本場的實況主身分碼。",
          );
      } else {
        if (!target.clientID)
          return id === "youtube"
            ? t(
                "请配置 Google 桌面 OAuth 应用。",
                "Set up your Google desktop OAuth app.",
                "請設定 Google 桌面 OAuth 應用程式。",
              )
            : t(
                "先登记上方回调，再填写 Public 应用的 Client ID。",
                "Register the callback above and enter the Public app’s Client ID.",
                "先登記上方回呼，再填寫 Public 應用程式的 Client ID。",
              );
        if (!has?.token)
          return t(
            "用本频道主播账号完成浏览器授权。",
            "Sign in as the channel owner in your browser.",
            "用本頻道實況主帳號完成瀏覽器授權。",
          );
      }
      if (chat === "ACTION_REQUIRED")
        return t(
          "打开频道设置，按连接提示处理后重试。",
          "Check the connection notice in channel settings and retry.",
          "開啟頻道設定，依連線提示處理後重試。",
        );
      if (
        chat === "CONNECTED" ||
        chat === "CONNECTING" ||
        chat === "RETRY_WAIT"
      )
        return t(
          "正在确认官方聊天连接…",
          "Checking the authorized chat connection…",
          "正在確認官方聊天連線…",
        );
      return t(
        "请连接本频道的官方聊天。",
        "Connect this channel’s official chat.",
        "請連線到本頻道的官方聊天。",
      );
    }
    if (partner && (partner.stage !== "live" || partner.detail))
      return I18n.t(BiliLive.caption(partner));
    if (output?.error || output?.state === "ACTION_REQUIRED")
      return t(
        "请在转推面板检查这一路的错误。",
        "Review this destination’s error in Outputs.",
        "請在轉推面板檢查這一路的錯誤。",
      );
    if (!partner && !has?.ingestURL && !status.setups?.[id]?.ingestSaved)
      return t(
        "聊天已连接。请获取或填入本场推流信息。",
        "Chat connected. Fetch or enter this stream’s ingest details.",
        "聊天已連線。請取得或填入本場串流資訊。",
      );
    if (!(partner ? partner.enabled : target.enabled))
      return t(
        "这一路尚未启用。开播前请核对可见范围。",
        "Output off. Check visibility before going live.",
        "這一路尚未啟用。開播前請核對可見範圍。",
      );
    if (!status.armed)
      return t(
        "输出已启用。请先核对 OBS 设置和直播可见范围。",
        "Output enabled. Review OBS and channel visibility first.",
        "輸出已啟用。請先核對 OBS 設定和直播可見範圍。",
      );
    if (status.input?.state !== "RECEIVING")
      return t(
        "等待 OBS 输入，请核对本机地址和密钥。",
        "Waiting for OBS. Verify the local server and stream key.",
        "等待 OBS 輸入，請核對本機網址和金鑰。",
      );
    if (channel.audioVideo.active && output?.state === "PUBLISHING")
      return null;
    if (channel.videoProgress !== channel.audioProgress)
      return channel.videoProgress
        ? t(
            "只有视频在写出，请检查 OBS 音轨。",
            "Video only. Check your OBS audio track.",
            "只有影像寫出，請檢查 OBS 音軌。",
          )
        : t(
            "只有音频在写出，请检查 OBS 视频源。",
            "Audio only. Check your OBS video source.",
            "只有音訊寫出，請檢查 OBS 影像來源。",
          );
    return t(
      "等待这一路同时写出视频和音频。",
      "Waiting for both audio and video on this output.",
      "等待這一路同時寫出影像和音訊。",
    );
  }

  function mount(root: HTMLDetailsElement) {
    root.hidden = false;
    const summary = node("summary");
    const heading = node("div", "trial-heading");
    heading.append(
      node("strong", "", t("实播联调", "Live check", "實播聯調")),
      node(
        "span",
        "",
        t(
          "独立方案 · 凭据仅本次有效",
          "Isolated • Session-only credentials",
          "獨立方案 · 憑證僅本次有效",
        ),
      ),
    );
    const timer = node("strong", "trial-timer");
    stats.set("time", timer);
    summary.append(
      heading,
      timer,
      node("span", "trial-open", t("验收清单", "Checklist", "驗收清單")),
    );
    const area = node("section", "trial-body");
    const intro = node("div", "trial-intro");
    const redirect = "http://localhost:" + location.port + "/oauth/twitch";
    intro.append(
      node(
        "p",
        "",
        t(
          "请先核对三个频道的可见范围。使用专用 OBS 场景，关闭麦克风和桌面音频。启用目标并向本机推流后，平台可能公开播出。",
          "Check channel visibility. Use a dedicated OBS scene with microphone and desktop audio off. Streaming to enabled targets may go public.",
          "請先核對三個頻道的可見範圍。使用專用 OBS 場景，關閉麥克風和桌面音訊。啟用目標並向本機推流後，平台可能公開播出。",
        ),
      ),
      node(
        "p",
        "trial-redirect",
        t("Twitch 回调", "Twitch redirect URI", "Twitch 回呼") +
          "  " +
          redirect,
      ),
    );
    const tools = node("div", "trial-tools");
    tools.append(
      button(
        t(
          "复制 Twitch 回调地址",
          "Copy Twitch callback",
          "複製 Twitch 回呼網址",
        ),
        () => copy(redirect),
        "trial-copy-twitch",
      ),
      button(
        I18n.t("OBS 接入设置"),
        async () => openSettings("obs"),
        "trial-open-obs",
      ),
    );
    intro.append(tools);
    const metrics = node("div", "trial-metrics");
    metric(metrics, "media", t("三路音画", "All three A/V feeds", "三路影音"));
    metric(
      metrics,
      "chat",
      t("三路授权聊天", "Three authorized chats", "三路授權聊天"),
    );
    metric(
      metrics,
      "both",
      t("音画和聊天同时在线", "A/V and chat together", "影音和聊天同時在線"),
    );
    const guide = node(
      "p",
      "trial-note",
      t(
        "显示最长连续时长。每秒检查音频包、视频帧和授权聊天。单路恢复只统计另外两路音画持续写出的情况。请核对播放器和聊天室后勾选。",
        "Longest continuous runs, checked every second for audio, video and authorized chat. A recovery counts as isolated only while both other feeds keep sending both tracks. Confirm playback and chat before checking the boxes.",
        "顯示最長連續時長。每秒檢查音訊封包、影格和授權聊天。單路恢復只統計另外兩路影音持續寫出的情況。請核對播放器和聊天室後勾選。",
      ),
    );
    const cards = node("div", "trial-cards");
    for (const id of platforms) {
      const card = node("fieldset");
      card.append(node("legend", "", names[id]));
      const step = node("p", "trial-next");
      step.dataset.channel = id;
      stats.set(id + "-next", step);
      const status = node("p", "trial-statline");
      stats.set(id, status);
      const tracks = node("p", "trial-statline trial-tracks");
      stats.set(id + "-tracks", tracks);
      const details = node("p", "trial-statline");
      stats.set(id + "-details", details);
      const setup = button(
        t("配置频道", "Channel settings", "設定頻道"),
        async () => openSettings(id),
      );
      card.append(step, tracks, status, details, setup);
      const boxes = node("div", "trial-checks");
      mark(boxes, id + ".video", t("画面", "Video", "畫面"));
      mark(boxes, id + ".audio", t("声音", "Audio", "聲音"));
      mark(boxes, id + ".sync", t("音画同步", "A/V sync", "影音同步"));
      mark(boxes, id + ".chat", t("聊天一致", "Chat matches", "聊天一致"));
      card.append(boxes);
      cards.append(card);
    }
    const manual = node("div", "trial-manual");
    mark(
      manual,
      "visibility",
      t(
        "已核对频道和可见范围",
        "Channels and visibility verified",
        "已核對頻道和可見範圍",
      ),
    );
    mark(
      manual,
      "bilibiliApproval",
      t(
        "B 站应用获准客户端接入",
        "Bilibili permits client access",
        "B 站應用獲准用戶端接入",
      ),
    );
    mark(
      manual,
      "independentRecovery",
      t(
        "单路恢复，另两路持续播放",
        "One recovered, two uninterrupted",
        "單路恢復，另兩路持續播放",
      ),
    );
    mark(
      manual,
      "sourceLabels",
      t(
        "已核对消息来源和撤回",
        "Sources and retractions checked",
        "已核對訊息來源和撤回",
      ),
    );
    mark(
      manual,
      "revocationChecked",
      t(
        "已在平台核对授权状态",
        "Access reviewed at providers",
        "已在平台核對授權狀態",
      ),
    );
    const end = node("div", "trial-end");
    const exit = button(
      t("退出并生成报告", "Exit and save report", "退出並產生報告"),
      async () => el("exit").click(),
    );
    end.append(
      node(
        "p",
        "trial-note",
        t(
          "停止 OBS 后退出直播台。程序将核对端口释放情况，保存本机 HTML 报告和 JSON 数据。退出后请在各平台确认停播。",
          "Stop OBS, then exit the console. The local HTML and JSON reports include port checks, counters, durations and your observations. Verify shutdown at each provider.",
          "停止 OBS 後退出直播台。程式將核對連接埠釋放情況，儲存本機 HTML 報告和 JSON 資料。退出後請在各平台確認停播。",
        ),
      ),
      exit,
    );
    area.append(intro, metrics, guide, cards, manual, end);
    root.append(summary, area);
  }
  export function update(
    report: Report,
    status: Status = statusData,
    config: Config = cfg,
  ) {
    if (!stats.size) mount(el<HTMLDetailsElement>("live-check"));
    set("time", clock(report.elapsedMs));
    for (const [id, span] of [
      ["media", report.threeAudioVideo],
      ["chat", report.threeOfficialChats],
      ["both", report.audioVideoAndChats],
    ] as const) {
      set(id, clock(span.longestMs), span.active);
    }
    for (const id of platforms) {
      const s = report.channels[id];
      const hint = nextStep(id, s, status, config);
      set(
        id + "-next",
        hint ??
          t(
            "音画和聊天已连通，请核对平台播放器。",
            "A/V and chat connected. Verify the platform player.",
            "影音和聊天已連線，請核對平台播放器。",
          ),
        hint === null,
      );
      const p = report.bilibiliProject;
      const tracks = s.audioVideo.active
        ? t("音画正常写出", "Sending audio and video", "影音正常寫出")
        : s.videoProgress
          ? t("仅视频", "Video only", "僅影像")
          : s.audioProgress
            ? t("仅音频", "Audio only", "僅音訊")
            : t("等待音画", "Waiting for A/V", "等待影音");
      set(
        id + "-tracks",
        [
          tracks,
          t("单路重连", "Isolated reconnects", "單路重連") +
            " " +
            s.isolatedRecovery.automatic,
          t("改设后恢复", "After edits", "改設後恢復") +
            " " +
            s.isolatedRecovery.reconfigured,
        ].join(" · "),
        s.audioVideo.active,
      );
      set(
        id,
        [
          t("重试", "Retries", "重試") + " " + s.retries,
          t("恢复", "Resumed", "恢復") + " " + s.resumptions,
          t("互动", "Events", "互動") + " " + s.officialEvents,
        ].join(" · "),
        s.audioVideo.active && s.officialChat.active,
      );
      const row =
        id === "bilibili"
          ? [
              t("开始", "Started", "開始") + " " + p.starts,
              t("心跳", "Heartbeats", "心跳") + " " + p.heartbeats,
              t("结束", "Ended", "結束") + " " + p.endConfirmed,
              ...(p.startUnconfirmed
                ? [
                    t("启动未确认", "Unconfirmed starts", "啟動未確認") +
                      " " +
                      p.startUnconfirmed,
                  ]
                : []),
              ...(p.endUnconfirmed
                ? [
                    t("未确认", "Unconfirmed", "未確認") +
                      " " +
                      p.endUnconfirmed,
                  ]
                : []),
            ]
          : [
              t("授权", "Grants", "授權") + " " + s.oauthGrants,
              t("取流", "Keys read", "取流") + " " + s.ingestReads,
              t("撤销", "Revoked", "撤銷") + " " + s.confirmedRevocations,
            ];
      if (id !== "bilibili" && (s.oauthRenewals || s.failedRenewals)) {
        row.push(t("续期", "Renewed", "續期") + " " + s.oauthRenewals);
        if (s.refreshTokenRotations)
          row.push(
            t("换发", "Rotated", "換發") + " " + s.refreshTokenRotations,
          );
        if (s.failedRenewals)
          row.push(
            t("续期失败", "Renewal failed", "續期失敗") +
              " " +
              s.failedRenewals,
          );
      }
      set(id + "-details", row.join(" · "));
    }
    for (const [key, box] of checks)
      if (!box.disabled) box.checked = report.operatorChecks[key] === true;
  }
}
