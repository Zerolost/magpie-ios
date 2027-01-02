package main

import "C"

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yetone/magpie/internal/gui"
	"github.com/yetone/magpie/internal/netproxy"
	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
)

type tailSettings struct {
	Hostname     string `json:"hostname"`
	ControlURL   string `json:"controlURL"`
	AcceptRoutes bool   `json:"acceptRoutes"`
	ExitNode     string `json:"exitNode"`
	SharePort    int    `json:"sharePort"`
}
type tailRequest struct {
	tailSettings
	Op      string `json:"op"`
	Peer    string `json:"peer"`
	AuthKey string `json:"authKey"`
}
type tailPeer struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	DNS    string       `json:"dns"`
	OS     string       `json:"os"`
	IPs    []netip.Addr `json:"ips"`
	Online bool         `json:"online"`
	Exit   bool         `json:"exit"`
}
type tailStatus struct {
	tailSettings
	State     string          `json:"state"`
	AuthURL   string          `json:"authURL,omitempty"`
	Network   string          `json:"tailnet,omitempty"`
	Addresses []netip.Addr    `json:"ips"`
	Peers     []tailPeer      `json:"peers"`
	Health    []string        `json:"health"`
	Version   string          `json:"version"`
	Ping      string          `json:"ping,omitempty"`
	Proxy     json.RawMessage `json:"proxy,omitempty"`
	Error     string          `json:"error,omitempty"`
}
type tailRuntime struct {
	sync.Mutex
	server  *tsnet.Server
	client  *local.Client
	cfg     tailSettings
	applied bool
	share   *sharedListener
	proxy   *tailProxy
	route   atomic.Pointer[netproxy.IOSTailRoute]
}

