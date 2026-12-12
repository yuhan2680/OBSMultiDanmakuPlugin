package browserload_test

import (
	"encoding/json"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

// The only stubbed request is the OAuth continuation. The preview, mode
// checks, settings and credential invalidation run against the normal app.
func TestBrowserRoomProtocolBeforeConnecting(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	settings := store.Settings()
	settings.Targets[2].ClientID = "fixture-client"
	settings.Targets[2].Room = "first"
	if err := store.Update(&settings, map[string]string{"twitch/token": "fixture-token", "twitch/streamKey": "manual-key"}, true); err != nil {
		t.Fatal(err)
	}
	f := startWithStore(t, `
(async () => {
  const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
  const wait = async (fn, message) => {
    for (let i=0; i<220; i++) {
      if (fn()) return;
      await delay(20);
    }
    throw Error(message);
  };
  const assert = (condition,message) => {if(!condition)throw Error(message)};
  const request = window.fetch.bind(window);
  const id = key=>document.getElementById(key);
  const field = id("room-link"), button = id("room-connect");
  const select = ()=>id("room-protocol-mode");
  const confirms=[], requests=[], setups=[];
  let allow=false;
  const paste = async text=>{
    field.value=text;
    field.dispatchEvent(new Event("input"));
    await wait(()=>select() && !button.disabled,"no protocol picker: " + text);
    assert(select().getAttribute("aria-describedby")==="room-protocol-hint","unlabelled protocol help");
    assert(!id("room-protocol").hidden && id("room-protocol-hint").textContent,"missing hint");
    assert(document.documentElement.scrollWidth<=innerWidth+1,"protocol selection overflow");
  };
  const choose = value=>{
    select().value=value;
    assert(select().value===value,"protocol unavailable");
    select().dispatchEvent(new Event("change"));
  };
  try {
    await wait(()=>id("ui-connection").classList.contains("online"),"not ready");
    source.close();
    window.confirm = message=>{confirms.push(message); return allow};
    window.fetch = (path,opts)=>{
      if(path==="/api/rooms/connect") {
        const payload=JSON.parse(opts.body);
        requests.push(payload);
        if(payload.link.includes("youtu")) throw Error("unexpected YouTube connection");
        if(payload.link.includes("twitch") && !payload.choice?.reauthorize) throw Error("missing Twitch consent");
      }
      if(path==="/api/platform/setup") {
        setups.push(JSON.parse(opts.body));
        return Promise.resolve(new Response("{}"));
      }
      return request(path,opts);
    };
    await paste("https://www.youtube.com/live_chat?is_popout=1&v=AbC_dEF-123");
    assert(select().value==="official" && select().options.length===2, "wrong video default");
    choose("web");
    button.click();
    await wait(()=>!field.readOnly,"YouTube cancel still busy");
    assert(confirms.length===1 && !requests.length && select().value==="web","YouTube cancel changed settings");
    await paste("https://twitch.tv/Second");
    assert(select().value==="official" && select().options.length===2,"wrong Twitch default");
    choose("irc");
    button.click();
    await wait(()=>!field.readOnly,"Twitch cancel still busy");
    assert(confirms.length===2 && !requests.length && !setups.length && select().value==="irc","Twitch cancel was ignored");
    const previous=cfg.revision;
    allow=true;
    button.click();
    await wait(()=>!field.readOnly && setups.length===1,"Twitch authorization not requested: "+id("room-result").textContent);
    assert(requests.length===1 && requests[0].choice.mode==="irc" && requests[0].choice.revision===previous,"wrong consent snapshot");
    assert(!setups[0].ingest && setups[0].connect && setups[0].room==="second","unexpected ingest or room");
    const twitch=cfg.targets.find(t=>t.id==="twitch");
    assert(!twitch.has.token && twitch.has.streamKey && !twitch.enabled,"token or output lifecycle");
    const deny={...statusData,configRevision:cfg.revision,setups:{twitch:{stage:"error",ingestSaved:false,detail:"fixture permission denied"}}};
    render(deny);
    assert(select()?.value==="irc" && id("room-result").textContent.includes("fixture permission denied"), "missing manual recovery");
    choose("official");
    render(deny);
    assert(select().value==="official" && requests.length===1 && setups.length===1,"status refresh reset protocol or started another request");
    await paste("https://live.bilibili.com/42");
    assert(select().options.length===2,"Bilibili protocols not available");
    choose("official");
    button.click();
    await wait(()=>dialog.open && editing==="bilibili","Bilibili setup missing");
    assert(id("protocol-mode").value==="official" && !input("approved").checked && input("room").value==="42","official protocol overwritten");
    dialog.close();
    await wait(()=>!field.readOnly && select()?.value==="official","missing choices after settings cancellation");
    await paste("https://live.bilibili.com/43");
    assert(select().value==="official","explicit Bilibili choice not remembered");
    choose("web");
    button.click();
    await wait(()=>dialog.open && input("room").value==="43","no direct permission review");
    assert(id("protocol-mode").value==="web" && !input("directReadApproved").checked,"read permission not specific to this room");
    assert(requests.length===3 && setups.length===1,"unexpected side effects");
    assert(!document.body.innerText.includes("fixture-token")&&!document.body.innerText.includes("manual-key"),"revealed credential");
    await request("/test-result",{method:"POST",body:JSON.stringify("ok")});
  } catch(e) {
    await request("/test-result",{method:"POST",body:JSON.stringify(String(e.stack||e))});
  }
})();`, "390,844", store)
	select {
	case raw := <-f.result:
		var result string
		if json.Unmarshal(raw, &result) != nil || result != "ok" {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("protocol selection timed out")
	}
	if store.Has("twitch/token") || !store.Has("twitch/streamKey") || store.Settings().Get("twitch").Mode != "irc" {
		t.Fatal("Twitch mode or key was not persisted correctly")
	}
}
