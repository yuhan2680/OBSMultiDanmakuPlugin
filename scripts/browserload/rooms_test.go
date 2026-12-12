package browserload_test

import (
	"encoding/json"
	"testing"
)

// Exercise the real page, resolver, room continuation and profile settings.
// Only browser consent and platform access are replaced with local responses.
func TestBrowserPasteRoomAndPlatformSetup(t *testing.T) {
	f := startBrowser(t, `
(async () => {
  const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
  const wait = async (fn, message) => {
    for (let i = 0; i < 180; i++) {
      if (fn()) return;
      await delay(20);
    }
    throw Error(message);
  };
  const assert = (condition, message) => { if (!condition) throw Error(message) };
  const byID = id => document.getElementById(id);
  const out = () => byID("room-result").textContent;
  const request = window.fetch.bind(window);
  const calls = [];
  let release, oldStarted = false;
  try {
    await wait(() => byID("ui-connection").classList.contains("online"), "page not ready");
    // The harness controls the clock for status updates after simulated consent.
    source.close();
    window.fetch = async (path, opts) => {
      if (path==="/api/config" && opts?.method==="PUT") {
        const snapshot=JSON.parse(opts.body).expectedRooms;
        assert(snapshot && ["youtube","bilibili","twitch"].every(p=>typeof snapshot[p]==="string"), "room snapshot incomplete");
      }
      if (path.startsWith("/api/rooms/") || path === "/api/platform/setup" || path.startsWith("/api/auth/")) {
        assert(opts.headers["X-Profile-ID"] === cfg.profileID && !!opts.headers["X-CSRF-Token"], "missing profile/CSRF");
        const body = JSON.parse(opts.body);
        calls.push({path, body});
        if (path === "/api/rooms/resolve" && body.link.includes("slowroom")) {
          oldStarted = true;
          await new Promise(resolve => { release = resolve });
        }
        if (path === "/api/platform/setup" || path.startsWith("/api/auth/")) return new Response("{}");
      }
      return request(path, opts);
    };
    const paste = text => { byID("room-link").value = text; byID("room-link").dispatchEvent(new Event("input")) };
    const clipboard = text => {
      const clipboardData = new DataTransfer();
      clipboardData.setData("text/plain", text);
      byID("room-link").select();
      const event = new ClipboardEvent("paste", {clipboardData, cancelable:true, bubbles:true});
      byID("room-link").dispatchEvent(event);
      assert(event.defaultPrevented, "browser would truncate the pasted URL");
    };
    clipboard("https://www.douyu.com/room/share/123?tracking=" + "a".repeat(4096));
    assert(!byID("room-link").value && byID("room-connect").disabled && !calls.length, "oversized paste left a connectable room");
    clipboard("分享直播间\r\nhttps://www.douyu.com/room/share/123\r\n456");
    await wait(() => out().includes("123"), "share link with line breaks not recognized");
    assert(!out().includes("123456"), "text appended to a numeric room");
    clipboard("https://www.twitch.tv/abc\nhttps://www.douyu.com/123");
    await wait(() => byID("room-link").getAttribute("aria-invalid") === "true", "multiple room links accepted");
    paste("https://example.invalid/live");
    await wait(() => byID("room-link").getAttribute("aria-invalid")==="true", "no error for unsupported host");
    paste("https://www.twitch.tv/slowroom");
    await wait(() => oldStarted, "no preview");
    paste("https://www.twitch.tv/FixtureRoom?from=fixture");
    await wait(() => out().includes("fixtureroom"), "no recognized room");
    assert(byID("notice").hidden, "unexpected error on a fresh console: " + byID("notice").textContent);
    release();
    await delay(100);
    assert(out().includes("fixtureroom") && !out().includes("slowroom"), "late preview overwrote new input");
    assert(calls.every(c=>c.path.endsWith("/resolve")), "preview connected without submit");
    byID("room-connect").click();
    await wait(() => dialog.open && input("clientID"), "missing settings continuation");
    assert(editing==="twitch" && input("room").value==="fixtureroom" && document.activeElement===input("clientID"), "wrong fields or focus");
    assert(input("clientID").parentElement.textContent.includes("http://localhost:"+location.port+"/oauth/twitch"), "Twitch callback does not match this instance");
    assert(byID("save-settings").textContent.includes("连接聊天") && !input("enabled").checked, "wrong save intent or relay enabled");
    input("clientID").value = "fixture-client-id";
    input("sessionOnly").checked = true;
    byID("save-settings").click();
    await wait(() => !dialog.open, "save did not continue and close");
    const setups=()=>calls.filter(c=>c.path==="/api/platform/setup");
    assert(setups().length===1 && setups()[0].body.room==="fixtureroom" && setups()[0].body.connect && !setups()[0].body.ingest && setups()[0].body.sessionOnly, "chat authorization lost pending options");
    assert(!byID("room-link").value.includes("from=fixture"), "tracking parameter retained");
    render({...statusData, setups:{twitch:{stage:"authorizing",ingestSaved:false}}});
    assert(out().includes("系统浏览器"), "no browser authorization progress");
    render({...statusData, chats:{twitch:{state:"CONNECTED"}}, setups:{twitch:{stage:"done",ingestSaved:false}}});
    assert(out().includes("已连接"), "chat completion hidden");
    render({...statusData, rooms:{...statusData.rooms,twitch:"anotherroom"}});
    assert(!out().includes("fixtureroom") && !out().includes("已连接"), "status for another room appeared under stale label");
    await delay(40);
    openSettings("twitch");
    [...form.querySelectorAll("button")].find(b=>b.textContent==="保存并授权").click();
    await wait(()=>calls.some(c=>c.path==="/api/auth/twitch/begin"), "standalone reauthorization was lost");
    assert(setups().length===1, "standalone reauthorization ran empty setup");
    byID("authorize-ingest").click();
    await wait(()=>setups().length===2 && !byID("authorize-ingest").disabled, "missing ingest request");
    const ingest = setups()[1].body;
    assert(ingest.platform==="twitch" && ingest.room==="fixtureroom" && ingest.ingest && !ingest.connect && ingest.sessionOnly, "wrong stand-alone ingest action");
    assert(cfg.targets.find(t=>t.id==="twitch").ingestAccess, "requested ingest access preference was lost");
    assert(input("ingestAccess").checked, "fixture lacks saved ingest access");
    const authBegins = () => calls.filter(c=>c.path==="/api/auth/twitch/begin").length;
    [...form.querySelectorAll("button")].find(b=>b.textContent==="保存并授权").click();
    await wait(()=>authBegins()===2, "saved ingest access prevented explicit reauthorization");
    assert(setups().length===2, "explicit reauthorization reused an old token to fetch the key");
    assert(!cfg.targets.find(t=>t.id==="twitch").enabled, "chat or ingest enabled relay");
    render({...statusData, setups:{twitch:{stage:"fetching",ingestSaved:false}}});
    assert(byID("setup-progress").textContent.includes("正在读取"), "no fetching progress");
    render({...statusData, setups:{twitch:{stage:"done",ingestSaved:true}}});
    assert(byID("setup-progress").textContent.includes("推流地址和密钥已保存") && byID("twitch-configured").textContent.includes("已保存"), "saved markers missing");
    assert(!input("streamKey").value && !input("ingestURL").value && input("streamKey").placeholder.includes("已保存"), "saved credentials not masked");
    render({...statusData, setups:{twitch:{stage:"error",ingestSaved:false,detail:"fixture permission denied"}}});
    assert(byID("setup-progress").textContent.includes("fixture permission denied") && byID("twitch-setup").textContent.includes("fixture permission denied"), "error detail hidden");
    dialog.close();
    await delay(40);
    paste("https://live.bilibili.com/12345");
    byID("room-connect").click();
    await wait(()=>dialog.open && editing==="bilibili", "Bilibili room continuation missing");
    assert(!byID("authorize-ingest") && !!form.querySelector('a[href^="https://link.bilibili.com/"]'), "Bilibili ingest guidance");
    assert(!input("directReadApproved").checked && input("room").value==="12345", "Bilibili permission pre-granted");
    dialog.close();
    await wait(()=>out().includes("已取消连接"), "closing settings retained pending intent");
    openSettings("bilibili");
    assert(byID("save-settings").textContent==="保存设置", "unexpected save and connect after cancellation");
    dialog.close();
    await delay(40);
    paste("https://youtu.be/A1b2C3d4E5f");
    byID("room-connect").click();
    await wait(()=>dialog.open && editing==="youtube", "no YouTube setup");
    input("clientID").value="fixture-youtube";
    input("clientSecret").value="fixture-client-secret";
    input("sessionOnly").checked=true;
    byID("authorize-ingest").click();
    await wait(()=>setups().length===3 && !byID("authorize-ingest").disabled, "missing combined consent request");
    const both=setups()[2].body;
    assert(both.platform==="youtube" && both.room==="A1b2C3d4E5f" && both.ingest && both.connect && both.sessionOnly, "lost room or chat continuation during OAuth + ingest");
    assert(input("clientSecret").value==="" && !document.body.innerText.includes("fixture-client-secret"), "submitted credential visible");
    dialog.close();
    await delay(40);
    openSettings("youtube");
    input("room").value="";
    byID("authorize-ingest").click();
    await wait(()=>setups().length===4 && !byID("authorize-ingest").disabled, "missing auto-selection request");
    assert(setups()[3].body.room==="" && !setups()[3].body.connect, "empty broadcast selection not preserved");
    render({...statusData,rooms:{...statusData.rooms,youtube:"Auto1234567"},setups:{youtube:{stage:"done",ingestSaved:true}}});
    assert(input("room").value==="Auto1234567", "authorized broadcast selection lost in open settings");
    await request("/test-result", {method:"POST",body:JSON.stringify("ok")});
  } catch (e) {
    await request("/test-result", {method:"POST",body:JSON.stringify(String(e.stack||e))});
  }
})();`)
	select {
	case raw := <-f.result:
		var message string
		if json.Unmarshal(raw, &message) != nil || message != "ok" {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("room and authorization workflow timed out")
	}
}
