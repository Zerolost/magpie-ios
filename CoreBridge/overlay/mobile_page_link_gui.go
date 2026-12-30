package gui

import (
	"bytes"
	"golang.org/x/net/html"
	"mime"
	"net/http"
	"strings"
)

const mobileLinkFile = "_ios_login_link.js"
const mobileLinkScript = `(() => {
  if (parent === window) return
  let pending = null
  function clear() {
    if (!pending) return
    clearTimeout(pending.timer)
    pending = null
  }
  addEventListener('message', event => {
    if (!pending || event.source !== parent || event.data?.magpie !== 1 || event.data.id !== pending.id) return
    const button = pending.button
    clear()
    if (event.data.error) button.insertAdjacentText('afterend', ' 无法打开，请重新点击。')
  })
  document.addEventListener('click', event => {
    if (!event.isTrusted || event.defaultPrevented || document.hidden || navigator.userActivation?.isActive === false) return
    const button = event.target.closest?.('button[type=button]:not(:disabled)')
    const input = button?.previousElementSibling
    if (!input?.matches('input[readonly]') || !/^(打开|前往|open\b|continue\b)/i.test(button.textContent.trim())) return
    const address = input.value
    if (!address || address.length > 4096) return
    let u
    try { u = new URL(address) } catch { return }
    if (u.protocol !== 'https:' || u.username || u.password || u.hash || !['auth.openai.com/oauth/authorize','auth.openai.com/api/accounts/authorize','accounts.google.com/o/oauth2/v2/auth'].includes(u.host + u.pathname)) return
    if (u.searchParams.get('response_type') !== 'code' || !u.searchParams.get('state') || u.searchParams.get('code_challenge_method') !== 'S256') return
    event.preventDefault()
    event.stopImmediatePropagation()
    if (pending) return
    const id = 'login-' + Date.now()
    pending = {button,id,timer:setTimeout(clear,3000)}
    parent.postMessage({magpie:1,id,method:'url.open',params:{url:address}},'*')
  },true)
})()`

func mobileLinkDocument(r *http.Request, contentType string, data []byte) []byte {
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil || media != "text/html" || r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/ui") || len(data) > 1<<20 || bytes.Contains(data, []byte(mobileLinkFile)) || !bytes.Contains(bytes.ToLower(data), []byte("readonly")) {
		return data
	}
	reader := html.NewTokenizer(bytes.NewReader(data))
	for pos := 0; pos < len(data); {
		kind := reader.Next()
		if kind == html.ErrorToken {
			break
		}
		pos += len(reader.Raw())
		if kind != html.StartTagToken {
			continue
		}
		name, _ := reader.TagName()
		if string(name) != "body" {
			continue
		}
		tag := []byte(`<script src="./` + mobileLinkFile + `" defer></script>`)
		result := make([]byte, 0, len(data)+len(tag))
		result = append(result, data[:pos]...)
		result = append(result, tag...)
		return append(result, data[pos:]...)
	}
	return data
}
