package plugin

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIOSNPMNodeTLSPolicy(t *testing.T) {
	config, err := mobileTLSConfig(`{"servername":"example.com"}`)
	if err != nil || config.RootCAs != nil || config.InsecureSkipVerify || config.MinVersion != tls.VersionTLS12 || config.MaxVersion != tls.VersionTLS13 {
		t.Fatalf("unexpected TLS defaults: %v", err)
	}
	for _, raw := range []string{
		`{}`, `{"servername":""}`, `{"servername":"a..test"}`, `{"servername":"*.test"}`,
		`{"servername":"example.com","rejectUnauthorized":false}`,
		`{"servername":"example.com","ca":[]}`, `{"servername":"example.com","checkServerIdentity":true}`,
		`{"servername":"example.com","minVersion":"TLSv1"}`, `{"servername":"example.com","maxVersion":"TLSv1.1"}`,
		`{"servername":"example.com","minVersion":"TLSv1.3","maxVersion":"TLSv1.2"}`,
		`{"servername":"example.com","ALPNProtocols":[""]}`,
	} {
		if _, err := mobileTLSConfig(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestIOSNPMNodeTLSHandshake(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS.ServerName != "example.com" || r.TLS.NegotiatedProtocol != "http/1.1" {
			t.Error("SNI or ALPN not negotiated")
		}
		io.WriteString(w, "test reply")
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	defer server.Close()
	for _, row := range []struct {
		name, host, want string
		trusted          bool
	}{
		{"unknown-cert", "example.com", "UNABLE_TO_VERIFY_LEAF_SIGNATURE", false},
		{"wrong-host", "other.invalid", "ERR_TLS_CERT_ALTNAME_INVALID", true},
		{"verified", "example.com", "", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cfg, err := mobileTLSConfig(`{"servername":"` + row.host + `","ALPNProtocols":["http/1.1"]}`)
			if err != nil {
				t.Fatal(err)
			}
			if row.trusted {
				cfg.RootCAs = x509.NewCertPool()
				cfg.RootCAs.AddCert(server.Certificate())
			}
			peer, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer peer.Close()
			peer.SetDeadline(time.Now().Add(10 * time.Second))
			client, err := newMobileTLSClient(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer client.shutdown()
			if client.step(ctx, "write", []byte("early")) == nil {
				t.Fatal("plaintext before authentication")
			}
			secure := false
			var reply strings.Builder
			for rounds := 0; rounds < 100; rounds++ {
				for len(client.events) != 0 {
					event := client.events[0]
					client.events = client.events[1:]
					switch event.Type {
					case "send":
						b, err := hex.DecodeString(event.Data)
						if err != nil || bytes.Contains(b, []byte("GET /")) {
							t.Fatal("bad TLS record")
						}
						if _, err = peer.Write(b); err != nil {
							t.Fatal(err)
						}
					case "secure":
						if secure || row.want != "" || event.ALPN != "http/1.1" || event.Cipher == "" || event.Protocol != "TLSv1.3" {
							t.Fatalf("bad handshake %+v", event)
						}
						secure = true
						if err := client.step(ctx, "write", []byte("GET / HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n\r\n")); err != nil {
							t.Fatal(err)
						}
					case "data":
						if !secure {
							t.Fatal("early data")
						}
						b, err := hex.DecodeString(event.Data)
						if err != nil {
							t.Fatal(err)
						}
						reply.Write(b)
					case "end":
						if !secure || !strings.HasSuffix(reply.String(), "test reply") || client.step(ctx, "end", nil) != nil {
							t.Fatal("incomplete exchange")
						}
						return
					case "error":
						if secure || event.Data != row.want {
							t.Fatalf("TLS failure %s, expected %s", event.Data, row.want)
						}
						return
					default:
						t.Fatalf("unexpected event %q", event.Type)
					}
				}
				buf := make([]byte, 4096)
				n, err := peer.Read(buf)
				if err != nil {
					t.Fatal(err)
				}
				if err = client.step(ctx, "input", buf[:n]); err != nil {
					t.Fatal(err)
				}
			}
			t.Fatal("TLS client stalled")
		})
	}
}

func TestIOSNPMNodeTLSCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg, err := mobileTLSConfig(`{"servername":"localhost"}`)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newMobileTLSClient(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if client.step(ctx, "input", []byte{0}) != context.Canceled {
		t.Fatal("ignored cancellation")
	}
	client.shutdown()
	client.shutdown()
}
