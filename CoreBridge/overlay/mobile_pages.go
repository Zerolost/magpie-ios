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
	"path"
	"path/filepath"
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
	var code string
	var err error
	if iosHostsBoth(m) {
		built := IOSCompilePackage(root, entry, IOSPageScript, files, false)
		if len(built.Errors) > 0 { return errors.New(built.Errors[0].Text) }
		if len(built.OutputFiles) != 1 || len(built.OutputFiles[0].Contents) > mobileProviderPackageLimit { return errors.New("invalid service bundle") }
		code = string(built.OutputFiles[0].Contents)
	} else {
		code, err = iosPageServiceBundle(entry, files)
	}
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
	bundle := api.Plugin{Name: "ios-page", Setup: func(build api.PluginBuild) {
		build.OnResolve(api.OnResolveOptions{Filter: ".*"}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
			name := args.Path
			if args.Importer != "" {
				if !strings.HasPrefix(name, ".") {
					return api.OnResolveResult{Path: name, External: true}, nil
				}
				name = path.Join(path.Dir(args.Importer), name)
			}
			if _, err := safeIOSPackagePath(name); err != nil {
				return api.OnResolveResult{}, err
			}
			for _, suffix := range []string{"", ".js", ".mjs", ".cjs", ".json", ".ts", ".tsx", ".jsx", "/index.js", "/index.mjs", "/index.ts"} {
				key := name + suffix
				if _, ok := files[key]; ok {
					return api.OnResolveResult{Path: key, Namespace: "ios-page"}, nil
				}
			}
			return api.OnResolveResult{}, fmt.Errorf("找不到页面模块 %s", name)
		})
		build.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: "ios-page"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
			key := args.Path
			data := files[key]
			if len(data) > 8<<20 || key == IOSPageScript || key == "package.source.json" {
				return api.OnLoadResult{}, errors.New("无效的页面模块")
			}
			loader := api.LoaderJS
			switch strings.ToLower(path.Ext(key)) {
			case ".ts":
				loader = api.LoaderTS
			case ".tsx":
				loader = api.LoaderTSX
			case ".jsx":
				loader = api.LoaderJSX
			case ".json":
				text := string(data)
				return api.OnLoadResult{Contents: &text, Loader: api.LoaderJSON}, nil
			case ".js", ".mjs", ".cjs":
			default:
				return api.OnLoadResult{}, errors.New("页面模块类型不支持")
			}
			file := "/package/" + key
			quote := func(value string) string { encoded, _ := json.Marshal(value); return string(encoded) }
			uri := (&url.URL{Scheme: "file", Path: file}).String()
			result := api.Transform(string(data), api.TransformOptions{Sourcefile: key, Loader: loader, Target: api.ES2020, Define: map[string]string{
				"import.meta.url": quote(uri), "import.meta.dir": quote(path.Dir(file)), "import.meta.dirname": quote(path.Dir(file)), "import.meta.filename": quote(file), "__dirname": quote(path.Dir(file)), "__filename": quote(file),
			}, TsconfigRaw: "{}"})
			if len(result.Errors) > 0 {
				return api.OnLoadResult{Errors: result.Errors}, nil
			}
			text := string(result.Code)
			return api.OnLoadResult{Contents: &text, Loader: api.LoaderJS}, nil
		})
	}}
	result := api.Build(api.BuildOptions{EntryPoints: []string{entry}, Bundle: true, Write: false, Plugins: []api.Plugin{bundle}, Format: api.FormatCommonJS, Target: api.ES2020, Platform: api.PlatformNeutral, TsconfigRaw: "{}", LogLevel: api.LogLevelSilent})
	if len(result.Errors) > 0 || len(result.OutputFiles) != 1 || len(result.OutputFiles[0].Contents) == 0 || len(result.OutputFiles[0].Contents) > 12<<20 {
		return "", errors.New("页面服务脚本格式无效")
	}
	return string(result.OutputFiles[0].Contents), nil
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
