// Private CDP pipe to a separate Chrome for Testing profile. The browser
// never navigates to the provider: the only HTTPS document is delivered
// by Fetch.fulfillRequest, with external DNS disabled as a second guard.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { readFileSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const consoleURL = new URL(readFileSync(0, "utf8"));
assert.equal(consoleURL.hostname, "127.0.0.1");
const extensionPath = fileURLToPath(
  new URL("../../extras/browser-chat/", import.meta.url),
);
const profile = await mkdtemp(path.join(tmpdir(), "multistream-mv3-"));
const processChrome = spawn(
  process.env.CHAT_TEST_CFT,
  [
    "--headless=new",
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-background-networking",
    "--disable-component-update",
    "--disable-gpu",
    "--disable-features=OptimizationHints",
    "--disable-background-timer-throttling",
    "--disable-renderer-backgrounding",
    "--disable-backgrounding-occluded-windows",
    "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
    "--no-proxy-server",
    "--remote-debugging-pipe",
    "--enable-unsafe-extension-debugging",
    "--user-data-dir=" + profile,
    "about:blank",
  ],
  { windowsHide: true, stdio: ["ignore", "ignore", "ignore", "pipe", "pipe"] },
);
const exited = once(processChrome, "exit");
const pending = new Map();
let id = 0;
function rejectPending() {
  for (const [key, resolve] of pending) {
    pending.delete(key);
    resolve({ error: { message: "browser pipe closed" } });
  }
}
processChrome.stdio[3].on("error", rejectPending);
processChrome.stdio[4].on("close", rejectPending);
function call(method, params = {}, sessionId) {
  return new Promise((resolve, reject) => {
    if (!processChrome.stdio[3].writable || processChrome.exitCode !== null)
      return reject(Error("Browser already closed"));
    const timer = setTimeout(() => {
      pending.delete(num);
      reject(Error(method + " timed out"));
    }, 20000);
    const num = ++id;
    pending.set(num, (message) => {
      clearTimeout(timer);
      if (message.error) reject(Error(method + ": " + message.error.message));
      else resolve(message.result);
    });
    processChrome.stdio[3].write(
      JSON.stringify({ id: num, method, params, sessionId }) + "\0",
    );
  });
}
const platform = process.argv[2];
const expectedSites = process.argv[3].split(",").sort();
const widget = platform === "acfun";
const [fixtureURL, expectedRoom] = {
  acfun: [
    "https://live.acfun.cn/room/264381?showAuthorclubOnly=true&showAvatar=false&theme=default",
    "AcFun / 264381 · OBS 仅粉丝团",
  ],
  showlive: [
    "https://showlive.tw/2024/viewfile.php?id=264381&webhost=showlive",
    "ShowLive.tw / 264381",
  ],
  picarto: ["https://picarto.tv/chatpopout/264381", "Picarto / 264381"],
  rumble: ["https://rumble.com/chat/popup/264381", "Rumble / 264381"],
  altstream: ["https://altstream.online/264381/chat", "Altstream / 264381"],
  owncast: ["https://stream.example.org/embed/chat/readonly", "Owncast / stream.example.org"],
  vklive: ["https://live.vkvideo.ru/264381", "VK Video Live / 264381"],
}[platform];
const fixtureHTML =
  '<!doctype html><meta charset="utf-8"><section id="public"><article class="row"><b>Old</b><span>fixture-history</span></article></section>';
