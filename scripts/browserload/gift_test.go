package browserload_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestLiveGiftUpdate(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report = msg=>fetch("/test-result",{method:"POST",body:JSON.stringify(msg)});
 const delay = ms=>new Promise(r=>setTimeout(r,ms));
 const wait = async(fn,step)=>{for(let i=0;i<250;i++){if(fn())return;await delay(20)}throw Error(step)};
 try {
  await wait(()=>document.querySelector("#ui-connection.online")&&EmotePacks.session,"connect");
  let spoken=0,cancelled=0;
  Object.defineProperty(window,"speechSynthesis",{value:{
    getVoices:()=>[{localService:true,lang:"zh"}],
    speak:()=>spoken++,cancel:()=>cancelled++,speaking:false
  }});
  Object.defineProperty(window,"SpeechSynthesisUtterance",{value:class {constructor(text){this.text=text}}});
  document.querySelector("#cv-settings-open").click();
  await wait(()=>document.querySelector(".cv-settings[open]"),"settings");
  [...document.querySelectorAll(".cv-settings .cv-check")].find(x=>x.textContent.includes("朗读")).querySelector("input").click();
  document.querySelector(".cv-settings").close();
  const list=document.querySelector("#youtube-messages");
  await report("ready");
  await wait(()=>list.textContent.includes("80 Jewels")&&spoken===1,"first notification");
  // Wait beyond the normal alert throttle. A duplicate append would speak again.
  await delay(1950);
  const count=list.children.length, row=list.lastElementChild;
  list.scrollTop=0;
  await report("next");
  await wait(()=>list.textContent.includes("连击 ×3"),"unit change");
  if (list.children.length!==count||list.lastElementChild!==row||list.scrollTop>1||
      !row.textContent.includes("140 Jewels")||spoken!==1||cancelled) throw Error("duplicate, jump or extra speech");
  await report("delete");
  await wait(()=>list.textContent.includes("end-marker")&&cancelled===1,"withdrawal");
  if(list.textContent.includes("Jewels")||list.textContent.includes("red-flower")||spoken!==1)throw Error("replay");
  await report("ok");
 } catch(e){await report("fail "+e.message)}
})();
`)
	wait := func(want string) {
		t.Helper()
		select {
		case raw := <-f.result:
			var got string
			if json.Unmarshal(raw, &got) != nil || got != want {
				t.Fatalf("want %q, got %s", want, raw)
			}
		case <-f.ctx.Done():
			t.Fatal("waiting for", want)
		}
	}
	wait("ready")
	b := f.app.Events
	msg := chat.Event{Platform: "youtube", Protocol: "official", RoomID: "abc", Kind: "text", Text: "earlier"}
	for i := range 32 {
		msg.EventID = strconv.Itoa(i)
		b.Publish(msg)
	}
	gift := chat.Event{Platform: "youtube", RoomID: "abc", Protocol: "official", EventID: "gift", Kind: "gift", AuthorName: "Example", Text: "red-flower", SourceUnits: "80 Jewels", GiftCombo: 1}
	b.Publish(gift)
	wait("next")
	gift.GiftCombo, gift.SourceUnits = 3, "140 Jewels · 连击 ×3"
	b.Publish(gift)
	wait("delete")
	b.Publish(chat.Event{Platform: "youtube", RoomID: "abc", Clear: chat.ClearItem, RelatedID: "gift"})
	gift.GiftCombo = 5
	b.Publish(gift)
	msg.Text, msg.EventID = "end-marker", "end"
	b.Publish(msg)
	wait("ok")
}
