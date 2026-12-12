package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestBrowserChatPrivacy(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 const wait=async fn=>{for(let i=0;i<180;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}throw Error("timeout: "+fn)};
 const expect=(ok,m)=>{if(!ok)throw Error(m)};
 try{
  const el=id=>document.getElementById(id);
  await wait(()=>document.querySelector("#ui-connection.online")&&EmotePacks.session&&cfg.revision);
  const session=EmotePacks.session;
  const canvas=document.createElement("canvas");
  canvas.width=canvas.height=2;
  const emote={platform:"bilibili",name:"[笑]",data:canvas.toDataURL("image/png").split(",")[1]};
  const rendered=()=>EmotePacks.render({platform:"bilibili",text:"你好[笑]"}).querySelector?.("img");
  await http("/api/emotes/import","POST",emote);
  await wait(()=>rendered());
  const before=EmotePacks.revision,uri=rendered().src;
  let release;
  const send=window.fetch.bind(window);
  const saved=await send("/api/emotes");
  window.fetch=(url,init)=>url==="/api/emotes"&&!release?
     new Promise(r=>{release=()=>r(saved)}):send(url,init);
  const late=EmotePacks.init(()=>{});
  await wait(()=>release);
  await http("/api/emotes/clear","POST",{});
  await wait(()=>EmotePacks.revision>before&&!rendered());
  release();
  await late;
  expect(!rendered()&&EmotePacks.session===session&&(await fetch(uri)).status===404,"delayed image history returned");
  window.fetch=send;
  await OperatorControls.open("chat");
  const site=el("export-platform"),format=el("export-format"),ok=el("export-consent"),save=el("export-download");
  const choose=(control,value)=>{control.value=value;control.dispatchEvent(new Event("change"))};
  ok.click();
  choose(site,"twitch");
  expect(!ok.checked,"changing source retained consent");
  ok.click();
  choose(format,"csv");
  expect(!ok.checked,"changing format retained consent");
  let hits=0,download="",releaseExport;
  const expected=cfg.revision;
  window.fetch=async(url,init)=>{
    if(url==="/api/chat/export"){
      hits++;
      const data=JSON.parse(init.body);
      expect(new Headers(init.headers).get("X-Config-Revision")===expected && data.platform==="twitch"&&data.format==="csv"&&data.confirm,"wrong export source");
      await new Promise(r=>{releaseExport=r});
    }
    return send(url,init)
  };
  HTMLAnchorElement.prototype.click=function(){download=this.download};
  save.click();
  await wait(()=>!save.disabled);
  expect(!hits,"exported without approval");
  ok.click();
  save.click();
  await wait(()=>releaseExport);
  expect(!ok.checked&&ok.disabled&&site.disabled&&format.disabled,"editable target during export");
  releaseExport();
  await wait(()=>!save.disabled);
  expect(hits===1&&download==="twitch-chat.csv"&&!ok.checked&&!site.disabled,"wrong download");
  let refused=false;
  try{await OperatorControls.downloadChat("twitch","csv",cfg.profileID,"prior")}catch{refused=true}
  expect(refused&&hits===1,"obsolete settings exported");
  await report("ok")
 }catch(e){await report(e.stack||String(e))}
})();
`)
	select {
	case data := <-f.result:
		var msg string
		if json.Unmarshal(data, &msg) != nil || msg != "ok" {
			t.Fatal(string(data))
		}
	case <-f.ctx.Done():
		t.Fatal("chat retention and export timed out")
	}
}
