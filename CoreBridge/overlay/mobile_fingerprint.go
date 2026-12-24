package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"sort"
)

func iosFingerprintRelease(dir, name string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Lstat("dist")
	if err != nil || !info.IsDir() {
		return false
	}
	names := []string{"dist/plugin.js", "package.json"}
	for _, folder := range []string{"dist/ui", "page"} {
		info, err := root.Lstat(folder)
		if err != nil || !info.IsDir() {
			return false
		}
		err = fs.WalkDir(root.FS(), folder, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if path != folder && path != "dist/ui/assets" {
					return fs.ErrInvalid
				}
				return nil
			}
			if !entry.Type().IsRegular() || len(names) >= 9 {
				return fs.ErrInvalid
			}
			names = append(names, path)
			return nil
		})
		if err != nil {
			return false
		}
	}
	sort.Strings(names)
	h := sha256.New()
	for _, path := range names {
		info, err := root.Lstat(path)
		if err != nil || !mobileDataRegular(info) || info.Size() > 512<<10 {
			return false
		}
		file, err := root.Open(path)
		if err != nil {
			return false
		}
		actual, err := file.Stat()
		if err != nil || !os.SameFile(info, actual) {
			file.Close()
			return false
		}
		io.WriteString(h, path+"\x00")
		n, err := io.Copy(h, io.LimitReader(file, info.Size()+1))
		file.Close()
		if err != nil || n != info.Size() {
			return false
		}
		h.Write([]byte{0})
	}
	digest := hex.EncodeToString(h.Sum(nil))
	switch name {
	case iosFingerprintPackage:
		switch digest {
		case "82412401ddf30e324ebaea90a93aa40930845cf2942d9f8faab443cb9ea5cf33",
			"3e292bbd5d7ae61bb05cbb08bcb1aa22964b60499362aa973dc73b1a1f83ccf7",
			"43147c2bf4a4d530a76b241d4106c9c4dcd0807eb993016dcc94d196188b0329",
			"d086d7bc3bca1ffb9fca476a6b8cebffef3c3a03546e2fe44f83f1b16897957e":
			return true
		}
	case "magpie-fingerprint":
		return digest == "dfe545c75d480af5aed85a9c734cff019b5368ad671785d9d4c59b55f299319d"
	}
	return false
}
