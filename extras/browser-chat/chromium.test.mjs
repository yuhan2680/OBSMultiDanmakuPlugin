import assert from "node:assert/strict";
import {execFile} from "node:child_process";
import {mkdtemp, readFile, rm, writeFile} from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import {test} from "node:test";
import {pathToFileURL} from "node:url";
import {promisify} from "node:util";

async function inChromium(html) {
  const directory = await mkdtemp(path.join(os.tmpdir(), "multistream-public-comments-"));
  try {
    const fixture = path.join(directory, "comments.html");
    await writeFile(fixture, html);
    // A relaunched Edge process loses its stdout pipe on Windows.
    const edge = process.platform === "win32" && path.basename(process.env.CHAT_TEST_CHROMIUM).toLowerCase() === "msedge.exe";
    const {stdout, stderr} = await promisify(execFile)(process.env.CHAT_TEST_CHROMIUM, [
      ...(edge ? ["--edge-skip-compat-layer-relaunch"] : []),
      "--headless=new", "--disable-gpu", "--disable-background-networking", "--disable-component-update",
      "--no-first-run", "--user-data-dir=" + path.join(directory, "profile"), "--virtual-time-budget=6000",
      "--dump-dom", pathToFileURL(fixture).href
    ], {timeout: 30000, windowsHide: true, maxBuffer: 4 << 20});
    const status = /<output id="result">([^<]*)<\/output>/.exec(stdout)?.[1];
    assert.equal(status, "passed", status || stderr.trim() || "Headless browser did not report a successful fixture.");
  } finally {
    await rm(directory, {recursive: true, force: true, maxRetries: 3, retryDelay: 100});
  }
}

// Real DOM operations in an isolated browser profile. The runtime transport is a local test double.
test("Chromium reads newly appended visible text and ends collection on stop", {
  skip: !process.env.CHAT_TEST_CHROMIUM
}, async () => {
    const capture = await readFile(new URL("./capture.js", import.meta.url), "utf8");
    await inChromium(`<!doctype html><meta charset="utf-8"><section id="comments">
      <p class="comment"><b>old</b><span>initial row</span></p></section><output id="result">pending</output>
      <script>
      let receive;
      const batches = [];
      globalThis.chrome = {runtime: {id: 'local-extension', onMessage: {addListener(f) { receive = f; }},
        async sendMessage(m) { batches.push(m.entries); return {ok: true}; }}};
      const command = message => receive(message, {id: 'local-extension'}, () => {});
      </script><script>${capture}</script><script>
      command({kind: 'capture-start', authorized: true, room: '42', platform: 'showlive', target: 3,
        origin: 'http://127.0.0.1:1111', fields: {container: '#comments', row: '.comment', author: 'b', body: 'span'}});
      const comments = document.getElementById('comments');
      comments.insertAdjacentHTML('beforeend', '<p class="comment"><b>A</b><span>新增</span></p><p hidden class="comment"><b>B</b><span>hidden</span></p>');
      setTimeout(() => {
        command({kind: 'capture-stop'});
        comments.insertAdjacentHTML('beforeend', '<p class="comment"><b>C</b><span>stopped</span></p>');
      }, 900);
      setTimeout(() => {
        document.getElementById('result').textContent = batches.length === 1 && batches[0].length === 1 &&
          batches[0][0].author === 'A' && batches[0][0].text === '新增' ? 'passed' : 'failed';
      }, 1600);
      </script>`);
});

