package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/yetone/magpie/internal/cssslim"
	"github.com/yetone/magpie/internal/jsascii"
	"github.com/yetone/magpie/internal/jsslim"
	"github.com/yetone/magpie/internal/zipzstd"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
)

func main() {
	arc, err := zip.OpenReader("internal/gui/assets.zip")
	if err != nil {
		panic(err)
	}
	defer arc.Close()
	zipzstd.Register(&arc.Reader)
	blocks := regexp.MustCompile(`(?ms)^  "?([\w-]+)"?: \{[^\n]*\n.*?^  \},?\r?(?:\n|\z)`)
	result := map[string]string{}
	for _, entry := range arc.File {
		name := strings.TrimPrefix(entry.Name, "assets/")
		if !strings.HasPrefix(entry.Name, "assets/") || path.Clean(name) != name || strings.HasPrefix(name, "..") || entry.UncompressedSize64 > 8<<20 {
			panic(entry.Name)
		}
		data, err := os.ReadFile("internal/gui/" + entry.Name)
		if err != nil {
			panic(err)
		}
		if jsascii.Of(name) {
			data, err = jsslim.Slim(name, data)
			if err != nil {
				panic(err)
			}
			data = jsascii.Escape(data)
		}
		if cssslim.Of(name) {
			data = cssslim.Slim(data)
		}
		f, err := entry.Open()
		if err != nil {
			panic(err)
		}
		raw, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
		f.Close()
		sum := sha256.Sum256(raw)
		if err != nil || string(sum[:]) != entry.Comment || !bytes.Equal(data, raw) {
			panic(entry.Name)
		}
		if path.Base(name) != "i18n.js" {
			continue
		}
		matches := blocks.FindAllSubmatchIndex(raw, -1)
		for _, lang := range []string{"en", "zh", "zh-TW", "de", "ko", "ja"} {
			var out []byte
			start := 0
			for _, m := range matches {
				if string(raw[m[2]:m[3]]) != lang {
					out = append(out, raw[start:m[0]]...)
					start = m[1]
				}
			}
			out = append(out, raw[start:]...)
			hash := sha256.Sum256(jsascii.Escape(out))
			result[name+":"+lang] = fmt.Sprintf("%x", hash[:6])
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		panic(err)
	}
}
