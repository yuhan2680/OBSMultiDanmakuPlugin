package browserload_test

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

// Exercise a real fragment redirect in a fresh browser profile with no
// console cookie. Cancel at the provider boundary, so the production reader
// never contacts an external service.
func TestBrowserVKSignIn(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	s.Extra = map[string]string{"vklive": "chan"}
	if err := store.Update(&s, map[string]string{"vklive/account": "client"}, true); err != nil {
		t.Fatal(err)
	}
	launch := make(chan string, 1)
	f := startWithLaunch(t, `
(async()=>{
const send=msg=>fetch("/test-result",{method:"POST",body:JSON.stringify(msg)});
const check=(ok,msg)=>{if(!ok)throw Error(msg)};
const wait=async(fn,msg)=>{
  for(let i=0;i<900;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}
  throw Error(msg);
};
try{
 if(location.pathname==="/oauth/vklive"){
  const label=document.querySelector("#vk-result");
  await wait(()=>label&&/Return to the local console|請回到本機控制台|请回到本机控制台/.test(label.textContent),"callback was not accepted");
  check(!location.hash&&!location.search,"fragment left in the address bar");
  await send({callback:document.documentElement.outerHTML});
  return;
 }
 const panel=()=>document.querySelector("#extra-vklive .tc-control");
 const ctl=id=>panel().querySelector('[data-creator="'+id+'"]');
 await wait(()=>panel()&&!ctl("authorize").hidden,"missing VK controls on the default official mode");
 const withKey=panel().querySelector('input[name="vklive-ingest"]');
 check(withKey&&!withKey.checked&&!withKey.parentElement.hidden,"key was preselected");
 check(!document.querySelector('input[name="vklive-credential"]')&&document.querySelector('input[name="vklive-account"]')?.maxLength===128,"incorrect app form");
 check(panel().querySelector(".tc-redirect").textContent===location.origin+"/oauth/vklive","invalid callback");
 check(panel().scrollWidth<=panel().clientWidth+1,"clipped VK controls");
 check(ctl("fetch").hidden&&ctl("start").hidden,"premature key controls");
 const preview={...statusData,vklive:{room:"chan",revision:"view",ready:false,enabled:false,plain:false}};
 CreatorTools.update(preview);
 check(ctl("fetch").hidden&&!ctl("forget").hidden&&withKey.parentElement.hidden&&!document.querySelector(".tc-output"),"chat-only grant exposed ingest");
 CreatorTools.update({...preview,vklive:{...preview.vklive,canReadKey:true}});
 check(!ctl("fetch").hidden&&ctl("start").hidden&&document.querySelector(".tc-output"),"missing owner controls");
 CreatorTools.update(statusData);
 let question="";
 window.confirm=msg=>{question=msg;return false};
 ctl("authorize").click();
 await wait(()=>!ctl("authorize").disabled,"cancel busy");
 check(question&&!question.includes("推流码"),"wrong default consent");
 withKey.checked=true;
 window.confirm=msg=>{question=msg;return true};
 ctl("authorize").click();
 check(question.includes("推流码"),"no extra consent");
 await wait(()=>document.querySelector("#extra-vklive [data-state='ACTION_REQUIRED']")?.textContent.includes("VK Video Live 授权未完成"),"browser denial not delivered");
 check(ctl("start").hidden&&ctl("fetch").hidden&&!ctl("authorize").hidden,"denied grant was retained");
 await send("ok");
}catch(err){await send(String(err.stack||err))}
})();`, "390,844", store, func(link string) error { launch <- link; return nil })
	var state string
	select {
	case link := <-launch:
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" || u.Host != "auth.live.vkvideo.ru" || u.Path != "/app/oauth2/authorize" {
			t.Fatal("incorrect sign-in URL")
		}
		q := u.Query()
		if q.Get("response_type") != "token" || q.Get("client_id") != "client" || q.Get("scope") != "channel:credentials" || q.Get("state") == "" || q.Get("redirect_uri") != "http://"+f.host+"/oauth/vklive" {
			t.Fatal("wrong request for creator sign-in")
		}
		state = q.Get("state")
		dest := q.Get("redirect_uri") + "#state=" + url.QueryEscape(state) + "&error=access_denied"
		// Wait for the actual callback response before inspecting the page.
		// A headless DOM dump can exit before fetch or stall on Edge shutdown.
		openTestWindow(t, f.ctx, os.Getenv("MULTISTREAM_TEST_CHROME"), "390,844", dest)
	case raw := <-f.result:
		t.Fatal(string(raw))
	case <-f.ctx.Done():
		t.Fatal("no authorization attempt")
	}
	var console, callback bool
	for !console || !callback {
		select {
		case raw := <-f.result:
			if string(raw) == `"ok"` {
				console = true
				continue
			}
			var page struct{ Callback string }
			if err := json.Unmarshal(raw, &page); err != nil {
				t.Fatal(string(raw))
			}
			if !strings.Contains(page.Callback, `id="vk-result"`) || strings.Contains(page.Callback, state) || strings.Contains(page.Callback, "access_denied") {
				t.Fatal("missing result or reflected authorization fragment")
			}
			callback = true
		case <-f.ctx.Done():
			t.Fatalf("VK sign-in timed out (console=%t, callback=%t)", console, callback)
		}
	}
}