function dispatch(msg) {
  if (pending.has(msg.id)) {
    pending.get(msg.id)(msg);
    pending.delete(msg.id);
  } else if (msg.method === "Fetch.requestPaused") {
    const { requestId, request } = msg.params;
    const page = request.url === fixtureURL;
    call(
      "Fetch.fulfillRequest",
      {
        requestId,
        responseCode: page ? 200 : 404,
        responseHeaders: [
          { name: "Content-Type", value: "text/html; charset=utf-8" },
        ],
        body: Buffer.from(page ? fixtureHTML : "").toString("base64"),
      },
      msg.sessionId,
    ).catch(() => {});
  }
}
let buffer = "";
processChrome.stdio[4].setEncoding("utf8").on("data", (chunk) => {
  const parts = (buffer + chunk).split("\0");
  buffer = parts.pop();
  for (const part of parts) if (part) dispatch(JSON.parse(part));
});
async function until(test, what) {
  const end = Date.now() + 14500;
  do {
    const value = await test();
    if (value) return value;
    await delay(100);
  } while (Date.now() < end);
  throw Error(what + " timed out");
}
async function attach(targetId) {
  const { sessionId } = await call("Target.attachToTarget", {
    targetId,
    flatten: true,
  });
  const send = (method, params) => call(method, params, sessionId);
  const evaluate = async (expression) => {
    const { result, exceptionDetails } = await send("Runtime.evaluate", {
      expression,
      returnByValue: true,
      awaitPromise: true,
      userGesture: true,
    });
    if (exceptionDetails)
      throw Error(
        exceptionDetails.exception?.description || exceptionDetails.text,
      );
    return result.value;
  };
  return {
    targetId,
    send,
    evaluate,
    wait: (expression, name) => until(() => evaluate(expression), name),
  };
}
const tab = async () =>
  attach((await call("Target.createTarget", { url: "about:blank" })).targetId);

// Headless window sizes can be clamped by the desktop window manager.
// Exercise the actual CSS viewport, including a narrow OBS dock.
async function narrowPicker(ui) {
  await ui.send("Emulation.setDeviceMetricsOverride", {
    width: 390,
    height: 812,
    deviceScaleFactor: 1,
    mobile: false,
  });
  try {
    await ui.wait(
      "innerWidth===390 && !!document.querySelector('#more-platforms')",
      "390px console",
    );
    const dimensions = await ui.evaluate(`(async()=>{
      document.getElementById("nav-open").click();
      document.getElementById("more-platforms").click();
      await document.fonts.ready;
      await new Promise(requestAnimationFrame);
      const d=document.querySelector("dialog.extra-picker[open]");
      const tiles=Array.from(d.querySelectorAll(".site-tile"));
      const within=(node)=>{
        const box=node.getBoundingClientRect();
        return box.left>=0 && box.right<=innerWidth && node.scrollWidth<=node.clientWidth+1;
      };
      return {sites:tiles.map(tile=>tile.dataset.site).sort(),fit:[d,...tiles,d.querySelector(".site-filters"),d.querySelector(".site-options")].every(within)};
    })()`);
    assert.equal(await ui.evaluate("document.documentElement.lang"), "en");
    assert.equal(
      await ui.evaluate("document.documentElement.dataset.theme"),
      "dark",
    );
    assert.deepEqual(dimensions.sites, expectedSites);
    assert(dimensions.fit, "platform picker clipped horizontally at 390px");
    if (process.env.CHAT_TEST_PICKER_SHOT === "1") {
      const { writeFile } = await import("node:fs/promises");
      const { data } = await ui.send("Page.captureScreenshot", {
        format: "png",
      });
      await writeFile(
        new URL("../../dist/preview-picker-narrow.png", import.meta.url),
        Buffer.from(data, "base64"),
      );
    }
    await ui.evaluate('document.querySelector(".extra-picker").close()');
  } finally {
    await ui.send("Emulation.clearDeviceMetricsOverride");
  }
}

