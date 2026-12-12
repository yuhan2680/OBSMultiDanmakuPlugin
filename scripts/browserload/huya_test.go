package browserload_test

import (
	"encoding/json"
	"testing"
)

// No permission or request is ever sent to Huya. Intercept even the final
// click to verify the browser sends only the room and the explicit grant.
func TestHuyaPermissionDialog(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 const wait=async fn=>{for(let i=0;i<150;i++){if(fn())return;await new Promise(r=>setTimeout(r,20));}throw Error(String(fn))};
 const find=s=>document.querySelector(s);
 try{
  await wait(()=>find("#ui-connection.online"));
  let grant=null,question="",allow=false;
  const send=window.fetch.bind(window);
  window.fetch=(url,init)=>{
    if(String(url)==="/api/rooms/huya"){
     grant={body:JSON.parse(init.body),rev:new Headers(init.headers).get("X-Config-Revision")};
     return Promise.resolve(new Response("{}",{status:200,headers:{"Content-Type":"application/json"}}));
    }
    return send(url,init)
  };
  window.confirm=q=>{question=q;return allow};
  const link=find("#room-link");
  link.value="https://www.huya.com/alice";
  link.dispatchEvent(new Event("input"));
  await wait(()=>find('#room-protocol-mode [value="web"]')&&find('#room-protocol-mode [value="official"]')&&find("#room-protocol-mode").value==="browser");
  const select=find("#room-protocol-mode");
  select.value="web";
  select.dispatchEvent(new Event("change"));
  if(!find("#room-protocol .help").textContent.includes("书面许可"))throw Error("missing permission notice");
  find("#room-connect").click();
  const connect=()=>find("#extra-huya .extra-head button");
  await wait(()=>connect()?.textContent.includes("核对并连接")&&statusData.chats.huya?.state==="ACTION_REQUIRED");
  if(grant||question||!find('#extra-huya a[href$="/docs/huya.md"]'))throw Error("unexpected connection or missing documentation");
  connect().click();
  await wait(()=>question.includes("alice")&&question.includes("书面许可")&&!connect().disabled);
  if(grant)throw Error("cancel was ignored");
  allow=true;
  connect().click();
  await wait(()=>grant&&!connect().disabled);
  if(grant.rev!==cfg.revision||!grant.rev||Object.keys(grant.body).length!==2||grant.body.room!=="alice"||grant.body.writtenPermission!==true)throw Error("stale or incorrect grant");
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
		t.Fatal("Huya permission dialog timeout")
	}
}
