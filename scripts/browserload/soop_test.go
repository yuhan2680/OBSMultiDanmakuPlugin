package browserload_test

import "testing"

// No provider traffic. Changing the connection method cannot start a
// read, publish a stream or persist the broadcaster's session token.
func TestBrowserSoopChannel(t *testing.T) {
	for _, size := range []string{"390,844", "1366,900"} {
		t.Run(size, func(t *testing.T) {
			f := startBrowserAtSize(t, `
(async()=>{
 const report=v=>fetch("/test-result",{method:"POST",body:JSON.stringify(v)});
 const check=(ok,msg)=>{if(!ok)throw Error(msg)};
 const wait=async fn=>{for(let i=0;i<400;i++){if(fn())return;await new Promise(r=>setTimeout(r,20));}throw Error(String(fn))};
 const dispatch=(type,room,binding,entries)=>new Promise((resolve,reject)=>{
   const ticket=crypto.randomUUID();
   const fn=e=>{
     if(e.origin!==location.origin||e.source!==window||e.data?.type!=="multistream-public-chat-ack"||e.data.ticket!==ticket)return;
     clearTimeout(cancel);window.removeEventListener("message",fn);resolve(e.data)
   };
   const cancel=setTimeout(()=>reject(Error("missing extension acknowledgement")),3500);
   window.addEventListener("message",fn);
   window.postMessage({type,platform:"soop",room,ticket,binding,entries},location.origin);
 });
 const pair=room=>dispatch("multistream-public-chat-pair",room);
 try{
  await wait(()=>document.querySelector("#ui-connection.online"));
  const link=document.querySelector("#room-link");
  link.value="https://play.afreecatv.com/Fixture?ref=social";
  link.dispatchEvent(new Event("input"));
  await wait(()=>document.querySelector('#room-protocol-mode [value="official"]'));
  const select=document.querySelector("#room-protocol-mode");
  check(select.value==="web","public default missing");
  select.value="official";select.dispatchEvent(new Event("change"));
  document.querySelector("#room-connect").click();
  const card=()=>document.querySelector("#extra-soop");
  const panel=()=>card()?.querySelector(".source-method");
  const save=()=>panel().querySelector(".source-method-body > button");
  await wait(()=>panel()?.open&&statusData.extraModes?.soop==="official");
  check(card().querySelector(".extra-head a").href==="https://play.sooplive.com/fixture","incorrect canonical URL");
  const form=()=>panel().querySelector(".source-inputs");
  const account=form().querySelector('[name="soop-account"]'), token=form().querySelector('[name="soop-credential"]'), temporary=form().querySelector('[name="soop-session"]');
  check(!account&&token.type==="password"&&temporary.checked&&temporary.disabled,"token control scope");
  check(panel().innerText.includes("Access Token")&&!panel().innerText.includes("Client ID"),"misleading authorization form");
  check(document.documentElement.scrollWidth<=window.innerWidth+1,"document overflow");
  token.value="synthetic-session-key";
  save().click();
  await wait(()=>statusData.extraReady?.soop&&!save().disabled);
  check(!token.value&&temporary.disabled&&temporary.checked,"retained or persistable token");
  check(!JSON.stringify([statusData,await http("/api/profiles/export")]).includes("synthetic-session-key"),"exported credential");
  check(statusData.chats.soop.state==="DISCONNECTED","save started connection");
  panel().open=true;
  const mode=panel().querySelector("select");
  mode.value="browser";mode.dispatchEvent(new Event("change"));
  save().click();
  await wait(()=>statusData.extraModes?.soop==="browser"&&card().querySelector(".extra-how"));
  const toggle=card().querySelector(".extra-head button");
  window.confirm=()=>true;
  toggle.click();
  await wait(()=>statusData.chats.soop.state==="CONNECTING"&&!toggle.disabled);
  check(!(await pair("somebody/555")).ok&&!(await pair("fixture/0")).ok,"accepted a wrong room");
  const good=await pair("fixture/123");
  check(good.ok&&good.binding,"failed to bind resolved broadcast");
  check(!(await pair("fixture/345")).ok&&!(await pair("fixture")).ok,"changed broadcast in active session");
  const entries=[{author:"reader",text:"example"}];
  check(!(await dispatch("multistream-public-chat","fixture/345",good.binding,entries)).ok,"delivered across broadcasts");
  check((await dispatch("multistream-public-chat","fixture/123",good.binding,entries)).ok,"extension delivery failed");
  await wait(()=>card().querySelector(".extra-msgs").textContent.includes("example"));
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})();`, size)
			select {
			case raw := <-f.result:
				if string(raw) != `"ok"` {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal("SOOP interaction timeout")
			}
		})
	}
}
