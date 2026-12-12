package browserload_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

type kickProvider struct{ t *testing.T }

func (p kickProvider) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	switch r.URL.String() {
	case "https://id.kick.com/oauth/token":
		if err := r.ParseForm(); err != nil || r.Method != "POST" || r.PostForm.Get("code") != "private-code" || r.PostForm.Get("client_secret") != "private-secret" || r.PostForm.Get("code_verifier") == "" {
			p.t.Error("bad exchange")
		}
		body = `{"access_token":"private-access","refresh_token":"private-refresh","token_type":"Bearer","expires_in":3600,"scope":"channel:read streamkey:read"}`
	case "https://api.kick.com/public/v1/channels":
		if r.Header.Get("Authorization") != "Bearer private-access" {
			p.t.Error("missing creator token")
		}
		body = `{"data":[{"broadcaster_user_id":36,"slug":"demo","stream":{"url":"rtmps://private-ingest.global-contribute.live-video.net:443/app/","key":"private-stream-key"}}]}`
	default:
		p.t.Error("unexpected provider request")
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// A real loopback callback with a local mock for the provider's two HTTPS
// responses. No OBS input, live publisher or public chat is started.
func TestBrowserKickCreator(t *testing.T) {
	for _, size := range []string{"390,844", "1366,900"} {
		t.Run(size, func(t *testing.T) {
			store, err := config.Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			s := store.Settings()
			s.Extra = map[string]string{"kick": "demo"}
			s.ExtraModes = map[string]string{"kick": "browser"}
			if err := store.Update(&s, nil, true); err != nil {
				t.Fatal(err)
			}
			old := oauth.HTTP
			oauth.HTTP = &http.Client{Transport: kickProvider{t}, CheckRedirect: old.CheckRedirect}
			t.Cleanup(func() { oauth.HTTP = old })
			launched := make(chan string, 2)
			f := startWithLaunch(t, `
(async()=>{
 const report=value=>fetch("/test-result",{method:"POST",body:JSON.stringify(value)});
 const wait=async(fn,msg)=>{for(let i=0;i<280;i++){if(fn())return;await new Promise(r=>setTimeout(r,25))}throw Error(msg)};
 const check=(ok,msg)=>{if(!ok)throw Error(msg)};
 try{
  const panel=()=>document.querySelector("#extra-kick .kick-creator");
  const control=(action,root=panel())=>root?.querySelector('[data-kick="'+action+'"]');
  const dest=()=>document.querySelector(".tc-output[data-kick-room=demo]");
  await wait(()=>document.querySelector("#ui-connection.online")&&panel(),"load");
  document.querySelector("#extra-kick").scrollIntoView();
  check(!panel().open&&!dest(),"unexpected output or expanded form");
  check(!control("authorize").hidden&&control("start").hidden&&control("forget").hidden,"uninitialized Kick controls");
  panel().querySelector("summary").click();
  const [id,secret]=panel().querySelectorAll("input");
  check(secret.type==="password"&&secret.autocomplete==="off","secret field");
  check(panel().querySelector("code").textContent==="http://localhost:"+location.port+"/oauth/kick","redirect");
  check(panel().scrollWidth<=panel().clientWidth+1,"horizontal overflow");
  id.value="test-client";
  secret.value="private-secret";
  control("authorize").click();
  check(secret.value==="","secret held in input");
  await wait(()=>!control("start").hidden&&dest()&&statusData.kickOutput?.ready,"missing fetched key");
  check(!statusData.kickOutput.enabled&&statusData.chats.kick?.state!=="CONNECTED","implicit startup");
  const exported=await http("/api/profiles/export");
  const state=JSON.stringify([exported,statusData,cfg,localStorage,sessionStorage])+document.documentElement.innerHTML;
  for(const forbidden of ["private-secret","private-ingest","private-stream-key","private-refresh","private-access","private-code"]){
   check(!state.includes(forbidden),"private data visible");
  }
  let asked=0;
  window.confirm=()=>{asked++;return false};
  control("start").click();
  await wait(()=>!control("start").disabled,"canceled start");
  check(asked===1&&!(await http("/api/status")).kickOutput.enabled,"cancellation ignored");
  window.confirm=()=>true;
  control("start").click();
  await wait(()=>statusData.kickOutput.enabled&&!control("stop",dest()).hidden,"not enabled");
  check(!statusData.armed&&!statusData.kickOutput.error,"listener started");
  control("stop",dest()).click();
  await wait(()=>!statusData.kickOutput.enabled&&!control("start").hidden,"not stopped");
  control("forget").click();
  await wait(()=>!dest()&&!statusData.kickOutput.ready,"target survived removal");
  check(!control("authorize").hidden&&secret.value===""&&statusData.extraRooms.kick==="demo","room removed");
  await report("ok");
 }catch(e){await report("failed "+e.message)}
})();`, size, store, func(link string) error { launched <- link; return nil })
			select {
			case link := <-launched:
				u, err := url.Parse(link)
				alias := "localhost:" + strings.Split(f.host, ":")[1]
				if err != nil || u.Host != "id.kick.com" || u.Query().Get("client_id") != "test-client" || u.Query().Get("redirect_uri") != "http://"+alias+"/oauth/kick" || strings.Contains(link, "private-") {
					t.Fatal("invalid launch")
				}
				client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}
				defer client.CloseIdleConnections()
				get := func(path string, want int) {
					t.Helper()
					req, err := http.NewRequestWithContext(f.ctx, "GET", "http://"+f.host+path, nil)
					if err != nil {
						t.Fatal(err)
					}
					req.Host = alias
					resp, err := client.Do(req)
					if err != nil {
						t.Fatal("callback transport")
					}
					defer resp.Body.Close()
					b, err := io.ReadAll(resp.Body)
					if err != nil || resp.StatusCode != want || strings.Contains(string(b), "private-") {
						t.Fatal("bad callback", resp.StatusCode)
					}
				}
				cb := "/oauth/kick?state=" + url.QueryEscape(u.Query().Get("state"))
				get("/api/status", 403)
				get("/oauth/kick?state=incorrect&code=private-code", 400)
				get(cb+"&error=denied&error=bad", 400)
				get(cb+"&error=&code=private-code", 400)
				get(cb+"&code=private-code&n=%xx", 400)
				get(cb+"&code=private-code", 200)
				get(cb+"&code=private-code", 400)
			case raw := <-f.result:
				t.Fatal("before login", string(raw))
			case <-f.ctx.Done():
				t.Fatal("no login")
			}
			select {
			case raw := <-f.result:
				if string(raw) != `"ok"` {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal("no response")
			}
		})
	}
}
