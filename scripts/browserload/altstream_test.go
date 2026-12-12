package browserload_test

import "testing"

// Do not contact any provider. Select browser mode to add the room and
// then check both public protocol choices without connecting.
func TestAltstreamPublicForm(t *testing.T) {
	f := startBrowserAtSize(t, `
(async()=>{
 const report=v=>fetch("/test-result",{method:"POST",body:JSON.stringify(v)});
 const wait=async fn=>{for(let i=0;i<350;i++){if(fn())return;await new Promise(r=>setTimeout(r,20));}throw Error(String(fn))};
 const check=(ok,msg)=>{if(!ok)throw Error(msg)};
 try {
  await wait(()=>document.querySelector("#ui-connection.online"));
  const input=document.querySelector("#room-link");
  input.value="https://altstream.online/Example/chat";
  input.dispatchEvent(new Event("input"));
  await wait(()=>document.querySelector('#room-protocol-mode [value="poll"]'));
  const select=document.querySelector("#room-protocol-mode"),hint=document.querySelector("#room-protocol-hint");
  const change=(el,mode)=>{el.value=mode;el.dispatchEvent(new Event("change"));};
  check(select.value==="official"&&!select.querySelector('[value="web"]'),"incorrect default");
  const initial=hint.textContent;
  change(select,"poll");
  check(hint.textContent&&initial!==hint.textContent&&!hint.textContent.includes("非官方"),"missing polling hint");
  change(select,"browser");
  document.querySelector("#room-connect").click();
  const panel=()=>document.querySelector("#extra-altstream .source-method");
  await wait(()=>panel()&&statusData.extraModes?.altstream==="browser");
  const mode=panel().querySelector("select");
  panel().open=true;
  for(const method of ["official","poll"]) {
   change(mode,method);
   check(mode.value===method&&panel().querySelector(".source-inputs").hidden,"unexpected credential form");
   check(!panel().innerText.includes("Client ID")&&!panel().innerText.includes("Client Secret"),"grant prompt");
  }
  change(mode,"official");
  panel().querySelector(".source-method-body > button").click();
  await wait(()=>statusData.extraModes?.altstream==="official");
  check(!statusData.extraReady?.altstream,"fake credentials");
  check(document.documentElement.scrollWidth<=innerWidth+1,"horizontal overflow");
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})();`, "390,844")
	select {
	case raw := <-f.result:
		if string(raw) != `"ok"` {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("public protocol UI timeout")
	}
}
