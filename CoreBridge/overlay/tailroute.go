package netproxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
)

type IOSTailRoute struct {
	Names  map[string]netip.Addr
	Routes []netip.Prefix
	Suffix string
	Exit   bool
	Dial   func(context.Context, string, string) (net.Conn, error)
}

var iosTail atomic.Pointer[IOSTailRoute]
var iosTailIPv4 = netip.MustParsePrefix("100.64.0.0/10")
var iosTailIPv6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")

func IOSSetTailRoute(next *IOSTailRoute) {
	iosTail.Store(next)
}

func (t *IOSTailRoute) Match(target string) (string, bool) {
	if t == nil {
		return target, false
	}
	host := strings.TrimSuffix(strings.ToLower(target), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return target, false
	}
	if ip, ok := t.Names[host]; ok {
		return ip.String(), true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsLoopback() {
			return target, false
		}
		if iosTailIPv4.Contains(ip) || iosTailIPv6.Contains(ip) {
			return ip.String(), true
		}
		for _, subnet := range t.Routes {
			if subnet.Bits() > 0 && subnet.Contains(ip) {
				return ip.String(), true
			}
		}
	}
	return host, t.Exit || strings.HasSuffix(host, ".ts.net") || (t.Suffix != "" && strings.HasSuffix(host, "."+t.Suffix))
}

func iosTailChoice(req *http.Request, choice string) *IOSTailRoute {
	t := iosTail.Load()
	if t == nil || choice != "" && choice != "direct" && choice != "system" {
		return nil
	}
	if _, ok := t.Match(req.URL.Hostname()); ok {
		return t
	}
	return nil
}

func (t *IOSTailRoute) connect(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	resolved, matches := t.Match(host)
	if !matches || t.Dial == nil || iosTail.Load() != t {
		return nil, errors.New("Tailscale route unavailable")
	}
	return t.Dial(ctx, network, net.JoinHostPort(resolved, port))
}

func (t *IOSTailRoute) install(tr *http.Transport) {
	tr.Proxy = nil
	tr.DialContext = t.connect
	tr.DialTLS = nil
	tr.DialTLSContext = nil
	tr.TLSNextProto = nil
}
