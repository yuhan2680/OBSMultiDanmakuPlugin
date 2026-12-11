(() => {
  function available() {
    return location.protocol === "http:" && location.hostname === "127.0.0.1" && location.pathname === "/" &&
      !!document.querySelector('meta[name="multistream-public-chat"][content="1"]');
  }

  chrome.runtime.onMessage.addListener((message, sender, respond) => {
    if (sender.id !== chrome.runtime.id || sender.tab || !available()) return;
    if (message?.kind === "probe") {
      respond({ok: true});
    } else if (message?.kind === "relay" && location.origin === message.origin) {
      const {platform, room, entries} = message;
      window.postMessage({type: "multistream-public-chat", platform, room, entries}, location.origin);
      respond({ok: true});
    }
  });
})();
