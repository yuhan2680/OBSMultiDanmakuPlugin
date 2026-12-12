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
          "  http://localhost:" +
          location.port +
          "/oauth/twitch",
      ),
    );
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
      card.append(tracks, status, details, setup);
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
  export function update(report: Report) {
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
