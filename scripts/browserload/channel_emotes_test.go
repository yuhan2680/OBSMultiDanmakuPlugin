package browserload_test

import (
	"encoding/json"
	"testing"
)

func TestBrowserChannelEmotes(t *testing.T) {
	for _, size := range []string{"1280,840", "390,780"} {
		t.Run(size, func(t *testing.T) {
			f := startBrowserAtSize(t, `
(async()=>{
 const send=window.fetch.bind(window),report=x=>send("/test-result",{method:"POST",body:JSON.stringify(x)});
 const wait=async f=>{for(let i=0;i<150;i++){if(f())return;await new Promise(r=>setTimeout(r,20))}throw Error("timeout: "+f)};
 const check=(ok,msg)=>{if(!ok)throw Error(msg)};
 const by=id=>document.getElementById(id);
 const change=(el,v)=>{el.value=v;el.dispatchEvent(new Event("change"))};
 try{
  await wait(()=>document.querySelector("#ui-connection.online")&&EmotePacks.session);
  const language=by("console-language"), lang=language.value;
  by("cv-settings-open").click();
  await wait(()=>by("emote-provider"));
  const source=by("emote-provider"),scope=by("emote-scope"),platform=by("emote-platform"),input=by("emote-reference"),load=by("emote-sync");
  const box=source.closest("fieldset")||source.parentElement.parentElement;
  let requests=[],question="",allow=false;
  window.confirm=q=>{question=q;return allow};
  window.fetch=(url,options)=>{
    if(url==="/api/emotes/sync"){
      requests.push([JSON.parse(options.body),new Headers(options.headers).get("X-Emote-Session")]);
      return Promise.resolve(new Response(JSON.stringify({items:[],skipped:0}),{headers:{"Content-Type":"application/json"}}));
    }
    return send(url,options)
  };
  // A live SSE status can replace either map with null during any await.
  // Model a complete room snapshot at each click. Exercise that boundary
  // deterministically even when the host sends no update between clicks.
  const room=(id,reference,mode="web")=>{
    statusData={...statusData,extraRooms:{[id]:reference},extraModes:{[id]:mode}};
  };
  const sync=async()=>{
    load.click();
    await wait(()=>!load.disabled);
    statusData={...statusData,extraRooms:null,extraModes:null};
  };
  const label={"zh-CN":"加载指定表情","zh-TW":"載入指定表情","en":"Load selected emotes"}[lang];
  check(scope.value==="global"&&!input.offsetWidth,"default changed");
  change(scope,"channel");
  check(load.textContent===label&&platform.value==="twitch"&&!input.offsetWidth,"native scope or language");
  await sync();
  check(!requests.length&&question.includes("Twitch"),"ignored cancel");
  allow=true;await sync();
  let [native,session]=requests[0];
  check(native.channel&&!native.shareReference&&!native.reference&&native.provider==="twitch"&&session===EmotePacks.session,"native authorization shape");
  change(source,"7tv");change(platform,"kick");
  check(input.offsetWidth&&input.placeholder.includes("7tv.app"),"missing set input");
  const link="https://7tv.app/emote-sets/0123456789abcdef01234567";
  input.value=link+"?private";
  question="";await sync();
  check(requests.length===1&&!question,"query accepted");
  input.value=link;
  allow=false;await sync();
  check(requests.length===1&&question.includes("7TV")&&question.includes(link)&&question.includes("Kick"),"missing scope consent");
  allow=true;await sync();
  const data=requests[1][0];
  check(data.reference===link&&data.platform==="kick"&&data.shareReference&&data.channel&&input.value==="","wrong public request");
  change(source,"ffz");change(platform,"youtube");
  check(input.placeholder.startsWith("UC")&&!input.value,"FFZ YouTube channel option");
  input.value="UCabcdefghij0123456789ab";
  change(source,"bttv");
  check(!input.value,"inherited public reference");
  check(box.scrollWidth<=box.clientWidth+2,"emote panel overflow");
  change(scope,"global");
  check(!input.offsetWidth,"reference visible in global mode");
  await sync();
  check(requests.length===3&&!requests[2][0].shareReference&&!requests[2][0].channel&&!requests[2][0].reference,"global request sent channel");
  change(source,"altstream");
  check(scope.value==="channel"&&scope.disabled&&platform.value==="altstream"&&platform.disabled&&input.placeholder.includes("altstream.online"),"unsupported global or cross-platform catalogue");
  input.value="Artist";await sync();
  check(requests.length===4&&requests[3][0].reference==="Artist"&&requests[3][0].shareReference&&requests[3][0].channel&&scope.disabled,"missing channel consent");
  change(source,"owncast");
  check(scope.disabled&&platform.disabled&&input.readOnly&&platform.value==="owncast","owncast must follow selected site");
  question="";await sync();
  check(!question&&requests.length===4,"missing room sent a request");
  room("owncast","stream.example.org");
  change(source,"owncast");
  await sync();
  check(requests.length===5&&question.includes("stream.example.org")&&requests[4][0].reference==="stream.example.org"&&input.value==="stream.example.org","owncast domain not confirmed");
  change(source,"kick");
  question="";await sync();
  check(!question&&requests.length===5&&scope.disabled&&platform.disabled&&input.readOnly&&platform.value==="kick","unconfirmed Kick channel");
  room("kick","fixture");
  change(source,"kick");
  allow=false;await sync();
  check(question.includes("fixture")&&question.includes("24")&&requests.length===5,"no image confirmation");
  room("kick","fixture");
  allow=true;await sync();
  check(requests.length===6&&requests[5][0].provider==="kick"&&requests[5][0].channel&&requests[5][0].reference==="fixture"&&requests[5][0].shareReference&&input.value==="fixture","wrong Kick selection");
  change(source,"bilibili");
  question="";await sync();
  check(!question&&requests.length===6&&scope.disabled&&platform.disabled&&input.readOnly&&platform.value==="bilibili","missing Bilibili room");
  const bl=(roomID,protocol,id)=>({platform:"bilibili",kind:"text",roomID,protocol,icons:id?[{id}]:undefined,text:"你好[笑]!",receivedAt:new Date().toISOString()});
  ChatViews.snapshot([bl("77123","web","bi1"),bl("77123","web","")]);
  allow=false;await sync();
  check(question.includes("77123")&&question.includes("24")&&requests.length===6,"no Bilibili confirmation");
  ChatViews.snapshot([bl("77123","web","bi1"),bl("712","web","")]);
  question="";allow=true;await sync();
  check(!question&&requests.length===6,"changed room used another room's emotes");
  ChatViews.snapshot([bl("314","official","bi2")]);
  await sync();
  check(requests.length===7&&requests[6][0].provider==="bilibili"&&requests[6][0].channel&&requests[6][0].reference==="314"&&requests[6][0].shareReference&&input.value==="314","wrong Bilibili selection");
  change(source,"acfun");
  question="";await sync();
  check(!question&&requests.length===7&&scope.disabled&&platform.disabled&&input.readOnly&&platform.value==="acfun","missing AcFun room");
  room("acfun","789");
  change(source,"acfun");
  allow=false;await sync();
  check(question.includes("789")&&question.includes("24")&&requests.length===7,"no AcFun image confirmation");
  room("acfun","789");
  allow=true;await sync();
  check(requests.length===8&&requests[7][0].provider==="acfun"&&requests[7][0].channel&&requests[7][0].reference==="789"&&requests[7][0].shareReference&&input.value==="789","wrong AcFun selection");
  room("acfun","789","browser");
  question="";await sync();
  check(!question&&requests.length===8,"read an AcFun image from browser mode");
  change(source,"chzzk");
  question="";await sync();
  check(!question&&requests.length===8&&input.readOnly&&scope.disabled&&platform.disabled&&platform.value==="chzzk","missing CHZZK channel");
  const channel="0123456789abcdef0123456789abcdef";
  room("chzzk",channel,"official");
  change(source,"chzzk");
  allow=false;await sync();
  check(question.includes("24")&&question.includes("Naver")&&question.includes(channel)&&requests.length===8,"no CHZZK channel disclosure");
  room("chzzk",channel,"official");
  allow=true;await sync();
  const request=requests[8][0];
  check(requests.length===9&&request.provider==="chzzk"&&request.platform==="chzzk"&&request.shareReference&&request.channel&&request.reference===channel&&input.value===channel,"CHZZK channel not bound");
  room("chzzk",channel,"local");
  question="";await sync();
  check(!question&&requests.length===9,"loaded CHZZK images from local mode");
  change(source,"showroom");
  question="";await sync();
  check(!question&&requests.length===9&&scope.disabled&&platform.disabled&&input.readOnly,"missing SHOWROOM room");
  room("showroom","my_room");
  change(source,"showroom");
  allow=false;await sync();
  check(question.includes("SHOWROOM")&&question.includes("my_room")&&question.includes("24")&&requests.length===9,"missing SHOWROOM notice");
  room("showroom","my_room");
  allow=true;await sync();
  check(requests.length===10&&requests[9][0].provider==="showroom"&&requests[9][0].channel&&requests[9][0].reference==="my_room","missing gift images request");
  room("showroom","my_room","poll");
  question="";await sync();
  check(!question&&requests.length===10,"requested gifts during comment polling");
  const video="Video-ABC_1";
  const yt=(overrides={})=>({platform:"youtube",kind:"text",roomID:video,protocol:"web",text:"🎵接:hi::hi: :hi:",icons:[{id:"yt1",offset:3},{id:"yt2",offset:7}],receivedAt:new Date().toISOString(),...overrides});
  ChatViews.snapshot([yt({protocol:"official"})]);
  change(source,"youtube");
  question="";await sync();
  check(!question&&requests.length===10&&scope.disabled&&platform.disabled&&input.readOnly&&platform.value==="youtube","used official chat as a web image source");
  ChatViews.snapshot([yt(),yt({roomID:"Video-ABC_2",icons:[]})]);
  await sync();
  check(!question&&requests.length===10,"loaded YouTube emotes after changing videos");
  ChatViews.snapshot([yt()]);
  allow=false; await sync();
  check(question.includes(video)&&question.includes("24")&&requests.length===10,"YouTube consent missing");
  ChatViews.snapshot([yt()]);
  allow=true; await sync();
  check(requests.length===11&&requests[10][0].provider==="youtube"&&requests[10][0].platform==="youtube"&&requests[10][0].reference===video&&requests[10][0].channel&&requests[10][0].shareReference,"wrong video reference");
  room("douyu","42");change(source,"douyu");
  allow=false;question="";await sync();
  check(scope.disabled&&input.readOnly&&input.value==="42"&&question.includes("42")&&question.includes("24")&&requests.length===11,"missing DouYu gift consent");
  room("douyu","43");question="";allow=true;await sync();
  check(!question&&requests.length===11,"accepted stale DouYu room");
  room("douyu","42","browser");await sync();
  check(!question&&requests.length===11,"accepted DouYu extension source");
  room("douyu","42");await sync();
  check(requests.length===12&&requests[11][0].provider==="douyu"&&requests[11][0].platform==="douyu"&&requests[11][0].reference==="42"&&requests[11][0].channel&&requests[11][0].shareReference,"wrong DouYu gift request");
  change(source,"7tv");
  check(!scope.disabled&&!input.value&&!input.readOnly,"locked following provider");
  EmotePacks.setItems([
    {provider:"altstream",channel:true,id:"alt123",name:":Wave:",platform:"altstream"},
    {provider:"owncast",channel:true,id:"own123",name:":Wave:",platform:"owncast"},
    {provider:"kick",id:"123",name:"[emote:123:Wave]",platform:"kick",roomID:"fixture",channel:true},
    {provider:"bilibili",id:"bi1",name:"[笑]",platform:"bilibili",roomID:"77123",channel:true},
    {provider:"bilibili",id:"bi2",name:"[笑]",platform:"bilibili",roomID:"314",channel:true},
    {provider:"bilibili",id:"bi3",name:"[笑]",platform:"bilibili",roomID:"314",channel:true},
    {provider:"bilibili",id:"gift1",name:"盲盒 · 星 星",platform:"bilibili",roomID:"314",channel:true,gift:true},
    {provider:"acfun",id:"a1",name:"acmini",platform:"acfun",roomID:"789",channel:true},
    {provider:"acfun",id:"a2",name:"acmini",platform:"acfun",roomID:"789",channel:true},
    {provider:"chzzk",id:"a1",name:"{:ok:}",platform:"chzzk",roomID:channel,channel:true},
    {provider:"showroom",id:"gift1",name:"Twinkle star",platform:"showroom",roomID:"my_room",channel:true,gift:true},
    {provider:"acfun",id:"gift1",name:"送出 礼物 A",platform:"acfun",roomID:"42",channel:true,gift:true},
    {provider:"douyu",id:"gift1",name:"送出 礼物 A",platform:"douyu",roomID:"42",channel:true,gift:true},
    {provider:"youtube",id:"yt1",name:":hi:",platform:"youtube",roomID:video,channel:true},
    {provider:"youtube",id:"yt2",name:":hi:",platform:"youtube",roomID:video,channel:true},
    {provider:"7tv",channel:true,id:"custom",name:"Cat",platform:"kick"},
    {provider:"7tv",id:"default",name:"Cat",platform:"kick"},
    {provider:"twitch",channel:true,id:"emotesv2_12",name:"Same",platform:"twitch"},
    {provider:"twitch",id:"25",name:"Same",platform:"twitch"},
    {provider:"ffz",channel:true,id:"125",name:"Third",platform:"youtube"}
  ]);
  const render=(p,text,emotes)=>EmotePacks.render({platform:p,text,emotes}).querySelector("img")?.src;
  check(render("kick","Cat").endsWith("/7tv-channel-kick/custom")&&!render("youtube","Cat"),"crossed target");
  const icon=(roomID,protocol,emotes,text="Hi[emote:123:Wave]!")=>EmotePacks.render({platform:"kick",roomID,protocol,text,emotes}).querySelector("img")?.src;
  for(const mode of ["web","official"])check(icon("fixture",mode,"Wave(123)")?.endsWith("/kick-channel-kick/123"),"missing native Kick emoji");
  check(!icon("other","web","Wave(123)")&&!icon("fixture","local","Wave(123)")&&!icon("fixture","browser","Wave(123)")&&!icon("fixture","web","Wave(1)")&&!icon("fixture","web","Wave(123)","https://example.org/[emote:123:Wave]"),"Kick image crossed a source or identifier");
  const bili=(...args)=>EmotePacks.render(bl(...args)).querySelector("img")?.src;
  check(bili("77123","web","bi1")?.endsWith("/bilibili-channel-bilibili/bi1")&&bili("314","official","bi3")?.endsWith("/bilibili-channel-bilibili/bi3"),"Bilibili file id mismatch");
  check(!bili("314","web","bi1")&&!bili("314","local","bi2")&&!bili("314","browser","bi2")&&!bili("314","official","")&&!render("youtube","[笑]"),"Bilibili image crossed a scope");
  const ac=(roomID="789",protocol="web",text="🎵你好acmini呀acmini！acmini",icons=[{id:"a1",offset:4},{id:"a2",offset:11}])=>EmotePacks.render({platform:"acfun",roomID,protocol,text,icons});
  const aa=ac(),imgs=aa.querySelectorAll("img");
  check(imgs.length===2&&imgs[0].src.endsWith("/acfun-channel-acfun/a1")&&imgs[1].src.endsWith("/acfun-channel-acfun/a2")&&aa.textContent==="🎵你好呀！acmini","wrong rich-text offset or file");
  check(!ac("other").querySelector("img")&&!ac("789","browser").querySelector("img")&&!ac("789","web","acmini",[]).querySelector("img")&&!ac("789","web","https://example.org/acmini",[{id:"a1",offset:20}]).querySelector("img"),"AcFun image crossed source, room or text boundary");
  const cz=(protocol,roomID=channel,icons=[{id:"a1",offset:3},{id:"a1",offset:9}])=>EmotePacks.render({platform:"chzzk",roomID,protocol,text:"😃안{:ok:}{:ok:}{:ok:}",icons});
  for(const mode of ["official","web"]){
    const f=cz(mode),images=f.querySelectorAll("img");
    check(images.length===2&&images[0].src.endsWith("/chzzk-channel-chzzk/a1")&&f.textContent==="😃안{:ok:}","CHZZK emote did not match message");
  }
  check(!cz("local").querySelector("img")&&!cz("browser").querySelector("img")&&!cz("official","other").querySelector("img")&&!cz("web",channel,[{id:"a1",offset:2}]).querySelector("img")&&!render("chzzk","{:ok:}"),"CHZZK label crossed a source or offset");
  const sr=(overrides={})=>EmotePacks.render({platform:"showroom",protocol:"web",roomID:"my_room",kind:"gift",text:"Twinkle star",icons:[{id:"gift1"}],...overrides});
  const biliGift={platform:"bilibili",roomID:"314",text:"盲盒 · 星 星"};
  for(const protocol of ["official","web"]){
    for(const text of [biliGift.text,biliGift.text+" ×13"]){
      const row=sr({...biliGift,protocol,text}),art=row.querySelector("img");
      check(art?.src.endsWith("/bilibili-channel-bilibili/gift1")&&!art.alt&&row.textContent.trim()===text,"Bilibili gift lost label or quantity");
      art.dispatchEvent(new Event("error"));
      check(!row.querySelector("img")&&row.textContent.trim()===text,"broken gift icon removed the text");
    }
  }
  for(const extra of [{roomID:"77123"},{kind:"text"},{protocol:"local"},{icons:[{id:"gift1",offset:1}]},...[" ×2!"," ×0"," ×01"," ×9223372036854775808"," 的留言"].map(s=>({text:biliGift.text+s}))]){
    check(!sr({...biliGift,...extra}).querySelector("img"),"Bilibili gift escaped its message");
  }
  const gift=sr(),picture=gift.querySelector("img");
  check(picture?.src.endsWith("/showroom-channel-showroom/gift1")&&gift.textContent.trim()==="Twinkle star"&&!picture.alt,"lost the gift label");
  picture.dispatchEvent(new Event("error"));
  check(!gift.querySelector("img")&&gift.textContent.trim()==="Twinkle star","gift fallback removed the name");
  for(const platform of ["acfun","douyu"]){
    const props={platform,roomID:"42",text:"送出 礼物 A"};
    const f=sr(props), pic=f.querySelector("img");
    check(pic?.src.endsWith("/"+platform+"-channel-"+platform+"/gift1")&&f.textContent.trim()===props.text&&!pic.alt,"gift label, id or source mismatch");
    pic.dispatchEvent(new Event("error"));
    check(f.textContent.trim()===props.text&&!f.querySelector("img"),"missing gift text fallback");
    for(const change of [{text:"送出 礼物 B"},{kind:"text"},{protocol:"local"},{roomID:"43"},{icons:[{id:"gift1",offset:1}]}]){
      check(!sr({...props,...change}).querySelector("img"),"gift crossed event boundary");
    }
  }
  for(const other of [{protocol:"poll"},{protocol:"local"},{protocol:"browser"},{kind:"text"},{roomID:"another"},{text:"Twinkle star!"},{icons:[]}])check(!sr(other).querySelector("img"),"SHOWROOM gift matched unrelated message");
  const tw=(changes={})=>EmotePacks.render({platform:"twitch",roomID:"owner",protocol:"official",text:"😄同SameSame Same",emotes:"Same (emotesv2_12), Same (25)",icons:[{id:"emotesv2_12",offset:3,length:4},{id:"25",offset:7,length:4}],...changes});
  for (const protocol of ["official","irc"]) {
    const f=tw({protocol}), pics=f.querySelectorAll("img");
    check(pics.length===2&&pics[0].src.endsWith("/twitch-channel-twitch/emotesv2_12")&&pics[1].src.endsWith("/twitch/25")&&f.textContent==="😄同 Same","Twitch replaced unmarked text");
    pics[0].dispatchEvent(new Event("error"));
    check(f.textContent==="😄同Same Same","Twitch fallback lost text");
  }
  for (const changes of [{protocol:"web"},{roomID:""},{icons:[]},{icons:[{id:"25",offset:3,length:3}]},{icons:[{id:"25",offset:2,length:4}]},{text:"https://e/Same",icons:[{id:"25",offset:10,length:4}]}]) {
    check(!tw(changes).querySelector("img"),"Twitch used an untrusted or mismatched position");
  }
  check(render("youtube","Third").endsWith("/ffz-channel-youtube/125"),"missing FFZ");
  for(const kind of ["text","super_chat","membership"]){
    const f=EmotePacks.render(yt({kind})), pics=f.querySelectorAll("img");
    check(pics.length===2&&pics[0].src.endsWith("/youtube-channel-youtube/yt1")&&pics[1].src.endsWith("/youtube-channel-youtube/yt2")&&f.textContent==="🎵接 :hi:","YouTube rich text replaced the wrong shortcut");
    pics[0].dispatchEvent(new Event("error"));
    check(f.textContent==="🎵接:hi: :hi:","YouTube image error hid a shortcut");
  }
  for(const change of [{protocol:"official"},{protocol:"browser"},{roomID:"Video-ABC_2"},{icons:[]},{icons:[{id:"yt1",offset:2}]},{text:"https://example.org/:hi:",icons:[{id:"yt1",offset:20}]}]){
    check(!EmotePacks.render(yt(change)).querySelector("img"),"YouTube emote crossed a video, protocol or position");
  }
  check(render("altstream","你好:Wave:!").endsWith("/altstream-channel-altstream/alt123")&&!render("kick",":Wave:")&&!render("altstream","https://example.invalid/:Wave:"),"wrong inline sticker scope");
  check(render("owncast","a:Wave::Wave:!").endsWith("/owncast-channel-owncast/own123")&&!render("owncast","https://example.org/:Wave:"),"wrong owncast inline scope");
  if(lang==="zh-CN"){change(language,"en");return}
  if(lang==="en"){change(language,"zh-TW");return}
  await report("ok")
 }catch(e){await report(e.stack||String(e))}
})();`, size)
			select {
			case data := <-f.result:
				var msg string
				if json.Unmarshal(data, &msg) != nil || msg != "ok" {
					t.Fatal(string(data))
				}
			case <-f.ctx.Done():
				t.Fatal("channel emotes timeout")
			}
		})
	}
}
