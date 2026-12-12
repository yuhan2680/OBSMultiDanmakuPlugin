package browserload_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

// Drive the real browser button, intercept only the OS launch request, and
// deliver a denied callback to the actual local HTTP server. No provider
// requests or login are needed to test cancellation, CSRF and replay guards.
func TestBrowserTwitCastingConsentAndCallback(t *testing.T) {
	testBrowserCreator(t, "twitcasting", "c:chan", "390,844", "TwitCasting 未完成授权")
}

func TestBrowserChzzkConsentAndCallback(t *testing.T) {
	for _, size := range []string{"390,844", "1366,900"} {
		t.Run(size, func(t *testing.T) {
			testBrowserCreator(t, "chzzk", "0123456789abcdef0123456789abcdef", size, "CHZZK 未授权所需权限")
		})
	}
}

func TestBrowserCiMeConsentAndCallback(t *testing.T) {
	for _, size := range []string{"1366,900", "390,844"} {
		t.Run(size, func(t *testing.T) {
			testBrowserCreator(t, "cime", "fixture-chan", size, "CiMe 授权未完成")
		})
	}
}

func testBrowserCreator(t *testing.T, id, room, size, denied string) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	s.Extra = map[string]string{id: room}
	s.ExtraModes = map[string]string{id: "official"}
	if err := store.Update(&s, map[string]string{id + "/account": "fixture-app", id + "/credential": "private-client-secret"}, true); err != nil {
		t.Fatal(err)
	}
	launched := make(chan string, 2)
	server := ""
	if id == "chzzk" {
		server = media.ChzzkServer
	} else if id == "cime" {
		server = "rtmp://ingest.ci.me"
	}
	f := startWithLaunch(t, fmt.Sprintf(`
(async()=>{
const id=%q,room=%q,denied=%q,server=%q;
const send=msg=>fetch("/test-result",{method:"POST",body:JSON.stringify(msg)});
const check=(ok,msg)=>{if(!ok)throw Error(msg)};
const wait=async(fn,msg)=>{
  for(let i=0;i<450;i++){if(fn())return;await new Promise(r=>setTimeout(r,20))}
  throw Error(msg);
};
try{
 const panel=()=>document.querySelector("#extra-"+id+" .tc-control");
 const ctl=id=>panel().querySelector('[data-creator="'+id+'"]');
 await wait(()=>panel()&&!ctl("authorize").hidden,"creator controls missing");
 check(panel().querySelector(".tc-redirect").textContent===(id==="chzzk"?"http://localhost:"+location.port:location.origin)+"/oauth/"+id,"wrong redirect");
 check(!document.body.innerText.includes("private-client-secret"),"app secret exposed");
 check(ctl("fetch").hidden&&ctl("start").hidden&&ctl("forget").hidden,"premature controls");
 if(id==="cime")check(ctl("revoke").hidden&&panel().querySelector(".ci-server").hidden,"CiMe exposed server or revoke before grant");
 const late=CreatorTools.panel(id,room);
 check([...late.querySelectorAll("[data-creator]")].every(b=>b.hidden),"controls shown before state");
 document.body.append(late);
 ExtraRooms.update(statusData);
 check(!late.querySelector("[data-creator=authorize]").hidden&&late.querySelector("[data-creator=start]").hidden,"late room metadata did not initialize actions");
 late.remove();
 let asks=0;
 window.confirm=()=>{asks++;return false};
 ctl("authorize").click();
 await wait(()=>!ctl("authorize").disabled,"consent busy");
 check(asks===1&&(await http("/api/status")).chats[id]?.state!=="AUTHORIZING","cancel ignored");
 window.confirm=()=>true;
 ctl("authorize").click();
 await wait(()=>document.querySelector("#extra-"+id+" [data-state='ACTION_REQUIRED']")?.textContent.includes(denied),"denial missing");
 check(ctl("start").hidden&&ctl("fetch").hidden&&!ctl("authorize").hidden,"denied grant was retained");
 check(panel().scrollWidth<=panel().clientWidth+1,"creator controls clipped");
 const preview={...statusData,[id]:{room,publicServer:server,ready:true,plain:true,enabled:false,revision:"fixture-only"}};
 CreatorTools.update(preview);
 check(!ctl("start").hidden && !!document.querySelector(".tc-output [data-creator='start']"),"authorized output not available");
 let prompt="";
 window.confirm=msg=>{prompt=msg;return false};
 if(id==="cime"){
  const serverInput=panel().querySelector(".ci-server input");
  check(!serverInput.closest("label").hidden&&serverInput.value===""&&serverInput.autocomplete==="off"&&!ctl("revoke").hidden,"server input missing");
  check(panel().scrollWidth<=panel().clientWidth+1,"server field clipped");
  serverInput.value="rtmps://ingest.ci.me/live";
  ctl("revoke").click();
  check(prompt.includes("撤销")&&prompt.includes("CiMe"),"missing separate revoke consent");
  prompt="";
 }
 ctl("start").click();
 check(prompt.includes("明文 RTMP")&&prompt.includes("立即开播")&&prompt.includes(room)&&prompt.includes(server),"missing publish warning");
 CreatorTools.update({...preview,[id]:{...preview[id],room:"other-channel"}});
 check(ctl("start").hidden&&!document.querySelector(".tc-output"),"other channel reused the grant");
 if(id==="cime")check(panel().querySelector(".ci-server input").value===""&&ctl("revoke").hidden,"stale CiMe controls");
 CreatorTools.update(statusData);
 check(!document.querySelector(".tc-output"),"stale destination");
 await send("ok");
}catch(err){await send(String(err.stack||err))}
})();`, id, room, denied, server), size, store, func(link string) error { launched <- link; return nil })
	select {
	case link := <-launched:
		u, err := url.Parse(link)
		host, appID, callbackHost := "apiv2.twitcasting.tv", "client_id", f.host
		if id == "cime" {
			host, appID = "ci.me", "clientId"
			if err != nil || u.Path != "/auth/openapi/account-interlock" || u.Query().Get("redirectUri") != "http://"+callbackHost+"/oauth/cime" {
				t.Fatal("incorrect CiMe authorization URL")
			}
		}
		if id == "chzzk" {
			host, appID, callbackHost = "chzzk.naver.com", "clientId", "localhost:"+strings.Split(f.host, ":")[1]
			if err != nil || u.Path != "/account-interlock" || u.Query().Get("redirectUri") != "http://"+callbackHost+"/oauth/chzzk" {
				t.Fatal("incorrect CHZZK authorization URL")
			}
		}
		if err != nil || u.Scheme != "https" || u.Host != host || u.Query().Get(appID) != "fixture-app" || u.Query().Get("state") == "" || strings.Contains(link, "private-client-secret") {
			t.Fatal("invalid launch")
		}
		client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil}}
		defer client.CloseIdleConnections()
		check := func(query string, want int) {
			t.Helper()
			req, err := http.NewRequestWithContext(f.ctx, "GET", "http://"+f.host+"/oauth/"+id+"?"+query, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = callbackHost
			r, err := client.Do(req)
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
