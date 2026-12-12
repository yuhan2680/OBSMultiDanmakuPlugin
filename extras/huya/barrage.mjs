// Import with the approved broadcaster mini app. Nothing runs on import.
// The SDK supports one barrage listener. Install only after taking ownership
// of that listener and obtaining the applicable permissions.
const owners = new WeakSet();

function byteLength(s) {
  // Some broadcaster runtimes do not expose TextEncoder.
  return encodeURIComponent(s).replace(/%[A-Fa-f0-9]{2}/g, "_").length;
}

function clean(raw, limit) {
  return typeof raw === "string" &&
    raw.length <= limit &&
    !/[\u0000-\u001f\u007f-\u009f]/.test(raw) &&
    byteLength(raw) <= limit
    ? raw
    : "";
}

function level(raw) {
  return Number.isInteger(raw) && raw > 0 && raw <= 9999 ? raw : 0;
}

export async function startBarrage({
  hyExt,
  origin,
  approved,
  hasConsent,
  onStatus = () => {},
}) {
  if (
    approved !== true ||
    typeof hasConsent !== "function" ||
    typeof onStatus !== "function" ||
    typeof origin !== "string" ||
    !/^https:\/\/[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$/.test(
      origin,
    ) ||
    !hyExt ||
    !hyExt.context ||
    typeof hyExt.context.onBarrageChange !== "function" ||
    typeof hyExt.context.offBarrageChange !== "function" ||
    typeof hyExt.request !== "function"
  ) {
    throw Error(
      "Huya approval, consent, SDK and registered HTTPS origin are required",
    );
  }
  const ctx = hyExt.context;
  if (owners.has(ctx)) throw Error("Barrage listener already active");
  owners.add(ctx);
  const queue = [];
  let timer,
    retry,
    seq = 0,
    active = true,
    ready = false,
    busy = false;
  function status(code) {
    try {
      onStatus(code);
    } catch {
      /* UI feedback must not interrupt teardown. */
    }
  }
  function permitted(id) {
    try {
      return (
        active &&
        typeof id === "string" &&
        id.length > 0 &&
        id.length <= 512 &&
        hasConsent(id) === true
      );
    } catch {
      return false;
    }
  }
  async function stop() {
    if (!active) return;
    active = false;
    clearTimeout(timer);
    queue.length = 0;
    retry = undefined;
    try {
      await ctx.offBarrageChange();
    } catch {
      status("unsubscribe-failed");
    } finally {
      owners.delete(ctx);
    }
  }
  function schedule(delay = 250) {
    if (
      !active ||
      !ready ||
      busy ||
      timer !== undefined ||
      (!retry && !queue.length)
    )
      return;
    timer = setTimeout(flush, delay);
  }
  function packet() {
    const entries = [];
    const data = { sentAt: Date.now(), seq: ++seq, rows: [] };
    while (queue.length && entries.length < 32) {
      const next = queue[0];
      if (!permitted(next.id)) {
        queue.shift();
        continue;
      }
      data.rows.push(next.row);
      if (byteLength(JSON.stringify(data)) > 4096) {
        data.rows.pop();
        if (entries.length) break;
        queue.shift();
        status("oversize");
        continue;
      }
      entries.push(queue.shift());
    }
    if (entries.length) return { data, entries };
  }
  async function flush() {
    timer = undefined;
    if (!active || busy) return;
    const again = !!retry;
    const current = retry || packet();
    retry = undefined;
    if (!current) return;
    // A retry keeps the original batch identity and row indices. If anyone
    // withdrew consent during the wait, discard that batch in its entirety.
    if (!current.entries.every((v) => permitted(v.id))) {
      schedule();
      return;
    }
    busy = true;
    let result;
    try {
      result = await hyExt.request({
        url: origin + "/huya/events",
        method: "POST",
        header: {},
        dataType: "json",
        isDirect: false,
        data: current.data,
      });
    } catch {
      /* Network errors do not expose the request in diagnostics. */
    }
    busy = false;
    if (!active) return;
    if (
      result &&
      result.statusCode === 200 &&
      result.data &&
      result.data.received === current.entries.length
    ) {
      schedule();
      return;
    }
    if (
      !again &&
      (!result || (result.statusCode >= 500 && result.statusCode < 600))
    ) {
      retry = current;
      schedule(800);
      return;
    }
    await stop();
    status("stopped");
  }
  function receive(event) {
    if (!event || !permitted(event.unionId)) return;
    try {
      const content = clean(event.content, 3072);
      if (!content.trim()) return;
      const row = {
        content,
        sendNick: clean(event.sendNick, 192),
        badgeName: clean(event.badgeName, 96),
        fansLevel: level(event.fansLevel),
        nobleLevel: level(event.nobleLevel),
      };
      if (queue.length === 128) {
        queue.shift();
        status("overflow");
      }
      queue.push({ id: event.unionId, row });
      schedule();
    } catch {
      status("invalid-text");
    }
  }
  try {
    await ctx.onBarrageChange(
      { sendNick: "", nobleLevel: 0, fansLevel: 0, content: "" },
      receive,
    );
    ready = true;
    schedule();
    return stop;
  } catch {
    active = false;
    clearTimeout(timer);
    queue.length = 0;
    owners.delete(ctx);
    throw Error("Huya could not register the barrage listener");
  }
}
