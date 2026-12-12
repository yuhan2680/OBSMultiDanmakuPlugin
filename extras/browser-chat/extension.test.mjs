import assert from "node:assert/strict";
import {readFile} from "node:fs/promises";
import {test} from "node:test";
import vm from "node:vm";
import {sourceRoom, consoleOrigin, validEntries} from "./rooms.mjs";

const file = name => readFile(new URL(name, import.meta.url), "utf8");

test("identifies public rooms, preserving case and requiring distinct ShowLive parameters", () => {
  for (const [url, platform, room] of [
    ["https://showlive.tw/2024/viewfile.php?webhost=showlive&id=42", "showlive", "42"],
    ["https://live.douyin.com/12", "douyin", "12"],
    ["https://www.huya.com/AbCd", "huya", "AbCd"],
    ["https://www.tiktok.com/@Ab.Cd/live?ref=x", "tiktok", "Ab.Cd"],
    ["https://twitcasting.tv/c:My_Show", "twitcasting", "c:My_Show"],
    ["https://live.kuaishou.com/u/a-B", "kuaishou", "a-B"]
  ]) assert.deepEqual(sourceRoom(url), {platform, room});

  for (const [raw,platform,room] of [
    ["https://live.acfun.cn/live/984","acfun","984"],
    ["https://live.nicovideo.jp/watch/lv723","niconico","lv723"],
    ["https://www.showroom-live.com/r/Mixed_Case","showroom","Mixed_Case"],
    ["https://www.showroom-live.com/room/profile?room_id=42","showroom","id_42"],
    ["https://kick.com/popout/Case/chat","kick","case"],
    ["https://live.vkvideo.ru/Test_TV-12/?ref=list","vklive","test_tv-12"],
    ["https://live.vkplay.ru/Streamer","vklive","streamer"],
    ["https://vkplay.live/Streamer","vklive","streamer"],
    ["https://ci.me/@channel_3/live?ref=list","cime","channel_3"],
    ["https://play.sooplive.com/Channel_3/123?from=live","soop","channel_3/123"],
    ["https://picarto.tv/Artist_3","picarto","Artist_3"],
    ["https://stream.example.org/embed/chat/readonly","owncast","stream.example.org"],
    ["https://rumble.com/chat/popup/60729383?size=large","rumble","60729383"],
    ["https://altstream.online/Artist_3","altstream","artist_3"],
    ["https://altstream.online/Artist_3/chat?ref=test","altstream","artist_3"],
    ["https://www.picarto.tv/chatpopout/Artist_3?view=chat","picarto","Artist_3"],
    ["https://play.sooplive.co.kr/Test","soop","test"],
    ["https://play.afreecatv.com/chan/","soop","chan"],
    ["https://17.live/ja/live/27080104","live17","27080104"],
    ["https://17.live/zh-Hant/live/2941?ref=foo","live17","2941"],
    ["https://chzzk.naver.com/live/1234567890ABCDEF1234567890abcDEF?ref=home","chzzk","1234567890abcdef1234567890abcdef"],
    ["https://m.chzzk.naver.com/live/1234567890abcdef1234567890abcdef/","chzzk","1234567890abcdef1234567890abcdef"],
    ["https://www.douyu.com/348","douyu","348"],
    ["https://m.douyu.com/room/share/348?from=share","douyu","348"],
    ["https://www.douyu.com/topic?rid=123","douyu","123"],
    ["https://www.douyu.com/topic/live_2026?rid=348","douyu","348"]
  ]) assert.deepEqual(sourceRoom(raw),{platform,room});
  assert.deepEqual(sourceRoom("https://live.acfun.cn/room/984?showAvatar=false&theme=default"), {platform:"acfun",room:"984",surface:"acfun-obs"});
  assert.deepEqual(sourceRoom("https://live.acfun.cn/room/984?showAuthorclubOnly=true&theme=default"), {platform:"acfun",room:"984",surface:"acfun-obs-club"});
  for (const url of [
    "https://altstream.online/terms","https://altstream.online/api/chat","https://altstream.online/Artist/chat/x","https://altstream.online.evil/Artist","https://altstream.online/Artist/videos",
    "https://picarto.tv/site","https://picarto.tv/Artist/videos","https://picarto.tv/chatpopout/settings","https://picarto.tv.example.org/Artist",
    "https://stream.example.org/","https://localhost/embed/chat/readonly","https://127.0.0.1/embed/chat/readonly",
    "https://room.local/embed/chat/readonly","https://stream.example.org/embed/chat/readonly?token=x",
    "https://stream.example.org:8443/embed/chat/readonly","https://stream.example.org/embed/chat/readonly#x",
    "https://rumble.com/embed/v105n3b", "https://rumble.com/v12rt2h-demo.html", "https://rumble.com/chat/popup/9007199254740992",
    "https://rumble.com/chat/popup/1?k%65y=ignored", "https://rumble.com/-livestream-api/get-data?key=ignored","https://rumble.com.invalid/chat/popup/1",
    "https://live.acfun.cn/room/0","https://m.live.acfun.cn/room/12","https://live.acfun.cn/room/12?uid=2",
    "https://live.acfun.cn/room/12?showAuthorclubOnly=true&showAuthorclubOnly=false","https://live.acfun.cn/room/12?showAuthorClubOnly=true",
    "https://live.acfun.cn/room/12?theme=foo/bar","https://www.huya.com/search","https://www.huya.com/g",
    "https://kick.com/settings","https://www.showroom-live.com/r/","https://live.nicovideo.jp/watch/foo",
    "https://live.vkvideo.ru/channel","https://live.vkvideo.ru/Stream","https://live.vkvideo.ru/foo/stream/sl_1",
    "https://live.vkvideo.ru/foo#access_token=no","https://live.vkvideo.ru/foo?token=no","https://live.vkvideo.ru.invalid/foo","https://vk.com/streamer",
    "https://www.douyu.com/room/share/42?rid=11","https://www.douyu.com/topic/live?rid=1&rid=2","https://www.douyu.com/?rid=1",
    "https://www.douyu.com/topic/live?rid=0","https://www.douyu.com/room/share/0","https://www.douyu.com/topic/foo/bar?rid=1",
    "https://ci.me/@channel/private","https://ci.me/@channel","https://ci.me.invalid/@channel/live",
    "https://17.live/en/profile/123","https://17.live/ja/live/0","https://17.live.invalid/en/live/33",
    "https://play.sooplive.com/abc/0","https://play.sooplive.com.evil/abc","https://play.sooplive.com/a%2F12","https://play.sooplive.com/abc/123/extra",
    "https://chzzk.naver.com/live/123","https://chzzk.naver.com/video/1234567890abcdef1234567890abcdef",
    "https://chzzk.naver.com.invalid/live/1234567890abcdef1234567890abcdef",
    "https://showlive.tw/2024/viewfile.php?id=3", "https://showlive.tw/2024/viewfile.php?webhost=other&id=3",
    "https://showlive.tw/2024/viewfile.php?id=1&id=2&webhost=showlive", "http://live.douyin.com/313",
    "https://www.huya.com.invalid/AbCd", "https://www.huya.com:8080/AbCd", "https://www.huya.com/a/b",
    "https://www.tiktok.com/@name", "https://name@twitcasting.tv/channel", "https://www.huya.com/a%2Fb"
  ]) assert.equal(sourceRoom(url), null, url);
  assert.equal(consoleOrigin("http://127.0.0.1:17863/"), "http://127.0.0.1:17863");
  assert.equal(consoleOrigin("http://127.0.0.1:17863/oauth/twitch"), null);
  assert.equal(consoleOrigin("http://localhost:17863/"), null);
});

