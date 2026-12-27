package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIOSNPMFSCallbackMethods(t *testing.T) {
	source := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const fs=require('node:fs');
const p='/data/fs-callback-methods';
const file=p+'/file.txt';
const call=(fn)=>new Promise((resolve,reject)=>fn((error,value)=>error?reject(error):resolve(value)));
await call(done=>fs.mkdir(p,{recursive:true},done));
await call(done=>fs.writeFile(file,'abc',done));
const appended=await call(done=>fs.appendFile(file,'def',done));
const read=await call(done=>fs.readFile(file,'utf8',done));
const stat=await call(done=>fs.stat(file,done));
const names=await call(done=>fs.readdir(p,done));
const fd=await call(done=>fs.open(file,'r+',done));
const buffer=Buffer.alloc(2);
const lowRead=await new Promise((resolve,reject)=>fs.read(fd,buffer,0,2,1,(error,bytes,same)=>error?reject(error):resolve({bytes,same})));
const writeBuffer=Buffer.from('XY');
const lowWrite=await new Promise((resolve,reject)=>fs.write(fd,writeBuffer,0,2,4,(error,bytes,same)=>error?reject(error):resolve({bytes,same})));
const fstat=await call(done=>fs.fstat(fd,done));
await call(done=>fs.close(fd,done));
const after=await new Promise((resolve,reject)=>fs.readFile(file,'utf8',(error,value)=>error?reject(error):resolve(value)));
await call(done=>fs.unlink(file,done));
await call(done=>fs.rmdir(p,done));
return {voidResult:appended===undefined,read,names:names.sort(),statFile:stat.isFile(),statSize:stat.size,lowRead:lowRead.bytes,lowReadText:buffer.toString(),lowReadBufferSame:lowRead.same===buffer,lowWrite:lowWrite.bytes,lowWriteBufferSame:lowWrite.same===writeBuffer,fstatSize:fstat.size,after};
})())`
	got := iosFSPromisesRuntime(t, source)
	want := `{"voidResult":true,"read":"abcdef","names":["file.txt"],"statFile":true,"statSize":6,"lowRead":2,"lowReadText":"bc","lowReadBufferSame":true,"lowWrite":2,"lowWriteBufferSame":true,"fstatSize":6,"after":"abcdXY"}`
	if got != want {
		t.Fatalf("callback fs contract mismatch: want=%s got=%s", want, got)
	}
}

func TestIOSNPMFSFileHandleAndStreamsDifferential(t *testing.T) {
	body := `const fs=require('node:fs');
const p=require('node:fs/promises');
const base=process.argv[2]||'/data/fs-handle-streams';
const file=base+'/source.bin';
const output=base+'/output.bin';
const callback=(fn)=>new Promise((resolve,reject)=>fn((error,value)=>error?reject(error):resolve(value)));
await p.mkdir(base,{recursive:true});
await p.writeFile(file,Buffer.from('0123456789'));
const handle=await p.open(file,'r+');
const first=Buffer.alloc(3);
const read=await handle.read(first,0,3,2);
const write=await handle.write(Buffer.from('XYZ'),0,3,5);
const handleStat=await handle.stat();
const streamChunks=[];
await new Promise((resolve,reject)=>{const stream=fs.createReadStream(file,{start:1,end:6,highWaterMark:2});stream.on('data',chunk=>streamChunks.push(chunk.toString('hex')));stream.once('error',reject);stream.once('end',resolve)});
const writer=fs.createWriteStream(output,{highWaterMark:2});
const finished=new Promise((resolve,reject)=>{writer.once('error',reject);writer.once('finish',resolve)});
writer.write('ab');writer.end(Buffer.from([0,255]));await finished;
const handleText=await handle.readFile('utf8');
await handle.close();
return {read:read.bytesRead,first:first.toString(),write:write.bytesWritten,handleText,handleSize:handleStat.size,streamChunks,streamText:Buffer.from(streamChunks.join(''),'hex').toString(),written:(await p.readFile(output)).toString('hex'),handleTag:Object.prototype.toString.call(handle)};`
	reference := t.TempDir()
	referenceBase := filepath.Join(reference, "runtime")
	nodeSource := `(async()=>{` + body + `})().then(value=>process.stdout.write(JSON.stringify(value))).catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	if err := os.WriteFile(filepath.Join(reference, iosFSPromisesNodeFixtureFile), []byte(nodeSource), 0600); err != nil {
		t.Fatal(err)
	}
	want := iosNode22Strict(t, reference, iosFSPromisesNodeFixtureFile, referenceBase)
	iosSource := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{` + body + `})())`
	got := iosFSPromisesRuntime(t, iosSource)
	if got != want {
		t.Fatalf("Node 22 fs FileHandle/stream mismatch: Node=%s iPhone=%s", want, got)
	}
}

func TestIOSNPMFSFileHandleBoundaries(t *testing.T) {
	source := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const fs=require('node:fs');
const p=require('node:fs/promises');
const base='/data/fs-handle-boundaries';
const file=base+'/file.bin';
const code=async operation=>{try{const value=await operation();return value===undefined?'ok':value}catch(error){return error.code||error.name||'unknown'}};
await p.mkdir(base,{recursive:true});
await p.writeFile(file,'abc');
const handle=await p.open(file,'r+');
const result={
  invalidFlag:await code(()=>p.open(file,'bad')),
  traversal:await code(()=>p.open('/data/../package/package.json','r')),
  packageWrite:await code(()=>p.open('/package/package.json','w')),
  readOnlyWrite:await (async()=>{const readOnly=await p.open(file,'r');return code(()=>readOnly.write('x'))})(),
  readFilePosition:await (async()=>{const positioned=await p.open(file,'r');const one=Buffer.alloc(1);await positioned.read(one,0,1,null);return positioned.readFile('utf8')})(),
  doubleCloseFd:await (async()=>{const closed=await p.open(file,'r');await closed.close();await closed.close();return closed.fd})(),
  callbackReadFilePosition:await (async()=>{const descriptor=fs.openSync(file,'r');const one=Buffer.alloc(1);fs.readSync(descriptor,one,0,1,null);const rest=await new Promise((resolve,reject)=>fs.readFile(descriptor,'utf8',(error,value)=>error?reject(error):resolve(value)));fs.closeSync(descriptor);return rest})(),
  closedStat:await (async()=>{const closed=await p.open(file,'r');await closed.close();return code(()=>closed.stat())})(),
  missingReadStream:await new Promise(resolve=>{const stream=fs.createReadStream(base+'/missing');stream.once('error',error=>resolve(error.code||error.name));stream.resume()}),
  sealedWriteStream:await new Promise(resolve=>{const stream=fs.createWriteStream('/package/not-allowed');stream.once('error',error=>resolve(error.code||error.name));stream.end('x')})
};
await handle.close();
return result;
})())`
	got := iosFSPromisesRuntime(t, source)
	want := `{"invalidFlag":"EINVAL","traversal":"EACCES","packageWrite":"EROFS","readOnlyWrite":"EBADF","readFilePosition":"bc","doubleCloseFd":-1,"callbackReadFilePosition":"bc","closedStat":"EBADF","missingReadStream":"ENOENT","sealedWriteStream":"EROFS"}`
	if got != want {
		t.Fatalf("FileHandle and stream boundary mismatch: want=%s got=%s", want, got)
	}
}
