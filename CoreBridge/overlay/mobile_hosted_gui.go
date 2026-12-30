package gui

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/yetone/magpie/internal/plugin"
)

func mobileModuleHTTP(w http.ResponseWriter, r *http.Request, page *pluginPage, root, part string, port int) {
	if len(r.Header.Values("Origin")) > 1 || strings.ContainsAny(part, "\\\x00") || part != "" && path.Clean(part) != strings.TrimSuffix(part, "/") || strings.HasPrefix(part, "/") || strings.HasPrefix(part, "..") {
		http.NotFound(w, r)
		return
	}
	if part == mobileLinkFile && r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, mobileLinkScript)
		return
	}
	headers := map[string]string{"host": "127.0.0.1:" + strconv.Itoa(port)}
	for key, values := range r.Header {
		name := strings.ToLower(key)
		switch name {
		case "content-type", "accept", "accept-language", "origin", "sec-fetch-mode", "sec-fetch-site", "range":
		default:
			if !strings.HasPrefix(name, "x-") || strings.HasPrefix(name, "x-magpie-") || strings.HasPrefix(name, "x-forwarded-") || strings.HasPrefix(name, "x-real-") || name == "x-api-key" || name == "x-auth-token" {
				continue
			}
		}
		headers[name] = strings.Join(values, ", ")
	}
	allowed := "GET, HEAD, PUT, POST, PATCH, DELETE, OPTIONS"
	switch r.Method {
	case http.MethodOptions:
		h := w.Header()
		h.Set("Access-Control-Allow-Headers", "*")
		h.Set("Access-Control-Allow-Methods", allowed)
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	headers["content-length"] = strconv.Itoa(len(body))
	target := (&url.URL{Path: "/" + part, RawQuery: r.URL.RawQuery}).RequestURI()
	reply, raw, err := plugin.IOSModuleRequest(r.Context(), page.Spec, root, port, map[string]any{
		"method": r.Method, "url": target, "headers": headers, "body": base64.StdEncoding.EncodeToString(body),
	})
	if err != nil {
		http.Error(w, "本机插件服务不可用，请检查已启用的插件和运行日志。", http.StatusBadGateway)
		return
	}
	if value := reply.Headers["Content-Type"]; value != "" {
		w.Header().Set("Content-Type", value)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	for name, value := range reply.Headers {
		if strings.EqualFold(name, "Content-Security-Policy") && value != "" {
			self := ownSources(r, pluginPagePrefix+page.token+"/"+pageServicePath)
			w.Header().Add("Content-Security-Policy", serviceSelf(value, self))
		}
	}
	if reply.Status == http.StatusOK {
		raw = mobileDependencyNotice(r, root, w.Header().Get("Content-Type"), raw)
		raw = mobileLinkDocument(r, w.Header().Get("Content-Type"), raw)
	}
	w.WriteHeader(reply.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(raw)
	}
}