async function exercise() {
  const version = await call("Browser.getVersion");
  const { id } = await call("Extensions.loadUnpacked", { path: extensionPath });
  const ui = await tab();
  await ui.send("Page.enable");
  await ui.send("Page.addScriptToEvaluateOnNewDocument", {
    source:
      'localStorage.setItem("multistream.language","en"); localStorage.setItem("multistream.theme","dark");',
  });
  await ui.send("Page.navigate", { url: consoleURL.href });
  const card = 'document.querySelector("#extra-' + platform + '")';
  if (widget) {
    await ui.wait(
      "document.querySelector('#ui-connection')?.classList.contains('online')",
      "console ready",
    );
    await ui.evaluate(
      `(()=>{
      const field=document.querySelector("#room-link");
      field.value=` +
        JSON.stringify(fixtureURL) +
        `;
      field.dispatchEvent(new Event("input"));
    })()`,
    );
    await ui.wait(
      "document.querySelector('#room-protocol-mode')?.value==='browser' && document.querySelector('#room-protocol-hint')?.textContent.includes('Fan club only')",
      "widget preview",
    );
    await ui.evaluate('document.querySelector("#room-connect").click()');
    await ui.wait(
      card +
        '?.querySelector(".extra-head a")?.href===' +
        JSON.stringify(fixtureURL),
      "canonical OBS link",
    );
  }
  await ui.wait(
    "!!" +
      card +
      '?.querySelector(".extra-head button") && document.querySelector("#ui-connection")?.classList.contains("online")',
    "live console",
  );
  if (platform === "showlive") await narrowPicker(ui);
  await ui.evaluate(
    "window.confirm=()=>true;" +
      card +
      '.querySelector(".extra-head button").click()',
  );
  await ui.wait(
    card + '.querySelector("[data-state]")?.dataset.state==="CONNECTING"',
    "browser receiver",
  );
  const live = await tab();
  await live.send("Fetch.enable", {
    patterns: [{ urlPattern: "*", requestStage: "Request" }],
  });
  await live.send("Page.navigate", { url: fixtureURL });
  await live.wait('!!document.querySelector("#public")', "synthetic room");
  async function openPopup() {
    await call("Target.activateTarget", { targetId: live.targetId });
    const targets = (
      await call("Target.getTargets", { filter: [{ type: "tab" }] })
    ).targetInfos;
    const sourceTab = targets.find((t) => t.url === fixtureURL);
    assert(sourceTab, "source tab missing");
    await call("Extensions.triggerAction", {
      id,
      targetId: sourceTab.targetId,
    });
    const target = await until(
      async () =>
        (await call("Target.getTargets")).targetInfos.find(
          (t) => t.url === "chrome-extension://" + id + "/popup.html",
        ),
      "extension popup",
    );
    const p = await attach(target.targetId);
    await p.wait(
      'document.querySelector("#room")?.textContent===' +
        JSON.stringify(expectedRoom) +
        ' && document.querySelector("#target")?.options.length===1',
      "source and target checks",
    );
    return p;
  }
  const p = await openPopup();
  await ui.evaluate(
    'window.importCounts=[];window.addEventListener("message",e=>{if(e.data?.type==="multistream-public-chat")importCounts.push(e.data.entries?.length)})',
  );
  await p.wait('!document.querySelector("#start").disabled', "popup ready");
  await p.evaluate(
    'document.querySelectorAll("details").forEach(el=>el.open=true)',
  );
  await p.wait(
    'document.querySelector("footer").getBoundingClientRect().bottom <= innerHeight + 1 && document.documentElement.scrollWidth <= innerWidth + 1',
    "popup actions in view",
  );
  const fields = {
    container: "#public",
    row: ".row",
    author: "b",
    body: "span",
    gift: ".gift",
    deletion: ".removed",
    decimal: "strong",
    currency: "small",
  };
  await p.evaluate(
    "for(const [k,v] of Object.entries(" +
      JSON.stringify(fields) +
      ')) document.getElementById(k).value=v;document.querySelector("#authorized").click();document.querySelector("#start").click()',
  );
  await p.wait('!document.querySelector("#stop").disabled', "explicit capture");
  await call("Target.closeTarget", { targetId: p.targetId });
  const insert = (html) =>
    live.evaluate(
      'document.querySelector("#public").insertAdjacentHTML("beforeend",' +
        JSON.stringify(html) +
        ")",
    );
  await insert(
    '<article class="row" id="first"><b>Demo</b><span>fixture-message</span></article><article class="row gift"><b>Demo</b><span>fixture-gift</span><strong>12.50</strong><small>TWD</small></article>',
  );
  const messages = card + '.querySelectorAll(".extra-message")';
  // A hidden tab can process the batch and refresh the server state, but
  // Chrome defers requestAnimationFrame until it becomes visible again.
  await ui.wait(
    "importCounts[0]===2 && " +
      card +
      '.querySelector("[data-state]").dataset.state==="CONNECTED"',
    "background relay",
  );
  await call("Target.activateTarget", { targetId: ui.targetId });
  await ui.wait(
    messages +
      ".length===2 && " +
      card +
      '.textContent.includes("fixture-message") && ' +
      card +
      '.textContent.includes("fixture-gift")',
    "two delivered events",
  );
  assert(
    !(await ui.evaluate(card + '.textContent.includes("fixture-history")')),
  );
  await live.evaluate(
    'document.querySelector("#first").classList.add("removed")',
  );
  await ui.wait(
    "!" +
      card +
      '.textContent.includes("fixture-message") && !!' +
      card +
      '.querySelector("[data-kind=deletion]")',
    "deletion",
  );
  const reopened = await openPopup();
  await reopened.wait(
    '!document.querySelector("#stop").disabled && document.querySelector("#container").value==="#public"',
    "restore picker state",
  );
  assert(
    await reopened.evaluate(
      'document.querySelector("#status").textContent.includes("3 条互动")',
    ),
  );
  await reopened.evaluate('document.querySelector("#stop").click()');
  await reopened.wait(
    'document.querySelector("#stop").disabled && !document.querySelector("#authorized").checked',
    "stop",
  );
  await insert(
    '<article class="row"><span>fixture-after-stop</span></article>',
  );
  await delay(1500);
  assert.deepEqual(await ui.evaluate("importCounts"), [2, 1]);
  await reopened.evaluate(
    'document.querySelector("#authorized").click(); document.querySelector("#start").click()',
  );
  await reopened.wait(
    '!document.querySelector("#stop").disabled',
    "pair again",
  );
  await call("Target.closeTarget", { targetId: reopened.targetId });
  await call("Target.activateTarget", { targetId: ui.targetId });
  assert(
    !(await ui.evaluate(card + '.textContent.includes("fixture-after-stop")')),
  );
  // Reusing the very same room and console must not renew the old grant.
  for (const expected of ["DISCONNECTED", "CONNECTING"]) {
    await ui.evaluate(card + '.querySelector(".extra-head button").click()');
    await ui.wait(
      card +
        '.querySelector("[data-state]").dataset.state==="' +
        expected +
        '" && !' +
        card +
        '.querySelector(".extra-head button").disabled',
      "receiver " + expected,
    );
  }
  await insert(
    '<article class="row"><span>fixture-stale-session</span></article>',
  );
  await ui.wait("importCounts.length===3", "stale binding attempt");
  const expired = await openPopup();
  await expired.wait(
    'document.querySelector("#status").textContent.includes("已断开") && document.querySelector("#stop").disabled && !document.querySelector("#authorized").checked',
    "automatic stop on rejection",
  );
  assert(
    !(await ui.evaluate(
      card + '.textContent.includes("fixture-stale-session")',
    )),
  );
  console.log(
    version.product,
    "MV3 popup, activeTab, worker, local console, rich chat, deletion, stop and stale binding passed",
  );
}
try {
  await exercise();
} finally {
  await call("Browser.close").catch(() => {});
  const timeout = setTimeout(() => processChrome.kill(), 5000);
  await exited;
  clearTimeout(timeout);
  await rm(profile, {
    recursive: true,
    force: true,
    maxRetries: 15,
    retryDelay: 160,
  });
}
