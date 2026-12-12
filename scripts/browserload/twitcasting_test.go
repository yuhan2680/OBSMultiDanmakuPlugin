package browserload_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

// Drive the real browser button, intercept only the OS launch request, and
// deliver a denied callback to the actual local HTTP server. No provider
// requests or login are needed to test cancellation, CSRF and replay guards.
func TestBrowserTwitCastingConsentAndCallback(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	s.Extra = map[string]string{"twitcasting": "c:chan"}
	s.ExtraModes = map[string]string{"twitcasting": "official"}
	if err := store.Update(&s, map[string]string{"twitcasting/account": "fixture-app", "twitcasting/credential": "private-client-secret"}, true); err != nil {
		t.Fatal(err)
	}
	launched := make(chan string, 2)
	f := startWithLaunch(t, `
(async()=>{
const send=msg=>fetch("/test-result",{method:"POST",body:JSON.stringify(msg)});
const check=(ok,msg)=>{if(!ok)throw Error(msg)};
const wait=async(fn,msg)=>{
  for(let i=0;i<450;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}
  throw Error(msg);
};
try{
 const panel=()=>document.querySelector("#extra-twitcasting .tc-control");
 const ctl=id=>panel().querySelector('[data-twit="'+id+'"]');
 await wait(()=>panel()&&!ctl("authorize").hidden,"creator controls missing");
 check(panel().querySelector(".tc-redirect").textContent===location.origin+"/oauth/twitcasting","wrong redirect");
 check(!document.body.innerText.includes("private-client-secret"),"app secret exposed");
 check(ctl("fetch").hidden&&ctl("start").hidden&&ctl("forget").hidden,"premature controls");
 let asks=0;
 window.confirm=()=>{asks++;return false};
 ctl("authorize").click();
 await wait(()=>!ctl("authorize").disabled,"consent busy");
 check(asks===1&&(await http("/api/status")).chats.twitcasting?.state!=="AUTHORIZING","cancel ignored");
 window.confirm=()=>true;
 ctl("authorize").click();
 await wait(()=>document.querySelector("#extra-twitcasting [data-state='ACTION_REQUIRED']")?.textContent.includes("TwitCasting 未完成授权"),"denial missing");
 check(ctl("start").hidden&&ctl("fetch").hidden&&!ctl("authorize").hidden,"denied grant was retained");
 check(panel().scrollWidth<=panel().clientWidth+1,"creator controls clipped");
 const preview={...statusData,twitcasting:{ready:true,plain:true,enabled:false,revision:"fixture-only"}};
 TwitCasting.update(preview);
 check(!ctl("start").hidden && !!document.querySelector(".tc-output [data-twit='start']"),"authorized output not available");
 let prompt="";
 window.confirm=msg=>{prompt=msg;return false};
 ctl("start").click();
 check(prompt.includes("明文 RTMP")&&prompt.includes("立即开播"),"missing publish warning");
 TwitCasting.update(statusData);
 check(!document.querySelector(".tc-output"),"stale destination");
 await send("ok");
}catch(err){await send(String(err.stack||err))}
})();`, "390,844", store, func(link string) error { launched <- link; return nil })
	select {
	case link := <-launched:
		u, err := url.Parse(link)
		if err != nil || u.Host != "apiv2.twitcasting.tv" || u.Query().Get("client_id") != "fixture-app" || u.Query().Get("state") == "" || strings.Contains(link, "private-client-secret") {
			t.Fatal("invalid launch")
		}
		client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil}}
		defer client.CloseIdleConnections()
		check := func(query string, want int) {
			t.Helper()
			r, err := client.Get("http://" + f.host + "/oauth/twitcasting?" + query)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			body, err := io.ReadAll(r.Body)
			if err != nil || r.StatusCode != want || strings.Contains(string(body), u.Query().Get("state")) || strings.Contains(string(body), "private") {
				t.Fatal("callback validation", r.StatusCode)
			}
		}
		state := "state=" + url.QueryEscape(u.Query().Get("state"))
		check("state=incorrect&code=private-code", 400)
		check(state+"&state=other&code=private-code", 400)
		check(state+"&error=access_denied&code=private-code", 400)
		check(state+"&error=access_denied", 200)
		check(state+"&error=access_denied", 400)
	case raw := <-f.result:
		t.Fatal("browser ended before authorization", string(raw))
	case <-f.ctx.Done():
		t.Fatal("authorization did not launch")
	}
	select {
	case raw := <-f.result:
		if string(raw) != `"ok"` {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("consent test timed out")
	}
}
