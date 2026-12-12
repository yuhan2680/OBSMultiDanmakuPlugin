package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestBrowserProtocolChoice(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 const wait=async fn=>{for(let i=0;i<100;i++){if(fn())return;await new Promise(r=>setTimeout(r,20));}throw Error(String(fn))};
 try{
  await wait(()=>document.querySelector("#ui-connection.online"));
  await http("/api/rooms/connect","POST",{link:"https://twitcasting.tv/channel"});
  await refresh();
  const card=()=>document.querySelector("#extra-twitcasting");
  const options=()=>card().querySelector(".source-method");
  const select=()=>options().querySelector("select");
  const change=v=>{select().value=v;select().dispatchEvent(new Event("change"))};
  const apply=async()=>{
   const panel=options();
   const save=panel.querySelector(".source-method-body > button");
   if(save.disabled)throw Error("saving before previous operation finished");
   save.click();
   if(!select().disabled||!panel.hasAttribute("aria-busy"))throw Error("form not locked while saving");
   await wait(()=>!panel.hasAttribute("aria-busy")&&!save.disabled);
  };
  await wait(()=>card());
  if(select().value!=="browser"||select().length<2)throw Error("default or missing protocol");
  options().open=true;
  change("official");
  await apply();
  await wait(()=>statusData.extraModes?.twitcasting==="official");
  if(!card().querySelector(".extra-head button").textContent.includes("设置"))throw Error("missing setup step");
  card().querySelector(".extra-head button").click();
  await wait(()=>options().open);
  const fields=options().querySelectorAll(".source-inputs input");
  if(fields[1].type!=="password"||!fields[2].checked)throw Error("credential display");
  fields[0].value="account-test";
  fields[1].value="session-test-value";
  await apply();
  await wait(()=>statusData.extraReady?.twitcasting);
  const exported=await http("/api/profiles/export");
  if(JSON.stringify(exported).includes("session-test-value")||exported.extraModes.twitcasting!=="official")throw Error("unexpected export");
  if(statusData.chats.twitcasting.state!=="DISCONNECTED")throw Error("saving sent request");
  options().open=true;
  change("browser");
  await apply();
  await wait(()=>statusData.extraModes?.twitcasting==="browser"&&card().querySelector(".extra-how"));
  if(document.querySelector(".source-inputs input").value)throw Error("retained credential");
  const field=document.querySelector("#room-link");
  field.value="https://kick.com/channel";
  field.dispatchEvent(new Event("input"));
  await wait(()=>document.querySelector("#room-protocol-mode")?.querySelector('[value="web"]'));
  const protocol=document.querySelector("#room-protocol-mode");
  if(protocol.value!=="web")throw Error("Kick default");
  protocol.value="official";
  protocol.dispatchEvent(new Event("change"));
  document.querySelector("#room-connect").click();
  const kick=()=>document.querySelector("#extra-kick .source-method");
  await wait(()=>kick()?.open&&statusData.extraModes?.kick==="official");
  if(statusData.chats.kick.state!=="ACTION_REQUIRED"||kick().querySelector("select").value!=="official"||kick().textContent.includes("Client Secret"))throw Error("wrong Kick setup");
  const pair=kick().querySelectorAll(".source-inputs input");
  if(pair[1].type!=="password"||!pair[2].checked||pair[0].placeholder!=="https://example.org")throw Error("insecure pairing");
  pair[0].value="https://partner.example.org";
  pair[1].value="A".repeat(43);
  kick().querySelector(".source-method-body > button").click();
  await wait(()=>statusData.extraReady?.kick);
  if(statusData.chats.kick.state!=="DISCONNECTED"||JSON.stringify(await http("/api/profiles/export")).includes("partner.example.org"))throw Error("unexpected automatic connection or exported partner");
  for(const [id,link] of [["douyin","https://live.douyin.com/123456"],["kuaishou","https://live.kuaishou.com/u/channel"],["huya","https://www.huya.com/123456"]]){
   field.value=link;
   field.dispatchEvent(new Event("input"));
   await wait(()=>document.querySelector("#room-protocol-mode")?.value==="browser");
   const p=document.querySelector("#room-protocol-mode");
   p.value="official";
   p.dispatchEvent(new Event("change"));
   if(!document.querySelector("#room-protocol .help").textContent.includes(id==="huya"?"主播小程序":"指令"))throw Error("missing gameplay scope: "+id);
   document.querySelector("#room-connect").click();
   const method=()=>document.querySelector("#extra-"+id+" .source-method");
   await wait(()=>method()?.open&&statusData.extraModes?.[id]==="official");
   const guide=method().querySelector(id==="huya"?'a[href$="/huya/README.md"]':'a[href$="/docs/interactive.md"]');
   if(statusData.chats[id].state!=="ACTION_REQUIRED"||!guide||guide.parentElement.hidden||method().querySelector("input").placeholder!=="https://example.org")throw Error("missing permission notice: "+id);
  }
  field.value="https://www.tiktok.com/@example/live";
  field.dispatchEvent(new Event("input"));
  await wait(()=>document.querySelector('#room-protocol-mode [value="tikfinity"]'));
  const desktop=document.querySelector("#room-protocol-mode");
  desktop.value="tikfinity";
  desktop.dispatchEvent(new Event("change"));
  document.querySelector("#room-connect").click();
  const confirmButton=()=>document.querySelector("#extra-tiktok .extra-head button");
  await wait(()=>confirmButton()?.textContent.includes("核对并连接")&&statusData.chats.tiktok.state==="ACTION_REQUIRED");
  let question="";
  window.confirm=q=>{question=q;return false};
  confirmButton().click();
  await wait(()=>question.includes("@example")&&!confirmButton().disabled);
  await refresh();
  if(statusData.chats.tiktok.state!=="ACTION_REQUIRED")throw Error("connected without channel confirmation");
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})()`)
	select {
	case raw := <-f.result:
		var msg string
		if json.Unmarshal(raw, &msg) != nil || msg != "ok" {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("protocol switch timeout")
	}
}
