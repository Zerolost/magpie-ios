from __future__ import annotations

import json
import os
import shutil
import subprocess
from pathlib import Path

MODULE = "github.com/MoeForge/moejs"
VERSION = "v0.2.0-alpha.6"


def replace_once(path: Path, old: str, new: str) -> None:
  source = path.read_text()
  if source.count(old) != 1:
    raise RuntimeError(f"MoeJS v0.1.0 patch anchor mismatch: {path}")
  path.write_text(source.replace(old, new, 1))


def patch_source(root: Path) -> None:
  jobs = root / "engine" / "jobs.go"
  replace_once(jobs, "\tqueue    []job\n\thead     int // queue[head:] is still to run\n\tdraining bool\n", "\tqueue        []job\n\thead         int // queue[head:] is still to run\n\tpriority     []job\n\tpriorityHead int\n\tdraining     bool\n")
  replace_once(jobs, "\treturn len(j.queue) != 0 || len(j.kept) != 0\n", "\treturn len(j.queue) != 0 || len(j.priority) != 0 || len(j.kept) != 0\n")
  replace_once(jobs, "func (r *Realm) enqueue(jb job) {\n\tj := r.jobState()\n\tj.queue = append(j.queue, jb)\n\tr.jobsPending = true\n}\n", "func (r *Realm) enqueue(jb job) {\n\tj := r.jobState()\n\tj.queue = append(j.queue, jb)\n\tr.jobsPending = true\n}\n\nfunc (r *Realm) EnqueuePriorityJob(fn Value) error {\n\tif !IsCallable(fn) {\n\t\treturn r.TypeError(\"%s is not a function\", r.DisplayString(fn))\n\t}\n\tif r.IsForeign(fn) {\n\t\treturn ErrForeign\n\t}\n\tj := r.jobState()\n\tj.priority = append(j.priority, job{fn: fn.AsObject()})\n\tr.jobsPending = true\n\treturn nil\n}\n")
  replace_once(jobs, "\tif len(j.queue) == 0 {\n", "\tif len(j.queue) == 0 && len(j.priority) == 0 {\n")
  old_loop = """\tfor j.head < len(j.queue) {
\t\tif ierr := r.CheckInterrupt(); ierr != nil {
\t\t\tr.dropJobs(nil, ierr)
\t\t\treturn ierr
\t\t}
\t\tjb := j.queue[j.head]
\t\tj.queue[j.head] = job{}
\t\tj.head++
\t\tif j.head == len(j.queue) {
\t\t\tj.queue, j.head = j.queue[:0], 0
\t\t} else if j.head >= 1024 && 2*j.head >= len(j.queue) {
\t\t\tn := copy(j.queue, j.queue[j.head:])
\t\t\tclear(j.queue[n:])
\t\t\tj.queue, j.head = j.queue[:n], 0
\t\t}
\t\tjerr := r.runJob(&jb)
\t\tj.clearKept()
\t\tif m != nil && m.allocated > m.room {
\t\t\tr.betweenJobs(m)
\t\t}
\t\tif jerr == nil {
\t\t\tcontinue
\t\t}
\t\tif _, ok := jerr.(*InterruptedError); ok {
\t\t\tr.dropJobs(jb.reaction, jerr)
\t\t\treturn jerr
\t\t}
\t\tif err == nil {
\t\t\terr = jerr
\t\t}
\t}
"""
  new_loop = """\tdrainPriority := true
\tfor j.priorityHead < len(j.priority) || j.head < len(j.queue) {
\t\tif drainPriority && j.priorityHead == len(j.priority) {
\t\t\tdrainPriority = false
\t\t}
\t\tif !drainPriority && j.head == len(j.queue) {
\t\t\tdrainPriority = true
\t\t}
\t\tif ierr := r.CheckInterrupt(); ierr != nil {
\t\t\tr.dropJobs(nil, ierr)
\t\t\treturn ierr
\t\t}
\t\tpriority := drainPriority
\t\tvar jb job
\t\tif priority {
\t\t\tjb = j.priority[j.priorityHead]
\t\t\tj.priority[j.priorityHead] = job{}
\t\t\tj.priorityHead++
\t\t\tif j.priorityHead == len(j.priority) {
\t\t\t\tj.priority, j.priorityHead = j.priority[:0], 0
\t\t\t} else if j.priorityHead >= 1024 && 2*j.priorityHead >= len(j.priority) {
\t\t\t\tn := copy(j.priority, j.priority[j.priorityHead:])
\t\t\t\tclear(j.priority[n:])
\t\t\t\tj.priority, j.priorityHead = j.priority[:n], 0
\t\t\t}
\t\t} else {
\t\t\tjb = j.queue[j.head]
\t\t\tj.queue[j.head] = job{}
\t\t\tj.head++
\t\t\tif j.head == len(j.queue) {
\t\t\t\tj.queue, j.head = j.queue[:0], 0
\t\t\t} else if j.head >= 1024 && 2*j.head >= len(j.queue) {
\t\t\t\tn := copy(j.queue, j.queue[j.head:])
\t\t\t\tclear(j.queue[n:])
\t\t\t\tj.queue, j.head = j.queue[:n], 0
\t\t\t}
\t\t}
\t\tjerr := r.runJob(&jb)
\t\tj.clearKept()
\t\tif m != nil && m.allocated > m.room {
\t\t\tr.betweenJobs(m)
\t\t}
\t\tif jerr == nil {
\t\t\tcontinue
\t\t}
\t\tif _, ok := jerr.(*InterruptedError); ok {
\t\t\tr.dropJobs(jb.reaction, jerr)
\t\t\treturn jerr
\t\t}
\t\tif priority {
\t\t\tj.dropPriority()
\t\t}
\t\tif err == nil {
\t\t\terr = jerr
\t\t}
\t}
"""
  replace_once(jobs, old_loop, new_loop)
  replace_once(jobs, "\tif cap(j.queue) > 1024 {\n\t\tj.queue = nil\n\t}\n\treturn r.endRun(err)\n", "\tif cap(j.queue) > 1024 {\n\t\tj.queue = nil\n\t}\n\tif cap(j.priority) > 1024 {\n\t\tj.priority = nil\n\t}\n\treturn r.endRun(err)\n")
  replace_once(jobs, "func (j *jobState) drop() {\n\tif cap(j.queue) > 1024 {\n\t\tj.queue = nil\n\t} else {\n\t\tclear(j.queue)\n\t\tj.queue = j.queue[:0]\n\t}\n\tj.head = 0\n}\n", "func (j *jobState) drop() {\n\tif cap(j.queue) > 1024 {\n\t\tj.queue = nil\n\t} else {\n\t\tclear(j.queue)\n\t\tj.queue = j.queue[:0]\n\t}\n\tj.head = 0\n\tj.dropPriority()\n}\n\nfunc (j *jobState) dropPriority() {\n\tif cap(j.priority) > 1024 {\n\t\tj.priority = nil\n\t} else {\n\t\tclear(j.priority)\n\t\tj.priority = j.priority[:0]\n\t}\n\tj.priorityHead = 0\n}\n")
  memlive = root / "engine" / "memlive.go"
  replace_once(memlive, "\t\tw.size += int64(cap(j.kept))*liveValue + int64(cap(j.queue))*int64(unsafe.Sizeof(job{}))\n", "\t\tw.size += int64(cap(j.kept))*liveValue + int64(cap(j.queue)+cap(j.priority))*int64(unsafe.Sizeof(job{}))\n")
  replace_once(memlive, "\t\tfor i := j.head; i < len(j.queue); i++ {\n\t\t\tjb := &j.queue[i]\n\t\t\tw.reaction(jb.reaction)\n\t\t\tw.object(jb.promise)\n\t\t\tw.object(jb.fn)\n\t\t\tw.value(jb.arg)\n\t\t}\n", "\t\tfor i := j.head; i < len(j.queue); i++ {\n\t\t\tjb := &j.queue[i]\n\t\t\tw.reaction(jb.reaction)\n\t\t\tw.object(jb.promise)\n\t\t\tw.object(jb.fn)\n\t\t\tw.value(jb.arg)\n\t\t}\n\t\tfor i := j.priorityHead; i < len(j.priority); i++ {\n\t\t\tw.object(j.priority[i].fn)\n\t\t}\n")

  gofmt = os.environ.get("GOFMT_BINARY", "gofmt")
  subprocess.run([gofmt, "-w", str(jobs), str(memlive)], check=True)


