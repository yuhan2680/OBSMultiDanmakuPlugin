package browserload_test

import "testing"

func TestBrowserPicartoBot(t *testing.T) {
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
  link.value="https://picarto.tv/chatpopout/ExampleArtist?ref=test";
  link.dispatchEvent(new Event("input"));
  await wait(()=>document.querySelector('#room-protocol-mode [value="official"]'));
  const select=document.querySelector("#room-protocol-mode");
  check(select.value==="official"&&!select.querySelector('[value="web"]'),"unsafe default");
  document.querySelector("#room-connect").click();
  const card=()=>document.querySelector("#extra-picarto");
  const panel=()=>card()?.querySelector(".source-method");
  await wait(()=>panel()?.open);
  check(panel().querySelector("select").value==="official","wrong active protocol");
  check(card().querySelector(".extra-head a").href==="https://picarto.tv/ExampleArtist","incorrect room");
  const form=panel().querySelector(".source-inputs");
  const url=form.querySelector("a");
  check(url?.href==="https://oauth.picarto.tv/chat/bot"&&url.target==="_blank"&&url.rel.includes("noreferrer"),"incorrect grant link");
  const token=form.querySelector('[name="picarto-credential"]'),session=form.querySelector('[name="picarto-session"]');
  check(!form.querySelector('[name="picarto-account"]')&&token.type==="password"&&session.checked&&session.disabled,"wrong account scope");
  check(!panel().innerText.includes("SOOP")&&!panel().innerText.includes("Client ID"),"misleading grant");
  check(document.documentElement.scrollWidth<=innerWidth+1,"document overflow");
  token.value="synthetic-bot-grant";
  panel().querySelector(".source-method-body > button").click();
  await wait(()=>statusData.extraReady?.picarto);
  check(!token.value&&session.disabled&&session.checked,"retained or persistable key");
  check(!JSON.stringify([statusData,await http("/api/profiles/export")]).includes("synthetic-bot-grant"),"exported credential");
  check(statusData.chats.picarto.state==="DISCONNECTED","save alone started a connection");
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})();`, size)
			select {
			case raw := <-f.result:
				if string(raw) != `"ok"` {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal("Picarto form timeout")
			}
		})
	}
}
