package browserload_test

import (
	"encoding/json"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestBrowserModerationAndSourceChange(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=msg=>fetch("/test-result",{method:"POST",body:JSON.stringify(msg)});
 const wait=async(fn,step)=>{for(let i=0;i<200;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}throw Error(step)};
 const check=(b,msg)=>{if(!b)throw Error(msg)};
 try {
  await wait(()=>document.querySelector("#ui-connection.online")&&EmotePacks.session,"load");
  await http("/api/rooms/connect","POST",{link:"https://twitcasting.tv/channel"});
  await refresh();
  const card=()=>document.getElementById("extra-twitcasting");
  const rows=()=>card().querySelector(".extra-msgs").textContent;
  const main=()=>document.querySelector("#twitch-lane").textContent;
  await wait(()=>card(),"card");
  let said="",cancels=0;
  Object.defineProperty(window,"speechSynthesis",{value:{
    getVoices:()=>[{localService:true,lang:"zh"}],
    speak:u=>said=u.text,cancel:()=>cancels++,speaking:false
  }});
  Object.defineProperty(window,"SpeechSynthesisUtterance",{value:class {constructor(text){this.text=text}}});
  document.querySelector("#cv-settings-open").click();
  await wait(()=>document.querySelector(".cv-settings[open]"),"settings");
  [...document.querySelectorAll(".cv-settings .cv-check")].find(x=>x.textContent.includes("朗读")).querySelector("input").click();
  document.querySelector(".cv-settings").close();
  await report("ready");
  await wait(()=>rows().includes("from-browser")&&main().includes("keep-this")&&main().includes("drop-this")&&said.includes("drop-this"),"chat and local voice");
  [...card().querySelectorAll("button")].find(b=>b.textContent==="暂停").click();
  await report("clear extra");
  await wait(()=>!rows().includes("from-browser"),"paused room clear");
  check(!cancels&&main().includes("drop-this"),"unrelated clear disturbed voice or chat");
  await report("clear user");
  await wait(()=>!main().includes("drop-this")&&cancels===1,"speech still active after user clear");
  check(main().includes("keep-this"),"unrelated user lost");
  const event={platform:"twitcasting",roomID:"channel",kind:"text",receivedAt:new Date().toISOString()};
  const prev={...event,text:"old-protocol",protocol:"browser"};
  const next={...event,text:"new-protocol",protocol:"official"};
  // In a reconnect, the first snapshot may arrive before status.
  ExtraRooms.history([prev,next]);
  check(rows()==="","new snapshot exposed while paused");
  [...card().querySelectorAll("button")].find(b=>b.textContent==="继续").click();
  check(rows().includes(prev.text)&&!rows().includes(next.text),"mixed modes");
  const changed={...statusData,extraModes:{...statusData.extraModes,twitcasting:"official"}};
  ExtraRooms.update(changed);
  check(!rows().includes(prev.text)&&rows().includes(next.text),"snapshot was dropped or former protocol retained");
  ExtraRooms.push(prev);
  ExtraRooms.update({...changed,extraRooms:{...changed.extraRooms,twitcasting:"another"}});
  check(rows()==="","different room inherited old messages");
  ExtraRooms.update(changed);
  check(rows()==="","stale messages returned");
  await report("done");
 } catch(e){await report("fail "+e.message)}
})();
`)
	wait := func(want string) {
		t.Helper()
		select {
		case raw := <-f.result:
			var got string
			if json.Unmarshal(raw, &got) != nil || got != want {
				t.Fatalf("expected %s, got %s", want, raw)
			}
		case <-f.ctx.Done():
			t.Fatal("timeout waiting for", want)
		}
	}
	wait("ready")
	b := f.app.Events
	b.Publish(chat.Event{Platform: "twitcasting", RoomID: "channel", Kind: "text", Protocol: "browser", Text: "from-browser"})
	b.Publish(chat.Event{Platform: "twitch", RoomID: "demo", Kind: "text", AuthorID: "1", EventID: "a", Text: "keep-this"})
	b.Publish(chat.Event{Platform: "twitch", RoomID: "demo", Kind: "cheer", AuthorID: "2", EventID: "b", Text: "drop-this"})
	wait("clear extra")
	b.Publish(chat.Event{Platform: "twitcasting", RoomID: "channel", Clear: chat.ClearRoom})
	wait("clear user")
	b.Publish(chat.Event{Platform: "twitch", RoomID: "demo", Clear: chat.ClearUser, AuthorID: "2"})
	wait("done")
}