test("relay verifies the sender, live room, chosen console and bounded plain text", async () => {
  const messages = [];
  let listener;
  let targetURL = "http://127.0.0.1:18443/";
  const chrome = {
    runtime: {id: "ext", onMessage: {addListener(callback) { listener = callback; }}},
    tabs: {
      async get(id) { return {id, url: targetURL}; },
      async sendMessage(...args) { messages.push(args); return {ok: true}; }
    }
  };
  const module = new URL("./worker.js", import.meta.url);
  globalThis.chrome = chrome;
  try {
    await import(module.href);
    const sender = {url: "https://www.huya.com/MyRoom", tab: {id: 2}, frameId: 0, id: "ext"};
    const batch = {kind: "batch", target: 3, origin: "http://127.0.0.1:18443", platform: "huya", room: "MyRoom",
      binding:"10101010-1010-1010-1010-010101010101",
      entries: [{author: "A", text: "你好", ignored: 123}]};
    function send(message = batch, from = sender) {
      return new Promise(resolve => { if (!listener(message, from, resolve)) resolve(undefined); });
    }
    assert.deepEqual(await send(), {ok: true});
    assert.deepEqual(await send({...batch, binding:undefined}), {ok:false});
    assert.deepEqual(messages[0], [3, {kind: "relay", platform: "huya", room: "MyRoom", origin: batch.origin,binding:batch.binding,
      entries: [{author: "A", text: "你好"}]}, {frameId: 0}]);
    const rich={author:"A",text:"hello",kind:"super_chat",badges:"MOD",sourceUnits:"2 gifts",emotes:"[wave]",eventID:"id",amount:{decimal:"10.00",currency:"JPY"}};
    assert.equal(validEntries([{...rich,kind:"unauthorized"}]),false);
    assert.equal(validEntries([{...rich,amount:{decimal:"NaN",currency:"EUR"}}]),false);
    assert.equal(validEntries([{...rich,kind:"deletion"}]),false);
    assert.deepEqual(await send({...batch,entries:[{...rich, ignored:"must disappear",amount:{...rich.amount,extra:"discard"}},{author:"X",text:"old",kind:"deletion",relatedID:"id"}]}), {ok:true});
    assert.deepEqual(messages.pop()[1].entries,[rich,{author:"",text:"",kind:"deletion",relatedID:"id"}]);
    assert.equal(await send(batch, {...sender, frameId: 2}), undefined);
    assert.equal(await send(batch, {...sender, id: "other"}), undefined);
    assert.deepEqual(await send({...batch, room: "myroom"}), {ok: false});
    assert.deepEqual(await send({...batch, entries: [{author: "", text: " ".repeat(3)}]}), {ok: false});
    assert.equal(validEntries(Array(25).fill({author: "", text: "x"})), false);
    const widget={...batch,platform:"acfun",room:"984",surface:"acfun-obs-club"};
    const tab={...sender,url:"https://live.acfun.cn/room/984?theme=default&showAuthorclubOnly=true&extra=discard"};
    assert.deepEqual(await send(widget,tab),{ok:true});
    const relayed=messages.pop()[1];
    assert.equal(relayed.surface,widget.surface);
    assert.equal(JSON.stringify(relayed).includes("discard"),false);
    assert.deepEqual(await send(widget,{...tab,url:"https://live.acfun.cn/live/984"}),{ok:false});
    assert.deepEqual(await send(widget,{...tab,url:"https://live.acfun.cn/room/984"}),{ok:false});
    assert.deepEqual(await send({...widget,surface:undefined},tab),{ok:false});
    targetURL = "http://127.0.0.1:2222/";
    assert.deepEqual(await send(), {ok: false});
    assert.equal(messages.length, 1);
  } finally {
    delete globalThis.chrome;
  }
});

