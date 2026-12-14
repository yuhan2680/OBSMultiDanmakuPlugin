package browserload_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Exercise the actual browser bundle, DOM, authenticated endpoint and CSP.
// A script provided only by this test fixture simulates source events and UI input.
const viewsProbe = `
(async () => {
  const delay=ms=>new Promise(r=>setTimeout(r,ms));
  const wait=async fn=>{for(let i=0;i<100;i++){if(fn())return;await delay(30);}throw Error("等待超时")};
  const expect=(b,s)=>{if(!b)throw Error(s)};
  const result=async msg=>fetch("/test-result",{method:"POST",body:JSON.stringify(msg)});
  try{
    await wait(()=>document.querySelector("#ui-connection.online"));
    await wait(()=>EmotePacks.session);
    const ids=["bilibili","youtube","twitch"];
    const grouping=document.querySelector("#cv-grouping");
    const set=(el,value,event="change")=>{el.value=value;el.dispatchEvent(new Event(event,{bubbles:true}))};
    set(grouping,"mixed");
    expect(document.querySelectorAll(".cv-lane").length===2,"合并后应有两个独立组");
    const now=Date.now();
    const make=(i,p)=>({platform:p,roomID:"R",kind:"text",authorName:"测试用户",text:"示例"+i,receivedAt:new Date(now+i).toISOString(),publishedAt:new Date(now-i).toISOString()});
    ChatViews.snapshot([make(0,ids[0]),make(1,ids[1]),make(2,ids[2])]);
    const group=document.querySelector("#bilibili-twitch-lane");
    const all=()=>Array.from(group.querySelectorAll(".cv-msg")).map(x=>x.textContent);
    expect(all().length===2&&all()[0].endsWith("示例0")&&all()[1].endsWith("示例2"),"聚合接收顺序");
    expect(document.querySelector("#youtube-messages").children.length===1,"YouTube 独立栏");
    expect(!grouping.querySelector('[value="youtube-twitch"]'),"未确认许可的连接保持 YouTube 独立");
    expect(group.querySelector("time").title.includes("平台发送"),"保留平台时间");
    EmotePacks.setItems([{provider:"7tv",id:"abc",name:"7Okay"},{provider:"twitch",id:"25",name:"Kappa"}]);
    const rendered=EmotePacks.render({...make(9,"twitch"),protocol:"irc",roomID:"test",text:"7Okay Kappa KappaX",emotes:"25:6-10",icons:[{id:"25",offset:6,length:5}]}),images=rendered.querySelectorAll("img");
    expect(images.length===2&&images[0].alt==="7Okay"&&new URL(images[1].src).origin===location.origin,"表情必须来自本机缓存");
    expect(EmotePacks.render({...make(9,"youtube"),text:"7Okay"}).textContent==="7Okay","YouTube 保留来源文字");
    EmotePacks.setItems([{provider:"7tv",id:"abc",name:"7Okay",platform:"kick"},{provider:"ffz",id:"notallowed",name:"7Other",platform:"kick"}]);
    const kickChat=EmotePacks.render({...make(9,"kick"),text:"7Okay 7Other"});
    expect(kickChat.querySelectorAll("img").length===1&&kickChat.querySelector("img").alt==="7Okay","只对指定平台启用可用表情包");
    expect(!EmotePacks.render({...make(9,"twitch"),text:"7Okay"}).querySelector("img"),"公共包需按平台开启");
    EmotePacks.setItems([]);
    const canvas=document.createElement("canvas");canvas.width=canvas.height=2;
    const imported=await http("/api/emotes/import","POST",{platform:"bilibili",name:"[微笑]",data:canvas.toDataURL("image/png").split(",")[1]});
    EmotePacks.setItems(imported);
    const localRendered=EmotePacks.render({...make(9,"bilibili"),text:"[微笑]"}),localImage=localRendered.querySelector("img");
    expect(localImage?.alt==="[微笑]" && (await fetch(localImage.src)).headers.get("Content-Type")==="image/png","本机图像导入与读取");
    expect(!EmotePacks.render({...make(9,"youtube"),text:"[微笑]"}).querySelector("img"),"按来源渲染本机表情");
    const inline=EmotePacks.render({...make(9,"bilibili"),text:"☀早[微笑][微笑]呀[未知] https://example.org/[微笑]"});
    expect(inline.querySelectorAll("img").length===2&&inline.textContent==="☀早呀[未知] https://example.org/[微笑]","中文连排表情应保留原文和链接");
    for(const img of [...inline.querySelectorAll("img")])img.dispatchEvent(new Event("error"));
    expect(inline.textContent==="☀早[微笑][微笑]呀[未知] https://example.org/[微笑]","图片不可用时还原原文");
    const many=EmotePacks.render({...make(9,"bilibili"),text:"[微笑]".repeat(34)});
    expect(many.querySelectorAll("img").length===32&&many.textContent==="[微笑][微笑]","单条图片上限和原文保留");
    EmotePacks.setItems(await http("/api/emotes/import","POST",{platform:"showlive",name:"[微笑]",data:canvas.toDataURL("image/png").split(",")[1]}));
    const extraEmote=EmotePacks.render({...make(9,"showlive"),text:"[微笑]"}).querySelector("img");
    expect(extraEmote&&extraEmote.src!==localImage.src&&extraEmote.src.includes("/showlive-local/"),"扩展平台同码图片隔离");
    await http("/api/emotes/clear","POST",{});EmotePacks.setItems([]);
    ChatViews.append({...make(8,"bilibili"),kind:"super_chat",amount:{decimal:"30.50",currency:"CNY"},sourceUnits:"1 份"});
    expect(group.querySelector(".cv-value").textContent==="30.50 CNY · 1 份","原币种和平台单位");
    ChatViews.snapshot([make(0,ids[0]),make(1,ids[1]),make(2,ids[2])]);
    const find=document.querySelector('.chat-tools input[type=search]');set(find,"示例2","input");
    expect(all().length===1&&!document.querySelector("#youtube-messages").children.length,"跨栏搜索");
    set(find,"","input");
    const pause=Array.from(group.querySelectorAll("button")).find(b=>b.textContent==="暂停滚动");
    pause.click();await delay(1);
    expect(pause.getAttribute("aria-pressed")==="true"&&document.querySelector("#youtube-lane [aria-pressed]").getAttribute("aria-pressed")==="false","每组独立暂停");
    pause.click();
    document.querySelector("#cv-settings-open").click();await wait(()=>document.querySelector(".cv-settings[open]"));
    const settings=document.querySelector(".cv-settings");
    const button=s=>Array.from(settings.querySelectorAll("button")).find(x=>x.textContent===s);
    const field=s=>Array.from(settings.querySelectorAll("label.cv-field")).find(x=>x.firstChild.textContent===s).querySelector("input,select");
    button("游戏高对比").click();await delay(1);
    expect(getComputedStyle(group.querySelector(".cv-msg")).color==="rgb(255, 255, 255)","严格 CSP 下样式未应用");
    const controls=group.querySelectorAll(".lane-actions button");
    expect(controls.length>=3,"缺少分组控制");
    const blocked=field("屏蔽词或用户名");
    set(blocked,"测试用户","input");expect(!all().length,"按用户名屏蔽");set(blocked,"","input");
    set(field("匹配正则（支持字符类、点、首尾锚点，无重复量词）"),"示例[12]$","input");
    expect(all().length===1&&all()[0].endsWith("示例2"),"正则筛选");
    set(field("匹配正则（支持字符类、点、首尾锚点，无重复量词）"),"","input");
    const widths=Array.from(settings.querySelectorAll("select[aria-label$=列宽]"));
    set(widths.find(x=>x.getAttribute("aria-label")==="哔哩哔哩列宽"),"3");
    expect(getComputedStyle(document.querySelector("#bilibili-twitch-lane")).flexGrow==="3","列宽比例");
    const storage=localStorage.getItem("multistream.chat.views.v1");
    expect(storage&&!storage.includes("示例")&&!storage.includes("测试用户"),"本地偏好不应包含消息或过滤词");
    const before=JSON.parse(storage).style;
    const nativeStyle=ChatViews.overlayStyle();nativeStyle.text="#bb00dd";
    expect(ChatViews.overlayStyle().text===before.text,"悬浮窗样式不应改写控制台配置");
    const input=settings.querySelector('input[type="file"][accept*="application/json"]');
    const transfer=new DataTransfer();transfer.items.add(new File([JSON.stringify({version:1,style:{...before,text:"url(https://example.invalid)"}})],"malformed.json",{type:"application/json"}));
    input.files=transfer.files;input.dispatchEvent(new Event("change"));await wait(()=>settings.querySelector('[role="status"]').textContent.includes("颜色"));
    expect(JSON.parse(localStorage.getItem("multistream.chat.views.v1")).style.text===before.text,"无效导入修改现有样式");
    set(field("展示模式"),"fly");set(field("最多轨道数"),"1");
    ChatViews.append(make(3,"bilibili"));ChatViews.append(make(4,"twitch"));
    expect(document.querySelectorAll(".cv-stage .cv-fly-item").length===1,"单轨道重叠");
    set(field("展示模式"),"list");
    const session="a".repeat(32),expires=new Date(Date.now()+90000).toISOString();
    ChatViews.mixCapability(session,expires);
    const originalConfirm=window.confirm;window.confirm=()=>true;
    for(const [choice,count] of [["youtube-bilibili",2],["youtube-twitch",2],["youtube-bilibili-twitch",1]]){
      set(grouping,choice);
      const owner={...make(5,"youtube"),mixSession:session,text:"owned-active"};
      ChatViews.snapshot([owner,{...owner,mixSession:"b".repeat(32),text:"other-account"},make(6,"bilibili"),make(7,"twitch")]);
      const mixed=document.getElementById(choice+"-lane");
      expect(mixed&&mixed.textContent.includes("owned-active")&&!mixed.textContent.includes("other-account"),"来源与会话绑定");
      expect(mixed.querySelector(".cv-attribution")&&document.querySelectorAll(".cv-lane").length===count,"分组范围与非 YouTube 署名");
    }
    ChatViews.mixCapability();window.confirm=originalConfirm;
    expect(!grouping.querySelector('[data-approved]')&&!document.body.textContent.includes("owned-active"),"撤权后混排与历史必须退出");
    await result("ok");
  }catch(e){await result(e.stack||String(e))}
})();
`

