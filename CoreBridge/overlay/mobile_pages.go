package plugin

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/evanw/esbuild/pkg/api"
	"github.com/yetone/magpie/internal/settings"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

func iosPackageArchive(ctx context.Context, name, wanted string, top bool) ([]byte, string, error) {
	raw, version, err := iosNPMResolveMetadata(ctx, name, wanted)
	if err == nil {
		var m iosNPMPackageVersion
		if json.Unmarshal(raw, &m) != nil || m.Name != name || m.Version != version || version == "" {
			return nil, "", errors.New("invalid npm version identity")
		}
		data, downloadErr := iosNPMTarball(ctx, name, m.Dist)
		if downloadErr == nil {
			return data, version, nil
		}
		if !strings.HasPrefix(downloadErr.Error(), "tarball server returned 404") {
			return nil, "", downloadErr
		}
		wanted, err = version, downloadErr
	}
	if !top || ctx.Err() != nil {
		return nil, "", err
	}
	if _, _, ok := distWanted(name + "@" + wanted); !ok {
		return nil, "", err
	}
	pkg, distErr := distPkg(ctx, name)
	if distErr != nil || pkg == nil {
		return nil, "", errors.Join(err, distErr)
	}
	if wanted == "latest" {
		wanted = pkg.Latest
	}
	v, ok := pkg.Versions[wanted]
	if !ok {
		return nil, "", err
	}
	if !exactVersion.MatchString(wanted) || !distFile.MatchString(v.File) || !strings.HasPrefix(v.Integrity, "sha512-") {
		return nil, "", errors.New("invalid community dist metadata")
	}
	data, distErr := fetchJSONFaithful(ctx, distBase+"/"+v.File, iosNPMPackageLimit+1)
	if distErr != nil {
		return nil, "", errors.Join(err, distErr)
	}
	sum := sha512.Sum512(data)
	if int64(len(data)) > iosNPMPackageLimit || v.Integrity != "sha512-"+base64.StdEncoding.EncodeToString(sum[:]) {
		return nil, "", fmt.Errorf("invalid community archive for %s@%s", name, wanted)
	}
	return data, wanted, nil
}

type iosPageManifest struct {
	Page *struct {
		File    string
		Service json.RawMessage
	}
	Panels                            []struct{ File string }
	Agent, Hooks, Middleware, Gateway string
	PrivacyModels                     json.RawMessage
}

func IOSPageEntry(m map[string]json.RawMessage) (string, bool) {
	var meta iosPageManifest
	if json.Unmarshal(m["magpie"], &meta) != nil {
		return "", false
	}
	if meta.Page == nil && len(meta.Panels) == 0 {
		return "", false
	}
	if meta.Middleware != "" || meta.Gateway != "" {
		return "", false
	}
	if (iosNPMString(m["main"]) != "" || len(m["exports"]) > 0) && (meta.Page == nil || service(meta.Page.Service) == nil) {
		return "", false
	}
	if meta.Page != nil {
		return strings.TrimPrefix(meta.Page.File, "./"), true
	}
	return strings.TrimPrefix(meta.Panels[0].File, "./"), true
}

const IOSPageScript = "magpie.ios.page.js"

func PrepareIOSPage(root string, m map[string]json.RawMessage, files map[string][]byte) error {
	var meta iosPageManifest
	if json.Unmarshal(m["magpie"], &meta) != nil || len(meta.PrivacyModels) > 0 || meta.Agent != "" {
		return errors.New("此页面需要启动外部程序，请切换到远程实例打开")
	}
	w, _ := Window(root)
	if w == nil || meta.Page != nil && w.Page == nil || len(w.Panels) != len(meta.Panels) {
		return errors.New("插件页面或面板文件无效")
	}
	if meta.Hooks != "" {
		hook, err := safeIOSPackagePath(strings.TrimPrefix(meta.Hooks, "./"))
		if err != nil || MobileKind(hook) != "hooks" || len(files[hook]) == 0 || strings.Contains(hook, "/") {
			return errors.New("页面钩子入口无效")
		}
		if _, err := PrepareMobile(hook, string(files[hook])); err != nil {
			return err
		}
	}
	if w.Page == nil || w.Page.Service == nil {
		return nil
	}
	entry := strings.TrimPrefix(iosNPMString(m["main"]), "./")
	if entry == "" {
		entry = strings.TrimPrefix(iosNPMExport(m["exports"]), "./")
	}
	if _, err := safeIOSPackagePath(entry); err != nil || len(files[entry]) == 0 {
		return errors.New("缺少已构建的页面服务，请安装发布的 tgz 包")
	}
	name := iosNPMString(m["name"])
	if (name == "@magpie-community/page-fingerprint" || name == "magpie-fingerprint") && len(files["dist/ui/index.html"]) == 0 {
		return errors.New("Fingerprint 缺少 dist/ui/index.html")
	}
	code, err := iosPageServiceBundle(entry, files)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(root, IOSPageScript), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(code)
	return errors.Join(err, f.Close())
}

