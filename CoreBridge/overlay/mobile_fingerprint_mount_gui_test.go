package gui

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestMobileMarketPageFingerprintMount(t *testing.T) {
	const test = `
const assert=require('node:assert/strict')
async function visit(attempt,broken){
 const options={reference:true,port:3488},location=new URL('http://127.0.0.1:2345/plugin/_magpie/service/?lang=zh')
 const window={fetch(){throw Error('unexpected network')}}
 const status={isConnected:true,textContent:'loading',setAttribute(k,v){this[k]=v},remove(){this.isConnected=false}}
 const root={firstElementChild:null}
 const document={
  querySelector:()=>status.isConnected?status:null,
  open(){status.remove()},write(){},close(){},addEventListener(){},
  head:{append(){}},body:{append(el){assert.equal(el,root)}},documentElement:{}
 }
 let notify
 class MutationObserver{
  constructor(fn){notify=fn}
  observe(el){assert.equal(el,root)}
  disconnect(){notify=null}
 }
 const code=broken?'throw Error("module failed")':'globalThis.started('+attempt+')'
 const source='data:text/javascript,'+encodeURIComponent(code)
 const markup='<html><head><script type="module" crossorigin src="'+source+'"></script></head><body><div id="root"></div></body></html>'
 class DOMParser{
  parseFromString(value){
   assert.equal(value,markup)
   return {documentElement:{lang:'zh-CN'},title:'Fingerprint',getElementById:id=>id==='root'?root:null,
    querySelector:()=>({getAttribute:()=>source}),querySelectorAll:()=>[]}
  }
 }
 const seen=[]
 globalThis.started=id=>seen.push(id)
` + mobilePageRuntime + `
 Bun.serve({port:3488,fetch:()=>new Response(markup.replace('</head>','<script nonce="n">window.__FINGERPRINT__={"token":"fixture"}</script></head>'))})
 await render().catch(fail)
 assert.equal(window.__FINGERPRINT__.token,'fixture')
 assert.equal(status.isConnected,true,'loading state lost before first render')
 if(broken){
  assert.equal(status.role,'alert')
  assert.match(status.textContent,/界面/)
 }else{
  assert.deepEqual(seen,[attempt])
  root.firstElementChild={}
  notify()
  assert.equal(status.isConnected,false)
  assert.equal(notify,null)
 }
}
;(async()=>{
 await visit(1,false)
 await visit(2,false)
 await visit(3,true)
 console.log('done')
})().catch(err=>{console.error(err);process.exitCode=1})
`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=commonjs", "-")
	cmd.Stdin = strings.NewReader(test)
	if output, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(output), "done") {
		t.Fatalf("fingerprint mount: %v %s", err, output)
	}
}
