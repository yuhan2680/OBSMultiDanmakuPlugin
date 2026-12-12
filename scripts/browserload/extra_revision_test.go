package browserload_test

import (
	"encoding/json"
	"testing"
)

// Make concurrent edits through the real loopback API while the browser
// keeps the first link preview and then a partly filled credential form.
func TestBrowserExtraRevision(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 const wait=async fn=>{for(let i=0;i<180;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}throw Error(String(fn))};
 const find=s=>document.querySelector(s);
 const connect=room=>http("/api/rooms/connect","POST",{link:"https://twitcasting.tv/"+room});
 const protocol=account=>http("/api/rooms/protocol","POST",{platform:"twitcasting",room:"bob",expected:account==="one"?"browser":"official",mode:"official",account:"app-"+account,credential:"fixture-"+account,sessionOnly:true,revision:cfg.revision});
 const panel=()=>find("#extra-twitcasting .source-method");
 const toggle=async open=>{
   const el=panel();
   if(el.open===open)return;
   await new Promise(r=>{el.addEventListener("toggle",r,{once:true});el.open=open});
 };
 try{
  await wait(()=>find("#ui-connection.online"));
  const link=find("#room-link");
  link.value="https://twitcasting.tv/alice";
  link.dispatchEvent(new Event("input"));
  await wait(()=>find("#room-protocol-mode")?.value==="browser");
  await connect("bob");
  await refresh();
  const rev=cfg.revision;
  find("#room-connect").click();
  await wait(()=>!find("#room-connect").disabled&&find("#room-result").textContent.includes("设置已更新"));
  await refresh();
  if(!find("#extra-twitcasting .extra-head a[href$='/bob']")||rev!==cfg.revision)throw Error("old preview replaced room");
  await protocol("one");
  await refresh();
  await wait(()=>panel()?.querySelector("select").value==="official");
  await toggle(true);
  const inputs=()=>panel().querySelectorAll(".source-inputs input");
  const save=()=>panel().querySelector(".source-method-body > button");
  const fill=()=>{
    inputs()[0].value="other-app";
    inputs()[1].value="private-fixture";
    inputs()[1].dispatchEvent(new Event("input",{bubbles:true}));
  };
  fill();
  await protocol("two");
  await refresh();
  const updated=cfg.revision;
  save().click();
  await wait(()=>!save().disabled&&find("#notice").textContent.includes("设置已更新"));
  await refresh();
  if(cfg.revision!==updated||!panel().open||find("#notice").textContent.includes("private-fixture"))throw Error("stale form replaced a secret");
  await toggle(false);
  if(inputs()[1].value)throw Error("closed form retained credentials");
  await toggle(true);
  fill();
  save().click();
  await wait(()=>!panel().open&&!save().disabled&&cfg.revision!==updated);
  if(inputs()[1].value||JSON.stringify(await http("/api/profiles/export")).includes("private-fixture"))throw Error("credential retained or exported");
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
		t.Fatal("extra room revision timeout")
	}
}