func TestBrowserPrivateChatViews(t *testing.T) {
	f := startBrowser(t, viewsProbe)
	select {
	case data := <-f.result:
		var msg string
		if json.Unmarshal(data, &msg) != nil || msg != "ok" {
			t.Fatal(string(data))
		}
	case <-f.ctx.Done():
		t.Fatal("browser view test timed out")
	}
}

func TestBrowserLanguageAndTheme(t *testing.T) {
	f := startBrowser(t, `
(async () => {
  const result = msg => fetch("/test-result",{method:"POST",body:JSON.stringify(msg)});
  const expect=(condition,message)=>{if(!condition)throw Error(message)};
  try {
    for(let i=0;i<100&&!document.querySelector("#ui-connection.online");i++) await new Promise(r=>setTimeout(r,25));
    const locale=document.getElementById("console-language"), theme=document.getElementById("console-theme");
    const change=(el,v)=>{el.value=v;el.dispatchEvent(new Event("change"))};
    const labels={
      "zh-CN":["公益捐款","赠订 7 份","高亮消息","里程碑"],
      "zh-TW":["公益捐款","贈訂 7 份","醒目訊息","里程碑"],
      "en":["Charity","Gift subs ×7","Highlighted message","Milestone"]
    }[locale.value];
    const rich=(kind,sourceUnits,amount)=>{
      ChatViews.append({platform:"twitch",kind,sourceUnits,amount,text:"高亮消息",authorName:"设置",receivedAt:new Date().toISOString()});
      return document.querySelector("#twitch-messages").lastElementChild;
    };
    const charity=rich("charity","设置",{decimal:"10.00",currency:"USD"});
    expect(charity.querySelector(".cv-kind").textContent===labels[0]&&charity.querySelector(".cv-value").textContent==="10.00 USD · 设置","beneficiary or value changed");
    expect(rich("subscription","Tier 1 · 赠订 7 份").querySelector(".cv-value").textContent==="Tier 1 · "+labels[1],"gift count language");
    const reward=rich("reward","频道积分 · 高亮消息");
    expect(reward.classList.contains("cv-highlight")&&reward.querySelector(".cv-value").textContent.endsWith(labels[2])&&reward.querySelector(".cv-body").textContent==="设置高亮消息","reward or chat content changed");
    const milestone=rich("milestone","徽章等级 100 Bits");
    expect(!milestone.classList.contains("cv-highlight")&&milestone.querySelector(".cv-kind").textContent===labels[3],"badge classified as cheer");
    ChatViews.snapshot([]);
    if(locale.value==="zh-CN"){change(theme,"dark");change(locale,"en");return}
    expect(document.documentElement.dataset.theme==="dark","theme persistence");
    expect(document.documentElement.lang===locale.value,"document language");
    expect(getComputedStyle(document.body).backgroundColor==="rgb(23, 27, 39)","dark palette");
    ChatViews.append({platform:"twitch",kind:"text",authorName:"设置",text:"保存设置",receivedAt:new Date().toISOString()});
    const body=document.querySelector("#twitch-messages .cv-body");
    expect(body.textContent==="设置保存设置","chat content was translated");
    expect(!!document.querySelector("#cv-settings-open"),"chat controls failed");
    openSettings("bilibili");
    const approval=input("directReadApproved"),official=input("approved");
    expect(approval.parentElement.hidden&&!approval.checked&&!official.parentElement.hidden,"official mode mixed with web permission");
    change(document.getElementById("protocol-mode"),"web");
    expect(!approval.parentElement.hidden&&official.parentElement.hidden,"independent Web declaration missing");
    approval.checked=true;input("room").dispatchEvent(new Event("input",{bubbles:true}));
    expect(!approval.checked,"declaration carried to a different room");
    openSettings("twitch");change(document.getElementById("protocol-mode"),"irc");
    expect(!input("directReadApproved").parentElement.hidden&&!input("directReadApproved").checked,"guest IRC declaration");
    document.querySelector("#setup-obs").click();
    if(locale.value==="en"){
      expect(document.querySelector("#input-heading").textContent===englishCatalog["OBS 输入"],"static shell");
      expect(document.querySelector("#dialog-title").textContent===englishCatalog["OBS 接入设置"],"dynamic form");
      document.getElementById("close-settings").click();change(locale,"zh-TW");return;
    }
    expect(document.querySelector("#dialog-title").textContent===traditionalCatalog["OBS 接入设置"],"Traditional form");
    expect(document.querySelector("#save-settings").textContent===traditionalCatalog["保存设置"],"Traditional button");
    await result("ok");
  }catch(e){await result(String(e.stack||e))}
})()`)
	select {
	case data := <-f.result:
		var msg string
		if json.Unmarshal(data, &msg) != nil || msg != "ok" {
			t.Fatal(string(data))
		}
	case <-f.ctx.Done():
		t.Fatal("language switch timed out")
	}
}

