package browserload_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

func TestPlatformPicker(t *testing.T) {
	var ids []string
	for _, site := range rooms.Sites {
		ids = append(ids, site.ID)
	}
	slices.Sort(ids)
	expected, _ := json.Marshal(strings.Join(ids, ","))
	for _, viewport := range []string{"1280,840", "390,780"} {
		t.Run(viewport, func(t *testing.T) {
			f := startBrowserAtSize(t, `
(async () => {
  const expected=`+string(expected)+`;
  const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
  const id=key=>document.getElementById(key);
  const check=(ok,reason)=>{if(!ok) throw Error(reason)};
  const wait=async(test,msg)=>{for(let i=0;i<250;i++){if(test())return;await pause(20)}throw Error(msg)};
  const report=s=>fetch("/test-result",{method:"POST",body:JSON.stringify(s)});
  try {
    await wait(()=>id("more-platforms")&&id("ui-connection").classList.contains("online"),"console not ready");
    const open=()=>{
      if(innerWidth<921)id("nav-open").click();
      id("more-platforms").click();
    };
    open();
    const dialog=document.querySelector("dialog.extra-picker");
    const get=selector=>dialog.querySelector(selector);
    const sites=()=>Array.from(dialog.querySelectorAll("[data-site]:not([hidden])")).map(b=>b.dataset.site).sort().join(",");
    const filter=id=>get('[data-filter="'+id+'"]').click();
    const search=get(".site-search");
    const find=s=>{search.value=s;search.dispatchEvent(new Event("input",{bubbles:true}));};
    const enter=(isComposing=false)=>search.dispatchEvent(new KeyboardEvent("keydown",{key:"Enter",isComposing}));
    check(dialog.open&&document.activeElement===search,"search focus");
    check(dialog.scrollWidth<=dialog.clientWidth+1&&get(".site-options").scrollWidth<=get(".site-options").clientWidth+1,"picker overflows horizontally");
    check(sites()===expected,"incomplete catalog");
    filter("ingest");
    check(sites()==="chzzk,cime,kick,twitcasting,vklive","misleading stream key filter");
    filter("official");
    check(sites()==="altstream,chzzk,cime,douyin,huya,kick,kuaishou,owncast,picarto,rumble,soop,twitcasting,vklive","official filter");
    filter("desktop");
    check(sites()==="live17,niconico,tiktok","desktop integration filter");
    filter("web");
    check(sites()==="acfun,altstream,chzzk,cime,douyu,huya,kick,kuaishou,live17,niconico,owncast,picarto,rumble,showroom,soop,twitcasting,vklive","direct filter");
    find("show");
    check(sites()==="showroom","site + capability filter");
    filter("all");
    check(sites()==="showlive,showroom","two SHOW services must remain separate");
    enter();
    check(dialog.open,"ambiguous search selected a room");
    find("no-matching-platform");
    check(!get(".site-empty").hidden&&sites()==="","missing empty state");
    find("17.live");
    check(sites()==="live17","domain search");
    find("PMI");
    check(sites()==="picarto","bot API alias");
    find("VK Play Live");
    check(sites()==="vklive","VK Play Live alias");
    find("Ａ站");
    check(sites()==="acfun","width-normalized alias");
    find("ニコ生");
    check(sites()==="niconico","NicoNico Japanese alias");
    enter(true);
    check(dialog.open,"IME confirmation triggered button");
    enter();
    const field=id("room-link");
    check(!dialog.open && field.value.slice(field.selectionStart, field.selectionEnd)==="lv123456789","keyboard room selection");
    await wait(()=>id("room-protocol-mode")?.value==="web","did not preserve default mode");
    check(!id("extra-niconico"),"preview silently connected");
    open();
    check(search.value===""&&sites()===expected&&get('[data-filter="all"]').getAttribute("aria-pressed")==="true","old search persisted");
    await report("ok");
  } catch(e){await report(String(e.stack||e));}
})();`, viewport)
			select {
			case raw := <-f.result:
				var message string
				if json.Unmarshal(raw, &message) != nil || message != "ok" {
					t.Fatal(string(raw))
				}
			case <-f.ctx.Done():
				t.Fatal("platform picker timed out")
			}
		})
	}
}
