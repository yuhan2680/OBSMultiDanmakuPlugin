package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestOwncastPairing(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=value=>fetch("/test-result",{method:"POST",body:JSON.stringify(value)});
 const wait=async fn=>{for(let i=0;i<200;i++){if(fn())return;await new Promise(r=>setTimeout(r,25));}throw Error(String(fn))};
 const find=s=>document.querySelector(s);
 try{
  await wait(()=>find("#ui-connection.online"));
  const copied=[];
  Object.defineProperty(navigator,"clipboard",{value:{writeText:async v=>copied.push(v)}});
  const field=find("#room-link");
  field.value="https://stream.example.org/embed/chat/readonly";
  field.dispatchEvent(new Event("input"));
  await wait(()=>find("#room-protocol-mode")?.value==="official"&&find("#room-protocol .help").textContent.includes("签名回调"));
  find("#room-connect").click();
  const guide=()=>find("#extra-owncast .local-guide");
  const toggle=()=>find("#extra-owncast .extra-head button");
  await wait(()=>guide()&&!guide().hidden&&guide().querySelectorAll("button").length===2);
  if(copied.length||!guide().textContent.includes("VISIBILITY-UPDATE")||!guide().querySelector('a[href$="owncast.md"]')) throw Error("pairing guide");
  const buttons=guide().querySelectorAll("button");
  buttons[0].click(); await wait(()=>copied.length===1);
  buttons[1].click(); await wait(()=>copied.length===2);
  const address=new URL(copied[0]);
  const secret=copied[1];
  if(address.hostname!=="127.0.0.1"||address.pathname!=="/events"||address.search||secret.length!==43||document.body.innerHTML.includes(secret)||JSON.stringify(statusData).includes(secret)||JSON.stringify(cfg).includes(secret))throw Error("unsafe webhook");
  toggle().click();
  await wait(()=>guide().hidden&&toggle().textContent==="连接"&&!toggle().disabled);
  toggle().click();
  await wait(()=>!guide().hidden&&!toggle().disabled);
  guide().querySelectorAll("button")[1].click();await wait(()=>copied.length===3);
  if(secret===copied[2])throw Error("previous session reused");
  toggle().click();
  await wait(()=>guide().hidden);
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
		t.Fatal("Owncast pairing timed out")
	}
}
