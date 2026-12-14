package browserload_test

import "testing"

// The app resolves real paste events against the local link parser. Stop at
// the connect boundary so the test never joins somebody's public channel.
func TestBrowserGuestPaste(t *testing.T) {
	for _, size := range []string{"1280,840", "390,780"} {
		t.Run(size, func(t *testing.T) {
			f := startBrowserAtSize(t, `
(async()=>{
  const by=id=>document.getElementById(id);
  const field=by("room-link"),auto=by("room-auto-connect"),hint=by("room-auto-hint");
  const result=()=>by("room-result").textContent;
  const wait=async(test,msg)=>{
    for(let i=0;i<300;i++){if(test())return;await new Promise(r=>setTimeout(r,20))}
    throw Error(msg+" ("+result()+")");
  };
  const check=(ok,msg)=>{if(!ok)throw Error(msg)};
  const request=fetch.bind(window);
  const calls=[];
  let extra={}, release, delayed, stale;
  try{
    await wait(()=>by("ui-connection").classList.contains("online")&&ExtraRooms.lookup("kick")?.pasteConnect,"not ready");
    source.close();
    showWorkspace("chat");
    const revision=statusData.configRevision;
    const response=x=>new Response(JSON.stringify(x),{headers:{"Content-Type":"application/json"}});
    window.fetch=async(path,opts)=>{
      if(path==="/api/rooms/resolve"&&JSON.parse(opts.body).link.includes("slowroom")){
        delayed=true;
        await new Promise(r=>{release=r});
        stale=true;
      }
      if(path==="/api/rooms/connect"){
        const input=JSON.parse(opts.body);
        calls.push(input);
        check(input.choice.fromPaste&&input.choice.revision===revision,"unbound automatic request");
        const {platform,room}=input.choice;
        extra[platform]=room;
        return response({platform,room,url:input.link,next:"connecting"});
      }
      if(path==="/api/status"&&calls.length) return response({...statusData,statusSerial:undefined,extraRooms:extra,chats:{kick:{state:"CONNECTED"}}});
      if(path.startsWith("/api/auth/")||path==="/api/platform/setup"){
        calls.push("auth");
        throw Error("pasting requested authorization");
      }
      return request(path,opts);
    };
    const type=text=>{
      field.value=text;
      field.dispatchEvent(new Event("input"));
    };
    const paste=(text,whole=true)=>{
      field.focus();
      if(whole)field.select();
      const data=new DataTransfer();
      data.setData("text/plain",text);
      const e=new ClipboardEvent("paste",{clipboardData:data,cancelable:true,bubbles:true});
      field.dispatchEvent(e);
      if(!e.defaultPrevented){
        field.setRangeText(text,field.selectionStart,field.selectionEnd,"end");
        field.dispatchEvent(new Event("input"));
      }
    };
    check(!auto.checked&&hint.hidden,"paste was enabled by default");
    paste("https://kick.com/first");
    await wait(()=>result().includes("first"),"no manual preview");
    auto.click();
    check(!hint.hidden&&document.documentElement.scrollWidth<=innerWidth+1,"paste help hidden or overflow");
    type("https://kick.com/typed");
    await wait(()=>result().includes("typed"),"typing did not preview");
    field.setSelectionRange(field.value.length-5,field.value.length);
    paste("partial",false);
    await wait(()=>result().includes("partial"),"partial paste did not preview");
    paste("https://kick.com/slowroom");
    await wait(()=>delayed,"missing delayed preview");
    paste("https://www.twitch.tv/manual");
    release();
    await wait(()=>stale&&result().includes("manual"),"a stale preview replaced the last paste");
    paste("https://live.acfun.cn/room/123456");
    await wait(()=>result().includes("123456"),"missing browser-only widget preview");
    paste("https://www.douyu.com/183771");
    auto.click();auto.click();
    await wait(()=>result().includes("183771"),"canceled paste did not preview");
    paste("https://www.douyu.com/123457");
    field.blur();
    await wait(()=>result().includes("123457"),"inactive field did not preview");
    paste("https://www.douyu.com/123458");
    field.blur();
    field.focus();
    await wait(()=>result().includes("123458")||calls.length,"preview lost on refocus");
    check(!calls.length,"refocusing resumed a canceled automatic connection");
    paste("https://www.douyu.com/123459");
    window.dispatchEvent(new Event("blur"));
    window.dispatchEvent(new Event("focus"));
    await wait(()=>result().includes("123459")||calls.length,"preview lost on window change");
    check(!calls.length,"returning to the window resumed a canceled automatic connection");
    paste("https://kick.com/alpha?ref=abc，https://live.acfun.cn/live/123");
    await wait(()=>field.getAttribute("aria-invalid")==="true"||calls.length,"ambiguous share was not rejected");
    check(!calls.length,"connected without a current guest paste");
    paste("分享直播间\n“https://kick.com/Fixture_Room?from=fixture”\n欢迎");
    await wait(()=>calls.length&&!field.readOnly,"paste did not start guest chat");
    const first=calls[0];
    check(first.link==="https://kick.com/fixture_room"&&first.choice.mode==="web"&&first.choice.room==="fixture_room","sent share text or wrong mode");
    check(document.activeElement===field&&field.selectionStart===0&&field.selectionEnd===field.value.length,"input not ready for the next paste");
    check(result().includes(labelState("CONNECTED"))&&!by("room-connect").disabled,"connection feedback missing");
    paste("https://kick.com/second");
    await wait(()=>result().includes("second"),"existing platform did not preview");
    check(calls.length===1&&!by("room-connect").disabled,"replaced existing room");
    paste("https://www.douyu.com/918884");
    statusData.configRevision="changed";
    await wait(()=>result().includes("918884"),"configuration change did not stop connect");
    check(calls.length===1,"stale config triggered paste connection");
    window.dispatchEvent(new PageTransitionEvent("pagehide"));
    check(!auto.checked&&hint.hidden,"page navigation retained paste consent");
    await request("/test-result",{method:"POST",body:JSON.stringify("ok")});
  }catch(e){
    await request("/test-result",{method:"POST",body:JSON.stringify(String(e.stack||e))});
  }
})();`, size)
			select {
			case raw := <-f.result:
				if string(raw) != `"ok"` {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal("paste-to-connect timed out")
			}
		})
	}
}