// OAuth can complete in a separate browser while this console remains open.
// The test uses an in-memory credential marker and never sends a message.
func TestBrowserSendPanelReadsCurrentAuthorization(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=value=>fetch("/test-result",{method:"POST",body:JSON.stringify(value)});
 const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
 const target=data=>data.targets.find(t=>t.id==="twitch");
 try{
   while(!document.querySelector("#ui-connection.online"))await delay(20);
   if(target(cfg).has.token)throw Error("fixture started with a credential");
   await report("ready");
   for(let i=0;i<100&&!target(await http("/api/config")).has.token;i++)await delay(20);
   await OperatorControls.replyTwitch("fixture-message");
   const dest=document.getElementById("operator-send-target"),reply=document.getElementById("operator-reply-id");
   if(dest?.value!=="twitch"||reply?.value!=="fixture-message")throw Error("new authorization was not available to reply");
   await report("authorized");
   for(let i=0;i<100&&(await http("/api/config")).targets.find(t=>t.id==="youtube").mode!=="web";i++)await delay(20);
   await OperatorControls.replyTwitch("fixture-message");
   const choices=document.getElementById("operator-send-target");
   if(!choices || choices.querySelector('option[value="youtube"],option[value="all"]'))throw Error("read-only YouTube appeared under individual or broadcast sends");
   await report("web");
   for(let i=0;i<100&&target(await http("/api/config")).has.token;i++)await delay(20);
   await OperatorControls.replyTwitch("another-message");
   if(document.getElementById("operator-send-target"))throw Error("reply could target another account after revoke");
   await report("ok");
 }catch(e){await report(String(e))}
})()`)
	await := func(want string) {
		t.Helper()
		select {
		case raw := <-f.result:
			var got string
			if json.Unmarshal(raw, &got) != nil || got != want {
				t.Fatalf("expected %s: %s", want, raw)
			}
		case <-f.ctx.Done():
			t.Fatal("browser timed out")
		}
	}
	await("ready")
	settings := f.store.Settings()
	for i := range settings.Targets {
		if settings.Targets[i].ID != "bilibili" {
			settings.Targets[i].SendEnabled = true
		}
	}
	if err := f.store.Update(&settings, map[string]string{"twitch/token": "fixture-twitch", "youtube/token": "fixture-youtube"}, true); err != nil {
		t.Fatal(err)
	}
	await("authorized")
	for i := range settings.Targets {
		if settings.Targets[i].ID == "youtube" {
			settings.Targets[i].Mode = "web"
		}
	}
	if err := f.store.Update(&settings, nil, true); err != nil {
		t.Fatal(err)
	}
	await("web")
	for i := range settings.Targets {
		if settings.Targets[i].ID == "youtube" {
			settings.Targets[i].Mode = "official"
		}
	}
	if err := f.store.Update(&settings, map[string]string{"twitch/token": ""}, true); err != nil {
		t.Fatal(err)
	}
	await("ok")
}

func TestBrowserPrivateMixRequiresExplicitOwnerOnlyConfirmation(t *testing.T) {
	f := startBrowser(t, `
