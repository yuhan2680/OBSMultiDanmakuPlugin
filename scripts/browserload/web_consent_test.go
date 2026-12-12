package browserload_test

import (
	"encoding/json"
	"testing"
)

// No permission or request is ever sent to any platform. Intercept even the final
// click to verify the browser sends only the platform, room and the explicit grant.
func TestWebPermissionDialog(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 let platform="initial",overlap=false;
 const wait=async fn=>{for(let i=0;i<150;i++){if(fn())return;await new Promise(r=>setTimeout(r,20));}throw Error([platform,"submit-disabled="+find("#room-connect")?.disabled,"overlap="+overlap,String(fn)].join(" "))};
 const find=s=>document.querySelector(s);
 try{
  await wait(()=>find("#ui-connection.online"));
  let grant=null,question="",allow=false;
  const send=window.fetch.bind(window);
  window.fetch=(url,init)=>{
    if(String(url)==="/api/rooms/approved-web"){
     grant={body:JSON.parse(init.body),rev:new Headers(init.headers).get("X-Config-Revision")};
     return Promise.resolve(new Response("{}",{status:200,headers:{"Content-Type":"application/json"}}));
    }
    // Let the event stream expose a new room before the HTTP action has
    // finished. The entry form is still locked during that interval.
    if(String(url)==="/api/rooms/connect"&&platform==="owncast")return send(url,init).then(async res=>{
      if(!res.ok)throw Error("fixture request rejected");
      await wait(()=>find("#extra-owncast .extra-head button")&&statusData.chats.owncast?.state==="ACTION_REQUIRED");
      const more=find("#more-platforms");
      more.click();
      overlap=link.readOnly&&find("#room-connect").disabled&&find("#room-connect-form").getAttribute("aria-busy")==="true"&&more.disabled&&!find("dialog.extra-picker[open]");
      if(!overlap)throw Error("room controls unexpectedly unlocked");
      return res;
    });
    return send(url,init)
  };
  window.confirm=q=>{question=q;return allow};
  const link=find("#room-link");
  for(const [id,base] of [["owncast","https://"],["huya","https://www.huya.com/"],["kuaishou","https://live.kuaishou.com/u/"],["live17","https://17.live/en/live/"],["twitcasting","https://twitcasting.tv/"],["picarto","https://picarto.tv/"],["vklive","https://live.vkvideo.ru/"],["rumble","https://rumble.com/chat/popup/"]]){
  platform=id;
  grant=null;question="";allow=false;
  const room=id==="owncast"?"stream.example.org":id==="rumble"?"36":id==="live17"?"123":"alice";
  link.value=base+room+(id==="owncast"?"/embed/chat/readonly":"");
  link.dispatchEvent(new Event("input"));
  await wait(()=>find('#room-protocol-mode [value="web"]')&&find('#room-protocol-mode [value="'+(id==="live17"?"obs17":"official")+'"]')&&find("#room-protocol-mode").value===(["vklive","owncast","picarto","rumble"].includes(id)?"official":"browser"));
  const select=find("#room-protocol-mode");
  select.value="web";
  select.dispatchEvent(new Event("change"));
  if(!find("#room-protocol .help").textContent.includes("书面许可"))throw Error("missing permission notice");
  if(link.readOnly||select.disabled||find("#room-connect").disabled)throw Error("room not ready for "+id);
  find("#room-connect").click();
  const connect=()=>find("#extra-"+id+" .extra-head button");
  await wait(()=>!link.readOnly&&!find("#room-connect").disabled&&!find("#more-platforms").disabled&&connect()?.textContent.includes("核对并连接")&&statusData.chats[id]?.state==="ACTION_REQUIRED");
  if(id==="owncast"&&!overlap)throw Error("response overlap missing");
  if(grant||question||!find('#extra-'+id+' a[href$="/docs/'+(id==="live17"?"17live":id)+'.md"]'))throw Error("unexpected connection or missing documentation");
  connect().click();
  await wait(()=>question.includes(room)&&question.includes("书面许可")&&(id!=="owncast"||question.includes("匿名访客"))&&!connect().disabled);
  if(grant)throw Error("cancel was ignored");
  allow=true;
  connect().click();
  await wait(()=>grant&&!connect().disabled);
  if(grant.rev!==cfg.revision||!grant.rev||Object.keys(grant.body).length!==3||grant.body.platform!==id||grant.body.room!==room||grant.body.writtenPermission!==true)throw Error("stale or incorrect grant");
  }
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
		t.Fatal("web permission dialog timeout")
	}
}
