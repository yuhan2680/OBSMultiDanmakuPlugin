package browserload_test

import (
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestBrowserRoomExportConsent(t *testing.T) {
	for _, size := range []string{"390,844", "1366,900"} {
		t.Run(size, func(t *testing.T) {
			store, err := config.Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			s := store.Settings()
			s.Extra = map[string]string{"kick": "demo", "picarto": "artist"}
			s.ExtraModes = map[string]string{"kick": "browser", "picarto": "browser"}
			if err := store.Update(&s, nil, true); err != nil {
				t.Fatal(err)
			}
			f := startWithStore(t, `
(async()=>{
 const report=s=>fetch("/test-result",{method:"POST",body:JSON.stringify(s)});
 const check=(ok,msg)=>{if(!ok)throw Error(msg)};
 const wait=async(fn,msg)=>{for(let i=0;i<220;i++){if(fn())return; await new Promise(r=>setTimeout(r,25))}throw Error(msg)};
 const id=key=>document.getElementById(key);
 const buttons=parent=>[...parent.querySelectorAll("button")];
 try{
   await wait(()=>document.querySelector("#ui-connection.online")&&document.querySelector("#extra-picarto .extra-options")&&document.querySelector("#extra-kick .extra-options"),"no room options");
   const art=document.querySelector("#extra-picarto .extra-options");
   check(!art.querySelector("select")&&!buttons(art).some(b=>b.textContent==="导出")&&art.textContent.includes("仅供实时显示"),"Picarto offered export");
   const menu=document.querySelector("#extra-kick .extra-options");
   menu.open=true;
   menu.querySelector("select").value="csv";
   const open=buttons(menu).find(b=>b.textContent==="导出");
   const send=window.fetch.bind(window);
   let hits=0,download="",release;
   window.fetch=async(url,init)=>{
     if(url==="/api/chat/export"){
       hits++;
       const form=JSON.parse(init.body);
       check(form.platform==="kick"&&form.format==="csv"&&form.confirm===true,"wrong request");
       if(hits===1)await new Promise(r=>release=r);
     }
     return send(url,init);
   };
   HTMLAnchorElement.prototype.click=function(){download=this.download};
   const review=async()=>{
     open.click();
     await wait(()=>id("export-consent")&&document.activeElement===id("export-consent"),"no export review");
     const site=id("export-platform"),format=id("export-format");
     check(site.value==="kick"&&site.selectedOptions[0].textContent.includes("demo")&&format.value==="csv","source changed");
     check(!site.querySelector('[value="picarto"]')&&!id("export-consent").checked,"unavailable source or reused consent");
     check(id("export-notice").textContent.includes("23")&&id("export-notice").textContent.includes("书面许可")&&!id("export-notice").hidden,"missing notice");
     const dialog=site.closest("dialog");
     check(dialog.scrollWidth<=dialog.clientWidth+2,"dialog overflow");
     return dialog;
   };
   const first=await review();
   id("export-download").click();
   await wait(()=>!id("export-download").disabled,"unconfirmed attempt");
   check(hits===0,"sent without permission");
   id("export-consent").click();
   const pending=id("export-download");
   pending.click();
   await wait(()=>release,"no request");
   first.close();
   await wait(()=>!pending.isConnected,"dialog still open");
   release();
   await wait(()=>!pending.disabled,"download did not settle");
   check(download==="","closed dialog still downloaded a file");
   const second=await review();
   id("export-consent").click();
   id("export-download").click();
   await wait(()=>download!=="","no local save");
   check(download==="kick-chat.csv"&&hits===2&&!id("export-consent").checked,"wrong file or permission reused");
   second.close();
   await wait(()=>!id("export-platform"),"stale controls");
   await OperatorControls.reviewExport("kick","different","csv");
   check(!id("export-download")&&hits===2,"old room opened a new download");
   await report("ok");
 }catch(e){await report(e.message)}
})();`, size, store)
			select {
			case raw := <-f.result:
				if string(raw) != `"ok"` {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal("room export timeout")
			}
		})
	}
}