func iosPageServiceBundle(entry string, files map[string][]byte) (string, error) {
	modules := make(map[string]string)
	for relative, data := range files {
		if relative == "package.source.json" || relative == IOSPageScript {
			continue
		}
		ext := strings.ToLower(filepath.Ext(relative))
		if ext != ".js" && ext != ".mjs" && ext != ".cjs" && ext != ".json" && ext != ".ts" && ext != ".tsx" && ext != ".jsx" {
			continue
		}
		if len(data) > 8<<20 {
			continue
		}
		if ext == ".json" {
			if !json.Valid(data) {
				continue
			}
			modules[filepath.ToSlash(relative)] = "module.exports=" + string(data) + ";"
			continue
		}
		relative = filepath.ToSlash(relative)
		file := "/package/" + relative
		uri, _ := (&url.URL{Scheme: "file", Path: file}).MarshalText()
		quote := func(value string) string {
			encoded, _ := json.Marshal(value)
			return string(encoded)
		}
		loader := api.LoaderJS
		switch ext {
		case ".ts":
			loader = api.LoaderTS
		case ".tsx":
			loader = api.LoaderTSX
		case ".jsx":
			loader = api.LoaderJSX
		}
		result := api.Transform(string(data), api.TransformOptions{
			Sourcefile: relative,
			Loader:     loader,
			Format:     api.FormatCommonJS,
			Target:     api.ES2020,
			Define: map[string]string{
				"import.meta.url":      quote(string(uri)),
				"import.meta.dir":      quote(filepath.ToSlash(filepath.Dir(file))),
				"import.meta.dirname":  quote(filepath.ToSlash(filepath.Dir(file))),
				"import.meta.filename": quote(file),
				"__dirname":            quote(filepath.ToSlash(filepath.Dir(file))),
				"__filename":           quote(file),
			},
			TsconfigRaw: "{}",
		})
		if len(result.Errors) > 0 || len(result.Code) == 0 {
			return "", fmt.Errorf("页面服务脚本格式无效: %s", relative)
		}
		modules[relative] = string(result.Code)
	}
	if _, ok := modules[entry]; !ok {
		return "", errors.New("页面服务脚本格式无效")
	}
	keys := make([]string, 0, len(modules))
	for key := range modules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var out strings.Builder
	out.WriteString("(function(root,rootRequire){const factories={")
	for _, key := range keys {
		quoted, _ := json.Marshal(key)
		out.Write(quoted)
		out.WriteString(":function(module,exports,require){")
		out.WriteString(modules[key])
		out.WriteString("},")
	}
	entryJSON, _ := json.Marshal(entry)
	out.WriteString("};const cache=new Map();const normalize=p=>{const a=[];for(const x of p.split('/')){if(!x||x==='.')continue;if(x==='..')a.pop();else a.push(x)}return a.join('/')};const resolve=(parent,id)=>{if(!id.startsWith('.'))return id;const base=parent.slice(0,parent.lastIndexOf('/')+1);const name=normalize(base+id);for(const candidate of [name,name+'.js',name+'.mjs',name+'.cjs',name+'.json',name+'.ts',name+'.tsx',name+'.jsx',name+'/index.js',name+'/index.mjs'])if(factories[candidate])return candidate;throw Error('Missing page module: '+id)};const execute=name=>{if(cache.has(name))return cache.get(name).exports;const factory=factories[name];if(!factory)throw Error('Missing page module: '+name);const module={exports:{}};cache.set(name,module);factory(module,module.exports,id=>id.startsWith('.')?execute(resolve(name,id)):rootRequire(id));return module.exports};root.exports=execute(")
	out.Write(entryJSON)
	out.WriteString(");})(module,require);")
	if out.Len() == 0 || out.Len() > 12<<20 {
		return "", errors.New("页面服务脚本格式无效")
	}
	return out.String(), nil
}

func iosPageHook(spec string) string {
	if MobileKind(spec) == "hooks" && mobileFile(spec) {
		return spec
	}
	target := Target(spec)
	if hook := Gateway(target); hook != "" && filepath.Dir(hook) == target && MobileKind(hook) == "hooks" && mobileFile(hook) {
		return hook
	}
	return ""
}

var iosFingerprintRoots sync.Map

func iosRememberFingerprint(bundle IOSPackageBundle) {
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+IOSNPMBundleDigest(bundle))
	iosFingerprintRoots.Store(root, true)
}
func IOSFingerprintVerified(root string) bool {
	name := iosPackageRootName(root)
	if name != iosFingerprintPackage && name != "magpie-fingerprint" {
		return false
	}
	if iosFingerprintRelease(root, name) {
		return true
	}

	m, err := readIOSRegistry()
	if err != nil || root == "" || m.Fingerprint == "" || m.Fingerprint != m.Packages[iosFingerprintPackage] {
		return false
	}
	return iosCurrentBundle(m.Fingerprint) == root && iosPackageRootName(root) == iosFingerprintPackage
}
