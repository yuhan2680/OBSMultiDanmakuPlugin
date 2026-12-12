import {consoleOrigin, sourceRoom} from "./rooms.mjs";

const byId = id => document.getElementById(id);
const fields = [...document.querySelectorAll("#selectors input")].map(input=>input.id);
let sourceTab;
let source;
const consoles = new Map();
const siteNames = {vklive:"VK Video Live",showlive:"ShowLive.tw",showroom:"SHOWROOM",twitcasting:"TwitCasting",kick:"Kick",huya:"虎牙",douyin:"抖音",kuaishou:"快手",douyu:"斗鱼",acfun:"AcFun",tiktok:"TikTok",niconico:"NicoNico",chzzk:"CHZZK",soop:"SOOP",cime:"CiMe",live17:"17LIVE",rumble:"Rumble",picarto:"Picarto",altstream:"Altstream",owncast:"Owncast"};

function show(active, status) {
  document.body.dataset.active=String(!!active);
  byId("connection").textContent=active?"导入中":"未导入";
  byId("status").textContent = status;
  byId("start").disabled = active || !source || consoles.size === 0;
  byId("target").disabled = active;
  byId("selectors").disabled = active;
  byId("authorized").disabled = active;
  byId("stop").disabled = !active;
  byId("pick").disabled = active || !source;
}

async function command(message) {
  return chrome.tabs.sendMessage(sourceTab.id, message, {frameId: 0});
}

async function initialize() {
  [sourceTab] = await chrome.tabs.query({active: true, currentWindow: true});
  source = sourceRoom(sourceTab?.url);
  byId("room").textContent = source ? (siteNames[source.platform]||source.platform) + " / " + source.room : "未识别直播间";
  if (source?.surface) byId("room").textContent += source.surface==="acfun-obs-club" ? " · OBS 仅粉丝团" : " · OBS 弹幕页";
  byId("room").title = byId("room").textContent;
  if (!source) {
    show(false, "请先打开支持的直播间，再点浏览器工具栏里的扩展图标。");
    return;
  }
  const candidates = await chrome.tabs.query({url: "http://127.0.0.1/*"});
  for (const tab of candidates) {
    const origin = consoleOrigin(tab.url);
    if (!origin) continue;
    const reply = await chrome.tabs.sendMessage(tab.id, {kind: "probe"}, {frameId: 0}).catch(() => null);
    if (!reply?.ok) continue;
    consoles.set(tab.id, origin);
    const position = Number.isSafeInteger(tab.index) ? " · 第 " + (tab.index + 1) + " 个标签页" : "";
    byId("target").add(new Option(origin + position, String(tab.id)));
  }
  if (!consoles.size) byId("target").add(new Option("未找到本机控制台", ""));
  const current = await command({kind: "capture-status"}).catch(() => null);
  const chosen = current?.active ? null : (await command({kind:"picker-status"}).catch(() => null))?.draft;
  const settings = chosen || current?.settings;
  if (settings) {
    fields.forEach(key => { byId(key).value = settings.fields[key] || ""; });
    if (consoles.has(settings.target)) byId("target").value = String(settings.target);
    byId("authorized").checked = !!(current?.active || chosen?.authorized);
    byId("manual").open = !!chosen;
  }
  const ready = chosen ? "已载入点选结果，请核对选择器再开始导入。" : current?.status || "点选评论或手填选择器，再开始导入。";
  show(!!current?.active, current?.active || consoles.size ? ready : "请用同一浏览器打开本机控制台，再重新打开此面板。");
}

async function sameRoom() {
  const current = sourceRoom((await chrome.tabs.get(sourceTab.id)).url);
  return !!current && current.platform === source?.platform && current.room === source.room && current.surface === source.surface;
}

byId("pick").addEventListener("click", async () => {
  if (!source || !byId("authorized").reportValidity()) return;
  try {
    if (!await sameRoom()) {
      show(false, "直播间已更换，请重新打开扩展面板。");
      return;
    }
    await chrome.scripting.executeScript({target:{tabId:sourceTab.id}, files:["picker.js"]});
    const result = await command({kind:"picker-start", authorized:true, target:Number(byId("target").value)});
    if (result?.ok) window.close();
    else show(false, "页面未能进入点选模式，请重新打开扩展。");
  } catch {
    show(false, "无法点选此直播页面，请检查页面访问权限。");
  }
});

byId("selectors").addEventListener("invalid", event => {
  const section=event.target.closest("details");
  if(section) section.open=true;
},true);
byId("form").addEventListener("submit", async event => {
  event.preventDefault();
  const target = Number(byId("target").value);
  if (!source || !consoles.has(target) || !byId("authorized").checked) return;
  byId("start").disabled = true;
  try {
    if (!await sameRoom()) {
      show(false, "直播间已更换，请重新打开扩展面板。");
      return;
    }
    const origin = consoles.get(target);
    const pair = await chrome.tabs.sendMessage(target, {kind:"pair",origin,...source}, {frameId:0}).catch(()=>null);
    if (!pair?.ok || !/^[a-f0-9-]{36}$/.test(pair.binding)) {
      show(false,"请在新版控制台为这个直播间开启接收，再开始导入。");
      return;
    }
    if (!await sameRoom()) {
      show(false, "直播间已更换，请重新打开扩展面板。");
      return;
    }
    await chrome.scripting.executeScript({target: {tabId: sourceTab.id}, files: ["capture.js"]});
    const result = await command({
      kind: "capture-start",
      authorized: true,
      ...source,
      target,
      origin,
      binding:pair.binding,
      fields: Object.fromEntries(fields.map(key => [key, byId(key).value.trim()]))
    });
    if (result?.active) await command({kind:"picker-clear"}).catch(() => null);
    show(!!result?.active, result?.status || "页面暂时无法接收指令。");
  } catch {
    show(false, "无法访问直播页，请重新打开扩展并检查浏览器授予的页面访问权限。");
  }
});

byId("stop").addEventListener("click", async () => {
  const result = await command({kind: "capture-stop"}).catch(() => null);
  byId("authorized").checked = false;
  show(false, result?.status || "页面已关闭或刷新，导入已停止。");
});

initialize().catch(() => show(false, "无法读取当前标签页。请在直播页重新打开扩展。"));
