package plugin

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/MoeForge/moejs"
	"github.com/google/uuid"
	"github.com/yetone/magpie/internal/settings"
)

const mobileDataLimit = 32
const mobileDataFileLimit = 16 << 20
const mobileFingerprintHistoryLimit = 201

type mobileDataEntry struct {
	Mode      uint32  `json:"mode,omitempty"`
	File      bool    `json:"file"`
	Directory bool    `json:"directory"`
	Size      int64   `json:"size"`
	Mtime     float64 `json:"mtimeMs"`
	info      os.FileInfo
}

type mobileDataDirent struct {
	Name string `json:"name"`
	File bool   `json:"file"`
	Dir  bool   `json:"dir"`
}

type mobileDataTree struct {
	root          *os.Root
	entries       map[string]mobileDataEntry
	memory        map[string]string
	maxFile       int64
	specialRoot   string
	specialLimit  int
	skipReference bool
}

func mobileDataResult(raw string, err error) (moejs.Value, error) {
	if err == nil {
		return moejs.String(raw), nil
	}
	var errno syscall.Errno
	errors.As(err, &errno)
	code := map[syscall.Errno]string{
		syscall.ENOENT: "ENOENT", syscall.EEXIST: "EEXIST", syscall.EACCES: "EACCES",
		syscall.EPERM: "EACCES", syscall.ELOOP: "EACCES", syscall.EISDIR: "EISDIR",
		syscall.ENOTDIR: "ENOTDIR", syscall.ENOTEMPTY: "ENOTEMPTY", syscall.EINVAL: "EINVAL",
		syscall.EROFS: "EROFS", syscall.ENOSPC: "ENOSPC", syscall.EFBIG: "EFBIG",
	}[errno]
	if code == "" {
		code = "EIO"
	}
	return moejs.String("!FS:" + code), nil
}

func mobileDataJSON(value any) (string, error) {
	data, err := json.Marshal(value)
	return string(data), err
}

func mobileDataMtimeMs(info os.FileInfo) float64 {
	stamp := info.ModTime()
	return float64(stamp.Unix())*1000 + float64(stamp.Nanosecond())/1e6
}

func mobileDataTimeval(value string) (syscall.Timeval, error) {
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return syscall.Timeval{}, syscall.EINVAL
	}
	whole := math.Floor(seconds)
	if whole < -0x1p63 || whole >= 0x1p63 {
		return syscall.Timeval{}, syscall.EINVAL
	}
	microseconds := math.Floor((seconds - whole) * 1e6)
	if microseconds < 0 || microseconds >= 1e6 {
		return syscall.Timeval{}, syscall.EINVAL
	}
	timeval := syscall.NsecToTimeval(int64(microseconds) * 1000)
	timeval.Sec += int64(whole)
	return timeval, nil
}

func mobileDataRelPath(name string) bool {
	if name == "." {
		return true
	}
	if len(name) > 8*128+7 || !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00") || strings.Count(name, "/") >= 8 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || len(part) > 128 {
			return false
		}
	}
	return true
}

func (vm *mobileVM) mobileDataIO(op string, arg func(int) string) (moejs.Value, error) {
	if op == "dataSync" && arg(2) == "cp" {
		original := arg
		op = "dataCp"
		arg = func(index int) string {
			if index == 1 {
				return original(index)
			}
			return original(index + 1)
		}
	}
	name := arg(1)
	if op == "packageReaddir" {
		return mobileDataResult(vm.mobilePackageReaddir(name))
	}
	if vm.worker != nil || !mobileDataRelPath(name) || op == "dataRename" && !mobileDataRelPath(arg(2)) || op == "dataCp" && (!mobileDataRelPath(arg(2)) || name == "." || arg(2) == ".") {
		return mobileDataResult("", syscall.EACCES)
	}
	if op == "dataCp" {
		valid := func(flag string) bool { return flag == "0" || flag == "1" }
		if !valid(arg(3)) || !valid(arg(4)) || !valid(arg(5)) {
			return mobileDataResult("", syscall.EINVAL)
		}
	}
	if op == "dataMkdir" || op == "dataRm" {
		valid := func(flag string) bool { return flag == "0" || flag == "1" }
		if !valid(arg(2)) || op == "dataRm" && !valid(arg(3)) {
			return mobileDataResult("", syscall.EINVAL)
		}
	}
	mobileStorage.Lock()
	defer mobileStorage.Unlock()
	if vm.ctx != nil && vm.ctx.Err() != nil {
		return moejs.Undefined(), vm.ctx.Err()
	}
	tree := mobileDataTree{entries: make(map[string]mobileDataEntry)}
	if vm.validationOnly {
		if vm.validationFiles == nil {
			vm.validationFiles = make(map[string]string)
		}
		tree.memory = vm.validationFiles
		for key, data := range tree.memory {
			path, dir := strings.CutSuffix(key, "/")
			tree.entries[path] = mobileDataEntry{File: !dir, Directory: dir, Size: int64(len(data))}
		}
	} else {
		root, err := mobileDataRoot(vm.file)
		if err != nil {
			return mobileDataResult("", err)
		}
		defer root.Close()
		tree.root = root
		if err := tree.scan("."); err != nil {
			return mobileDataResult("", err)
		}
	}
	return mobileDataResult(tree.run(op, name, arg))
}

