package browserload_test

import (
	"encoding/json"
	"testing"
)

// Exercise the real local rejection path, then intercept the consented
// action so this browser test never contacts a platform.
func TestBilibiliProjectCheck(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=x=>fetch("/test-result",{method:"POST",body:JSON.stringify(x)});
 const wait=async fn=>{for(let i=0;i<200;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}throw Error(String(fn))};
 const button=()=>document.querySelector("#bilibili-connect");
 try{
  await wait(()=>document.querySelector("#ui-connection.online")&&button()&&!button().disabled);
  let rejected=false;
  try{await http("/api/chat/bilibili/resume","POST",{biliProjectCheck:"unrelated"})}catch{rejected=true}
  if(!rejected)throw Error("unrelated end acknowledgement accepted");
  let question="",approved=false,actions=[];
  const send=window.fetch.bind(window);
  window.fetch=(url,init)=>{
    if(String(url).startsWith("/api/chat/")){
      actions.push([String(url),new Headers(init.headers).get("X-Config-Revision"),JSON.parse(init.body)]);
      return Promise.resolve(new Response("{}",{status:200,headers:{"Content-Type":"application/json"}}));
    }
    return send(url,init);
  };
  window.confirm=message=>{question=message;return approved};
  for(const flag of [false,true]){
    approved=flag;
    question="";
    const s=structuredClone(statusData);
    s.biliProjectCheck="check-only-this-project";
    s.chats.bilibili={state:"ACTION_REQUIRED",detail:"上次互动场次未确认结束，请先在哔哩哔哩开放平台核对，再点击连接"};
    render(s);
    button().click();
    await wait(()=>question.includes("互动场次")&&!button().disabled);
    if(actions.length!==Number(flag))throw Error("cancel or confirmation not respected");
  }
  const [url,rev,payload]=actions[0];
  if(url!=="/api/chat/bilibili/resume"||!rev||rev!==cfg.revision||payload.biliProjectCheck!=="check-only-this-project"||Object.keys(payload).length!==1)throw Error("incorrect consent scope");
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})();`)
	select {
	case raw := <-f.result:
		var result string
		if json.Unmarshal(raw, &result) != nil || result != "ok" {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("end check timed out")
	}
}
