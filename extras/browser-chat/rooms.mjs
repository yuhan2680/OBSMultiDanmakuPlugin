const sources = {
  "ci.me": ["cime", /^\/@([a-zA-Z0-9_][a-zA-Z0-9_-]{0,63})\/live\/?$/],
  "17.live": ["live17", /^\/(?:en|ja|zh-Hant|zh-Hans|ko|th|id|vi)\/live\/([1-9][0-9]{0,17})\/?$/],
  "live.acfun.cn": ["acfun", /^\/live\/([1-9][0-9]{0,17})\/?$/],
  "m.live.acfun.cn": ["acfun", /^\/live\/([1-9][0-9]{0,17})\/?$/],
  "live.nicovideo.jp": ["niconico", /^\/watch\/(lv[1-9][0-9]{0,17})\/?$/],
  "live2.nicovideo.jp": ["niconico", /^\/watch\/(lv[1-9][0-9]{0,17})\/?$/],
  "sp.live.nicovideo.jp": ["niconico", /^\/watch\/(lv[1-9][0-9]{0,17})\/?$/],
  "live.douyin.com": ["douyin", /^\/([1-9][0-9]{0,19})\/?$/],
  "www.huya.com": ["huya", /^\/([0-9a-zA-Z_-]{1,50})\/?$/],
  "www.tiktok.com": ["tiktok", /^\/@([a-zA-Z0-9_][a-zA-Z0-9._]{0,39})\/live\/?$/],
  "twitcasting.tv": ["twitcasting", /^\/([a-zA-Z0-9_][a-zA-Z0-9_:-]{0,63})\/?$/],
  "live.kuaishou.com": ["kuaishou", /^\/u\/([a-zA-Z0-9_-]{1,64})\/?$/]
};

