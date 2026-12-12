package browserload_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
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
 const language=document.getElementById("console-language");
 const changeLocale=value=>{language.value=value;language.dispatchEvent(new Event("change"))};
 const layout=()=>{
  check(document.documentElement.scrollWidth<=window.innerWidth+1 && panel.scrollWidth<=panel.clientWidth+1,"horizontal overflow");
  for(const el of panel.querySelectorAll("fieldset,label,button,.trial-next,.trial-redirect"))
   check(el.scrollWidth<=el.clientWidth+1,"clipped "+el.innerText);
 };
 const step=id=>panel.querySelector(".trial-next[data-channel="+id+"]");
 const copyButton=panel.querySelector("#trial-copy-twitch");
 const callback="http://localhost:"+location.port+"/oauth/twitch";
 check(panel.querySelector(".trial-redirect").innerText.includes(callback),"wrong redirect");
 let copied="";
 Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async value=>{copied=value}}});
 copyButton.click();
 await wait(()=>copied===callback,"wrong callback copied");
 layout();
 if(language.value!=="zh-CN"){
  const en=language.value==="en";
  check(copyButton.innerText===(en?"Copy Twitch callback":"複製 Twitch 回呼網址")&&step("youtube").innerText.includes(en?"desktop":"桌面")&&step("bilibili").innerText.includes(en?"approval":"許可"),"wrong setup language");
  check(panel.querySelector("[data-check='youtube.sync']").checked,"lost observation on reload");
  if(en)changeLocale("zh-TW");
  else await report(innerWidth);
  return;
 }
 const orig=(await http("/api/status")).liveCheck;
 const copy=structuredClone(orig);
 const config=structuredClone(cfg),status=structuredClone(statusData);
 const target=id=>config.targets.find(t=>t.id===id);
 const draw=(r=orig)=>LiveCheck.update(r,status,config);
 draw();
 check(step("youtube").innerText.includes("OAuth")&&step("twitch").innerText.includes("Public")&&step("bilibili").innerText.includes("开放平台"),"no app guidance");
 status.configRevision="wrong";draw();
 check(!step("youtube").innerText.includes("OAuth")&&!step("youtube").classList.contains("active"),"stale guidance");
 status.configRevision=config.revision;
 target("twitch").mode="irc";
 target("youtube").publicAPIKey=true;
 status.biliProjectCheck="private-ticket";
 draw();
 check(step("twitch").innerText.includes("EventSub")&&step("youtube").innerText.includes("API Key")&&step("bilibili").innerText.includes("上一场")&&!panel.innerText.includes("private-ticket"),"unverified setup counted");
 status.biliProjectCheck="";
 target("bilibili").appID="123";target("bilibili").approved=true;
 target("bilibili").has={accessKey:true,accessSecret:true};
 target("twitch").mode="official";target("twitch").clientID="fixture-private-client";
 target("youtube").publicAPIKey=false;target("youtube").clientID="fixture-private-client";
 status.chats.youtube={state:"AUTHORIZING"};
 draw();
 check(step("youtube").innerText.includes("系统浏览器")&&step("bilibili").innerText.includes("身份码")&&step("twitch").innerText.includes("浏览器")&&!panel.innerText.includes("fixture-private-client"),"wrong next consent");
 const connected=structuredClone(orig);
 for(const id of platforms){connected.channels[id].officialChat.active=true;status.chats[id]={state:"CONNECTED"}}
 target("twitch").has={ingestURL:true,streamKey:true,token:true};
 target("youtube").has={token:true};
 target("bilibili").has={...target("bilibili").has,identityCode:true,ingestURL:true,streamKey:true};
 target("bilibili").enabled=true;
 status.armed=true;status.input.state="RECEIVING";
 connected.channels.bilibili.videoProgress=true;
 draw(connected);
 check(step("youtube").innerText.includes("推流信息")&&step("bilibili").innerText.includes("音轨")&&step("twitch").innerText.includes("尚未启用"),"missing ingest or track guidance");
 connected.channels.bilibili.audioVideo.active=true;
 status.outputs.bilibili={state:"PUBLISHING"};
 draw(connected);
 check(step("bilibili").innerText.includes("播放器")&&step("bilibili").classList.contains("active")&&!panel.querySelector("input:checked"),"misreported manual verification");
 status.biliProjectCheck="private-ticket";draw(connected);
 check(!step("bilibili").classList.contains("active")&&step("bilibili").innerText.includes("上一场"),"stale measurement obscured a pending session");
 status.biliProjectCheck="";status.chats.bilibili={state:"ACTION_REQUIRED"};draw(connected);
 check(!step("bilibili").classList.contains("active"),"stale chat state shown as connected");
 draw();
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
 layout();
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
  const button=id==="obs"?panel.querySelector("#trial-open-obs"):step(id).closest("fieldset").querySelector("button");
  button.click();
  await wait(()=>dialog.open&&editing===id,"failed to open settings for "+id);
  check(input("sessionOnly").disabled&&input("sessionOnly").checked,"could select persistent keys for "+id);
  document.getElementById("close-settings").click();
  await wait(()=>!dialog.open&&!document.getElementById("settings-body").childElementCount,"settings not closed");
 }
 changeLocale("en");
}catch(e){await report(e.stack||String(e))}
})();`, size, store)
			select {
			case raw := <-f.result:
				var width int
				if json.Unmarshal(raw, &width) != nil || width < 1 {
					t.Fatal("live-check", string(raw))
				}
				t.Logf("console width %d CSS px", width)
				if strings.HasPrefix(size, "390,") && width > 390 {
					t.Fatal("browser did not exercise the narrow layout")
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
