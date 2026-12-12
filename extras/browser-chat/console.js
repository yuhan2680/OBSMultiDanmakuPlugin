(() => {
  function available() {
    return location.protocol === "http:" && location.hostname === "127.0.0.1" && location.pathname === "/" &&
      !!document.querySelector('meta[name="multistream-public-chat"][content="1"]');
  }

  // Replies are scoped to this document. Neither the application's HTTP
  // session nor the controller launch URL crosses the extension boundary.
  const pending = new Map();
  window.addEventListener("message", event => {
    if (event.source !== window || event.origin !== location.origin ||
        event.data?.type !== "multistream-public-chat-ack") return;
    const {ticket, ok, binding} = event.data;
    pending.get(ticket)?.(ok === true, binding);
  });
  chrome.runtime.onMessage.addListener((message, sender, respond) => {
    if (sender.id !== chrome.runtime.id || sender.tab || !available()) return;
    if (message?.kind === "probe") {
      respond({ok: true});
      return;
    }
    const pair = message?.kind === "pair";
    if ((!pair && message?.kind !== "relay") || location.origin !== message.origin) return;
    if (pending.size >= 32) { respond({ok:false}); return; }
    const ticket=crypto.randomUUID();
    const timeout=setTimeout(()=>pending.get(ticket)?.(false),10000);
    pending.set(ticket, (ok, binding) => {
      pending.delete(ticket);
      clearTimeout(timeout);
      respond(pair && ok ? {ok, binding} : {ok});
    });
    const {platform, room, entries, binding, surface}=message;
    const type=pair ? "multistream-public-chat-pair" : "multistream-public-chat";
    window.postMessage({type,ticket,platform,room,entries,binding,surface},location.origin);
    return true;
  });
})();
