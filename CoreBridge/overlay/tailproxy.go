package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	tailProxyConnections = 48
	tailProxyHandshake   = 8 * time.Second
	tailProxyDialTimeout = 15 * time.Second
	tailProxyIdle        = 5 * time.Minute
	tailProxyByteLimit   = 1 << 30
)

type tailProxyInfo struct {
	Port     uint16 `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type tailProxy struct {
	listener *net.TCPListener
	info     tailProxyInfo
	dial     func(context.Context, string, string) (net.Conn, error)
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func startTailProxy(dial func(context.Context, string, string) (net.Conn, error)) (*tailProxy, error) {
	if dial == nil {
		return nil, errors.New("missing proxy dialer")
	}
	var secret [64]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &tailProxy{
		listener: listener, dial: dial, ctx: ctx, cancel: cancel,
		info: tailProxyInfo{
			Port:     listener.Addr().(*net.TCPAddr).AddrPort().Port(),
			Username: hex.EncodeToString(secret[:32]),
			Password: hex.EncodeToString(secret[32:]),
		},
	}
	p.wg.Add(1)
	go p.accept()
	return p, nil
}

func (p *tailProxy) Info() string {
	if p.ctx.Err() != nil {
		return "null"
	}
	data, _ := json.Marshal(p.info)
	return string(data)
}

func (p *tailProxy) Close() {
	p.cancel()
	p.listener.Close()
	p.wg.Wait()
}

func (p *tailProxy) accept() {
	defer p.wg.Done()
	defer p.cancel()
	defer p.listener.Close()
	slots := make(chan struct{}, tailProxyConnections)
	for {
		c, err := p.listener.AcceptTCP()
		if err != nil {
			if errors.Is(err, net.ErrClosed) || p.ctx.Err() != nil {
				return
			}
			select {
			case <-p.ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		if !c.RemoteAddr().(*net.TCPAddr).IP.IsLoopback() {
			c.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			p.wg.Add(1)
			go func() {
				defer p.wg.Done()
				defer func() { <-slots }()
				p.serve(c)
			}()
		default:
			c.Close()
		}
	}
}

func (p *tailProxy) authenticate(c net.Conn) bool {
	var header [2]byte
	if _, err := io.ReadFull(c, header[:]); err != nil || header[0] != 5 || header[1] == 0 {
		return false
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return false
	}
	method := byte(255)
	for _, m := range methods {
		if m == 2 {
			method = 2
			break
		}
	}
	if _, err := c.Write([]byte{5, method}); err != nil || method != 2 {
		return false
	}
	if _, err := io.ReadFull(c, header[:]); err != nil || header[0] != 1 {
		return false
	}
	user := make([]byte, int(header[1])+1)
	if _, err := io.ReadFull(c, user); err != nil {
		return false
	}
	password := make([]byte, int(user[len(user)-1]))
	if _, err := io.ReadFull(c, password); err != nil {
		return false
	}
	ok := subtle.ConstantTimeCompare(user[:len(user)-1], []byte(p.info.Username)) & subtle.ConstantTimeCompare(password, []byte(p.info.Password))
	_, err := c.Write([]byte{1, byte(1 - ok)})
	return err == nil && ok == 1
}

func tailProxyReply(c net.Conn, code byte) error {
	_, err := c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0})
	return err
}

func (p *tailProxy) serve(c *net.TCPConn) {
	defer c.Close()
	stop := context.AfterFunc(p.ctx, func() { c.Close() })
	defer stop()
	if c.SetDeadline(time.Now().Add(tailProxyHandshake)) != nil || !p.authenticate(c) {
		return
	}
	dst, code := tailProxyDestination(c)
	if code != 0 {
		tailProxyReply(c, code)
		return
	}
	if c.SetDeadline(time.Now().Add(tailProxyDialTimeout+tailProxyHandshake)) != nil {
		return
	}
	ctx, cancel := context.WithTimeout(p.ctx, tailProxyDialTimeout)
	up, err := p.dial(ctx, "tcp", dst)
	cancel()
	if up != nil {
		defer up.Close()
	}
	if p.ctx.Err() != nil {
		return
	}
	if err != nil || up == nil || up.RemoteAddr() == nil {
		tailProxyReply(c, 5)
		return
	}
	remote, err := netip.ParseAddrPort(up.RemoteAddr().String())
	if err != nil || !tailProxyAllowedIP(remote.Addr()) {
		tailProxyReply(c, 2)
		return
	}
	if p.ctx.Err() != nil || tailProxyReply(c, 0) != nil || c.SetDeadline(time.Time{}) != nil {
		return
	}
	closeBoth := func() { c.Close(); up.Close() }
	interrupt := context.AfterFunc(p.ctx, closeBoth)
	defer interrupt()
	idle := time.AfterFunc(tailProxyIdle, closeBoth)
	defer idle.Stop()
	done := make(chan struct{})
	pipe := func(dst, src net.Conn) {
		n, err := io.CopyN(tailProxyWriter{dst, idle}, src, tailProxyByteLimit)
		if half, ok := dst.(interface{ CloseWrite() error }); ok && err == io.EOF && n < tailProxyByteLimit && half.CloseWrite() == nil {
			return
		}
		closeBoth()
	}
	go func() { defer close(done); pipe(up, c) }()
	pipe(c, up)
	<-done
}

type tailProxyWriter struct {
	out  io.Writer
	idle *time.Timer
}

func (w tailProxyWriter) Write(data []byte) (int, error) {
	n, err := w.out.Write(data)
	if n > 0 {
		w.idle.Reset(tailProxyIdle)
	}
	return n, err
}
