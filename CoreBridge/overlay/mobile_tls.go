package plugin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
)

type mobileTLSOptions struct {
	ServerName string   `json:"servername"`
	ALPN       []string `json:"ALPNProtocols"`
	Min        string   `json:"minVersion"`
	Max        string   `json:"maxVersion"`
}

var mobileTLSLabel = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
})

func mobileTLSConfig(raw string) (*tls.Config, error) {
	var opt mobileTLSOptions
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 4096 || decoder.Decode(&opt) != nil || decoder.Decode(&struct{}{}) != io.EOF || len(opt.ServerName) > 253 || len(opt.ALPN) > 16 {
		return nil, errors.New("EINVAL")
	}
	for _, label := range strings.Split(opt.ServerName, ".") {
		if !mobileTLSLabel().MatchString(label) {
			return nil, errors.New("EINVAL")
		}
	}
	for _, name := range opt.ALPN {
		if len(name) < 1 || len(name) > 255 || strings.ContainsAny(name, "\r\n\x00") {
			return nil, errors.New("EINVAL")
		}
	}
	versions := map[string]uint16{"TLSv1.2": tls.VersionTLS12, "TLSv1.3": tls.VersionTLS13}
	if opt.Min == "" {
		opt.Min = "TLSv1.2"
	}
	if opt.Max == "" {
		opt.Max = "TLSv1.3"
	}
	if versions[opt.Min] == 0 || versions[opt.Max] < versions[opt.Min] {
		return nil, errors.New("EINVAL")
	}
	return &tls.Config{ServerName: opt.ServerName, NextProtos: opt.ALPN, MinVersion: versions[opt.Min], MaxVersion: versions[opt.Max]}, nil
}

type mobileTLSEvent struct {
	Type     string `json:"type"`
	Data     string `json:"data,omitempty"`
	Protocol string `json:"protocol,omitempty"`
	Cipher   string `json:"cipher,omitempty"`
	ALPN     string `json:"alpn,omitempty"`
}

type mobileTLSClient struct {
	conn             *tls.Conn
	input            chan []byte
	idle, done, stop chan struct{}
	once             sync.Once
	pending          []byte
	events           []mobileTLSEvent
	ready, ended     bool
}

func (c *mobileTLSClient) LocalAddr() net.Addr              { return nil }
func (c *mobileTLSClient) RemoteAddr() net.Addr             { return nil }
func (c *mobileTLSClient) SetDeadline(time.Time) error      { return errors.ErrUnsupported }
func (c *mobileTLSClient) SetReadDeadline(time.Time) error  { return errors.ErrUnsupported }
func (c *mobileTLSClient) SetWriteDeadline(time.Time) error { return errors.ErrUnsupported }
func (c *mobileTLSClient) Close() error {
	c.once.Do(func() { close(c.stop) })
	return nil
}

func (c *mobileTLSClient) shutdown() {
	c.Close()
	<-c.done
}

func (c *mobileTLSClient) Read(b []byte) (int, error) {
	if len(c.pending) == 0 {
		select {
		case <-c.stop:
			return 0, net.ErrClosed
		case c.idle <- struct{}{}:
		}
		select {
		case <-c.stop:
			return 0, net.ErrClosed
		case c.pending = <-c.input:
			if len(c.pending) == 0 {
				return 0, io.EOF
			}
		}
	}
	n := copy(b, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func (c *mobileTLSClient) Write(data []byte) (int, error) {
	c.events = append(c.events, mobileTLSEvent{Type: "send", Data: hex.EncodeToString(data)})
	return len(data), nil
}

func mobileTLSError(err error) string {
	var hostname x509.HostnameError
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	switch {
	case errors.As(err, &hostname):
		return "ERR_TLS_CERT_ALTNAME_INVALID"
	case errors.As(err, &unknown):
		return "UNABLE_TO_VERIFY_LEAF_SIGNATURE"
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "CERT_HAS_EXPIRED"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "ECONNRESET"
	}
	return "EPROTO"
}

func (c *mobileTLSClient) serve() {
	defer close(c.done)
	if err := c.conn.Handshake(); err != nil {
		c.events = append(c.events, mobileTLSEvent{Type: "error", Data: mobileTLSError(err)})
		return
	}
	state := c.conn.ConnectionState()
	c.ready = true
	version := "TLSv1.2"
	if state.Version == tls.VersionTLS13 {
		version = "TLSv1.3"
	}
	c.events = append(c.events, mobileTLSEvent{Type: "secure", Protocol: version, Cipher: tls.CipherSuiteName(state.CipherSuite), ALPN: state.NegotiatedProtocol})
	buf := make([]byte, 16384)
	for {
		n, err := c.conn.Read(buf)
		if n > 0 {
			c.events = append(c.events, mobileTLSEvent{Type: "data", Data: hex.EncodeToString(buf[:n])})
		}
		if err == io.EOF {
			c.events = append(c.events, mobileTLSEvent{Type: "end"})
			return
		}
		if err != nil {
			c.events = append(c.events, mobileTLSEvent{Type: "error", Data: mobileTLSError(err)})
			return
		}
	}
}

func (c *mobileTLSClient) wait(ctx context.Context) error {
	select {
	case <-c.done:
	case <-c.idle:
	case <-ctx.Done():
		c.shutdown()
		return ctx.Err()
	}
	return nil
}

func newMobileTLSClient(ctx context.Context, config *tls.Config) (*mobileTLSClient, error) {
	c := &mobileTLSClient{
		input: make(chan []byte), idle: make(chan struct{}),
		done: make(chan struct{}), stop: make(chan struct{}),
	}
	c.conn = tls.Client(c, config)
	go c.serve()
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *mobileTLSClient) step(ctx context.Context, op string, data []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch op {
	case "input", "eof":
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.done:
			return net.ErrClosed
		case c.input <- data:
		}
		return c.wait(ctx)
	case "write", "end":
		if !c.ready || c.ended {
			return net.ErrClosed
		}
		if op == "end" {
			c.ended = true
			return c.conn.CloseWrite()
		}
		_, err := c.conn.Write(data)
		return err
	}
	return errors.ErrUnsupported
}
