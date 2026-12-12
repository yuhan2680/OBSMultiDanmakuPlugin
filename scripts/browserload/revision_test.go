package browserload_test

import (
	"encoding/json"
	"testing"
)

// A second writer uses the actual configuration API. Let the console receive
// the change via SSE without manually calling refresh or rebuilding settings.
func TestBrowserConcurrentSettingsAndRevoke(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const post = s=>fetch("/test-result",{method:"POST",body:JSON.stringify(s)});
 const check = (value,msg)=>{if(!value)throw Error(msg)};
 const wait = async (fn,msg)=>{
  for(let n=0;n<270;n++){
   if(fn())return;
   await new Promise(resolve=>setTimeout(resolve,20));
  }
  throw Error(msg);
 };
 const byId=id=>document.getElementById(id);
 const current=config=>config.targets.find(t=>t.id==="youtube");
 try{
  await wait(()=>byId("ui-connection").classList.contains("online"),"not online");
  openSettings("youtube");
  const old=await http("/api/config");
  const saveFromAnotherWindow=async id=>{
    const next=await http("/api/config");
    current(next).clientID=id;
    next.sessionOnly=true;
    await http("/api/config","PUT",next);
  };
  await saveFromAnotherWindow("first");
  await wait(()=>input("clientID").value==="first","untouched dialog stale");
  current(old).clientID="stale";
  let rejected=false;
  try{await http("/api/config","PUT",old)}catch{rejected=true}
  check(rejected,"stale write allowed");
  input("clientID").value="unfinished";
  input("clientID").dispatchEvent(new Event("input",{bubbles:true}));
  await saveFromAnotherWindow("second");
  await wait(()=>!byId("reload-settings").hidden,"conflict missing");
  check(input("clientID").value==="unfinished","draft overwritten");
  let prompts=[];
  window.confirm=msg=>{prompts.push(msg);return false};
  byId("reload-settings").click();
  check(prompts.length===1 && input("clientID").value==="unfinished","discarded draft on cancel");
  byId("save-settings").click();
  await wait(()=>!byId("save-settings").disabled,"stale save did not finish");
  check(current(await http("/api/config")).clientID==="second","old dialog overwrote new settings");
  window.confirm=()=>true;
  byId("reload-settings").click();
  await wait(()=>input("clientID").value==="second"&&byId("reload-settings").hidden,"reload failed");
  await post("ready");
  await wait(()=>input("streamKey").placeholder.includes("授权取得"),"OAuth origin not visible");
  check(!input("streamKey").value && !input("ingestURL").value && !document.body.innerText.includes("synthetic-origin"),"leaked ingest");
  const revoke=()=>[...form.querySelectorAll("button")].find(b=>b.textContent==="撤销授权");
  window.confirm=msg=>{prompts.push(msg);return false};
  revoke().click();
  await wait(()=>prompts.length===2,"revoke had no confirmation");
  check(prompts[1].includes("立即停用") && current(await http("/api/config")).has.streamKey,"cancel did not preserve input");
  window.confirm=()=>true;
  revoke().click();
  await wait(()=>!current(cfg).has.streamKey && !input("streamKey").placeholder.includes("授权取得"),"automatic key still present");
  await wait(()=>byId("auth-status").textContent.includes("未向平台申请撤销"),"missing token looked like success");
  const replaceKey=async key=>{
    const next=await http("/api/config");
    current(next).secrets={streamKey:key};
    next.sessionOnly=true;
    await http("/api/config","PUT",next);
  };
  await replaceKey("first-manual");
  await wait(()=>input("streamKey").placeholder.includes("已保存"),"no manual key");
  input("streamKey").value="draft-key";
  input("streamKey").dispatchEvent(new Event("input",{bubbles:true}));
  await replaceKey("second-manual");
  await wait(()=>!byId("reload-settings").hidden,"masked-to-masked replacement went unnoticed");
  check(input("streamKey").value==="draft-key","draft key discarded");
  byId("reload-settings").click();
  await wait(()=>!input("streamKey").value&&byId("reload-settings").hidden,"draft key not discarded on request");
  openSettings("obs");
  input("port").value="17672";
  input("port").dispatchEvent(new Event("input",{bubbles:true}));
  input("sessionOnly").checked=true;
  const generate=()=>[...form.querySelectorAll("button")].find(b=>b.textContent.includes("生成"));
  generate().click();
  await wait(()=>byId("generated-obs-key").value,"missing OBS key");
  check(byId("reload-settings").hidden && input("port").value==="17672","self-rotation caused a conflict");
  await http("/api/ingest/rotate","POST",{sessionOnly:true});
  await wait(()=>!byId("reload-settings").hidden,"OBS key conflict missing");
  check(input("port").value==="17672" && !byId("generated-obs-key").value &&
    byId("generated-obs-key").parentElement.querySelector("button").disabled,"stale OBS key could be copied");
  await post("ok");
 }catch(err){await post(String(err.stack||err))}
})();`)
	for _, expected := range []string{"ready", "ok"} {
		select {
		case raw := <-f.result:
			var actual string
			if json.Unmarshal(raw, &actual) != nil || actual != expected {
				t.Fatalf("expected %s: %s", expected, raw)
			}
			if actual == "ready" {
				if err := f.store.SaveOAuthIngest(nil, "youtube", "rtmps://a.rtmps.youtube.com/live2", "synthetic-origin", true); err != nil {
					t.Fatal(err)
				}
			}
		case <-f.ctx.Done():
			t.Fatal("concurrent settings test timed out")
		}
	}
}
