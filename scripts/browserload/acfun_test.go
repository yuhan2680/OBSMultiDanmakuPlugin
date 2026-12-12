package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestAcFunWidgetScope(t *testing.T) {
	f := startBrowserAtSize(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 const wait=async fn=>{for(let i=0;i<150;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}throw Error(String(fn))};
 const find=s=>document.querySelector(s);
 const assert=(ok,why)=>{if(!ok)throw Error(why)};
 const deliver=(surface,binding,text)=>new Promise((resolve,reject)=>{
   const ticket=crypto.randomUUID();
   const timeout=setTimeout(()=>reject(Error("no acknowledgement")),2500);
   const handler=e=>{
     if(e.data?.type!=="multistream-public-chat-ack"||e.data.ticket!==ticket)return;
     clearTimeout(timeout);window.removeEventListener("message",handler);resolve(e.data);
   };
   window.addEventListener("message",handler);
   window.postMessage({type:text?"multistream-public-chat":"multistream-public-chat-pair",platform:"acfun",room:"7890",ticket,surface,binding,entries:text?[{author:"test",text}]:undefined},location.origin)
 });
 try{
  await wait(()=>find("#ui-connection.online"));
  window.confirm=()=>true;
  const link=find("#room-link");
  const start=async(path,expected)=>{
    link.value="https://live.acfun.cn/"+path;
    link.dispatchEvent(new Event("input"));
    await wait(()=>find("#room-protocol-mode")?.value==="browser");
    if(expected)assert(find("#room-protocol-mode").length===1,"widget allowed a different feed");
    find("#room-connect").click();
    await wait(()=>!find("#room-connect").disabled && find("#extra-acfun .extra-head button")?.textContent.includes("开启接收"));
    const a=find("#extra-acfun .extra-head a");
    assert(!a.href.includes("discard") && a.href===link.value,"incorrect presentation link");
    assert(!expected||a.href.includes("/room/7890"),"wrong widget link");
    find("#extra-acfun .extra-head button").click();
    await wait(()=>find("#extra-acfun .extra-head button").textContent.includes("断开")&&!find("#extra-acfun .extra-head button").disabled);
    assert(document.documentElement.scrollWidth<=innerWidth+1,"widget overflow");
    for(const surface of [undefined,"acfun-obs","acfun-obs-club"]){
      if(surface!==expected)assert(!(await deliver(surface)).ok,"paired wrong surface");
    }
    const ack=await deliver(expected);
    assert(ack.ok&&ack.binding,"missing grant");
    return ack.binding;
  };
  const club=await start("room/7890?theme=default&showAuthorclubOnly=true&tracking=discard","acfun-obs-club");
  assert(!(await deliver("acfun-obs",club,"wrong filter")).ok,"accepted whole room");
  assert((await deliver("acfun-obs-club",club,"club fixture")).ok,"missing club message");
  await wait(()=>find("#extra-acfun").textContent.includes("club fixture"));
  const all=await start("room/7890?showAuthorclubOnly=false","acfun-obs");
  assert(!(await deliver("acfun-obs",club,"expired")).ok,"reused grant");
  assert((await deliver("acfun-obs",all,"OBS fixture")).ok,"missing widget message");
  const live=await start("live/7890",undefined);
  assert(!(await deliver("acfun-obs",all,"expired")).ok,"late widget");
  assert((await deliver(undefined,live,"normal fixture")).ok,"regular page failed");
  await wait(()=>find("#extra-acfun").textContent.includes("normal fixture"));
  const exported=JSON.stringify(await http("/api/profiles/export"));
  assert(!exported.includes("showAuthorclubOnly")&&!exported.includes("discard"),"persisted widget query");
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})()`, "390,844")
	select {
	case raw := <-f.result:
		var msg string
		if json.Unmarshal(raw, &msg) != nil || msg != "ok" {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("widget scope timeout")
	}
}