var phoneTail tailRuntime
var tailCurrentShare atomic.Pointer[sharedListener]
var tailName = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func (c tailSettings) valid() bool {
	if !tailName.MatchString(c.Hostname) || len(c.ExitNode) > 128 || c.SharePort != 0 && (c.SharePort < 1024 || c.SharePort > 65535) {
		return false
	}
	if c.ControlURL == "" {
		return true
	}
	u, e := url.Parse(c.ControlURL)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !strings.Contains(c.ControlURL, "\\")
}
func (r *tailRuntime) stopShare() {
	if r.share != nil {
		tailCurrentShare.CompareAndSwap(r.share, nil)
		r.share.socket.Close()
		r.share.server.Close()
		r.share = nil
	}
	r.cfg.SharePort = 0
}
func (r *tailRuntime) shutdown() {
	r.stopShare()
	netproxy.IOSSetTailRoute(nil)
	r.route.Store(nil)
	if r.proxy != nil {
		r.proxy.Close()
		r.proxy = nil
	}
	if r.server != nil {
		r.server.Close()
	}
	r.server = nil
	r.client = nil
	r.applied = false
}
func (r *tailRuntime) connect(root string, req tailRequest) error {
	if !filepath.IsAbs(root) || root == "/" || !req.valid() || len(req.AuthKey) > 4096 || req.SharePort != 0 {
		return errors.New("请检查 Tailscale 连接设置。")
	}
	if r.server != nil {
		return errors.New("请先断开现有连接。")
	}
	dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(req.ControlURL))))
	silent := func(string, ...any) {}
	s := &tsnet.Server{Dir: dir, Hostname: req.Hostname, ControlURL: req.ControlURL, AuthKey: req.AuthKey, UserLogf: silent, Logf: silent}
	if err := s.Start(); err != nil {
		return errors.New("Tailscale 节点启动失败，请检查授权及网络设置。")
	}
	c, err := s.LocalClient()
	if err != nil {
		s.Close()
		return errors.New("无法连接本机 Tailscale 节点。")
	}
	r.server = s
	r.client = c
	r.cfg = req.tailSettings
	r.applied = false
	netproxy.IOSSetTailRoute(&netproxy.IOSTailRoute{Exit: r.cfg.ExitNode != ""})
	return nil
}
func (r *tailRuntime) listen(port int) (*sharedListener, error) {
	if port == 0 {
		return nil, nil
	}
	runtimeLock.Lock()
	defer runtimeLock.Unlock()
	gw := gui.ServedGateway()
	if runtimeWeb == nil || gw == nil || localAddress() == "" || !keyAvailable() {
		return nil, errors.New("请先启动本机网关并启用 API 密钥。")
	}
	ip, _ := r.server.TailscaleIPs()
	if !ip.Is4() {
		return nil, errors.New("等待节点分配 IPv4 地址。")
	}
	ln, err := r.server.Listen("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return nil, errors.New("私网端口不可用。")
	}
	shared, err := newShare(ln, ip.String(), gw)
	if err != nil {
		ln.Close()
		return nil, err
	}
	return shared, nil
}
func (r *tailRuntime) configure(ctx context.Context, c tailSettings, st *ipnstate.Status) error {
	if !c.valid() || c.ControlURL != r.cfg.ControlURL {
		return errors.New("请检查主机名与端口，更换控制服务器请先断开。")
	}
	if c.ExitNode != "" {
		found := false
		for _, p := range st.Peer {
			if p != nil && string(p.ID) == c.ExitNode && p.ExitNodeOption {
				found = true
				break
			}
		}
		if !found {
			return errors.New("所选出口节点已不可用，请重新选择。")
		}
	}
	change := c.SharePort != r.cfg.SharePort
	var candidate *sharedListener
	var err error
	if change {
		candidate, err = r.listen(c.SharePort)
		if err != nil {
			return err
		}
	}
	prefs := &ipn.MaskedPrefs{RouteAllSet: true, HostnameSet: true, ExitNodeIDSet: true, ExitNodeIPSet: true}
	prefs.RouteAll = c.AcceptRoutes
	prefs.ExitNodeID = tailcfg.StableNodeID(c.ExitNode)
	prefs.Hostname = c.Hostname
	if _, err = r.client.EditPrefs(ctx, prefs); err != nil {
		if candidate != nil {
			candidate.socket.Close()
		}
		return errors.New("Tailscale 未接受新的路由设置。")
	}
	if change {
		r.stopShare()
		r.share = candidate
		if candidate != nil {
			tailCurrentShare.Store(candidate)
			go candidate.serve()
		}
	}
	r.cfg = c
	r.applied = true
	return nil
}
func tailSnapshot(st *ipnstate.Status, c tailSettings) (tailStatus, *netproxy.IOSTailRoute) {
	out := tailStatus{tailSettings: c, State: st.BackendState, Addresses: st.TailscaleIPs, Health: st.Health, Version: tsnet.MagpieVersion}
	if st.BackendState == "NeedsLogin" || st.BackendState == "Starting" {
		if u, e := url.Parse(st.AuthURL); e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil {
			out.AuthURL = st.AuthURL
		}
	}
	route := &netproxy.IOSTailRoute{Names: make(map[string]netip.Addr), Exit: c.ExitNode != ""}
	if n := st.CurrentTailnet; n != nil {
		out.Network = n.Name
		route.Suffix = strings.ToLower(strings.TrimSuffix(n.MagicDNSSuffix, "."))
	}
	for _, p := range st.Peer {
		if p == nil || p.ID == "" {
			continue
		}
		name := strings.TrimSuffix(strings.ToLower(p.DNSName), ".")
		out.Peers = append(out.Peers, tailPeer{string(p.ID), p.HostName, name, p.OS, p.TailscaleIPs, p.Online, p.ExitNodeOption})
		if name != "" && len(p.TailscaleIPs) > 0 {
			route.Names[name] = p.TailscaleIPs[0]
			if short, ok := strings.CutSuffix(name, "."+route.Suffix); ok && !strings.Contains(short, ".") {
				route.Names[short] = p.TailscaleIPs[0]
			}
		}
		if c.AcceptRoutes && p.PrimaryRoutes != nil {
			for _, prefix := range p.PrimaryRoutes.All() {
				if prefix.Bits() > 0 {
					route.Routes = append(route.Routes, prefix)
				}
			}
		}
	}
	slices.SortFunc(route.Routes, func(a, b netip.Prefix) int { return strings.Compare(a.String(), b.String()) })
	slices.SortFunc(out.Peers, func(a, b tailPeer) int { return strings.Compare(a.ID, b.ID) })
	return out, route
}
func (r *tailRuntime) publish(t *netproxy.IOSTailRoute) {
	prev := r.route.Load()
	if prev != nil && t.Exit == prev.Exit && t.Suffix == prev.Suffix && slices.Equal(t.Routes, prev.Routes) && maps.Equal(t.Names, prev.Names) {
		return
	}
	t.Dial = r.server.MagpieDial
	r.route.Store(t)
	netproxy.IOSSetTailRoute(t)
}
func (r *tailRuntime) proxyDial(ctx context.Context, network, address string) (net.Conn, error) {
	route := r.route.Load()
	if route == nil {
		return nil, errors.New("Tailscale unavailable")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if target, ok := route.Match(host); ok {
		return route.Dial(ctx, network, net.JoinHostPort(target, port))
	}
	return tailProxyDirect(ctx, network, address)
}
func (r *tailRuntime) command(root string, req tailRequest) tailStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	off := tailStatus{State: "Off", Version: tsnet.MagpieVersion}
	switch req.Op {
	case "connect":
		if err := r.connect(root, req); err != nil {
			off.Error = err.Error()
			return off
		}
	case "disconnect":
		r.shutdown()
		return off
	case "logout":
		if r.client == nil {
			return tailStatus{Error: "请先连接需要注销的节点。"}
		}
		if err := r.client.Logout(ctx); err != nil {
			return tailStatus{Error: "注销未完成，请检查网络后重试。"}
		}
		r.shutdown()
		r.cfg = tailSettings{}
		return off
	case "status", "configure", "ping":
	default:
		return tailStatus{Error: "未知 Tailscale 操作。"}
	}
	if r.client == nil {
		return off
	}
	st, err := r.client.Status(ctx)
	if err != nil || st == nil {
		return tailStatus{State: "Starting", Error: "暂时无法读取本机节点状态。"}
	}
	if st.BackendState != "Running" {
		r.stopShare()
		if r.proxy != nil {
			r.proxy.Close()
			r.proxy = nil
		}
		guardRoute := &netproxy.IOSTailRoute{Exit: r.cfg.ExitNode != ""}
		if old := r.route.Load(); old != nil {
			guardRoute.Names, guardRoute.Suffix, guardRoute.Routes = old.Names, old.Suffix, old.Routes
		}
		netproxy.IOSSetTailRoute(guardRoute)
		r.route.Store(nil)
		r.applied = false
		out, _ := tailSnapshot(st, r.cfg)
		if st.BackendState == "Stopped" {
			r.shutdown()
		}
		return out
	}
	if !r.applied || req.Op == "configure" {
		c := r.cfg
		if req.Op == "configure" {
			c = req.tailSettings
		}
		if e := r.configure(ctx, c, st); e != nil {
			return tailStatus{State: st.BackendState, Error: e.Error()}
		}
	}
	if r.share != nil && r.share.ended.Load() {
		r.stopShare()
	}
	out, t := tailSnapshot(st, r.cfg)
	r.publish(t)
	if r.proxy == nil {
		r.proxy, err = startTailProxy(r.proxyDial)
	}
	if r.proxy != nil {
		out.Proxy = json.RawMessage(r.proxy.Info())
	} else {
		out.Health = append(out.Health, "远程实例私网代理暂不可用。")
	}
	if req.Op == "ping" {
		out.Error = "找不到该节点的私网地址。"
		for _, p := range out.Peers {
			if req.Peer != p.ID || len(p.IPs) == 0 {
				continue
			}
			result, e := r.client.Ping(ctx, p.IPs[0], tailcfg.PingDisco)
			if e != nil || result == nil || result.Err != "" {
				out.Error = "节点探测失败，请检查设备与访问策略。"
				break
			}
			path := "直连"
			if result.DERPRegionCode != "" {
				path = "DERP · " + result.DERPRegionCode
			} else if result.PeerRelay != "" {
				path = "节点中继"
			}
			out.Ping = fmt.Sprintf("%.1f ms · %s", result.LatencySeconds*1000, path)
			out.Error = ""
			break
		}
	}
	return out
}

func MagpieTailCommand(root, raw *C.char) (result *C.char) {
	defer func() {
		if recover() != nil {
			result = C.CString(`{"error":"Tailscale 操作异常。"}`)
		}
	}()
	var req tailRequest
	if root == nil || raw == nil || json.Unmarshal([]byte(C.GoString(raw)), &req) != nil {
		return C.CString(`{"error":"节点请求格式有误。"}`)
	}
	phoneTail.Lock()
	defer phoneTail.Unlock()
	data, err := json.Marshal(phoneTail.command(C.GoString(root), req))
	if err != nil {
		return C.CString(`{"error":"节点状态读取失败。"}`)
	}
	return C.CString(string(data))
}
