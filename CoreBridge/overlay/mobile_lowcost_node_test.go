package plugin

import (
	"context"
	"encoding/json"
	"testing"
)

func TestIOSNode22LowCostBuiltinsDifferential(t *testing.T) {
	expression := `(function(){
const modules=require('node:module')
const names=['console','constants','sys','punycode']
const consoleModule=require('node:console')
const constants=require('node:constants')
const util=require('node:util')
const sys=require('node:sys')
const punycode=require('node:punycode')
return {
  builtins:names.every(name=>modules.isBuiltin(name)&&modules.isBuiltin('node:'+name)&&require(name)===require('node:'+name)),
  console:consoleModule===console&&['log','info','debug','warn','error'].every(name=>typeof consoleModule[name]==='function'),
  constants:[constants.ENOENT,constants.EACCES,constants.EEXIST,constants.ENOTDIR,constants.EISDIR,constants.EINVAL,constants.EROFS,constants.SIGKILL,constants.SIGINT,constants.SIGTERM,constants.F_OK,constants.R_OK,constants.W_OK,constants.X_OK],
  sys:sys===util&&typeof sys.format==='function'&&sys.types===util.types,
  punycode:[punycode.version,punycode.encode('mañana'),punycode.decode('maana-pta'),punycode.toASCII('mañana.com'),punycode.toUnicode('xn--maana-pta.com'),punycode.toASCII('user@mañana\u3002com'),punycode.ucs2.decode('A🐟\uD800'),punycode.ucs2.encode([65,0x1f41f,0xd800]),punycode.encode(String.fromCodePoint(0x10ffff)),punycode.decode('dn32g')]
}
})()`
	want := iosNode22(t, t.TempDir(), "--no-deprecation", "-e", `process.stdout.write(JSON.stringify(`+expression+`))`)
	root, _ := iosWorkerFixture(t, `return {output:JSON.stringify(`+expression+`)}`)
	answer, err := mobileRunTool(context.Background(), root, "run", json.RawMessage(`{}`), "test")
	if err != nil {
		t.Fatal(err)
	}
	if answer.Text != want {
		t.Fatalf("Node 22 mismatch: Node=%s iPhone=%s", want, answer.Text)
	}
}