test("Chromium picks two rows, previews selectors and relays only after an explicit start", {
  skip: !process.env.CHAT_TEST_CHROMIUM
}, async () => {
  const [picker, capture] = await Promise.all(["picker.js", "capture.js"].map(
    script => readFile(new URL(script, import.meta.url), "utf8")));
  await inChromium(`<!doctype html><meta charset="utf-8"><div id="live"><div class="comments">
    <article class="评论"><a class="author">A</a><span class="msg">首条</span></article>
    <article class="评论"><a class="author">B</a><span class="msg">次条</span></article>
    </div></div><form><input id="private"></form><output id="result">pending</output>
    <script>
    const listeners = [], batches = [];
    globalThis.chrome = {runtime:{id:"ext", onMessage:{addListener(f) { listeners.push(f); }},
      async sendMessage(m) { batches.push(m.entries); return {ok:true}; }}};
    function command(msg) {
      let reply;
      for (const fn of listeners) fn(msg, {id:"ext"}, value => {reply = value;});
      return reply;
    }
    let panel;
    const attach = Element.prototype.attachShadow;
    Element.prototype.attachShadow = function(options) { panel = attach.call(this, options); return panel; };
    const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
    const check = (condition, reason) => { if (!condition) throw Error(reason); };
    const button = text => Array.from(panel.querySelectorAll("button")).find(b => b.textContent === text);
    </script><script>${picker}</script><script>${capture}</script><script>
    (async () => {
      const result = document.getElementById("result");
      try {
        check(!command({kind:"picker-start", authorized:false}) && !panel, "opened picker without permission");
        const start = () => command({kind:"picker-start", authorized:true, target:8});
        start();
        document.getElementById("private").click();
        check(panel.textContent.includes("不能选择"), "accepted form");
        window.dispatchEvent(new KeyboardEvent("keydown", {key:"Escape", bubbles:true}));
        check(!panel.host.isConnected && !command({kind:"picker-status"}).draft, "escape retained draft");
        start();
        const [first, second] = document.querySelectorAll(".msg");
        first.click();
        first.click();
        check(panel.textContent.includes("请选择另一条"), "selected the same comment twice");
        second.click();
        check(panel.textContent.includes("当前匹配 2 行") && !command({kind:"picker-status"}).draft, "missing review step");
        button("点选作者").click();
        document.querySelectorAll(".author")[1].click();
        button("使用这些选择器").click();
        const draft = command({kind:"picker-status"}).draft;
        check(draft.target === 8 && draft.authorized && !command({kind:"capture-status"}).active, "selection started importing or lost tab");
        const list = document.querySelector(draft.fields.container);
        const rows = list.querySelectorAll(draft.fields.row);
        check(rows.length === 2 && rows[1].querySelector(draft.fields.body) === second &&
          rows[1].querySelector(draft.fields.author).textContent === "B", "selectors do not match picked elements");
        const add = text => {
          const row = rows[0].cloneNode(true);
          row.querySelector(".msg").textContent = text;
          list.append(row);
        };
        add("before start");
        const started = command({kind:"capture-start", ...draft, platform:"showlive", room:"42", origin:"http://127.0.0.1:42"});
        check(started.active, "could not start with reviewed selectors");
        command({kind:"picker-clear"});
        add("after start");
        await wait(900);
        check(batches.length === 1 && batches[0].length === 1 && batches[0][0].text === "after start" &&
          batches[0][0].author === "A", "new comment not captured or replayed history");
        const fields={...draft.fields, super_chat:".paid", badges:".badge", decimal:".money",currency:".currency",sourceUnits:".quantity",emotes:".face",eventID:".public-id",deletion:".withdrawn"};
        check(command({kind:"capture-start", ...draft,fields, platform:"showlive",room:"42",origin:"http://127.0.0.1:42"}).active,"rich setup");
        const paid=rows[0].cloneNode(true);
        paid.querySelector(".msg").textContent="visible";
        paid.insertAdjacentHTML("beforeend",'<span class="paid">SC</span><b class="badge">Fan</b><b class="money">39.20</b><b class="currency">CNY</b><b class="quantity">2 份</b><i class="face">[smile]</i><i class="public-id">42</i>');
        list.append(paid);
        await wait(850);
        const event=batches[1]?.[0];
        check(event?.kind==="super_chat" && event.eventID==="42" && event.amount.decimal==="39.20" && event.amount.currency==="CNY" && event.sourceUnits==="2 份" && event.emotes==="[smile]" && event.badges==="Fan","visible fields or units");
        paid.classList.add("withdrawn");
        await wait(850);
        check(batches[2]?.[0].kind==="deletion" && batches[2]?.[0].relatedID==="42" && !batches[2][0].text,"withdrawal");
        paid.remove();
        await wait(750);
        check(batches.length===3,"removal incorrectly treated as deletion");
        result.textContent = "passed";
      } catch (error) { result.textContent = error.message; }
    })();
    </script>`);
});

