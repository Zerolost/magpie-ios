package plugin

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMobileProviderImmediateRetry(t *testing.T) {
	id := uuid.NewString()
	if _, err := mobileHTTPListen(id, "0", ""); err != nil {
		t.Fatal(err)
	}
	defer mobileHTTPClose(id)
	mobileHTTPServers.Lock()
	addr := mobileHTTPServers.byID[id].listener.Addr().String()
	mobileHTTPServers.Unlock()
	_, port, ok := strings.Cut(addr, ":")
	if !ok {
		t.Fatal("missing callback port")
	}
	session := mobileOAuthSession{listeners: []string{id}}
	session.closeListeners()
	second := uuid.NewString()
	if _, err := mobileHTTPListen(second, port, ""); err != nil {
		t.Fatal("port not reusable", err)
	}
	defer mobileHTTPClose(second)
	session.closeListeners()
	mobileHTTPServers.Lock()
	defer mobileHTTPServers.Unlock()
	if mobileHTTPServers.byID[id] != nil || mobileHTTPServers.byID[second] == nil {
		t.Fatal("wrong listener released")
	}
}

const mobileBrowserStartFixture = `
const {createHash,randomBytes} = require('node:crypto')
const endpoint = 'https://example.invalid/authorize'
async function start({base = endpoint, timeoutMs = 600000} = {}) {
  const state = randomBytes(24).toString('hex')
  const verifier = randomBytes(48).toString('base64url')
  const challenge = createHash('sha256').update(verifier).digest('base64url')
  await Promise.resolve()
  const url = new URL(base)
  url.searchParams.set('state', state)
  url.searchParams.set('code_challenge', challenge)
  url.searchParams.set('code_challenge_method', 'S256')
  url.searchParams.set('redirect_uri', 'http://localhost:1455/auth/callback')
  const timeoutHandle = setTimeout(() => {throw Error('unexpected timer')},timeoutMs)
  timeoutHandle?.unref?.()
  if (timeoutHandle.hasRef()) throw Error('timer still referenced')
  return {url:url.toString(),method:'auto',callback(){}}
}
function browser({startFlow = start} = {}) {
  return {type:'oauth',async authorize(inputs,{signal} = {}) {
    if (inputs !== undefined || signal.aborted) throw Error('unexpected context')
    return startFlow({})
  }}
}
module.exports = {auth:{provider:'fixture',methods:[
  browser(),
  {type:'oauth',authorize(){return {get url(){throw Error('private-input')},callback(){}}}},
  {type:'oauth',authorize(){throw Error('private-input')}},
  {type:'oauth',authorize(){return new Promise(()=>{})}}
]}}`

func TestMobileProviderBrowserStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	vm, err := mobileLoad(ctx, mobileBrowserStartFixture, "")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := vm.call(ctx, "providerInit", map[string]any{"spec": "fixture"}, &ids); err != nil || len(ids) != 1 || ids[0] != "fixture" {
		t.Fatal("fixture did not initialize")
	}
	var response struct {
		OK                   bool
		Session, URL, Method string
	}
	launch := func(method int) error {
		return vm.call(ctx, "providerAuthorize", map[string]any{"provider": "fixture", "method": method, "inputs": nil}, &response)
	}
	for i := 0; i < 17; i++ {
		if err := launch(1); err == nil || !strings.Contains(err.Error(), "授权信息") || strings.Contains(err.Error(), "private-input") {
			t.Fatal("malformed result was not isolated")
		}
	}
	if err := launch(2); err == nil || !strings.Contains(err.Error(), "发生异常") || strings.Contains(err.Error(), "private-input") {
		t.Fatal("thrown error was not isolated")
	}
	if err := launch(3); err == nil || !strings.Contains(err.Error(), "未正常结束") {
		t.Fatal("unsettled result was not recognized")
	}
	if err := launch(0); err != nil || !response.OK || response.Method != "auto" || response.Session == "" {
		t.Fatal("could not start after malformed results")
	}
	u, err := url.Parse(response.URL)
	if err != nil || u.Scheme != "https" || u.Host != "example.invalid" || u.Path != "/authorize" {
		t.Fatal("invalid authorization URL")
	}
	q := u.Query()
	if len(q.Get("state")) != 48 || len(q.Get("code_challenge")) != 43 || q.Get("code_challenge_method") != "S256" || q.Get("redirect_uri") != "http://localhost:1455/auth/callback" {
		t.Fatal("invalid authorization parameters")
	}
	if err := vm.call(ctx, "providerCancel", map[string]any{"session": response.Session}, nil); err != nil {
		t.Fatal("cancel failed")
	}
}

func TestMobileProviderAuthorizationStartRedaction(t *testing.T) {
	for text, want := range map[string]string{
		"Timeout.prototype.unref called on an object that is not a Timeout":    "定时器",
		"Failed to construct 'URL': Invalid URL":                               "授权地址",
		"Method URLSearchParams.prototype.set called on incompatible receiver": "查询参数",
		"Cannot access 'input' before initialization":                          "未初始化",
		"too many pending sign-ins":                                            "待完成",
		"request timeout":                                                      "请求超时",
		"no callback":                                                          "未提供授权回调",
		"address already in use":                                               "回调端口",
	} {
		for _, returned := range []bool{false, true} {
			message := mobileAuthorizationFailure(text+" private-input", returned)
			if !strings.Contains(message, want) || strings.Contains(message, "private-input") {
				t.Fatalf("unexpected category for %q", text)
			}
		}
	}
	if got := mobileAuthorizationFailure("private-input", true); !strings.Contains(got, "登录方法返回失败") || strings.Contains(got, "private-input") {
		t.Fatal("unclassified failure leaked details or lost its origin")
	}
}