(async()=>{
 const report=value=>fetch("/test-result",{method:"POST",body:JSON.stringify(value)});
 const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
 const wait=async fn=>{for(let i=0;i<180;i++){if(fn())return;await delay(25)}throw Error("timed out")};
 try{
   await wait(()=>document.querySelector("#ui-connection.online"));
   const button=document.getElementById("cv-private-license"),groups=document.getElementById("cv-grouping");
   if(!button.hidden)throw Error("unconnected session can start grouping");
   await report("ready");
   await wait(()=>!button.hidden);
   if(groups.querySelector('[value="youtube-twitch"]'))throw Error("ordinary OAuth enabled mixed display");
   button.click();await wait(()=>document.querySelector('dialog[open] input[type=checkbox]'));
   const box=document.querySelector("dialog[open]"),flags=box.querySelectorAll("input[type=checkbox]"),ok=box.querySelectorAll("button")[1];
   if(flags.length!==2 || !ok.disabled || !box.textContent.includes("fixture.apps.googleusercontent.com"))throw Error("missing private ownership declaration or source");
   flags[0].click();if(!ok.disabled)throw Error("single declaration sufficed");
   flags[1].click();if(ok.disabled)throw Error("covered owner cannot confirm");
   ok.click();await wait(()=>box.querySelector('[role=alert]').textContent.length);
   if(!box.open || groups.querySelector('[value="youtube-twitch"]'))throw Error("local input alone granted a session");
   box.querySelector("button").click();
   await report("checked");await wait(()=>groups.querySelector('[value="youtube-twitch"]'));
   button.click();await wait(()=>!groups.querySelector('[value="youtube-twitch"]'));
   await report("ok");
 }catch(e){await report(String(e))}
})()`)
	await := func(want string) {
		t.Helper()
		select {
		case raw := <-f.result:
			var got string
			if json.Unmarshal(raw, &got) != nil || got != want {
				t.Fatalf("expected %s: %s", want, raw)
			}
		case <-f.ctx.Done():
			t.Fatal("browser timed out")
		}
	}
	await("ready")
	// The regular release has no configured Google client here. This makes a
	// correct consent submission fail locally without reaching a live account.
	f.app.Events.BeginYouTubeSource("fixture.apps.googleusercontent.com", "UC"+strings.Repeat("f", 22), "aaaaaaaaaaa", true)
	await("checked")
	if _, err := f.app.Events.GrantYouTubeMix(f.app.Events.MixCandidate(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	await("ok")
}
