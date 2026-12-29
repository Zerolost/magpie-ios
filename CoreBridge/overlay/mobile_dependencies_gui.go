package gui

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/yetone/magpie/internal/plugin"
	"golang.org/x/net/html"
)

const mobilePythonNotice = `<details open data-magpie-python-notice style="box-sizing:border-box;max-width:1040px;margin:0 auto 14px;border-radius:14px;padding:10px 14px;background:rgba(65,135,230,.105);font:13px/1.55 -apple-system,system-ui,sans-serif"><summary style="cursor:pointer;font-weight:600">本机运行限制 · Python</summary><div style="padding-top:4px">此插件声明了额外的 Python 依赖。iOS 端无法创建虚拟环境或安装依赖，扩展版也仅支持离线脚本。如需登录，请优先使用供应商提供的网页授权。</div></details>`

func mobilePackageDependencies(root string) bool {
	for _, relative := range []string{"python/requirements.txt", "requirements.txt"} {
		name, ok := plugin.FileIn(root, relative)
		if !ok {
			continue
		}
		info, err := os.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
			continue
		}
		file, err := os.Open(name)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(file, 64<<10))
		file.Close()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if text := strings.TrimSpace(line); text != "" && !strings.HasPrefix(text, "#") {
				return true
			}
		}
	}
	return false
}

func mobileDependencyNotice(r *http.Request, root, contentType string, data []byte) []byte {
	if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/ui") || len(data) > 1<<20 {
		return data
	}
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil || media != "text/html" || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") || bytes.Contains(data, []byte("data-magpie-python-notice")) || !mobilePackageDependencies(root) {
		return data
	}
	reader := html.NewTokenizer(bytes.NewReader(data))
	for pos := 0; pos < len(data); {
		kind := reader.Next()
		if kind == html.ErrorToken {
			break
		}
		pos += len(reader.Raw())
		if kind == html.StartTagToken {
			name, _ := reader.TagName()
			if string(name) == "body" {
				out := make([]byte, 0, len(data)+len(mobilePythonNotice))
				out = append(out, data[:pos]...)
				out = append(out, mobilePythonNotice...)
				return append(out, data[pos:]...)
			}
		}
	}
	return data
}