def copy_writable(source: str, destination: str) -> str:
  copied: str = shutil.copy2(source, destination)
  os.chmod(copied, os.stat(copied, follow_symlinks=False).st_mode | 0o200, follow_symlinks=False)
  return copied


def make_tree_writable(root: Path) -> None:
  paths: list[Path] = [root, *root.rglob("*")]
  for path in paths:
    if path.is_dir():
      os.chmod(path, os.stat(path, follow_symlinks=False).st_mode | 0o700, follow_symlinks=False)


def apply(destination: Path) -> None:
  go = os.environ.get("GO_BINARY", "go")
  download = subprocess.run([go, "mod", "download", "-json", f"{MODULE}@{VERSION}"], cwd=destination, check=True, text=True, stdout=subprocess.PIPE)
  source = Path(json.loads(download.stdout)["Dir"])
  target = destination.parent / "moejs-priority"
  if target.exists():
    shutil.rmtree(target)
  shutil.copytree(source, target, ignore=shutil.ignore_patterns(".git"), copy_function=copy_writable)
  make_tree_writable(target)
  patch_source(target)
  subprocess.run([go, "mod", "edit", f"-replace={MODULE}=../moejs-priority"], cwd=destination, check=True)
  print(f"Installed priority-job hook for {MODULE}@{VERSION}")
