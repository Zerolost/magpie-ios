package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func iosHostsBoth(m map[string]json.RawMessage) bool {
	var words any
	var meta iosPageManifest
	if json.Unmarshal(m["keywords"], &words) != nil || !keyword(words, "opencode-plugin") || keyword(words, pageKeyword) {
		return false
	}
	return json.Unmarshal(m["magpie"], &meta) == nil && meta.Page != nil && service(meta.Page.Service) != nil && (iosNPMString(m["main"]) != "" || iosNPMExport(m["exports"]) != "")
}

func IOSHostedModule(root string) bool {
	if !filepath.IsAbs(root) || filepath.Dir(root) == root {
		return false
	}
	path, ok := FileIn(root, "package.json")
	if !ok {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > mobileLimit {
		return false
	}
	raw, err := os.ReadFile(path)
	return err == nil && iosHostsBoth(iosNPMManifestMap(raw))
}

func iosPageOptions(e Entry, root string, options map[string]any) (int, map[string]any) {
	w, _ := Window(root)
	if w == nil || w.Page == nil || w.Page.Service == nil {
		return 0, nil
	}
	merged := make(map[string]any)
	for k, v := range e.Options {
		merged[k] = v
	}
	for k, v := range options {
		merged[k] = v
	}
	port := w.Page.Service.ServicePort(merged)
	if key := w.Page.Service.Option; key != "" {
		merged[key] = port
	}
	return port, merged
}

type IOSModuleResponse struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

func IOSModuleRequest(ctx context.Context, spec, root string, port int, input map[string]any) (IOSModuleResponse, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var reply IOSModuleResponse
	denied := errors.New("页面服务不可用")
	catalog, err := IOSActiveCatalog()
	if err != nil || catalog.Resolve(spec) != root || !IOSHostedModule(root) {
		return reply, nil, denied
	}
	for _, e := range catalog.Entries {
		if e.Spec != spec || e.Off {
			continue
		}
		entry, ok := catalog.provider(e)
		if !ok || entry != filepath.Join(root, IOSPageScript) {
			break
		}
		h, err := mobileResolvedRuntime(ctx, e, entry)
		if err != nil {
			return reply, nil, err
		}
		input["port"] = port
		if err := h.call(ctx, "moduleHTTP", input, &reply); err != nil {
			return reply, nil, err
		}
		if reply.Status < 200 || reply.Status > 599 {
			return reply, nil, denied
		}
		for key, value := range reply.Headers {
			if len(key) > 128 || len(value) > 8192 || strings.ContainsAny(value, "\x00\r\n") {
				return reply, nil, denied
			}
			if strings.EqualFold(key, "Content-Type") && value != "" {
				reply.Headers[http.CanonicalHeaderKey(key)] = value
			}
		}
		body, err := base64.StdEncoding.DecodeString(reply.Body)
		if err != nil || len(body) > 5<<20 {
			return reply, nil, denied
		}
		return reply, body, nil
	}
	return reply, nil, denied
}
