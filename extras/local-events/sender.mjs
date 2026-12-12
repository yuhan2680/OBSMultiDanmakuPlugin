// Use inside a trusted local app that has permission to display these events.
// No global hotkeys, platform tokens, files, proxies, redirects or telemetry.
import { request } from "node:http";

const allowed = new Set([
  "eventID",
  "text",
  "author",
  "kind",
  "relatedID",
  "badges",
  "emotes",
  "sourceUnits",
  "amount",
]);
function invalid() {
  throw new Error("Invalid event or local pairing");
}

export async function sendEvents(pairing, { platform, room, events }) {
  const match =
    typeof pairing?.url === "string" &&
    /^http:\/\/127\.0\.0\.1:([1-9][0-9]{0,4})\/events$/.exec(pairing.url);
  if (
    !match ||
    +match[1] > 65535 ||
    pairing.version !== 1 ||
    typeof platform !== "string" ||
    !platform ||
    typeof room !== "string" ||
    !room ||
    platform !== pairing.platform ||
    room !== pairing.room ||
    typeof pairing.session !== "string" ||
    !/^[0-9A-Za-z_-]{43}$/.test(pairing.session) ||
    !Array.isArray(events) ||
    events.length < 1 ||
    events.length > 24
  )
    invalid();
  const selected = events.map((event) => {
    if (!event || typeof event !== "object" || Array.isArray(event)) invalid();
    const out = {};
    for (const [k, v] of Object.entries(event)) {
      if (!allowed.has(k)) invalid();
      if (k === "amount") {
        if (typeof v?.decimal !== "string" || typeof v?.currency !== "string")
          invalid();
        out.amount = { decimal: v.decimal, currency: v.currency };
      } else {
        if (typeof v !== "string") invalid();
        out[k] = v;
      }
    }
    return out;
  });
  const data = JSON.stringify({
    version: 1,
    platform,
    room,
    session: pairing.session,
    events: selected,
  });
  const length = Buffer.byteLength(data);
  if (length > 65536) invalid();
  return new Promise((resolve, reject) => {
    const fail = () =>
      reject(
        new Error(
          "Local input unavailable. Check the connection and pair again.",
        ),
      );
    const req = request(
      {
        hostname: "127.0.0.1",
        port: Number(match[1]),
        path: "/events",
        method: "POST",
        agent: false,
        headers: {
          "Content-Type": "application/json",
          "Content-Length": length,
        },
        signal: AbortSignal.timeout(3000),
      },
      (res) => {
        res.resume();
        if (res.statusCode === 204) resolve();
        else if (res.statusCode === 429)
          reject(new Error("Local input queue is full. Slow down."));
        else fail();
      },
    );
    req.on("error", fail);
    req.end(data);
  });
}
