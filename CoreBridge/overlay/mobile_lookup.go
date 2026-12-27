package plugin

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/netproxy"
)

func (vm *mobileVM) lookupHost(host, network, choice string) string {
	if vm.worker != nil || vm.validationOnly || len(host) > 253 || host == "" || strings.ContainsAny(host, "\r\n\t /@:#?\\%") || network != "ip" && network != "ip4" && network != "ip6" {
		return "EINVAL"
	}
	if _, ok := mobileProviderEntry(vm.file); !ok || netproxy.Held(vm.ctx) != nil {
		return "EACCES"
	}
	if choice == "" {
		choice = netproxy.Choice(vm.ctx)
	}
	ctx, cancel := context.WithTimeout(vm.ctx, 5*time.Second)
	defer cancel()
	if strings.EqualFold(host, "localhost") || strings.EqualFold(host, "localhost.") {
		switch network {
		case "ip4":
			return `["127.0.0.1"]`
		case "ip6":
			return `["::1"]`
		default:
			return `["127.0.0.1","::1"]`
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/", nil)
	if err != nil {
		return "EINVAL"
	}
	if choice != "" && choice != "direct" {
		return "EACCES"
	}
	if proxy, _, err := netproxy.ForRequest(req); err != nil || proxy != nil {
		return "EACCES"
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, network, host)
	if err != nil {
		if dns, ok := err.(*net.DNSError); ok && dns.IsNotFound {
			return "ENOTFOUND"
		}
		return "EAI_AGAIN"
	}
	if len(ips) == 0 {
		return "ENOTFOUND"
	}
	if len(ips) > 64 {
		ips = ips[:64]
	}
	raw, err := json.Marshal(ips)
	if err != nil {
		return "EAI_FAIL"
	}
	return string(raw)
}
