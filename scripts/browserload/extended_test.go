package browserload_test

import (
	"encoding/json"
	"testing"
)

// Exercise the actual console and authenticated HTTP/SSE handlers. The only
// external input is the same postMessage envelope the optional extension sends.
func TestBrowserShowLiveImport(t *testing.T) {
	f := startBrowser(t, `
(async () => {
  const id = name => document.getElementById(name);
  const wait = async (predicate, reason) => {
    const end = performance.now() + 5000;
    while (!predicate()) {
      if (performance.now() >= end) throw Error(reason);
      await new Promise(resolve => setTimeout(resolve, 25));
    }
  };
  const check = (ok, message) => { if (!ok) throw Error(message); };
  const room = "473829";
  const link = "https://showlive.tw/2024/viewfile.php?id=" + room + "&webhost=showlive";
  const card = () => id("extra-showlive");
  const rows = () => Array.from(card().querySelectorAll(".extra-message"));
  const post = (to, entries) => window.postMessage({
    type: "multistream-public-chat", platform: "showlive", room: to, entries
  }, location.origin);
  const fill = (field, value) => {
    field.value = value;
    field.dispatchEvent(new Event("input", {bubbles: true}));
  };
  const report = value => fetch("/test-result", {method:"POST", body:JSON.stringify(value)});
  try {
    await wait(() => id("more-platforms") && id("ui-connection").classList.contains("online"), "console did not connect");
    id("more-platforms").click();
    const picker = document.querySelector("dialog.extra-picker[open]");
    const option = picker?.querySelector('button[title^="https://showlive.tw/"]');
    check(!!option, "ShowLive missing from platform picker");
    option.click();
    const input = id("room-link");
    check(!picker.open && input.value.slice(input.selectionStart, input.selectionEnd) === "123456", "sample ID is not selected");
    fill(input, link);
    await wait(() => id("room-result").textContent.includes(room), "room preview missing");
    id("room-connect").click();
    await wait(() => card()?.querySelector(".extra-head a")?.href === link, "canonical room card missing");
    const toggle = card().querySelector(".extra-head button");
    const state = () => card().querySelector("[data-state]")?.dataset.state;
    const before = {author:"X", text:"before consent"};
    post(room, [before]);
    let confirmations = 0;
    window.confirm = () => { confirmations++; return false; };
    toggle.click();
    await wait(() => confirmations === 1 && !toggle.disabled, "missing start confirmation");
    check(state() === "DISCONNECTED", "declined permission opened the receiver");
    window.confirm = () => true;
    // Reproduce an SSE status racing ahead of the receiver's HTTP response.
    // Hold back that response and deliver the new status on purpose.
    const fetchNow = window.fetch;
    const beforePairing = statusData;
    let release,delayed=false;
    const gate = new Promise(resolve=>release=resolve);
    window.fetch = async (...args)=>{
      const res=await fetchNow(...args);
      if (String(args[0]).endsWith("/api/rooms/browser") && args[1]?.method==="POST" && !delayed) {
        delayed=true;
        await gate;
      }
      return res;
    };
    toggle.click();
    await wait(()=>delayed, "receiver was not requested");
    await refresh();
    const premature = state() === "CONNECTING";
    window.fetch=fetchNow;
    release();
    check(!premature,"receiver advertised before pairing data arrived");
    await wait(() => state() === "CONNECTING", "browser receiver did not start");
    check(statusData.statusSerial > beforePairing.statusSerial,"status ordering missing");
    render(beforePairing);
    check(state() === "CONNECTING", "delayed disconnect cleared the receiver");

    const first = {author:"MiXeD Author", text:"公开评论 <i>原样文字</i>"};
    const second = {author:"主播", text:"换个话题"};
    post("473830", [{author:"错误房间", text:"private-fixture"}]);
    post(room, [first, second]);
    await wait(() => rows().length === 2, "real SSE did not render two submitted comments");
    check(rows()[0].querySelector("b").textContent === first.author &&
      rows()[0].querySelector("span").textContent === first.text &&
      !rows()[0].querySelector("i") && rows()[1].querySelector("span").textContent === second.text, "comment content or order changed");
    check(!id("chat-lanes").textContent.includes(first.text), "extended source appeared in a core lane");
    const history = await http("/api/chat/export", "POST", {platform:"showlive", format:"json", confirm:true});
    check(history.length === 2 && history.every(e => e.roomID === room && e.platform === "showlive" && e.kind === "text") &&
      history[0].text === first.text && history[1].text === second.text, "backend accepted an unexpected room or pre-consent entry");

    const find = document.querySelector(".chat-search input");
    fill(find, "mixed author");
    await wait(() => rows().length === 1 && rows()[0].textContent.includes(first.text), "author search failed");
    fill(find, second.text);
    await wait(() => rows().length === 1 && rows()[0].textContent.includes(second.text), "message search failed");
    fill(find, "");
    await wait(() => rows().length === 2, "clearing the search did not restore history");
    const rich={kind:"super_chat",author:"Supporter",text:"paid-original",eventID:"fixture-1",badges:"PRO",emotes:"[wave]",amount:{decimal:"9.90",currency:"TWD"},sourceUnits:"1 份"};
    post(room,[rich]);
    await wait(()=>rows().length===3,"missing rich event");
    check(["醒目留言","PRO","[wave]","9.90 TWD","1 份"].every(s=>rows()[2].textContent.includes(s)),"rich labels or units missing");
    const show=card().querySelector(".extra-filter");
    const choose = value => {show.value=value;show.dispatchEvent(new Event("change"));};
    check(show.value==="all" && show.getAttribute("aria-label"),"missing per-platform filter");
    choose("support");
    check(rows().length===1 && rows()[0].textContent.includes("paid-original"),"support filter lost Super Chat");
    fill(find,"mixed author");
    check(rows().length===0,"search ignored active type filter");
    fill(find,"");
    check(localStorage.getItem("multistream.extra.messages.showlive")==="support","view preference not saved");
    choose("all");
    check(rows().length===3&&!localStorage.getItem("multistream.extra.messages.showlive"),"reset filter did not restore comments");
    const pause=Array.from(card().querySelectorAll("button")).find(b=>b.textContent==="暂停");
    pause.click();
    fill(find, "paid-original");
    const removedAt=performance.now();
    post(room,[{author:"New",text:"held-during-pause",kind:"gift",eventID:"gift-2"},{author:"",text:"",kind:"deletion",relatedID:"fixture-1"}]);
    await wait(()=>!rows().some(r=>r.textContent.includes("paid-original")),"deleted text remained");
    check(performance.now()-removedAt<2400,"deletion waited for SSE reconnect");
    fill(find,"");choose("support");
    check(!rows().length && pause.getAttribute("aria-pressed")==="true","pause leaked a new gift during a redraw");
    choose("all");
    check(rows().length===2&&!card().textContent.includes("held-during-pause"),"resuming search leaked new messages");
    EmotePacks.setItems([{provider:"showlive-local",id:"test",name:second.text}]);
    check(rows().length===2&&rows()[1].querySelector("img")?.alt===second.text,"paused list did not load a local emote");
    EmotePacks.setItems([]);
    check(rows().length===2&&!card().querySelector(".extra-message img")&&rows()[1].textContent.includes(second.text)&&!card().textContent.includes("held-during-pause")&&pause.getAttribute("aria-pressed")==="true","clearing an emote changed pause state or leaked messages");
    pause.click();
    await wait(()=>rows().length===4&&rows()[3].dataset.kind==="deletion","missing retraction");
    choose("chat");
    check(rows().length===2 && rows().every(row=>row.dataset.kind==="text"),"chat-only filter leaked gift or deletion");
    const filtered=await http("/api/chat/export","POST",{platform:"showlive",format:"json",confirm:true});
    check(filtered.length===4&&filtered[3].protocol==="browser"&&!JSON.stringify(filtered).includes("paid-original"),"withdrawn entry exported");
    toggle.click();
    await wait(() => state() === "DISCONNECTED", "receiver did not stop");
    await new Promise(resolve => {
      window.addEventListener("message", resolve, {once:true});
      post(room, [{author:"X", text:"after stop"}]);
    });
    const stopped = await http("/api/chat/export", "POST", {platform:"showlive", format:"json", confirm:true});
    check(stopped.length === 4, "stopped receiver accepted another message");
    const options = card().querySelector(".extra-options");
    options.querySelector("summary").click();
    const remove = [...options.querySelectorAll("button")].find(b => b.textContent === "移除房间");
    check(options.open && remove, "remove action missing");
    remove.click();
    await wait(() => !card() && !id("extended-source-nav").textContent.includes("ShowLive"), "room card or navigation retained after removal");
    await report("ok");
  } catch (e) {
    await report(String(e.stack || e));
  }
})();`)
	select {
	case raw := <-f.result:
		var result string
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		if result != "ok" {
			t.Fatal(result)
		}
	case <-f.ctx.Done():
		t.Fatal("timed out during ShowLive room and browser import")
	}
	if _, exists := f.store.Settings().Extra["showlive"]; exists {
		t.Fatal("removed room remained in profile settings")
	}
	if retained := f.app.Events.Snapshot("showlive"); len(retained) != 0 {
		t.Fatalf("removed room retained %d events", len(retained))
	}
}
