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
    toggle.click();
    await wait(() => state() === "CONNECTING", "browser receiver did not start");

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
    const pause=Array.from(card().querySelectorAll("button")).find(b=>b.textContent==="暂停");
    pause.click();
    fill(find, "paid-original");
    const removedAt=performance.now();
    post(room,[{author:"",text:"",kind:"deletion",relatedID:"fixture-1"}]);
    await wait(()=>!rows().some(r=>r.textContent.includes("paid-original")),"deleted text remained");
    check(performance.now()-removedAt<2400,"deletion waited for SSE reconnect");
    fill(find,"");pause.click();
    await wait(()=>rows().length===3&&rows()[2].dataset.kind==="deletion","missing retraction");
    const filtered=await http("/api/chat/export","POST",{platform:"showlive",format:"json",confirm:true});
    check(filtered.length===3&&filtered[2].protocol==="browser"&&!JSON.stringify(filtered).includes("paid-original"),"withdrawn entry exported");
    toggle.click();
    await wait(() => state() === "DISCONNECTED", "receiver did not stop");
    await new Promise(resolve => {
      window.addEventListener("message", resolve, {once:true});
      post(room, [{author:"X", text:"after stop"}]);
    });
    const stopped = await http("/api/chat/export", "POST", {platform:"showlive", format:"json", confirm:true});
    check(stopped.length === 3, "stopped receiver accepted another message");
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
