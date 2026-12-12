import { test } from "node:test";
import assert from "node:assert/strict";
import { startBarrage } from "./barrage.mjs";

const sample = {
  content: "晚上好✨",
  sendNick: "测试",
  fansLevel: 2,
  nobleLevel: 1,
  badgeName: "月亮",
  unionId: "private-id",
  senderAvatarUrl: "private-avatar",
  senderGender: 1,
};
function fixture(t) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const f = {
    sent: [],
    states: [],
    consent: true,
    off: 0,
    async tick(ms = 250) {
      t.mock.timers.tick(ms);
      await new Promise((r) => setImmediate(r));
    },
  };
  f.options = {
    origin: "https://live.example.org",
    approved: true,
    hasConsent: (id) => id === sample.unionId && f.consent,
    onStatus: (code) => f.states.push(code),
    hyExt: {
      context: {
        onBarrageChange: async (filter, cb) => {
          assert.equal(filter.content, "");
          f.receive = cb;
        },
        offBarrageChange: async () => {
          f.off++;
        },
      },
      request: async (r) => {
        f.sent.push(structuredClone(r));
        if (f.respond) return f.respond(r);
        return { statusCode: 200, data: { received: r.data.rows.length } };
      },
    },
  };
  return f;
}
test("no default collection, no direct request, no forwarded identifier", async (t) => {
  const f = fixture(t);
  await assert.rejects(startBarrage({ ...f.options, approved: false }));
  await assert.rejects(startBarrage({ ...f.options, hasConsent: null }));
  await assert.rejects(
    startBarrage({ ...f.options, origin: "https://live.example.org/user" }),
  );
  assert.equal(f.receive, undefined);
  const stop = await startBarrage(f.options);
  await assert.rejects(startBarrage(f.options));
  f.receive({ ...sample, unionId: "other" });
  f.receive({ ...sample, content: "" });
  f.receive({ ...sample, content: "\u0001" });
  f.receive(sample);
  f.receive(sample);
  await f.tick();
  assert.equal(f.sent.length, 1);
  const r = f.sent[0];
  assert.equal(r.isDirect, false);
  assert.equal(r.method, "POST");
  assert.equal(r.url, "https://live.example.org/huya/events");
  assert.deepEqual(r.data.rows[0], {
    content: sample.content,
    sendNick: "测试",
    badgeName: "月亮",
    fansLevel: 2,
    nobleLevel: 1,
  });
  assert.equal(r.data.rows.length, 2);
  assert.doesNotMatch(JSON.stringify(r), /private|sender|unionId/);
  f.receive(sample);
  await stop();
  await stop();
  f.receive(sample);
  await f.tick();
  assert.equal(f.off, 1);
  assert.equal(f.sent.length, 1);
});
test("consent is explicit, revocation takes effect before send and retry", async (t) => {
  const f = fixture(t);
  const stop = await startBarrage(f.options);
  f.consent = Promise.resolve(true);
  f.receive(sample);
  f.consent = true;
  await f.tick();
  assert.equal(f.sent.length, 0);
  f.receive(sample);
  f.consent = false;
  await f.tick();
  assert.equal(f.sent.length, 0);
  f.consent = true;
  f.respond = async () => {
    throw Error("internal");
  };
  f.receive(sample);
  await f.tick();
  f.consent = false;
  await f.tick(800);
  assert.equal(f.sent.length, 1);
  await stop();
});
test("one transient retry reuses identifiers, a rejection detaches the listener", async (t) => {
  const f = fixture(t);
  await startBarrage(f.options);
  f.respond = () => ({ statusCode: 503 });
  f.receive(sample);
  await f.tick();
  await f.tick(800);
  assert.equal(f.sent.length, 2);
  assert.deepEqual(f.sent[0], f.sent[1]);
  assert.equal(f.off, 1);
  assert.deepEqual(f.states, ["stopped"]);
  await startBarrage(f.options);
  f.respond = () => ({ statusCode: 409 });
  f.receive(sample);
  await f.tick();
  assert.equal(f.off, 2);
  assert.equal(f.sent.length, 3);
});
test("bounded queue and UTF-8 packet sizes", async (t) => {
  const f = fixture(t);
  const stop = await startBarrage(f.options);
  for (let i = 0; i < 135; i++)
    f.receive({ ...sample, content: "直播".repeat(250) });
  await f.tick();
  await f.tick();
  assert.equal(f.states.filter((v) => v === "overflow").length, 7);
  assert.equal(f.sent.length, 2);
  for (const r of f.sent) {
    assert.ok(Buffer.byteLength(JSON.stringify(r.data)) <= 4096);
    assert.equal(r.data.rows.length, 2);
  }
  assert.equal(f.sent[1].data.seq, 2);
  await stop();
});
test("an SDK failure cannot start forwarding", async (t) => {
  const f = fixture(t);
  f.options.hyExt.context.onBarrageChange = async (_, receive) => {
    receive(sample);
    await f.tick();
    throw Error("sensitive");
  };
  await assert.rejects(startBarrage(f.options), /could not register/);
  await f.tick();
  assert.equal(f.sent.length, 0);
});
