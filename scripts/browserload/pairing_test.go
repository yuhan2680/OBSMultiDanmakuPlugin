package browserload_test

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestLocalQRAndNativeYouTubeLink(t *testing.T) {
	code, err := qrcode.NewQRCodeWriter().Encode("obsws://127.0.0.1:4567/test-only", gozxing.BarcodeFormat_QR_CODE, 210, 210, nil)
	if err != nil {
		t.Fatal(err)
	}
	var image bytes.Buffer
	if err := png.Encode(&image, code); err != nil {
		t.Fatal(err)
	}
	payload := strings.ReplaceAll(`(async()=>{
    const delay=ms=>new Promise(r=>setTimeout(r,ms));
    const wait=async fn=>{for(let i=0;i<150;i++){if(fn())return;await delay(30)}throw Error("UI timed out")};
    const assert=(x,msg)=>{if(!x)throw Error(msg)};
    try{
      await wait(()=>document.querySelector("#ui-connection.online"));
      openSettings("youtube");
      const room=document.querySelector('#settings [name="room"]');
      const link=Array.from(document.querySelectorAll("#settings a")).find(a=>a.textContent.includes("YouTube"));
      const valid="abcdefghijk";
      for(const input of [valid,"https://youtu.be/"+valid,"https://www.youtube.com/watch?v="+valid+"&si=ignored","https://m.youtube.com/live/"+valid,"https://www.youtube.com/live_chat?is_popout=1&v="+valid,"https://youtube.com/embed/"+valid,"https://youtube.com/shorts/"+valid]){
        room.value=input;room.dispatchEvent(new Event("input"));
        assert(!link.hidden&&link.href==="https://www.youtube.com/live_chat?is_popout=1&v="+valid&&link.rel.includes("noreferrer"),"invalid native chat target")
      }
      for(const input of ["","https://example.com/live/"+valid,"https://evil.invalid@youtube.com/watch?v="+valid,"https://youtube.com/live_chat?v="+valid+"&v=other","https://youtu.be/"+valid+"?v=other"]){
        room.value=input;room.dispatchEvent(new Event("input"));assert(link.hidden&&!link.hasAttribute("href"),"invalid room link visible")
      }
      document.getElementById("close-settings").click();
      document.querySelector('[data-tool="obs"]').click();
      await wait(()=>document.querySelector("dialog[open] input[type=file]"));
      const dialog=document.querySelector("dialog[open]"),picker=dialog.querySelector("input[type=file]");
      const transfer=new DataTransfer(),bytes=Uint8Array.from(atob("IMAGE"),c=>c.charCodeAt(0));
      transfer.items.add(new File([bytes],"fixture.png",{type:"image/png"}));picker.files=transfer.files;
      picker.dispatchEvent(new Event("change"));
      await wait(()=>dialog.querySelector("input[type=number]").value==="4567");
      assert(picker.value===""&&dialog.querySelector("input[type=password]").value==="test-only","local image decode or clearing");
      await fetch("/test-result",{method:"POST",body:JSON.stringify("ok")});
    }catch(e){await fetch("/test-result",{method:"POST",body:JSON.stringify(String(e.stack||e))})}
  })()`, "IMAGE", base64.StdEncoding.EncodeToString(image.Bytes()))
	fixture := startBrowser(t, payload)
	select {
	case msg := <-fixture.result:
		if string(msg) != `"ok"` {
			t.Fatal(string(msg))
		}
	case <-fixture.ctx.Done():
		t.Fatal("browser pairing and chat link test timed out")
	}
}
