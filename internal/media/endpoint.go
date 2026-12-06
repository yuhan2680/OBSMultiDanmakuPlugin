package media

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

var errEndpoint = errors.New("请输入该平台控制台提供的 RTMP(S) 推流地址和密钥")
var errPrivate = errors.New("推流目标必须解析到公网地址")

func ValidateTarget(id, baseURL, key string) error {
	_, err := targetURL(id, baseURL, key)
	return err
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
		return nil, errEndpoint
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
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast()
}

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