test("only the marked console can pair and acknowledge delivery of the pending batch", async () => {
  let listener,receive,expire;
  let marked = true;
  const posted = [], replies = [];
  const location = new URL("http://127.0.0.1:18443/");
  const window={postMessage(data, target) { posted.push([JSON.parse(JSON.stringify(data)), target]); },
    addEventListener(name,callback){if(name==="message")receive=callback;}};
  vm.runInNewContext(await file("console.js"), {
    location,window,crypto,
    setTimeout(fn){expire=fn;return 1;},clearTimeout(){},
    chrome: {runtime: {id: "ext", onMessage: {addListener(fn) { listener = fn; }}}},
    document: {querySelector() { return marked; }}
  });
  const reply = value => replies.push(JSON.parse(JSON.stringify(value)));
  const binding=crypto.randomUUID();
  const ack = (ticket,ok) => ({origin:location.origin,source:window,data:{type:"multistream-public-chat-ack",ticket,ok,binding}});
  const base={origin:location.origin,platform:"tiktok",room:"MyRoom"};
  assert.equal(listener({...base,kind:"pair"},{id:"ext"},reply),true);
  assert.equal(posted[0][0].type,"multistream-public-chat-pair");
  receive(ack(posted[0][0].ticket,true));
  assert.deepEqual(replies,[{ok:true,binding}]);
  const msg = {...base,kind: "relay",binding, entries: [{author: "", text: "a"}]};
  assert.equal(listener(msg, {id: "ext"}, reply),true);
  const ticket=posted[1][0].ticket;
  assert.notEqual(ticket,posted[0][0].ticket);
  receive({...ack(ticket,true),origin:"https://other.test"});
  receive({...ack(ticket,true),source:{}});
  receive(ack("other",true));
  assert.equal(replies.length,1);
  receive(ack(ticket,true));
  receive(ack(ticket,false));
  assert.deepEqual(replies[1],{ok:true});
  listener(msg,{id:"ext"},reply);
  expire();
  receive(ack(posted[2][0].ticket,true));
  assert.deepEqual(replies.slice(2),[{ok:false}]);
  listener(msg, {id: "ext", tab: {id: 8}}, reply);
  listener({...msg, origin: "http://127.0.0.1:123"}, {id: "ext"}, reply);
  marked = false;
  listener(msg, {id: "ext"}, reply);
  assert.equal(posted.length,3);
  assert.deepEqual(posted[1], [{type: "multistream-public-chat", ticket,binding,platform: msg.platform, room: msg.room, entries: msg.entries}, location.origin]);
});

