package main

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
)

var tailProxyDenied = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("100.100.100.100/32"),
	netip.MustParsePrefix("100.100.100.200/32"),
	netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
	netip.MustParsePrefix("fd00:ec2::23/128"),
	netip.MustParsePrefix("fd7a:115c:a1e0::53/128"),
}

var tailProxyNAT64 = netip.MustParsePrefix("64:ff9b::/96")

func tailProxyAllowedIP(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if tailProxyNAT64.Contains(ip) {
		v6 := ip.As16()
		ip = netip.AddrFrom4([4]byte(v6[12:]))
	}
	if !ip.IsGlobalUnicast() || ip.IsLoopback() {
		return false
	}
	for _, prefix := range tailProxyDenied {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func tailProxyDirect(ctx context.Context, network, address string) (net.Conn, error) {
	if network != "tcp" {
		return nil, syscall.EACCES
	}
	dialer := net.Dialer{Control: func(_, resolved string, _ syscall.RawConn) error {
		addr, err := netip.ParseAddrPort(resolved)
		if err != nil || addr.Port() == 0 || !tailProxyAllowedIP(addr.Addr()) {
			return syscall.EACCES
		}
		return nil
	}}
	return dialer.DialContext(ctx, network, address)
}

func tailProxyHost(raw string) (string, bool) {
	host := strings.TrimSuffix(raw, ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().String(), tailProxyAllowedIP(ip)
	}
	if host == "" || len(host) > 253 {
		return "", false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for _, c := range label {
			if c != '-' && !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') {
				return "", false
			}
		}
	}
	host = strings.ToLower(host)
	last := host[strings.LastIndexByte(host, '.')+1:]
	if strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x") && strings.Trim(last[2:], "0123456789abcdef") == "" {
		return "", false
	}
	for _, name := range []string{"localhost", "localhost.localdomain", "ip6-localhost", "ip6-loopback", "metadata", "metadata.google.internal", "metadata.goog", "metadata.internal", "metadata.azure.internal", "metadata.tencentyun.com", "metadata.packet.net", "metadata.platformequinix.com", "instance-data", "instance-data.ec2.internal"} {
		if host == name || strings.HasSuffix(host, "."+name) {
			return "", false
		}
	}
	return host, true
}

func tailProxyDestination(r io.Reader) (string, byte) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || header[0] != 5 || header[2] != 0 {
		return "", 1
	}
	if header[1] != 1 {
		return "", 7
	}
	var size int
	switch header[3] {
	case 1:
		size = 4
	case 4:
		size = 16
	case 3:
		if _, err := io.ReadFull(r, header[:1]); err != nil || header[0] == 0 {
			return "", 8
		}
		size = int(header[0])
	default:
		return "", 8
	}
	data := make([]byte, size+2)
	if _, err := io.ReadFull(r, data); err != nil {
		return "", 1
	}
	port := binary.BigEndian.Uint16(data[size:])
	if port == 0 {
		return "", 2
	}
	var host string
	if header[3] == 3 {
		host = string(data[:size])
	} else {
		ip, ok := netip.AddrFromSlice(data[:size])
		if !ok {
			return "", 8
		}
		host = ip.String()
	}
	host, ok := tailProxyHost(host)
	if !ok {
		return "", 2
	}
	return net.JoinHostPort(host, strconv.Itoa(int(port))), 0
}
