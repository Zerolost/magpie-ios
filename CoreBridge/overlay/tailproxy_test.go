package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"
)

type tailProxyTestConn struct {
	net.Conn
	remote net.Addr
}

func (c tailProxyTestConn) RemoteAddr() net.Addr { return c.remote }

func tailProxyExchange(t *testing.T, c net.Conn, request, reply []byte) {
	t.Helper()
	if _, err := c.Write(request); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(reply))
	if _, err := io.ReadFull(c, got); err != nil || !bytes.Equal(got, reply) {
		t.Fatal("unexpected SOCKS5 response", err)
	}
}

func TestTailProxySession(t *testing.T) {
	peer, target := net.Pipe()
	defer peer.Close()
	defer target.Close()
	dials := make(chan string, 2)
	p, err := startTailProxy(func(ctx context.Context, network, address string) (net.Conn, error) {
		dials <- network + " " + address
		return tailProxyTestConn{target, &net.TCPAddr{IP: net.IPv4(100, 64, 1, 2), Port: 443}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var info struct {
		Port     int    `json:"port"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if json.Unmarshal([]byte(p.Info()), &info) != nil || info.Port < 1024 || len(info.Username) != 64 || len(info.Password) != 64 || info.Username == info.Password {
		t.Fatal("invalid ephemeral endpoint")
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(info.Port))
	connect := func() net.Conn {
		t.Helper()
		client, err := net.DialTimeout("tcp4", address, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { client.Close() })
		client.SetDeadline(time.Now().Add(3 * time.Second))
		return client
	}
	auth := []byte("\x01\x40" + info.Username + "\x40" + info.Password)
	noAuth := connect()
	tailProxyExchange(t, noAuth, []byte{5, 1, 0}, []byte{5, 255})
	wrong := connect()
	tailProxyExchange(t, wrong, []byte{5, 1, 2}, []byte{5, 2})
	invalid := bytes.Clone(auth)
	invalid[len(invalid)-1] ^= 1
	tailProxyExchange(t, wrong, invalid, []byte{1, 1})
	login := func() net.Conn {
		client := connect()
		tailProxyExchange(t, client, []byte{5, 2, 0, 2}, []byte{5, 2})
		tailProxyExchange(t, client, auth, []byte{1, 0})
		return client
	}
	for _, cmd := range []byte{2, 3} {
		tailProxyExchange(t, login(), []byte{5, cmd, 0, 1, 100, 64, 1, 2, 1, 187}, []byte{5, 7})
	}
	tailProxyExchange(t, login(), []byte{5, 1, 0, 1, 127, 0, 0, 1, 1, 187}, []byte{5, 2})
	tailProxyExchange(t, login(), []byte{5, 1, 0, 1, 100, 64, 1, 2, 0, 0}, []byte{5, 2})
	if len(dials) != 0 {
		t.Fatal("invalid request reached dialer")
	}
	client := login()
	peer.SetDeadline(time.Now().Add(3 * time.Second))
	tailProxyExchange(t, client, []byte("\x05\x01\x00\x03\x04Node\x01\xbbhi"), []byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	if <-dials != "tcp node:443" {
		t.Fatal("unexpected destination")
	}
	var buf [2]byte
	if _, err := io.ReadFull(peer, buf[:]); err != nil || string(buf[:]) != "hi" {
		t.Fatal("upload", err)
	}
	if _, err := peer.Write([]byte("OK")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(client, buf[:]); err != nil || string(buf[:]) != "OK" {
		t.Fatal("download", err)
	}
	half := connect()
	p.Close()
	for _, c := range []net.Conn{client, peer, half} {
		if _, err := c.Read(buf[:]); err == nil || isTailTestTimeout(err) {
			t.Fatal("connection not closed")
		}
	}
	if p.Info() != "null" {
		t.Fatal("credentials exposed after shutdown")
	}
}

func isTailTestTimeout(err error) bool {
	n, ok := err.(net.Error)
	return ok && n.Timeout()
}

func TestTailProxyDestinations(t *testing.T) {
	for _, name := range []string{"localhost", "Foo.LocalHost.", "169.254.169.254", "0x7f.1", "127.1", "2130706433", "metadata.google.internal.", "me@peer", "a..b", "a\x00b", "a:80", "-a", ""} {
		if _, ok := tailProxyHost(name); ok {
			t.Errorf("allowed %q", name)
		}
	}
	for _, raw := range []string{"0.1.2.3", "127.0.0.1", "::1", "::ffff:127.1.2.3", "::", "fe80::1", "224.0.0.1", "100.100.100.200", "100.100.100.100", "64:ff9b::7f00:1", "fd00:ec2::254", "169.254.169.254"} {
		if tailProxyAllowedIP(netip.MustParseAddr(raw)) {
			t.Errorf("allowed %q", raw)
		}
	}
	for _, raw := range []string{"100.64.0.10", "fd7a:115c:a1e0::1", "192.168.1.20", "node", "node.my-net.ts.net.", "www.example.org"} {
		if _, ok := tailProxyHost(raw); !ok {
			t.Errorf("denied %q", raw)
		}
	}
}
