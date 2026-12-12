import test from "node:test";
import assert from "node:assert/strict";
import { createServer } from "node:http";
import { once } from "node:events";
import { sendEvents } from "./sender.mjs";
test("only sends selected chat fields to the exact loopback destination", async (t) => {
  const seen = [];
  const srv = createServer(async (req, res) => {
    const chunks = [];
    for await (const b of req) chunks.push(b);
    seen.push({
      method: req.method,
      path: req.url,
      body: JSON.parse(Buffer.concat(chunks)),
    });
    if (seen.length === 2) res.writeHead(307, { location: "/redirect" });
    else res.writeHead(204);
    res.end();
  });
  t.after(() => srv.close());
  srv.listen(0, "127.0.0.1");
  await once(srv, "listening");
  const url = "http://127.0.0.1:" + srv.address().port + "/events";
  const p = {
    url,
    version: 1,
    room: "1234",
    platform: "acfun",
    session: "A".repeat(43),
  };
  const item = {
    eventID: "id1",
    kind: "gift",
    amount: { currency: "原币", decimal: "999999999999999.10" },
    author: "Viewer",
    text: "✨",
  };
  const b = { platform: "acfun", room: "1234", events: [item] };
  for (const u of [
    url + "/other",
    url + "?other",
    url.replace("127.0.0.1", "example.org"),
    url.replace("127.0.0.1", "other@127.0.0.1"),
  ])
    await assert.rejects(sendEvents({ ...p, url: u }, b));
  for (const bad of [
    { ...b, room: "1235" },
    { ...b, platform: "other" },
    { ...b, events: [{ ...item, token: "x" }] },
    { ...b, events: [{ ...item, amount: { decimal: 5, currency: "USD" } }] },
    { ...b, events: Array(25).fill(item) },
  ])
    await assert.rejects(sendEvents(p, bad));
  assert.equal(seen.length, 0);
  await sendEvents(p, b);
  assert.equal(seen[0].method, "POST");
  assert.equal(seen[0].path, "/events");
  assert.deepEqual(seen[0].body, { ...b, version: 1, session: p.session });
  await assert.rejects(sendEvents(p, b), /unavailable/);
  assert.equal(seen.length, 2);
});
