package plugin

import (
	"context"
	"testing"
	"time"
)

func TestIOSWorkerPathWin32BuiltinBoundary(t *testing.T) {
	for _, id := range []string{"path/win32", "node:path/win32"} {
		if !iosWorkerBuiltin(id) {
			t.Fatalf("missing worker builtin %q", id)
		}
	}
	for _, id := range []string{"node:node:path/win32", "path/win32/extra", "path//win32", "node:path/posix/win32"} {
		if iosWorkerBuiltin(id) {
			t.Fatalf("unexpected worker builtin %q", id)
		}
	}
}

func TestIOSNPMNodePathPosixAndWin32(t *testing.T) {
	body := `const assert = require('node:assert/strict')
const path = require('node:path'), posix = require('node:path/posix'), win32 = require('node:path/win32')
const mod = require('node:module')
assert.strictEqual(path, posix)
assert.strictEqual(path.posix, posix)
assert.strictEqual(path.win32, win32)
assert.notStrictEqual(path, win32)
assert.notStrictEqual(posix, win32)
assert.strictEqual(win32.posix, posix)
assert.strictEqual(win32.win32, win32)
assert.strictEqual(path._makeLong, path.toNamespacedPath)
assert.strictEqual(posix._makeLong, posix.toNamespacedPath)
assert.strictEqual(win32._makeLong, win32.toNamespacedPath)
assert.strictEqual(mod.isBuiltin('path/win32'), true)
assert.strictEqual(mod.isBuiltin('node:path/win32'), true)
assert(mod.builtinModules.includes('path/win32'))
assert.strictEqual(require('path/win32'), win32)
assert.strictEqual(require('node:path'), path)
assert.strictEqual(require('node:path/posix'), posix)
assert.strictEqual(path.normalize('/a//b/../c/'), '/a/c/')
assert.strictEqual(path.normalize('a//./b/../../c/'), 'c/')
assert.strictEqual(path.join('/foo', '/bar'), '/foo/bar')
assert.strictEqual(path.resolve('/a/b', '../c'), '/a/c')
assert.strictEqual(path.relative('/a/b', '/a/c'), '../c')
assert.deepStrictEqual(path.parse('/tmp/a.tar.gz'), {root:'/', dir:'/tmp', base:'a.tar.gz', ext:'.gz', name:'a.tar'})
assert.deepStrictEqual(path.parse('/'), {root:'/', dir:'/', base:'', ext:'', name:''})
assert.strictEqual(path.format({dir:'/tmp', name:'x', ext:'js'}), '/tmp/x.js')
assert.strictEqual(posix.extname('.env'), '')
assert.strictEqual(posix.extname('foo..'), '.')
const normalize = [
  ['', '.'], ['foo\\', 'foo\\'], ['C:foo\\..\\bar', 'C:bar'],
  ['C:/foo/../bar/', 'C:\\bar\\'], ['\\\\server\\share', '\\\\server\\share\\'],
  ['\\\\server\\share\\a\\..\\..\\x', '\\\\server\\share\\x'],
  ['\\\\server', '\\server'], ['\\foo\\..\\bar', '\\bar'],
  ['CON:/foo', '.\\CON:foo'], ['NUL:', '.\\NUL:.']
]
for (const [input, expected] of normalize) assert.strictEqual(win32.normalize(input), expected, 'normalize '+input)
assert.strictEqual(win32.join('C:\\foo', 'bar'), 'C:\\foo\\bar')
assert.strictEqual(win32.join('\\\\server', 'share', 'a'), '\\\\server\\share\\a')
assert.strictEqual(win32.join('/foo', 'bar'), '\\foo\\bar')
assert.strictEqual(win32.join('', ''), '.')
assert.strictEqual(win32.resolve('C:\\a', '..', 'b'), 'C:\\b')
assert.strictEqual(win32.resolve('C:foo'), 'C:\\data\\foo')
assert.strictEqual(win32.resolve('C:'), 'C:\\data')
assert.strictEqual(win32.resolve('\\\\srv\\share\\a\\..\\file'), '\\\\srv\\share\\file')
assert.strictEqual(win32.resolve('D:\\a', 'C:\\b'), 'C:\\b')
assert.strictEqual(win32.isAbsolute('\\foo'), true)
assert.strictEqual(win32.isAbsolute('C:/foo'), true)
assert.strictEqual(win32.isAbsolute('C:foo'), false)
assert.strictEqual(win32.isAbsolute('foo'), false)
assert.strictEqual(win32.relative('C:\\a\\b', 'C:\\a\\c'), '..\\c')
assert.strictEqual(win32.relative('C:\\a', 'D:\\b'), 'D:\\b')
assert.strictEqual(win32.relative('\\\\srv\\share\\a', '\\\\srv\\share\\b'), '..\\b')
assert.strictEqual(win32.relative('\\\\', '\\foo'), 'foo')
assert.strictEqual(win32.relative('\\foo', '\\\\'), '..')
assert.strictEqual(win32.dirname('C:\\foo\\bar.txt'), 'C:\\foo')
assert.strictEqual(win32.dirname('C:foo'), 'C:')
assert.strictEqual(win32.dirname('\\\\srv\\share\\dir\\file.txt'), '\\\\srv\\share\\dir')
assert.strictEqual(win32.basename('C:\\foo\\bar.txt'), 'bar.txt')
assert.strictEqual(win32.basename('C:\\foo\\bar.txt', '.txt'), 'bar')
assert.strictEqual(win32.basename('\\\\srv\\share'), 'share')
assert.strictEqual(win32.extname('C:\\foo\\bar.txt'), '.txt')
assert.strictEqual(win32.extname('C:\\foo\\.env'), '')
assert.deepStrictEqual(win32.parse('C:\\foo\\bar.txt'), {root:'C:\\', dir:'C:\\foo', base:'bar.txt', ext:'.txt', name:'bar'})
assert.deepStrictEqual(win32.parse('C:foo'), {root:'C:', dir:'C:', base:'foo', ext:'', name:'foo'})
assert.deepStrictEqual(win32.parse('\\\\srv\\share\\dir\\file.txt'), {root:'\\\\srv\\share\\', dir:'\\\\srv\\share\\dir', base:'file.txt', ext:'.txt', name:'file'})
assert.deepStrictEqual(win32.parse('\\\\srv\\share'), {root:'\\\\srv\\share', dir:'\\\\srv\\share', base:'', ext:'', name:''})
assert.strictEqual(win32.format({dir:'C:\\foo', name:'bar', ext:'txt'}), 'C:\\foo\\bar.txt')
assert.strictEqual(win32.format({root:'C:', name:'foo', ext:'.js'}), 'C:foo.js')
assert.strictEqual(win32.toNamespacedPath('C:\\foo'), '\\\\?\\C:\\foo')
assert.strictEqual(win32.toNamespacedPath('\\\\server\\share\\foo'), '\\\\?\\UNC\\server\\share\\foo')
assert.strictEqual(posix.toNamespacedPath('/tmp/a'), '/tmp/a')
assert.throws(() => win32.normalize(null), {code:'ERR_INVALID_ARG_TYPE', message:'The "path" argument must be of type string. Received null'})
assert.throws(() => win32.resolve('ok', 1), {code:'ERR_INVALID_ARG_TYPE', message:'The "paths[1]" argument must be of type string. Received type number (1)'})
return true`
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	vm, err := mobileLoad(ctx, "module.exports.onRequest = async () => {\n"+body+"\n}", "")
	if err != nil {
		t.Fatal(err)
	}
	var result struct{ Body bool }
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil || !result.Body {
		t.Fatalf("Node 22 path compatibility: %+v, %v", result, err)
	}
}
