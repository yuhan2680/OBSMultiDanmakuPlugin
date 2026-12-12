package browserload_test

import (
	"encoding/json"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"testing"
)

func TestBrowserLiveCheck(t *testing.T) {
	for _, size := range []string{"1366,900", "390,844"} {
		t.Run(size, func(t *testing.T) {
			store, err := config.OpenLiveCheck(t.TempDir(), 17775)
			if err != nil {
				t.Fatal(err)
			}
			f := startWithStore(t, `
(async()=>{
const report=result=>fetch("/test-result",{method:"POST",body:JSON.stringify(result)});
const check=(ok,message)=>{if(!ok)throw Error(message)};
const wait=async(fn,label)=>{
 for(let i=0;i<300;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}
 throw Error(label);
};
try{
 const panel=document.getElementById("live-check");
 await wait(()=>!panel.hidden,"missing live check");
 panel.querySelector("summary").click();
 check(panel.open,"collapsed");
 check(panel.querySelectorAll("fieldset").length===3,"not three platforms");
 check(panel.querySelector(".trial-redirect").innerText.includes("localhost:"+location.port+"/oauth/twitch"),"wrong redirect");
 check(document.documentElement.scrollWidth<=window.innerWidth+1 && panel.scrollWidth<=panel.clientWidth+1,"horizontal overflow");
 for(const el of panel.querySelectorAll("fieldset,label,button"))
  check(el.scrollWidth<=el.clientWidth+1,"clipped "+el.innerText);
 const checkboxes=panel.querySelectorAll("[data-check]");
 check(checkboxes.length===17,"checklist incomplete");
 const mark=panel.querySelector("[data-check='youtube.sync']");
 mark.click();
 await wait(()=>!mark.disabled,"mark pending");
 check((await http("/api/status")).liveCheck.operatorChecks["youtube.sync"],"mark not stored");
 let rejected=false;
 try{await http("/api/live-check/mark","POST",{key:"private-account",checked:true})}catch{rejected=true}
 check(rejected,"arbitrary labels accepted");
 await http("/api/live-check/mark","POST",{key:"bilibili.chat",checked:true});
 await wait(()=>panel.querySelector("[data-check='bilibili.chat']").checked,"external mark missing");
 for(const id of ["obs",...platforms]){
  openSettings(id);
  check(input("sessionOnly").disabled&&input("sessionOnly").checked,"could select persistent keys for "+id);
 }
 await report("ok");
}catch(e){await report(e.stack||String(e))}
})();`, size, store)
			select {
			case raw := <-f.result:
				var s string
				if json.Unmarshal(raw, &s) != nil || s != "ok" {
					t.Fatal("live-check", string(raw))
				}
				result := f.app.Check.Snapshot()
				if !result.Manual["youtube.sync"] || !result.Manual["bilibili.chat"] || len(result.Manual) != 17 || result.Combined.Active {
					t.Fatal("wrong marked items")
				}
			case <-f.ctx.Done():
				t.Fatal("live check UI timeout")
			}
		})
	}
}
