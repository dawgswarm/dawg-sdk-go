package dawgsdk

import (
	"fmt"
	"net/url"
	"strings"
)

// Proxy describes an upstream proxy the cloud browser should route through.
// Either build directly or use [ParseProxyURL].
type Proxy struct {
	Server   string // e.g. "socks5://host:port" or "http://host:port"
	Username string // optional
	Password string // optional
}

// ParseProxyURL parses a proxy URL of the form "scheme://[user:pass@]host:port"
// into a Proxy. Auth is optional; when present it is stripped from Server and
// moved into Username/Password.
//
//	ParseProxyURL("socks5://u:p@1.2.3.4:1080") →
//	    Proxy{Server: "socks5://1.2.3.4:1080", Username: "u", Password: "p"}
//
//	ParseProxyURL("http://1.2.3.4:8080") →
//	    Proxy{Server: "http://1.2.3.4:8080"}
func ParseProxyURL(raw string) (Proxy, error) {
	if raw == "" {
		return Proxy{}, fmt.Errorf("dawgsdk: empty proxy URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Proxy{}, fmt.Errorf("dawgsdk: parse proxy URL: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return Proxy{}, fmt.Errorf("dawgsdk: proxy URL %q must include scheme and host", raw)
	}
	p := Proxy{Server: raw}
	if u.User != nil {
		p.Username = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			p.Password = pw
		}
		stripped := *u
		stripped.User = nil
		p.Server = stripped.String()
	}
	p.Server = strings.TrimRight(p.Server, "/")
	return p, nil
}

func (p Proxy) toPayload() map[string]string {
	out := map[string]string{"server": p.Server}
	if p.Username != "" {
		out["username"] = p.Username
	}
	if p.Password != "" {
		out["password"] = p.Password
	}
	return out
}

// Geo pins the browser's apparent location. Use [GeoSlug] or [GeoCoords] to
// construct.
type Geo struct {
	Slug string
	Lat  float64
	Lon  float64

	usesCoords bool
}

// GeoSlug returns a Geo selecting a server-known city by slug, e.g. "moskva".
func GeoSlug(slug string) Geo {
	return Geo{Slug: slug}
}

// GeoCoords returns a Geo with explicit coordinates.
func GeoCoords(lat, lon float64) Geo {
	return Geo{Lat: lat, Lon: lon, usesCoords: true}
}

func (g Geo) toPayload() map[string]any {
	if g.usesCoords || g.Slug == "" {
		return map[string]any{"lat": g.Lat, "lon": g.Lon}
	}
	return map[string]any{"slug": g.Slug}
}
