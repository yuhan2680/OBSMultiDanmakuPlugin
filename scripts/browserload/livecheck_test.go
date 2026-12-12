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
 const orig=(await http("/api/status")).liveCheck;
 const copy=structuredClone(orig);
 copy.threeOutputs.longestMs=120000;
 copy.outputsAndChats.longestMs=100000;
 copy.threeAudioVideo.longestMs=71000;
 copy.audioVideoAndChats.longestMs=52000;
 for (const [i,id] of platforms.entries()) {
  const c=copy.channels[id];
  c.media.active=true;
  c.videoProgress=i!==1;
  c.audioProgress=i!==0;
  c.audioVideo.active=i===2;
  c.isolatedRecovery={automatic:12345,reconfigured:67890};
  c.oauthRenewals=9876;
  c.refreshTokenRotations=8765;
  c.failedRenewals=7654;
 }
 LiveCheck.update(copy);
 const metrics=panel.querySelectorAll(".trial-stat strong");
 check(metrics[0].innerText==="00:01:11"&&metrics[2].innerText==="00:00:52","counted bytes alone as sound and picture");
 check(panel.innerText.includes("9876")&&panel.innerText.includes("8765")&&panel.innerText.includes("7654"),"renewal stats missing");
 const tracks=panel.querySelectorAll(".trial-tracks");
 check(tracks.length===3&&tracks[0].innerText!==tracks[1].innerText,"missing track distinctions");
 for(const [i,row] of tracks.entries()){
  check(row.classList.contains("active")===(i===2),"single track shown as A/V");
  check(row.innerText.includes("12345")&&row.innerText.includes("67890"),"lost isolated recovery measurements");
  check(row.scrollWidth<=row.clientWidth+1,"track status overflow");
 }
 check(panel.querySelectorAll("fieldset").length===3,"not three platforms");
 check(panel.querySelector(".trial-redirect").innerText.includes("localhost:"+location.port+"/oauth/twitch"),"wrong redirect");
 check(document.documentElement.scrollWidth<=window.innerWidth+1 && panel.scrollWidth<=panel.clientWidth+1,"horizontal overflow");
 for(const el of panel.querySelectorAll("fieldset,label,button"))
  check(el.scrollWidth<=el.clientWidth+1,"clipped "+el.innerText);
 LiveCheck.update(orig);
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
