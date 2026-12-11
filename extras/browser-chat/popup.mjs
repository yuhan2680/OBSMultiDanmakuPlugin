import {consoleOrigin, sourceRoom} from "./rooms.mjs";

const byId = id => document.getElementById(id);
const fields = ["container","row","author","body","gift","super_chat","membership","subscription","deletion","eventID","badges","emotes","decimal","currency","sourceUnits"];
let sourceTab;
let source;
const consoles = new Map();

function show(active, status) {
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
  byId("room").textContent = source ? source.platform + " / " + source.room : "请在支持的直播间标签页打开此扩展。";
  if (!source) return;
  const candidates = await chrome.tabs.query({url: "http://127.0.0.1/*"});
  for (const tab of candidates) {
    const origin = consoleOrigin(tab.url);
    if (!origin) continue;
    const reply = await chrome.tabs.sendMessage(tab.id, {kind: "probe"}, {frameId: 0}).catch(() => null);
    if (!reply?.ok) continue;
    consoles.set(tab.id, origin);
    byId("target").add(new Option(origin + " · 标签页 " + tab.id, String(tab.id)));
  }
  const current = await command({kind: "capture-status"}).catch(() => null);
  const chosen = current?.active ? null : (await command({kind:"picker-status"}).catch(() => null))?.draft;
  const settings = chosen || current?.settings;
  if (settings) {
    fields.forEach(key => { byId(key).value = settings.fields[key] || ""; });
    if (consoles.has(settings.target)) byId("target").value = String(settings.target);
    byId("authorized").checked = !!(current?.active || chosen?.authorized);
  }
  const ready = chosen ? "已载入点选结果，请核对选择器再开始导入。" : current?.status || "就绪";
  show(!!current?.active, current?.active || consoles.size ? ready : "请用同一浏览器打开本机控制台，再重新打开此面板。");
}

async function sameRoom() {
  const current = sourceRoom((await chrome.tabs.get(sourceTab.id)).url);
  return !!current && current.platform === source?.platform && current.room === source.room;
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
    await chrome.scripting.executeScript({target: {tabId: sourceTab.id}, files: ["capture.js"]});
    const result = await command({
      kind: "capture-start",
      authorized: true,
      ...source,
      target,
      origin: consoles.get(target),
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
