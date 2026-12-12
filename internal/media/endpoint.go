package media

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

// ChzzkServer is the default from OBS's rtmp-services list. The API only
// returns a stream key. Require separate consent for unencrypted RTMP.
const ChzzkServer = "rtmp://global-rtmp.lip2.navercorp.com:8080/relay"

var ciServer = regexp.MustCompile(`^(?:[a-z0-9-]+(?:\.[a-z0-9-]+)*\.ci\.me|[a-z0-9-]+\.global-contribute\.live-video\.net)$`)

var errEndpoint = errors.New("请输入该平台控制台提供的 RTMP(S) 推流地址和密钥")
var errPrivate = errors.New("推流目标必须解析到公网地址")

func ValidateTarget(id, baseURL, key string) error {
	_, err := targetURL(id, baseURL, key)
	return err
}

// SplitIngest only operates on a freshly pasted value. A separately entered
// key takes precedence over path guessing for providers with nested app paths.
func SplitIngest(id, raw string, split bool) (base, key string, err error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", errEndpoint
	}
	path := u.EscapedPath()
	idx := strings.LastIndex(path, "/")
	tail := path[idx+1:]
	decoded, _ := url.PathUnescape(tail)
	template := id == "twitch" && decoded == "{stream_key}"
	if template || split && idx > 0 && tail != "" {
		if !template {
			key = tail
			if u.RawQuery != "" {
				key += "?" + u.RawQuery
				u.RawQuery = ""
			}
			u.ForceQuery = false
		}
		u.RawPath = path[:idx]
		u.Path, err = url.PathUnescape(u.RawPath)
		if err != nil {
			return "", "", errEndpoint
		}
	}
	base = u.String()
	probe := key
	if probe == "" {
		probe = "validation"
	}
	if _, err = targetURL(id, base, probe); err != nil {
		return "", "", err
	}
	return base, key, nil
}

func targetURL(id, base, key string) (*url.URL, error) {
	if len(base)+len(key) > 8192 || strings.ContainsAny(base+key, "\\\r\n\t") || strings.IndexFunc(base+key, unicode.IsControl) >= 0 {
		return nil, errEndpoint
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "rtmp" && u.Scheme != "rtmps") || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || strings.Contains(u.Host, "%") {
		return nil, errEndpoint
	}
	if u.Port() != "" {
		p, err := strconv.Atoi(u.Port())
		if err != nil || p < 1 || p > 65535 {
			return nil, errEndpoint
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return nil, errEndpoint
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	domain := func(s string) bool { return host == s || strings.HasSuffix(host, "."+s) }
	switch id {
	case "kick":
		// The creator lookup returns an RTMPS server, never a combined
		// publish URL. Keep the key separate from the application path.
		if u.Scheme != "rtmps" || (u.Port() != "" && u.Port() != "443") ||
			!strings.HasSuffix(host, ".global-contribute.live-video.net") ||
			strings.TrimSuffix(u.EscapedPath(), "/") != "/app" ||
			u.RawQuery != "" || u.ForceQuery || key == "" || strings.ContainsAny(key, "/?") {
			return nil, errEndpoint
		}
	case "cime":
		// The official API supplies a key only. Never attach it to a
		// generic custom target or a user-supplied signed URL.
		path := strings.TrimSuffix(u.EscapedPath(), "/")
		if !ciServer.MatchString(host) || u.Hostname() != host || u.RawQuery != "" || u.ForceQuery || strings.Contains(base, "#") ||
			(path != "/app" && !(path == "/live" && domain("ci.me"))) ||
			(u.Port() != "" && !(u.Scheme == "rtmps" && u.Port() == "443" || u.Scheme == "rtmp" && u.Port() == "1935")) ||
			key == "" || strings.ContainsAny(key, "/?#") || strings.IndexFunc(key, unicode.IsSpace) >= 0 {
			return nil, errEndpoint
		}
	case "chzzk":
		if base != ChzzkServer || key == "" || strings.ContainsAny(key, "/?") {
			return nil, errEndpoint
		}
	case "twitcasting":
		if !strings.HasSuffix(host, ".twitcasting.tv") {
			return nil, errEndpoint
		}
	case "youtube":
		if !domain("rtmp.youtube.com") && !domain("rtmps.youtube.com") {
			return nil, errEndpoint
		}
	case "twitch":
		if !domain("live-video.net") && !domain("live.twitch.tv") && !(strings.HasPrefix(host, "live-") && domain("twitch.tv")) {
			return nil, errEndpoint
		}
	case "bilibili":
		if !domain("bilivideo.com") && !domain("bilivideo.net") && !domain("live.bilibili.com") {
			return nil, errEndpoint
		}
	case "generic":
	default:
		if !config.IsCustomID(id) {
			return nil, errEndpoint
		}
	}
	if domain("localhost") {
		return nil, errPrivate
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !publicIP(ip) {
			return nil, errPrivate
		}
		if ip.Is6() && u.Port() == "" {
			port := "1935"
			if u.Scheme == "rtmps" {
				port = "443"
			}
			u.Host = net.JoinHostPort(host, port)
		}
	}
	// gortmplib uses the URL fragment as RTMP's separate publish stream name.
	// Keep provider-signed queries byte-for-byte, including escapes and ordering.
	if key == "" {
		path := u.EscapedPath()
		idx := strings.LastIndex(path, "/")
		if idx <= 0 || idx == len(path)-1 {
			return nil, errEndpoint
		}
		key = path[idx+1:]
		if u.RawQuery != "" {
			key += "?" + u.RawQuery
			u.RawQuery = ""
		}
		u.RawPath = path[:idx]
		u.Path, err = url.PathUnescape(u.RawPath)
		if err != nil {
			return nil, errEndpoint
		}
	} else {
		u.Path = strings.TrimRight(u.Path, "/")
		u.RawPath = strings.TrimRight(u.RawPath, "/")
	}
	if strings.Trim(u.Path, "/") == "" || strings.HasPrefix(key, "/") || strings.ContainsAny(key, "# \t") {
		return nil, errEndpoint
	}
	u.Fragment = key
	return u, nil
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, network := range nonPublic {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

// IsGlobalUnicast also includes shared, reserved, documentation and transition
// ranges. Restrict operator-supplied destinations to native public addresses.
var nonPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "::/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errEndpoint
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	machine := make(map[netip.Addr]bool)
	for _, a := range local {
		if prefix, err := netip.ParsePrefix(a.String()); err == nil {
			machine[prefix.Addr().Unmap()] = true
		}
	}
	// Pin each dial to a checked answer; do not ask a second resolver to dial the hostname.
	for _, ip := range ips {
		if !publicIP(ip) || machine[ip.Unmap()] {
			return nil, errPrivate
		}
	}
	var dialer net.Dialer
	last := errors.New("没有可用的推流地址")
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}
