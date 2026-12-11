const sources = {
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
  if (u.hostname === "showlive.tw" || u.hostname === "www.showlive.tw") {
    const ids = u.searchParams.getAll("id");
    const hosts = u.searchParams.getAll("webhost");
    if (u.pathname === "/2024/viewfile.php" && ids.length === 1 && /^[1-9][0-9]{0,14}$/.test(ids[0])
      && hosts.length === 1 && hosts[0] === "showlive") return {platform: "showlive", room: ids[0]};
    return null;
  }
  if (!Object.hasOwn(sources, u.hostname)) return null;
  const [platform, pattern] = sources[u.hostname];
  const match = pattern.exec(u.pathname);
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
    typeof item.text === "string" && item.text.trim() && item.text.length <= 2048);
}
