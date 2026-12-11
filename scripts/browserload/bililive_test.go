package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestBrowserPartnerConsent(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 const expect=(x,msg)=>{if(!x)throw Error(msg)};
 const wait=()=>new Promise(r=>setTimeout(r,30));
 try{
  while(!document.querySelector("#ui-connection.online"))await wait();
  source.close();
  const calls=[];
  const original=window.fetch;
  const v={revision:"fixture",stage:"authorizing",area:5,account:"<i>Fixture</i>",enabled:false};
  let active=false;
  window.fetch=async(path,opts)=>{
    if(path==="/api/bili-live"){
     const body=JSON.parse(opts.body);
     calls.push(body);
     active=true;
     if(body.action==="start")v.stage="live";
     if(body.action==="enable")v.enabled=true;
     if(body.action==="end")active=false;
     return new Response("{}");
    }
    if(path==="/api/status")return new Response(JSON.stringify({...statusData,biliLive:active?v:{}}));
    return original(path,opts);
  };
  const change=stage=>{v.stage=stage;render({...statusData,biliLive:{...v}})};
  openSettings("bilibili");
  el("partner-panel").open=true;
  input("partnerHost").value="https://example.org";
  input("partnerPair").value="demo-only";
  el("partner-begin").click();await wait();
  expect(!calls.length,"accepted missing approval");
  input("partnerApproved").checked=true;
  el("partner-begin").click();
  for(let i=0;i<60&&!el("partner-form").hidden;i++)await wait();
  expect(calls.length===1&&calls[0].action==="begin"&&calls[0].confirm&&!input("partnerPair").value,"pairing");
  change("scanning");
  expect(!el("partner-start")&&document.querySelector(".partner-qr")?.src.startsWith(location.origin+"/api/bili-live/qr?revision="),"scan QR");
  change("ready");
  expect(input("ingestURL").disabled&&!document.querySelector(".partner-account i"),"manual destination and account isolation");
  window.confirm=()=>false;
  el("partner-start").click();await wait();
  expect(calls.length===1,"ignored decline");
  window.confirm=()=>true;
  el("partner-start").click();
  for(let i=0;i<60&&!el("partner-enable");i++)await wait();
  expect(calls[1]?.action==="start"&&calls[1].revision==="fixture"&&calls[1].confirm&&!v.enabled,"automatic output");
  el("partner-enable").click();
  for(let i=0;i<60&&el("partner-enable")?.textContent!=="暂停本场输出";i++)await wait();
  expect(calls[2]?.action==="enable"&&v.enabled,"enable live");
  el("partner-end").click();
  for(let i=0;i<60&&el("partner-form").hidden;i++)await wait();
  expect(calls[3]?.action==="end"&&calls[3]?.confirm&&!input("enabled").disabled,"end and restore");
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})()`)
	select {
	case data := <-f.result:
		var msg string
		if json.Unmarshal(data, &msg) != nil || msg != "ok" {
			t.Fatal(string(data))
		}
	case <-f.ctx.Done():
		t.Fatal("partner flow timed out")
	}
}
