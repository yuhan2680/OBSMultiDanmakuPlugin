package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestCustomOutputConcurrentWindows(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
  const report=s=>fetch("/test-result",{method:"POST",body:JSON.stringify(s)});
  const check=(v,label)=>{if(!v)throw Error(label)};
  const wait=async(f,label)=>{for(let i=0;i<250;i++){if(f())return;await new Promise(r=>setTimeout(r,25))}throw Error(label)};
  const row=()=>document.querySelector(".custom-row");
  const form=()=>document.querySelector(".destination-editor[open] form");
  const click=(root,name)=>[...root.querySelectorAll("button")].find(b=>b.textContent===name).click();
  try {
    await wait(()=>document.querySelector("#ui-connection.online")&&document.querySelector(".custom-destinations"),"startup");
    Destinations.addPlatform("Example");
    const [name,url,key,enabled,once]=form().querySelectorAll("input");
    url.value="rtmps://public.example/live";
    key.value="test-only-first";
    enabled.checked=true;
    once.checked=true;
    click(form(),"保存");
    await wait(()=>!form()&&row()&&row().textContent.includes("Example"),"create");
    const original=await http("/api/config");
    const target=original.destinations[0];
    check(target.hasKey&&target.hasURL&&target.secretRevision&&!JSON.stringify(original).includes("test-only"),"secret exposure");
    const chart=()=>[...document.querySelectorAll(".health-card")].find(c=>c.querySelector("h4")?.textContent===cfg.destinations?.[0]?.label);
    const oldChart=chart();
    check(oldChart,"initial chart");
    let finish;
    const realFetch=window.fetch.bind(window);
    window.fetch=(url,opts)=>{
      if(url==="/api/destinations/"+target.id+"/probe")return new Promise(r=>{finish=r});
      return realFetch(url,opts);
    };
    click(oldChart,"检查接入点");
    await wait(()=>finish,"probe not started");
    const command=(path,body,revision=original.revision,method="POST")=>fetch("/api/destinations/"+path,{method,headers:{
      "Content-Type":"application/json","X-CSRF-Token":csrf,"X-Profile-ID":original.profileID,"X-Config-Revision":revision
    },body:JSON.stringify(body)});
    click(row(),"设置");
    form().querySelectorAll("input")[2].value="test-only-stale";
    form().querySelectorAll("input")[4].checked=true;
    // Another authenticated window replaces only the key. Label and
    // credential-presence flags are unchanged.
    const edit={id:target.id,label:target.label,enabled:true,sessionOnly:true,key:"test-only-second"};
    check((await command("save",edit)).ok,"other window");
    await wait(()=>cfg.destinations[0].secretRevision!==target.secretRevision,"stale custom list");
    check(!oldChart.isConnected&&chart(),"reused old chart");
    finish(new Response(JSON.stringify({tls:true,elapsedMs:7654321})));
    window.fetch=realFetch;
    await new Promise(r=>setTimeout(r,25));
    check(!document.querySelector("#notice").textContent.includes("7654321"),"late probe landed on new target");
    const current=cfg.revision;
    check(!(await command("save",edit)).ok,"stale overwrite");
    check(!(await command("save",edit,"")).ok,"missing revision");
    check(!(await command(target.id,{},original.revision,"DELETE")).ok,"stale delete");
    click(form(),"保存");
    await wait(()=>form()?.querySelector("[role=alert]").textContent.includes("推流目标已更改"),"stale editor");
    check((await http("/api/config")).revision===current,"changed current key");
    click(form(),"取消");
    await wait(()=>!form(),"cancel");
    click(row(),"设置");
    form().querySelector("input").value="Updated";
    // A different form changing unrelated configuration must not
    // invalidate this target.
    const next=await http("/api/config");
    next.targets.find(t=>t.id==="twitch").room="fixturechannel";
    await http("/api/config","PUT",next);
    await wait(()=>cfg.revision!==current,"unrelated change");
    click(form(),"保存");
    await wait(()=>!form()&&row().textContent.includes("Updated"),"save after unrelated edit");
    check(chart()?.querySelector("canvas")?.getAttribute("aria-label").includes("Updated"),"chart kept old name");
    check(cfg.destinations[0].secretRevision!==target.secretRevision&&cfg.destinations[0].hasKey,"credentials missing");
    click(row(),"停用");
    await wait(()=>!cfg.destinations[0].enabled&&row().textContent.includes("启用"),"disable");
    const before=cfg.revision;
    check((await command(target.id,{},before,"DELETE")).ok,"delete");
    await wait(()=>!row()&&!cfg.destinations?.length,"stale row after delete");
    await report("ok");
  } catch(e) {await report(String(e.stack||e))}
})();
`)
	select {
	case data := <-f.result:
		var result string
		if json.Unmarshal(data, &result) != nil || result != "ok" {
			t.Fatal(string(data))
		}
	case <-f.ctx.Done():
		t.Fatal("custom output test timed out")
	}
}
