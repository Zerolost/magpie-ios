package gui

import (
	"encoding/base64"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func mobilePagePackageFiles(root string) (map[string]string, error) {
	files := make(map[string]string)
	total := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == "magpie.ios.page.js" || relative == "package.source.json" || relative == "reference.bin" || strings.HasPrefix(relative, ".reference-") {
			return nil
		}
		if strings.Contains(relative, "/") {
			public := false
			for _, prefix := range []string{"dist/", "ui/", "static/", "assets/", "lib/", "page/"} {
				if strings.HasPrefix(relative, prefix) {
					public = true
					break
				}
			}
			if !public {
				return nil
			}
		} else {
			ext := strings.ToLower(filepath.Ext(relative))
			if relative != "package.json" && ext != ".js" && ext != ".mjs" && ext != ".cjs" {
				return nil
			}
		}
		info, err := entry.Info()
		if err != nil || info.Size() < 0 || info.Size() > 20<<20 || total+int(info.Size()) > 24<<20 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[relative] = base64.StdEncoding.EncodeToString(data)
		total += len(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}
