package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestConsoleWorkspaceNavigation(t *testing.T) {
	for _, viewport := range []string{"1440,900", "390,844"} {
		t.Run(viewport, func(t *testing.T) {
			f := startBrowserAtSize(t, `
(async () => {
  const sleep = ms => new Promise(yes=>setTimeout(yes,ms));
  const wait = async (test, msg) => {for(let i=0;i<150;i++){if(test()) return; await sleep(20)}throw Error(msg)};
  const expect=(ok,msg)=>{if(!ok)throw Error(msg)};
  const id=key=>document.getElementById(key);
  const by=s=>document.querySelector(s);
  const report=s=>fetch("/test-result",{method:"POST",body:JSON.stringify(s)});
  const change=(x,v)=>{x.value=v;x.dispatchEvent(new Event("change"))};
  try {
    await wait(()=>by("#ui-connection.online")&&by(".operator-settings"),"console did not boot");
    const narrow=innerWidth<921;
    const openNav=()=>{
      if(narrow){id("nav-open").click();expect(id("nav-drawer").open&&id("nav-open").getAttribute("aria-expanded")==="true","drawer did not open")}
    };
    const chat=by(".cv-lane .messages").getBoundingClientRect();
    expect(chat.height>=225 && innerHeight-chat.top>=220,"first viewport has too little chat");
    expect(document.documentElement.scrollWidth<=innerWidth,"horizontal overflow on chat");
    openNav();by('[data-workspace="destinations"]').click();
    expect(!id("workspace-destinations").hidden&&id("workspace-chat").hidden&&document.activeElement===id("workspace-title"),"destination navigation or keyboard focus");
    expect(!id("nav-drawer").open&&by('[data-workspace="destinations"]').getAttribute("aria-current")==="page","active navigation");
    openNav();by('[data-tool="profiles"]').click();
    await wait(()=>by(".operator-settings[open]")&&by('.operator-tabs [data-tab="profiles"][aria-pressed="true"]'),"profiles dialog not reached");
    by(".operator-settings").close();await sleep(20);
    openNav();by('[data-workspace="chat"]').click();
    openNav();id("preferences-open").click();
    expect(id("preferences").open,"preferences inaccessible");
    change(id("console-theme"),"dark");
    expect(ChatViews.overlayStyle().background==="#202534","default message colors did not follow the console");
    id("preferences-close").click();
    openNav();by("#platform-nav button.youtube, #platform-nav button").click();
    await wait(()=>id("settings").open,"platform settings inaccessible");
    expect(editing==="youtube","unexpected platform");
    change(id("protocol-mode"),"web");
    expect(input("clientID").parentElement.hidden && input("autoLive").parentElement.hidden && !input("room").parentElement.hidden,"Web mode still prompts for API credentials");
    input("room").value="@demochannel";
    input("autoLive").checked=true;
    input("sessionOnly").checked=true;
    await saveSettings();
    expect(!cfg.targets.find(t=>t.id==="youtube").autoLive,"hidden auto-connect leaked into web mode");
    id("settings").close();await sleep(20);
    openSettings("bilibili");change(id("protocol-mode"),"web");
    expect(!input("sessdata").parentElement.hidden && !input("buvid3").parentElement.hidden && input("identityCode").parentElement.hidden,"Bilibili protocol fields mixed");
    expect(input("sessdata").type==="password" && input("buvid3").type==="password","Cookie fields exposed visually");
    input("sessdata").value="test-local-cookie";input("buvid3").value="test-local-device";input("sessionOnly").checked=true;
    await saveSettings();
    const bili=cfg.targets.find(t=>t.id==="bilibili");
    expect(bili.has.sessdata && bili.has.buvid3 && !input("sessdata").value && !input("buvid3").value,"Web cookie not masked after save");
    change(id("protocol-mode"),"official");
    expect(input("sessdata").parentElement.hidden&&!input("identityCode").parentElement.hidden,"official mode shows stale web fields");
    id("settings").close();
    ChatViews.snapshot([{platform:"douyu",kind:"text",receivedAt:new Date().toISOString(),text:"fixture-extra-private"}]);
    expect(!id("chat-lanes").textContent.includes("fixture-extra-private"),"extended source entered core lanes");
    await wait(()=>id("more-platforms"),"platform picker unavailable");
    source.close();
    render({...statusData, extraRooms:{kick:"fixtureplayer"}, chats:{youtube:{state:"CONNECTED"},kick:{state:"CONNECTED"}},
      outputs:{youtube:{state:"PUBLISHING",bitrate:6000000},custom_demo:{state:"PUBLISHING",bitrate:3000000}}});
    expect(id("chat-connected").textContent==="2" && id("chat-total").textContent==="/ 4","configured extra chat excluded from summary");
    expect(id("outputs-live").textContent==="2" && id("aggregate-rate").textContent==="9.00 Mbps","custom output excluded from summary");
    await wait(()=>id("extra-kick"),"extended room card missing");
    change(id("filter"),"youtube");expect(id("extra-kick").hidden,"YouTube filter did not hide unrelated room");
    change(id("filter"),"all");expect(!id("extra-kick").hidden,"all platforms did not restore extended room");
    const notice=id("twitch-simulcast");
    const original=cfg;
    cfg={...original,targets:original.targets.map(t=>({...t,enabled:t.id==="twitch"})),destinations:[]};
    const state={...statusData,twitcasting:undefined,chzzk:undefined,cime:undefined,kickOutput:undefined,biliLive:undefined};
    render(state);
    expect(notice.hidden,"single platform should not warn");
    cfg={...cfg,destinations:[{id:"rtmp-test",label:"Example",enabled:true}]};
    render(state);
    expect(!notice.hidden&&notice.querySelector("a").hostname==="legal.twitch.com","Twitch and custom output");
    notice.querySelector("summary").click();
    expect(notice.open&&document.documentElement.scrollWidth<=innerWidth,"simulcast notice layout");
    const priorFetch=window.fetch.bind(window), priorConfirm=window.confirm;
    let requested=0,confirmation="";
    window.fetch=(url,opts)=>{
      if(url==="/api/overlay")return Promise.resolve(new Response(JSON.stringify({supported:true,youtubeMix:true,windows:{},monitors:[]})));
      if(String(url).startsWith("/api/overlay/")){requested++;return Promise.reject(Error("unexpected capture change"))}
      return priorFetch(url,opts);
    };
    window.confirm=text=>{confirmation=text;return false};
    await OperatorControls.open("overlay");
    const modal=by(".operator-settings[open]");
    const sourceSelect=[...modal.querySelectorAll("select")].find(s=>s.querySelector('option[value="bili-twitch"]'));
    const capture=()=>[...modal.querySelectorAll("label")].find(l=>l.textContent.includes("允许捕获此窗口")).querySelector("input");
    change(sourceSelect,"bili-twitch");
    capture().click();
    [...modal.querySelectorAll("button")].find(b=>b.textContent==="打开悬浮窗").click();
    await wait(()=>confirmation.length>0,"no capture confirmation");
    expect(confirmation.includes("Twitch")&&!capture().checked&&!requested,"capture cancellation");
    change(sourceSelect,"youtube-twitch");
    expect(capture().disabled,"allowed private mix capture");
    modal.close();
    window.fetch=priorFetch;
    window.confirm=priorConfirm;
    cfg={...cfg,destinations:[]};
    render({...state,kickOutput:{enabled:true}});
    expect(!notice.hidden,"Twitch and creator output");
    cfg={...cfg,targets:cfg.targets.map(t=>({...t,enabled:t.id!=="twitch"}))};
    render(state);
    expect(notice.hidden&&!notice.open,"notice for other platforms");
    cfg=original;
    render(state);
    await report("ok");
  } catch(e){await report(String(e.stack||e));}
})();`, viewport)
			select {
			case raw := <-f.result:
				var message string
				if json.Unmarshal(raw, &message) != nil || message != "ok" {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal("workspace navigation timed out")
			}
		})
	}
}
