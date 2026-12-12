package browserload_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestBrowserNAirPairing(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=value=>fetch("/test-result",{method:"POST",body:JSON.stringify(value)});
 const wait=async fn=>{for(let i=0;i<200;i++){if(fn())return;await new Promise(r=>setTimeout(r,25));}throw Error(String(fn))};
 try{
  await wait(()=>document.querySelector("#ui-connection.online"));
  const copied=[];
  Object.defineProperty(navigator,"clipboard",{value:{writeText:async v=>copied.push(v)}});
  const field=document.querySelector("#room-link");
  field.value="https://live.nicovideo.jp/watch/lv123456";
  field.dispatchEvent(new Event("input"));
  await wait(()=>document.querySelector('#room-protocol-mode [value="nair"]'));
  const source=document.querySelector("#room-protocol-mode");
  source.value="nair";source.dispatchEvent(new Event("change"));
  document.querySelector("#room-connect").click();
  const guide=()=>document.querySelector("#extra-niconico .local-guide");
  await wait(()=>guide()&&!guide().hidden&&guide().querySelectorAll("button").length===2);
  if(copied.length)throw Error("clipboard changed before user action");
  const buttons=guide().querySelectorAll("button");
  buttons[0].click(); await wait(()=>copied.length===1);
  buttons[1].click(); await wait(()=>copied.length===2);
  const data=JSON.parse(copied[1]);
  if(!copied[0].includes("{comment}")||data.room!=="lv123456"||data.session.length!==43||document.body.textContent.includes(data.session)||JSON.stringify(statusData).includes(data.session))throw Error("unsafe template");
  await report("ready");
  const msg=()=>document.querySelector("#extra-niconico .extra-message");
  await wait(()=>msg()&&msg().textContent.includes("nair-message"));
  if(!msg().textContent.includes("N Air")||!msg().textContent.includes("Premium"))throw Error("missing attribution");
  document.querySelector("#extra-niconico .extra-head button").click();
  await wait(()=>guide().hidden);
  await report("ok");
 }catch(e){await report(String(e.stack||e))}
})()`)
	wait := func(value string) {
		t.Helper()
		select {
		case b := <-f.result:
			var got string
			if json.Unmarshal(b, &got) != nil || got != value {
				t.Fatalf("browser: %s", b)
			}
		case <-f.ctx.Done():
			t.Fatal("N Air browser timeout")
		}
	}
	wait("ready")
	pair, err := f.app.LocalPair("default", "niconico", "lv123456", "nair")
	if err != nil {
		t.Fatal(err)
	}
	url := strings.Split(pair.URL, "?")[0] + "?id=example&type=normal&owner=false&premium=true&anonymous=false&name=Test&text=nair-message"
	req, err := http.NewRequestWithContext(f.ctx, "POST", url, bytes.NewBufferString(pair.Body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 204 {
		t.Fatal(res.StatusCode)
	}
	wait("ok")
	if _, err = f.app.LocalPair("default", "niconico", "lv123456", "nair"); err == nil {
		t.Fatal("stale active pairing")
	}
}