test("Chromium follows visible IDs when a list reuses a row without importing edits or earlier history", {
  skip: !process.env.CHAT_TEST_CHROMIUM
}, async () => {
  const capture = await readFile(new URL("./capture.js",import.meta.url),"utf8");
  await inChromium(`<!doctype html><meta charset="utf-8">
    <section id="chat"><article class="row"><i>initial</i><b>old</b></article></section>
    <output id="result">pending</output>
    <script>
      const batches=[];
      let receive;
      globalThis.chrome={runtime:{id:"ext",onMessage:{addListener(fn){receive=fn}},
        async sendMessage(msg){batches.push(...msg.entries);return {ok:true}}}};
    </script><script>${capture}</script><script>
    (async()=>{
      const row=document.querySelector(".row"), result=document.getElementById("result");
      receive({kind:"capture-start",authorized:true,room:"42",platform:"huya",target:2,
        fields:{container:"#chat",row:".row",body:"b",eventID:"i",deletion:".deleted",like:".like",super_sticker:".paid"}},
        {id:"ext"}, r=>{if(!r.active)throw Error("setup")});
      async function change(id,text,kind=""){
        row.className="row "+kind;
        row.querySelector("i").firstChild.data=id;
        row.querySelector("b").firstChild.data=text;
        await new Promise(r=>setTimeout(r,720));
      }
      await change("initial","edit");
      await change("m1","A","like");
      await change("m1","edit");
      await change("m1","","deleted");
      await change("m2","B","paid");
      await change("m1","removed");
      await change("initial","previous");
      result.textContent=batches.length===3 && batches[0].kind==="like" && batches[0].eventID==="m1" &&
        batches[0].text==="A" && batches[1].kind==="deletion" && batches[1].relatedID==="m1" &&
        batches[2].kind==="super_sticker" && batches[2].eventID==="m2" && batches[2].text==="B" ? "passed":"wrong reuse";
    })();
    </script>`);
});

test("reopened popup restores the reviewed selectors and starts with the user's final edits", {
  skip: !process.env.CHAT_TEST_CHROMIUM
}, async () => {
  const [form, popup, rooms] = await Promise.all(["popup.html", "popup.mjs", "rooms.mjs"].map(
    name => readFile(new URL(name, import.meta.url), "utf8")));
  const fixture = `
    <output id="result">pending</output><script>
    const sourceURL = 'https://www.huya.com/Room';
    const calls = [];
    const draft = {target:22, authorized:true, fields:{container:'#comments', row:':scope > li', author:'b', body:'span'}};
    globalThis.chrome = {
      scripting:{async executeScript(value) { calls.push(value.files[0]); }},
      tabs:{
        async query(q) { return q.active ? [{id:17,url:sourceURL}] : [{id:21,url:'http://127.0.0.1:1121/'},{id:22,url:'http://127.0.0.1:1122/'}]; },
        async get() {return {id:17,url:sourceURL};},
        async sendMessage(tab, message) {
          if (message.kind === 'probe') return {ok:true};
          if (message.kind === 'pair') return {ok:tab===22 && message.platform==="huya" && message.room==="Room",binding:"10101010-1010-1010-1010-010101010101"};
          if (message.kind === 'picker-status') return {draft};
          if (message.kind === 'capture-status') return {active:false,settings:{target:21,fields:{container:'.old'}}};
          if (message.kind === 'capture-start') { calls.push(message); return {active:true, status:'正在导入新增评论'}; }
          if (message.kind === 'picker-clear') calls.push(message.kind);
        }
      }
    };
    (() => {
    ${rooms.replace(/^export /gm, "")}
    ${popup.replace(/^import [^\n]+\n/, "")}
    })();
    const check = (ok, reason) => { if (!ok) throw Error(reason); };
    const el = id => document.getElementById(id);
    setTimeout(async () => {
      try {
        check(el('target').value === '22' && el('authorized').checked && el('row').value === draft.fields.row &&
          el('status').textContent.includes('点选结果') && !el('start').disabled, 'review fields or selected console not restored');
        check(!calls.length, 'popup started importing without approval');
        el('body').value = 'span.text';
        el('start').click();
        await new Promise(done => setTimeout(done, 40));
        check(calls[0] === 'capture.js' && calls[1].target === 22 && calls[1].platform === 'huya' &&
          calls[1].binding==="10101010-1010-1010-1010-010101010101" &&
          calls[1].fields.body === 'span.text' && calls[2] === 'picker-clear' && el('start').disabled &&
          !el('stop').disabled, 'reviewed settings not used for explicit start');
        el('result').textContent = 'passed';
      } catch(error) { el('result').textContent = error.message; }
    }, 30);
    </script>`;
  await inChromium(form.replace(/<script type="module"[^>]*><\/script>/, "").replace("</body>", fixture + "</body>"));
});
