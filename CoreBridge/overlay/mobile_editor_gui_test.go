package gui

import (
	"os/exec"
	"testing"
)

func TestIOSMobileEditorRows(t *testing.T) {
	const probe = `
const assert = require('node:assert/strict');
const src = require('node:fs').readFileSync('assets/app.js', 'utf8');
const draft = {headers: [['First','{"x":1}',false],['Second','2',false]]};
const document = {activeElement:null,getElementById: id => id === 'magpie-ios-native-shell'};
const t = s => s;
function el(tag, cls, text) {
  return {tagName:tag.toUpperCase(), cls, text, childNodes:[], classList:{toggle(){}}, style:{},
    get firstChild(){return this.childNodes[0]},
    get children(){return this.childNodes},
    get nextSibling(){return this.parent.childNodes[this.parent.childNodes.indexOf(this)+1]},
    get previousElementSibling(){return this.parent.childNodes[this.parent.childNodes.indexOf(this)-1]},
    replaceChildren(){this.childNodes=[]},
    append(...nodes){for (const node of nodes) this.insertBefore(node, null)},
    remove(){if (this.parent) this.parent.childNodes.splice(this.parent.childNodes.indexOf(this),1); this.parent=null},
    insertBefore(node, at){node.remove();node.parent=this;this.childNodes.splice(at ? this.childNodes.indexOf(at) : this.childNodes.length,0,node)},
    querySelectorAll(tag){return this.childNodes.flatMap(n=>[...(n.tagName===tag.toUpperCase()?[n]:[]),...n.querySelectorAll(tag)])}
  };
}
const input = value => Object.assign(el('input'), {value});
const modalMark = () => {};
const headerEditor = eval('"use strict";'+src.slice(src.indexOf('function replaceKeeping('),src.indexOf('function svg('))+
  src.slice(src.indexOf('function headerRows('),src.indexOf('function extraBodyEditor('))+';headerEditor');
const box=headerEditor(['Hint']), [first,second,adds]=box.childNodes;
const field=first.querySelectorAll('input')[0], [toggle,remove]=first.querySelectorAll('button');
document.activeElement=field;
adds.firstChild.onclick();
assert.ok(box.childNodes[0]===first && box.childNodes[1]===second && box.childNodes[3]===adds,'add replaced existing nodes');
toggle.onclick();
assert.ok(first.querySelectorAll('input')[0]===field && first.querySelectorAll('button')[0]===toggle,'JSON removed the row anchor');
const json=first.querySelectorAll('textarea')[0];
assert.equal(json.value,JSON.stringify({x:1},null,2));
json.value='{"x": 2}';json.oninput();
draft.headers[1][1]='updated';box.render();
assert.ok(first.querySelectorAll('textarea')[0]===json);
assert.equal(json.value,'{"x": 2}');
assert.equal(second.querySelectorAll('input')[1].value,'updated');
toggle.onclick();
assert.equal(draft.headers[0][1],'{"x":2}');
remove.onclick();second.querySelectorAll('button')[1].onclick();
assert.deepEqual(draft.headers,[['','',false]]);
`
	if output, err := exec.Command("node", "-e", probe).CombinedOutput(); err != nil {
		t.Fatalf("editor row regression: %v: %s", err, output)
	}
}