export function sourceRoom(raw) {
  if (!URL.canParse(raw)) return null;
  const u = new URL(raw);
  if (u.protocol !== "https:" || u.username || u.password || u.port) return null;
  if (u.hostname === "live.acfun.cn" && u.pathname.startsWith("/room/")) {
    const room = /^\/room\/([1-9][0-9]{0,17})\/?$/.exec(u.pathname)?.[1];
    if (!room || u.search.includes(";")) return null;
    for (const [key,value] of u.searchParams) {
      switch (key.toLowerCase()) {
        case "userid": case "roomid": case "uid":
          if (u.searchParams.getAll(key).length !== 1 || value !== room) return null;
          break;
        case "theme":
          if (key !== "theme" || u.searchParams.getAll(key).length !== 1 || !/^[A-Za-z0-9_-]{1,20}$/.test(value)) return null;
          break;
        case "showauthorclubonly": case "showavatar":
          if (!["showAuthorclubOnly","showAvatar"].includes(key) || u.searchParams.getAll(key).length !== 1 || !["true","false"].includes(value)) return null;
          break;
      }
    }
    return {platform:"acfun",room,surface:u.searchParams.get("showAuthorclubOnly")==="true" ? "acfun-obs-club" : "acfun-obs"};
  }
  if (["www.douyu.com", "m.douyu.com", "douyu.com"].includes(u.hostname)) {
    const id = /^\/(?:room\/share\/)?([1-9][0-9]{0,12})\/?$/.exec(u.pathname)?.[1];
    const ids = u.searchParams.getAll("rid");
    if (ids.length > 1 || (id && ids.length && ids[0] !== id)) return null;
    if (id) return {platform: "douyu", room: id};
    if (/^\/topic(?:\/[A-Za-z0-9_-]{1,100})?\/?$/.test(u.pathname) &&
        ids.length === 1 && /^[1-9][0-9]{0,12}$/.test(ids[0]))
      return {platform: "douyu", room: ids[0]};
    return null;
  }
  if (u.hostname === "showlive.tw" || u.hostname === "www.showlive.tw") {
    const ids = u.searchParams.getAll("id");
    const hosts = u.searchParams.getAll("webhost");
    if (u.pathname === "/2024/viewfile.php" && ids.length === 1 && /^[1-9][0-9]{0,14}$/.test(ids[0])
      && hosts.length === 1 && hosts[0] === "showlive") return {platform: "showlive", room: ids[0]};
    return null;
  }
  if (["live.vkvideo.ru","live.vkplay.ru","vkplay.live"].includes(u.hostname)) {
    const room = /^\/([A-Za-z0-9_][A-Za-z0-9_-]{0,63})\/?$/.exec(u.pathname)?.[1]?.toLowerCase();
    if (!room || u.hash || [...u.searchParams.keys()].some(k=>/token|code|secret|password|key/i.test(k)) || ["api","auth","login","signup","logout","settings","profile","channels","channel","catalog","directory","categories","category","following","subscriptions","clips","videos","video","stream","search","terms","support","about","help","embed","app","apps","docs","oauth","dashboard","studio","chat","player","donate","events"].includes(room)) return null;
    return {platform: "vklive", room};
  }
  if (["kick.com", "www.kick.com"].includes(u.hostname)) {
    const match = /^\/([A-Za-z0-9_][A-Za-z0-9_-]{0,59})\/?$/.exec(u.pathname)
      || /^\/popout\/([A-Za-z0-9_][A-Za-z0-9_-]{0,59})\/chat\/?$/.exec(u.pathname);
    const room = match?.[1].toLowerCase();
    if (!room || ["categories","directory","browse","following","search","video","settings","dashboard","auth","login","signup","account","subscriptions","clips","popout","store","terms-of-service","creator-dashboard"].includes(room)) return null;
    return {platform: "kick", room};
  }
  if (["rumble.com","www.rumble.com"].includes(u.hostname)) {
    if ([...u.searchParams.keys()].some(k => k.toLowerCase()==="key") || /key=/i.test(u.hash)) return null;
    // Bind only to the popup's numeric ID. Watch slugs are not chat IDs.
    const room = /^\/chat\/popup\/([1-9][0-9]{0,15})\/?$/.exec(u.pathname)?.[1];
    if (!room || !Number.isSafeInteger(Number(room))) return null;
    return {platform: "rumble", room};
  }
  if (u.hostname === "altstream.online") {
    const room = /^\/([a-zA-Z0-9_-]{1,64})(?:\/chat)?\/?$/.exec(u.pathname)?.[1].toLowerCase();
    if (!room || ["api","documentation","support","terms","guidelines","privacy","login","register","signup","logout","auth","oauth","dashboard","settings","account","profile","browse","discover","following","directory","category","categories","search","teams","notifications","clips","videos","admin","blog","about","help","chat","embed","contact","status","partners","rules"].includes(room)) return null;
    return {platform: "altstream", room};
  }
  if (["picarto.tv", "www.picarto.tv"].includes(u.hostname)) {
    const room = /^\/(?:chatpopout\/)?([a-zA-Z0-9_][a-zA-Z0-9_-]{0,39})\/?$/.exec(u.pathname)?.[1];
    if (!room || ["site","chatpopout","user","login","signup","account","register","settings","dashboard","profile","browse","explore","search","categories","directory","following","premium","shop","store","help","support","oauth","auth","privacy","terms","logout","videos","video","clips","embed","multistream","about","api","contact"].includes(room.toLowerCase())) return null;
    return {platform: "picarto", room};
  }
  if (["play.sooplive.com", "play.sooplive.co.kr", "play.afreecatv.com"].includes(u.hostname)) {
    const room = /^\/([a-zA-Z0-9][a-zA-Z0-9_]{0,24}(?:\/[1-9][0-9]{0,17})?)\/?$/.exec(u.pathname)?.[1];
    return room ? {platform: "soop", room: room.toLowerCase()} : null;
  }
  if (["chzzk.naver.com", "m.chzzk.naver.com"].includes(u.hostname)) {
    const room = /^\/live\/([a-fA-F0-9]{32})\/?$/.exec(u.pathname)?.[1];
    return room ? {platform: "chzzk", room: room.toLowerCase()} : null;
  }
  if (["www.showroom-live.com", "showroom-live.com"].includes(u.hostname)) {
    const key = /^\/r\/([a-zA-Z0-9_-]{1,100})\/?$/.exec(u.pathname)?.[1];
    if (key) return {platform: "showroom", room: key};
    const ids = u.searchParams.getAll("room_id");
    if (["/room/profile","/room"].includes(u.pathname) && ids.length === 1 && /^[1-9][0-9]{0,17}$/.test(ids[0]))
      return {platform:"showroom", room:"id_"+ids[0]};
    return null;
  }
  if (/^\/embed\/chat\/readonly\/?$/.test(u.pathname) && !/[?#]/.test(u.href) && !Object.hasOwn(sources, u.hostname)) {
    const room = u.hostname;
    if (room.length > 96 || !/^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/.test(room) ||
        /\.(?:local|localhost|onion|internal|home\.arpa|lan)$/.test(room)) return null;
    return {platform:"owncast",room};
  }
  if (!Object.hasOwn(sources, u.hostname)) return null;
  const [platform, pattern] = sources[u.hostname];
  const match = pattern.exec(u.pathname);
  if (platform === "huya" && match && /^(?:g|l|u|search|download|login|register|category|directory|activity|help|about|0)$/i.test(match[1])) return null;
  return match ? {platform, room: match[1]} : null;
}

export function consoleOrigin(raw) {
  if (!URL.canParse(raw)) return null;
  const u = new URL(raw);
  return u.protocol === "http:" && u.hostname === "127.0.0.1" && !u.username && !u.password && u.pathname === "/"
    ? u.origin : null;
}

export function validEntries(items) {
  return Array.isArray(items) && items.length > 0 && items.length <= 24 && items.every(item =>
    typeof item?.author === "string" && item.author.length <= 160 &&
    typeof item.text === "string" && item.text.length <= 2048 &&
    !!(item.text.trim() || item.emotes || item.amount || item.sourceUnits || item.kind === "deletion") &&
    (item.kind === undefined || ["text","gift","super_chat","super_sticker","membership","subscription","cheer","follow","like","share","deletion"].includes(item.kind)) &&
    (item.kind === "deletion" ? !!item.relatedID : !item.relatedID) &&
    Object.entries(limits).every(([key,max]) => item[key] === undefined || (typeof item[key] === "string" && item[key].length <= max)) &&
    (item.amount === undefined || (typeof item.amount?.decimal === "string" && /^[0-9]{1,32}([.][0-9]{1,16})?$/.test(item.amount.decimal)
      && typeof item.amount.currency === "string" && !!item.amount.currency.trim() && new TextEncoder().encode(item.amount.currency).length <= 16)));
}

const limits = {eventID:64, relatedID:64, badges:128, sourceUnits:64, emotes:128};
export function publicEntry(item) {
  if (item.kind === "deletion") return {author:"", text:"", kind:"deletion", relatedID:item.relatedID};
  const entry = {author:item.author, text:item.text};
  for (const k of ["kind",...Object.keys(limits)]) if (item[k]) entry[k] = item[k];
  if (item.amount) entry.amount = {decimal:item.amount.decimal, currency:item.amount.currency};
  return entry;
}
