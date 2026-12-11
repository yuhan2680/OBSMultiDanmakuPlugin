import {consoleOrigin, sourceRoom, validEntries} from "./rooms.mjs";

async function relay(message, sender) {
  const source = sourceRoom(sender.url);
  if (!source || source.platform !== message.platform || source.room !== message.room ||
      !Number.isSafeInteger(message.target) || message.target === sender.tab.id || !validEntries(message.entries)) {
    return false;
  }
  const tab = await chrome.tabs.get(message.target);
  if (!message.origin || consoleOrigin(tab.url) !== message.origin) return false;
  const reply = await chrome.tabs.sendMessage(tab.id, {
    kind: "relay",
    platform: source.platform,
    room: source.room,
    origin: message.origin,
    entries: message.entries.map(({author, text}) => ({author, text}))
  }, {frameId: 0});
  return reply?.ok === true;
}

chrome.runtime.onMessage.addListener((message, sender, respond) => {
  if (sender.id !== chrome.runtime.id || !sender.tab || sender.frameId !== 0 || message?.kind !== "batch") return;
  relay(message, sender).then(ok => respond({ok}), () => respond({ok: false}));
  return true;
});