func mobileDataRoot(file string) (*os.Root, error) {
	base := filepath.Join(settings.Dir(), "ios-plugins")
	if !filepath.IsAbs(file) || filepath.Clean(file) != file || filepath.Dir(filepath.Dir(file)) != base {
		return nil, syscall.EACCES
	}
	for _, dir := range []string{base, filepath.Dir(file)} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return nil, syscall.EACCES
		}
	}
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() || !mobileFile(file) {
		return nil, syscall.EACCES
	}
	parent, err := iosStorageBase("XDG_CONFIG_HOME", base)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	folder := filepath.Dir(file)
	if name, ok := iosPackageManifestName(folder); ok {
		return iosOpenData(parent, iosBundleStorageKey(folder, strings.TrimSpace(name)), filepath.Base(folder))
	}
	if !iosStorageHex(filepath.Base(folder)) {
		return nil, syscall.EACCES
	}
	scriptDir, err := iosChildDir(parent, filepath.Base(folder), false)
	if err != nil {
		return nil, err
	}
	defer scriptDir.Close()
	return iosOpenData(scriptDir, filepath.Base(file), "")
}

func mobileDataRegular(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return info.Mode().IsRegular() && ok && stat.Nlink == 1
}

func mobileDataNames(root *os.Root, name string, limit int) ([]string, error) {
	dir, err := root.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(limit + 1)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if len(names) > limit {
		return nil, syscall.ENOSPC
	}
	sort.Strings(names)
	return names, nil
}

func (vm *mobileVM) mobilePackageReaddir(name string) (string, error) {
	if vm.bundleRoot == "" || len(name) > 1024 || !utf8.ValidString(name) || !filepath.IsLocal(name) || filepath.Clean(name) != name || strings.ContainsAny(name, "\\:\x00") {
		return "", syscall.EACCES
	}
	if info, err := os.Lstat(vm.bundleRoot); err != nil || !info.IsDir() {
		return "", syscall.EACCES
	}
	root, err := os.OpenRoot(vm.bundleRoot)
	if err != nil {
		return "", err
	}
	defer root.Close()
	rel := "."
	for _, part := range strings.Split(name, "/") {
		rel = filepath.Join(rel, part)
		info, err := root.Lstat(rel)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", syscall.EACCES
		}
		if !info.IsDir() {
			return "", syscall.ENOTDIR
		}
	}
	names, err := mobileDataNames(root, name, iosNPMFileLimit+2)
	if err != nil {
		return "", err
	}
	list := make([]mobileDataDirent, 0, len(names))
	for _, child := range names {
		_, info, err := mobileBundleResource(vm, filepath.Join(name, child))
		if err != nil || !utf8.ValidString(child) || !info.IsDir() && (!mobileDataRegular(info) || info.Size() > mobileLimit) {
			continue
		}
		list = append(list, mobileDataDirent{child, !info.IsDir(), info.IsDir()})
	}
	return mobileDataJSON(list)
}

func (tree *mobileDataTree) fileLimit() int64 {
	if tree.maxFile > 0 {
		return tree.maxFile
	}
	return mobileLimit
}

func (tree *mobileDataTree) special(name string) bool {
	return tree.specialRoot != "" && (name == tree.specialRoot || strings.HasPrefix(name, tree.specialRoot+"/"))
}

func (tree *mobileDataTree) ignored(name string) bool {
	return tree.skipReference && filepath.Dir(name) == "." && mobileFingerprintReferencePath(name)
}

