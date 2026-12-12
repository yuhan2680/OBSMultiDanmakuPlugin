package browserload_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Exercise clipboard → console → app → two real loopback sockets → SSE
// without an OBS account, public network, cookies, or a user identifier.
func TestBrowserOBS17Chat(t *testing.T) {
	var requests atomic.Int32
	ping := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.RequestURI != "/ping" {
			t.Error("unexpected request")
			return
		}
		_, _ = w.Write([]byte("PONG"))
	}))
	defer ping.Close()
	closed := make(chan struct{}, 1)
	dock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"localhost:*"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		if _, data, err := ws.Read(ctx); err != nil || !strings.Contains(string(data), "register_chatdock") {
			t.Error("no chat registration")
			return
		}
		for _, msg := range []string{
			`{"type":"youtube_chat_message","payload":{"type":3,"commentMsg":{"content":"WRONG CHANNEL"}}}`,
			`{"type":"ably_chat_message","payload":{"type":3,"commentMsg":{"displayUser":{"displayName":"Sample"},"content":"Fixture comment"}}}`,
			`{"type":"ably_chat_message","payload":{"type":13,"giftMsg":{"displayUser":{"displayName":"hidden-name"},"anonymous":true,"giftID":"g123","giftPoint":"420"}}}`,
		} {
			if err := ws.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
				t.Error(err)
				return
			}
		}
		_, _, _ = ws.Read(ctx)
		select {
		case closed <- struct{}{}:
		default:
		}
	}))
	defer dock.Close()
	applyPorts := strings.NewReplacer("HTTPPORT", strconv.Itoa(ping.Listener.Addr().(*net.TCPAddr).Port), "WSPORT", strconv.Itoa(dock.Listener.Addr().(*net.TCPAddr).Port))
	script := applyPorts.Replace(`(async()=>{
  const q=s=>document.querySelector(s);
  const wait=async check=>{for(let i=0;i<240;i++){if(check())return;await new Promise(r=>setTimeout(r,25));}throw Error(String(check)+" "+JSON.stringify({state:statusData?.chats?.live17?.state,feedback:q(".dock17 small")?.textContent,notice:q("#notice")?.textContent,messages:q("#extra-live17 .extra-msgs")?.childElementCount}))};
  const assert=(v,msg)=>{if(!v)throw Error(msg)};
  const original=window.fetch.bind(window);
  const report=result=>original("/test-result",{method:"POST",body:JSON.stringify(result)});
  try{
    await wait(()=>q("#ui-connection.online"));
    const posted=[];
    let leak=false;
    // Reproduce a new status arriving before the matching configuration.
    const previous=JSON.stringify(cfg);
    let delayed=true;
    window.fetch=async(path,opts)=>{
      if (path==="/api/config" && delayed) return new Response(previous,{headers:{"Content-Type":"application/json"}});
      if(typeof opts?.body==="string" && (opts.body.includes("private-fixture") || opts.body.includes("ws://127.")))leak=true;
      if(path==="/api/rooms/obs17"){
        assert(!!opts.headers["X-Config-Revision"]&&!!opts.headers["X-CSRF-Token"],"missing revision or CSRF");
        posted.push(JSON.parse(opts.body));
      }
      return original(path,opts);
    };
    const field=q("#room-link");
    field.value="https://17.live/ja/live/2025";
    field.dispatchEvent(new Event("input"));
    await wait(()=>q('#room-protocol-mode [value="obs17"]'));
    const mode=q("#room-protocol-mode");
    assert(mode.value==="browser","unexpected default");
    mode.value="obs17";mode.dispatchEvent(new Event("change"));
    q("#room-connect").click();
    const card=()=>q("#extra-live17"),dock=()=>card()?.querySelector(".dock17"),activate=()=>card().querySelector(".extra-head button");
    await wait(()=>dock() && !dock().hidden && !activate().disabled);
    assert(statusData.configRevision!==cfg.revision,"expected a delayed form snapshot");
    const picker=dock().querySelector("input");
    const paste=value=>{
      const clip=new DataTransfer();clip.setData("text/plain",value);
      const event=new ClipboardEvent("paste",{clipboardData:clip,bubbles:true,cancelable:true});
      picker.dispatchEvent(event);
      assert(event.defaultPrevented && !picker.value,"local Chat URL retained");
    };
    const url="http://localhost:HTTPPORT/zh-TW.html?roomID=2025&userID=private-fixture&ws=ws://127.0.0.1:WSPORT";
    for(const bad of [url.replace("2025","999"),url.replace("localhost","example.invalid"),url.replace("127.0.0.1","127.0.0.2"),url+"&roomID=2025",url+"&token=private-fixture",url+"#x",url.replace(":WSPORT",":80"),url.replace("ws://","wss://"),url.replace("localhost","other@localhost")]){
      paste(bad);
      assert(picker.getAttribute("aria-invalid")==="true","accepted wrong room or endpoint");
    }
    let prompts=0,accept=false;
    window.confirm=msg=>{prompts++;return msg.includes("2025")&&accept};
    paste(url);
    activate().click();
    await wait(()=>prompts===1&&!activate().disabled);
    assert(posted.length===0 && !leak,"sent login detail or connected after cancellation");
    accept=true;
    paste("Chat URL: "+url);
    delayed=false;
    picker.dispatchEvent(new KeyboardEvent("keydown",{key:"Enter",bubbles:true}));
    await wait(()=>card()?.querySelector(".extra-msgs")?.textContent.includes("420 giftPoint"));
    await wait(()=>dock().hidden&&statusData.chats.live17.state==="CONNECTED"&&!activate().disabled);
    const shown=card().innerText;
    assert(shown.includes("Fixture comment")&&shown.includes("g123")&&shown.includes("17LIVE OBS")&&!shown.includes("hidden-name")&&!shown.includes("WRONG CHANNEL"),"wrong events or attribution");
    assert(!leak&&posted.length===1&&posted[0].room==="2025"&&Object.keys(posted[0]).length===2,"unexpected request");
    assert(!JSON.stringify(localStorage).includes("private-fixture")&&!document.body.innerText.includes("private-fixture"),"persisted user ID");
    assert(document.documentElement.scrollWidth<=innerWidth+1,"dock layout overflows");
    activate().click();
    await wait(()=>!dock().hidden && !activate().disabled);
    activate().click();
    await wait(()=>picker.getAttribute("aria-invalid")==="true");
    assert(posted.length===1&&prompts===2,"reused old ports");
    paste(url);
    const before=cfg.revision;
    // A real settings edit after paste invalidates the pending decision.
    await http("/api/rooms/connect","POST",{link:"https://live.douyin.com/123"});
    await refresh();
    assert(cfg.revision!==before && statusData.configRevision===cfg.revision,"revision did not change");
    activate().click();
    await wait(()=>dock().querySelector("small").textContent.includes("设置已更改"));
    assert(posted.length===1,"older confirmation used for changed settings");
    await report("ok");
  }catch(e){await report(String(e.stack||e))}
})()`)
	f := startBrowserAtSize(t, script, "390,844")
	select {
	case raw := <-f.result:
		var msg string
		if json.Unmarshal(raw, &msg) != nil || msg != "ok" {
			t.Fatalf("local requests=%d %s", requests.Load(), raw)
		}
	case <-f.ctx.Done():
		t.Fatal("local chat timed out")
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("chat was not disconnected")
	}
	if requests.Load() != 1 {
		t.Fatal("unexpected local service requests")
	}
}