test("capture ignores initial rows, batches new visible rows once and stops after navigation", async () => {
  let listener, observer, tick, retired;
  const sent = [];
  class Element {
    constructor(role, innerText = "", parent = null) {
      this.role = role;
      this.innerText = innerText;
      this.parentElement = parent;
      this.nodeType = 1;
      this.isConnected = true;
      this.children = [];
      if (parent) parent.children.push(this);
    }
    matches(key) { return key === "." + this.role; }
    querySelectorAll(key) { return this.children.flatMap(c => [...(c.matches(key) ? [c] : []), ...c.querySelectorAll(key)]); }
    querySelector(key) { return this.querySelectorAll(key)[0]; }
    closest(key) { return this.matches(key) ? this : this.parentElement?.closest(key); }
    contains(child) { return !!child && (child === this || this.contains(child.parentElement)); }
    checkVisibility() { return !this.hidden; }
    getClientRects() { return [{}]; }
  }
  const root = new Element("chat");
  function row(author, text) {
    const el = new Element("row", "", root);
    new Element("author", author, el);
    new Element("body", text, el);
    return el;
  }
  const old = row("Old", "before start");
  const location = new URL("https://www.huya.com/Room");
  vm.runInNewContext(await file("capture.js"), {
    chrome: {runtime: {id: "ext", onMessage: {addListener(fn) { listener = fn; }},
      async sendMessage(msg) { sent.push(JSON.parse(JSON.stringify(msg))); return {ok: true}; }}},
    document: {querySelectorAll(css) { return root.matches(css) ? [root] : []; }, createElement() { return new Element("div"); }},
    HTMLElement: Element, Node: {ELEMENT_NODE: 1}, location, window: {addEventListener() {}},
    MutationObserver: class {
      constructor(fn) { observer = fn; }
      observe() {}
      disconnect() { retired = true; }
    },
    setInterval(fn) { tick = fn; return 1; }, clearInterval() {}
  });
  const settings = {kind: "capture-start", platform: "huya", room: "Room", target: 7, origin: "http://127.0.0.1:123",
    fields: {container: ".chat", row: ".row", author: ".author", body: ".body"}, authorized: true};
  const command = msg => { let reply; listener(msg, {id: "ext"}, answer => { reply = answer; }); return reply; };
  assert.equal(command({...settings, authorized: false}).ok, false);
  assert.equal(command(settings).active, true);
  const added = row("A", "新增");
  const hidden = row("B", "隐藏");
  hidden.querySelector(".body").hidden = true;
  observer([{addedNodes: [old, added, hidden]}]);
  await tick();
  observer([{addedNodes: [added]}]);
  await tick();
  assert.equal(sent.length, 1);
  assert.deepEqual(sent[0].entries, [{author: "A", text: "新增"}]);
  location.pathname = "/other";
  observer([{addedNodes: [row("C", "其他房间")]}]);
  location.pathname = "/Room";
  await tick();
  assert.equal(retired, true);
  assert.equal(sent.length, 1);
  assert.equal(command({kind: "capture-status"}).active, false);
});

test("extension only requests temporary source access and a loopback host grant", async () => {
  const manifest = JSON.parse(await file("manifest.json"));
  assert.deepEqual(manifest.permissions.sort(), ["activeTab", "scripting"]);
  assert.deepEqual(manifest.host_permissions, ["http://127.0.0.1/*"]);
  assert.equal(manifest.manifest_version, 3);
  for (const script of manifest.content_scripts) assert.deepEqual(script.matches, manifest.host_permissions);
});