func mobileFingerprintReferencePath(name string) bool {
	if name == "reference.bin" {
		return true
	}
	rawID, ok := strings.CutPrefix(name, ".reference-")
	if !ok {
		return false
	}
	id, err := uuid.Parse(rawID)
	return err == nil && id.String() == rawID
}

func (tree *mobileDataTree) canAdd(name string) bool {
	limit := mobileDataLimit
	if tree.special(name) {
		limit = tree.specialLimit
	}
	count := 0
	for path := range tree.entries {
		if tree.special(path) == tree.special(name) {
			count++
		}
	}
	return count < limit
}

func (tree *mobileDataTree) scanLimit() int {
	return mobileDataLimit + tree.specialLimit + 1
}

func (tree *mobileDataTree) scan(dir string) error {
	names, err := mobileDataNames(tree.root, dir, tree.scanLimit())
	if err != nil {
		return err
	}
	for _, child := range names {
		name := filepath.Join(dir, child)
		if tree.ignored(name) {
			info, err := tree.root.Lstat(name)
			if err != nil {
				return err
			}
			if !mobileDataRegular(info) {
				return syscall.EACCES
			}
			continue
		}
		if !tree.canAdd(name) {
			return syscall.ENOSPC
		}
		if !mobileDataRelPath(name) {
			return syscall.EACCES
		}
		info, err := tree.root.Lstat(name)
		if err != nil {
			return err
		}
		entry := mobileDataEntry{File: !info.IsDir(), Directory: info.IsDir(), Mtime: mobileDataMtimeMs(info), info: info}
		if entry.File {
			if !mobileDataRegular(info) {
				return syscall.EACCES
			}
			fileLimit := tree.maxFile
			if fileLimit <= 0 {
				fileLimit = mobileLimit
			}
			if info.Size() > fileLimit {
				return syscall.EFBIG
			}
			entry.Size = info.Size()
		}
		tree.entries[name] = entry
		if entry.Directory {
			if err := tree.scan(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (tree *mobileDataTree) read(name string) ([]byte, error) {
	entry := tree.entries[name]
	if entry.Directory {
		return nil, syscall.EISDIR
	}
	if !entry.File {
		return nil, syscall.ENOENT
	}
	if tree.root == nil {
		return []byte(tree.memory[name]), nil
	}
	file, err := tree.root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !mobileDataRegular(info) || !os.SameFile(info, entry.info) {
		return nil, syscall.EACCES
	}
	data, err := io.ReadAll(io.LimitReader(file, tree.fileLimit()+1))
	if int64(len(data)) > tree.fileLimit() {
		return nil, syscall.EFBIG
	}
	return data, err
}

func (tree *mobileDataTree) write(name, raw string, appendMode, exclusive bool) error {
	entry := tree.entries[name]
	if exclusive && (entry.File || entry.Directory) {
		return syscall.EEXIST
	}
	if entry.Directory {
		return syscall.EISDIR
	}
	if !entry.File && !tree.canAdd(name) {
		return syscall.ENOSPC
	}
	if int64(len(raw)/2) > tree.fileLimit() || appendMode && entry.Size+int64(len(raw)/2) > tree.fileLimit() {
		return syscall.EFBIG
	}
	data, err := hex.DecodeString(raw)
	if err != nil {
		return syscall.EINVAL
	}
	if appendMode && entry.File {
		old, err := tree.read(name)
		if err != nil {
			return err
		}
		if int64(len(old))+int64(len(data)) > tree.fileLimit() {
			return syscall.EFBIG
		}
		data = append(old, data...)
	}
	if tree.root == nil {
		tree.memory[name] = string(data)
		return nil
	}
	target := name
	if entry.File {
		target = ".write-" + uuid.NewString()
	}
	file, err := tree.root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		tree.root.Remove(target)
		return err
	}
	if entry.File {
		if err := tree.root.Rename(target, name); err != nil {
			tree.root.Remove(target)
			return err
		}
	}
	info, err := tree.root.Lstat(name)
	if err != nil {
		return err
	}
	if !mobileDataRegular(info) {
		return syscall.EACCES
	}
	tree.entries[name] = mobileDataEntry{File: true, Size: int64(len(data)), Mtime: mobileDataMtimeMs(info), info: info}
	return nil
}

func (tree *mobileDataTree) utimes(name, atimeValue, mtimeValue string) error {
	atime, err := mobileDataTimeval(atimeValue)
	if err != nil {
		return err
	}
	mtime, err := mobileDataTimeval(mtimeValue)
	if err != nil {
		return err
	}
	entry := tree.entries[name]
	if tree.root == nil {
		entry.Mtime = float64(mtime.Sec)*1000 + float64(mtime.Usec)/1000
		tree.entries[name] = entry
		return nil
	}
	file, err := tree.root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || entry.info == nil || !os.SameFile(info, entry.info) {
		return syscall.EACCES
	}
	if err := syscall.Futimes(int(file.Fd()), []syscall.Timeval{atime, mtime}); err != nil {
		return err
	}
	if updated, err := file.Stat(); err == nil {
		entry.Mtime = mobileDataMtimeMs(updated)
		entry.info = updated
		tree.entries[name] = entry
	}
	return nil
}

func (tree *mobileDataTree) copy(source, destination string, recursive, force, errorOnExist bool) error {
	entry, exists := tree.entries[source]
	if !exists {
		return syscall.ENOENT
	}
	if source == destination || entry.Directory && strings.HasPrefix(destination, source+"/") {
		return syscall.EINVAL
	}
	if entry.Directory && !recursive {
		return syscall.EISDIR
	}
	parent := filepath.Dir(destination)
	if parent != "." && !tree.entries[parent].Directory {
		if tree.entries[parent].File {
			return syscall.ENOTDIR
		}
		if err := tree.mkdir(parent, true); err != nil {
			return err
		}
	}
	return tree.copyEntry(source, destination, recursive, force, errorOnExist)
}

func (tree *mobileDataTree) copyEntry(source, destination string, recursive, force, errorOnExist bool) error {
	if !mobileDataRelPath(destination) || destination == "." {
		return syscall.EACCES
	}
	sourceEntry, exists := tree.entries[source]
	if !exists {
		return syscall.ENOENT
	}
	destinationEntry, destinationExists := tree.entries[destination]
	if sourceEntry.Directory {
		if destinationExists && !destinationEntry.Directory {
			return syscall.ENOTDIR
		}
		if !destinationExists {
			if err := tree.mkdir(destination, false); err != nil {
				return err
			}
		}
		children := make([]string, 0)
		for path := range tree.entries {
			if filepath.Dir(path) == source {
				children = append(children, path)
			}
		}
		sort.Strings(children)
		for _, child := range children {
			if err := tree.copyEntry(child, filepath.Join(destination, filepath.Base(child)), recursive, force, errorOnExist); err != nil {
				return err
			}
		}
		return nil
	}
	if destinationExists && destinationEntry.Directory {
		return syscall.EISDIR
	}
	if destinationExists && !force {
		if errorOnExist {
			return syscall.EEXIST
		}
		return nil
	}
	data, err := tree.read(source)
	if err != nil {
		return err
	}
	return tree.write(destination, hex.EncodeToString(data), false, false)
}

func (tree *mobileDataTree) run(op, name string, arg func(int) string) (string, error) {
	if op == "dataMkdir" {
		return "", tree.mkdir(name, arg(2) == "1")
	}
	if op == "dataCp" {
		return "", tree.copy(name, arg(2), arg(3) == "1", arg(4) == "1", arg(5) == "1")
	}
	entry, exists := tree.entries[name]
	if name == "." {
		switch op {
		case "dataStat", "dataReaddir":
			entry, exists = mobileDataEntry{Directory: true}, true
		case "dataReadHex":
			return "", syscall.EISDIR
		default:
			return "", syscall.EROFS
		}
	}
	force := op == "dataRm" && arg(3) == "1"
	if err := tree.parents(name); err != nil {
		if force && err == syscall.ENOENT {
			return "", nil
		}
		return "", err
	}
	if op == "dataWriteHex" || op == "dataAppendHex" {
		return "", tree.write(name, arg(2), op == "dataAppendHex", arg(3) == "wx")
	}
	if !exists {
		if force {
			return "", nil
		}
		return "", syscall.ENOENT
	}
	switch op {
	case "dataStat":
		if entry.info != nil {
			entry.Mode = uint32(entry.info.Mode().Perm())
		}
		return mobileDataJSON(entry)
	case "dataSync", "dataChmod":
		if op == "dataSync" && arg(2) == "utimes" {
			return "", tree.utimes(name, arg(3), arg(4))
		}
		var mode uint64
		if op == "dataChmod" {
			var err error
			mode, err = strconv.ParseUint(arg(2), 10, 9)
			if err != nil {
				return "", syscall.EINVAL
			}
		}
		if tree.root == nil {
			return "", nil
		}
		f, err := tree.root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return "", err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || entry.info == nil || !os.SameFile(info, entry.info) {
			return "", syscall.EACCES
		}
		if op == "dataChmod" {
			return "", f.Chmod(os.FileMode(mode))
		}
		return "", f.Sync()
	case "dataReadHex":
		data, err := tree.read(name)
		return hex.EncodeToString(data), err
	case "dataReaddir":
		if !entry.Directory {
			return "", syscall.ENOTDIR
		}
		list := make([]mobileDataDirent, 0)
		for path, child := range tree.entries {
			if filepath.Dir(path) == name {
				list = append(list, mobileDataDirent{filepath.Base(path), child.File, child.Directory})
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		return mobileDataJSON(list)
	case "dataRename":
		return "", tree.rename(name, arg(2))
	case "dataUnlink", "dataRm":
		if entry.Directory && op == "dataUnlink" {
			return "", syscall.EISDIR
		}
		paths := tree.subtree(name)
		if len(paths) > 1 && arg(2) != "1" {
			return "", syscall.ENOTEMPTY
		}
		sort.Sort(sort.Reverse(sort.StringSlice(paths)))
		for _, path := range paths {
			if tree.root == nil {
				delete(tree.memory, tree.key(path))
			} else if err := tree.root.Remove(path); err != nil {
				return "", err
			}
		}
		return "", nil
	}
	return "", syscall.EINVAL
}

func (tree *mobileDataTree) parents(name string) error {
	for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
		if tree.entries[dir].File {
			return syscall.ENOTDIR
		}
	}
	if dir := filepath.Dir(name); dir != "." && !tree.entries[dir].Directory {
		return syscall.ENOENT
	}
	return nil
}

func (tree *mobileDataTree) mkdir(name string, recursive bool) error {
	if name == "." || tree.entries[name].Directory {
		if recursive {
			return nil
		}
		return syscall.EEXIST
	}
	if tree.entries[name].File {
		return syscall.EEXIST
	}
	var missing []string
	for dir := name; dir != "." && !tree.entries[dir].Directory; dir = filepath.Dir(dir) {
		if tree.entries[dir].File {
			return syscall.ENOTDIR
		}
		missing = append(missing, dir)
	}
	if !recursive && len(missing) > 1 {
		return syscall.ENOENT
	}
	ordinary, special := 0, 0
	for path := range tree.entries {
		if tree.special(path) {
			special++
		} else {
			ordinary++
		}
	}
	for _, path := range missing {
		if tree.special(path) {
			if special >= tree.specialLimit {
				return syscall.ENOSPC
			}
			special++
		} else {
			if ordinary >= mobileDataLimit {
				return syscall.ENOSPC
			}
			ordinary++
		}
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if tree.root == nil {
			tree.memory[missing[i]+"/"] = ""
		} else if err := tree.root.Mkdir(missing[i], 0700); err != nil {
			return err
		}
		tree.entries[missing[i]] = mobileDataEntry{Directory: true}
	}
	return nil
}

func (tree *mobileDataTree) key(name string) string {
	if tree.entries[name].Directory {
		return name + "/"
	}
	return name
}

func (tree *mobileDataTree) subtree(name string) []string {
	paths := []string{name}
	for path := range tree.entries {
		if strings.HasPrefix(path, name+"/") {
			paths = append(paths, path)
		}
	}
	return paths
}

func (tree *mobileDataTree) rename(old, next string) error {
	if next == "." {
		return syscall.EROFS
	}
	if old == next {
		return nil
	}
	if strings.HasPrefix(next, old+"/") && tree.entries[old].Directory {
		return syscall.EINVAL
	}
	if err := tree.parents(next); err != nil {
		return err
	}
	src, dst := tree.entries[old], tree.entries[next]
	if dst.Directory {
		if !src.Directory {
			return syscall.EISDIR
		}
		if len(tree.subtree(next)) != 1 {
			return syscall.ENOTEMPTY
		}
	} else if dst.File && src.Directory {
		return syscall.ENOTDIR
	}
	paths := tree.subtree(old)
	for _, path := range paths {
		if !mobileDataRelPath(next + path[len(old):]) {
			return syscall.EACCES
		}
	}
	if tree.root != nil {
		if !dst.Directory && !dst.File {
			if _, err := tree.root.Lstat(next); !errors.Is(err, os.ErrNotExist) {
				return syscall.EEXIST
			}
		}
		return tree.root.Rename(old, next)
	}
	for _, path := range paths {
		key := tree.key(path)
		tree.memory[next+key[len(old):]] = tree.memory[key]
		delete(tree.memory, key)
	}
	return nil
}

func IOSWithPageData(bundleRoot string, work func(*os.Root) error) error {
	base := iosPackageBase()
	if !filepath.IsAbs(bundleRoot) || filepath.Dir(bundleRoot) != base || filepath.Base(bundleRoot) != "bundle-"+strings.TrimPrefix(filepath.Base(bundleRoot), "bundle-") {
		return syscall.EACCES
	}
	pkg, ok := iosPackageManifestName(bundleRoot)
	if !ok || pkg == "" {
		return syscall.EACCES
	}
	mapping, err := readIOSRegistry()
	if err != nil {
		return err
	}
	registered := false
	for _, root := range iosPackageRoots(mapping) {
		if root == bundleRoot || iosCurrentBundle(root) == bundleRoot {
			registered = true
			break
		}
	}
	if !registered {
		list, listErr := LoadNow()
		if listErr != nil {
			return listErr
		}
		for _, entry := range list.Plugins {
			if IsPath(entry.Spec) && iosCurrentBundle(strings.TrimPrefix(entry.Spec, "file://")) == bundleRoot {
				registered = true
				break
			}
		}
	}
	if !registered {
		return syscall.EACCES
	}
	mobileStorage.Lock()
	defer mobileStorage.Unlock()
	file := filepath.Join(bundleRoot, "magpie.ios.page.js")
	root, err := mobileDataRoot(file)
	if err != nil {
		return err
	}
	defer root.Close()
	return work(root)
}

func IOSPageDataIO(bundleRoot, operation, name, destination string, data []byte) (string, error) {
	if !mobileDataRelPath(name) || operation == "rename" && !mobileDataRelPath(destination) || operation != "rename" && destination != "" {
		return "", syscall.EACCES
	}
	var value string
	err := IOSWithPageData(bundleRoot, func(root *os.Root) error {
		fingerprint := IOSFingerprintVerified(bundleRoot)
		if fingerprint && (mobileFingerprintReferencePath(name) || operation == "rename" && mobileFingerprintReferencePath(destination)) {
			return syscall.EACCES
		}
		tree := mobileDataTree{root: root, entries: map[string]mobileDataEntry{}, maxFile: mobileDataFileLimit}
		if fingerprint {
			tree.specialRoot = "jobs"
			tree.specialLimit = mobileFingerprintHistoryLimit
			tree.skipReference = true
		}
		if err := tree.scan("."); err != nil {
			return err
		}
		arg := func(index int) string {
			if index != 2 {
				return ""
			}
			if operation == "rename" {
				return destination
			}
			return hex.EncodeToString(data)
		}
		var err error
		switch operation {
		case "read":
			value, err = tree.run("dataReadHex", name, arg)
		case "write":
			if len(data) > mobileDataFileLimit {
				return syscall.EFBIG
			}
			value, err = tree.run("dataWriteHex", name, arg)
		case "append":
			if len(data) > mobileDataFileLimit {
				return syscall.EFBIG
			}
			value, err = tree.run("dataAppendHex", name, arg)
		case "mkdir":
			value, err = tree.run("dataMkdir", name, func(index int) string {
				if index == 2 {
					return "1"
				}
				return ""
			})
		case "readdir":
			value, err = tree.run("dataReaddir", name, arg)
		case "stat", "access":
			value, err = tree.run("dataStat", name, arg)
		case "rename":
			value, err = tree.run("dataRename", name, arg)
		case "unlink":
			value, err = tree.run("dataUnlink", name, arg)
		case "rm":
			value, err = tree.run("dataRm", name, func(index int) string {
				if index == 2 || index == 3 {
					return "1"
				}
				return ""
			})
		default:
			err = syscall.EINVAL
		}
		return err
	})
	return value, err
}
