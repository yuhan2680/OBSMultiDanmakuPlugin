package browserload_test

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
		ctx, cancel := context.WithTimeout(f.ctx, 15*time.Second)
		defer cancel()
		profile := t.TempDir()
		defer func() {
			if err := retireProfile(profile, time.Sleep); err != nil {
				t.Error(err)
			}
		}()
		chrome := os.Getenv("MULTISTREAM_TEST_CHROME")
		args := []string{"--headless", "--disable-gpu", "--disable-background-networking", "--no-first-run", "--disable-component-update", "--user-data-dir=" + profile, "--dump-dom", "--virtual-time-budget=3000"}
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(chrome), "msedge.exe") {
			args = append(args, "--edge-skip-compat-layer-relaunch")
		}
		dest := q.Get("redirect_uri") + "#state=" + url.QueryEscape(q.Get("state")) + "&error=access_denied"
		out, err := exec.CommandContext(ctx, chrome, append(args, dest)...).Output()
		if err != nil || !strings.Contains(string(out), `id="vk-result"`) || strings.Contains(string(out), q.Get("state")) || strings.Contains(string(out), "access_denied") {
			t.Fatal("callback failed or reflected its fragment", err)
		}
	case raw := <-f.result:
		t.Fatal(string(raw))
	case <-f.ctx.Done():
		t.Fatal("no authorization attempt")
	}
	select {
	case raw := <-f.result:
		if string(raw) != `"ok"` {
			t.Fatal(string(raw))
		}
	case <-f.ctx.Done():
		t.Fatal("VK sign-in timed out")
	}
}
