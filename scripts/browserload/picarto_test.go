package browserload_test

import "testing"

func TestBrowserPicartoBot(t *testing.T)  { checkScopedGrant(t, "picarto") }
func TestBrowserRumbleGrant(t *testing.T) { checkScopedGrant(t, "rumble") }

func checkScopedGrant(t *testing.T, platform string) {
	for _, size := range []string{"390,844", "1366,900"} {
		t.Run(size, func(t *testing.T) {
			f := startBrowserAtSize(t, `
(async()=>{
 const report=v=>fetch("/test-result",{method:"POST",body:JSON.stringify(v)});
 const check=(ok,msg)=>{if(!ok)throw Error(msg)};
 const wait=async fn=>{for(let i=0;i<400;i++){if(fn())return;await new Promise(r=>setTimeout(r,20));}throw Error(String(fn))};
 try {
  await wait(()=>document.querySelector("#ui-connection.online"));
  const link=document.querySelector("#room-link");
  const site="`+platform+`", rumble=site==="rumble";
  const grant=rumble?"https://rumble.com/-livestream-api/get-data?key=synthetic-bot-grant":"synthetic-bot-grant";
  if(rumble){
    const data=new DataTransfer();
    data.setData("text/plain",grant);
    const paste=new ClipboardEvent("paste",{clipboardData:data,cancelable:true});
    link.dispatchEvent(paste);
    check(paste.defaultPrevented&&!link.value&&link.getAttribute("aria-invalid")==="true","private paste exposed");
    link.value=grant;
    link.dispatchEvent(new Event("input"));
    check(!link.value&&document.querySelector("#room-connect").disabled,"private URL exposed");
  }
  link.value=rumble?"https://rumble.com/embed/v105n3b/":"https://picarto.tv/chatpopout/ExampleArtist?ref=test";
  link.dispatchEvent(new Event("input"));
  await wait(()=>document.querySelector('#room-protocol-mode [value="official"]'));
  const select=document.querySelector("#room-protocol-mode");
  check(select.value==="official"&&!!select.querySelector('[value="web"]')===rumble,"unsafe default");
  document.querySelector("#room-connect").click();
  const card=()=>document.querySelector("#extra-"+site);
  const panel=()=>card()?.querySelector(".source-method");
  await wait(()=>panel()?.open);
  check(panel().querySelector("select").value==="official","wrong active protocol");
  check(card().querySelector(".extra-head a").href===(rumble?"https://rumble.com/chat/popup/60729383":"https://picarto.tv/ExampleArtist"),"incorrect room");
  const form=panel().querySelector(".source-inputs");
  const url=form.querySelector("a");
  check(url?.href===(rumble?"https://rumble.com/account/livestream-api":"https://oauth.picarto.tv/chat/bot")&&url.target==="_blank"&&url.rel.includes("noreferrer"),"incorrect grant link");
  const token=form.querySelector('[name="'+site+'-credential"]'),session=form.querySelector('[name="'+site+'-session"]');
  check(!form.querySelector('[name="'+site+'-account"]')&&token.type==="password"&&session.checked&&session.disabled,"wrong account scope");
  check(!panel().innerText.includes("SOOP")&&!panel().innerText.includes("Client ID"),"misleading grant");
  check(document.documentElement.scrollWidth<=innerWidth+1,"document overflow");
  token.value=grant;
  panel().querySelector(".source-method-body > button").click();
  check(!token.value&&session.disabled&&session.checked,"key still visible while save is pending");
  await wait(()=>statusData.extraReady?.[site]);
  check(!token.value&&session.disabled&&session.checked,"retained or persistable key");
  check(!JSON.stringify([statusData,await http("/api/profiles/export")]).includes("synthetic-bot-grant"),"exported credential");
  check(statusData.chats[site].state==="DISCONNECTED","save alone started a connection");
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})();`, size)
			select {
			case raw := <-f.result:
				if string(raw) != `"ok"` {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal(platform, "form timeout")
			}
		})
	}
}
