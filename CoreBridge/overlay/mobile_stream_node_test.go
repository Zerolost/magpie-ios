package plugin

import (
	"encoding/json"
	"testing"
)

func TestIOSNPMNode22StreamPipelineDifferential(t *testing.T) {
	root, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	reference := t.TempDir()
	source := `const {Readable,Writable,Transform,PassThrough,finished:finishedCallback}=require('node:stream'); const {pipeline,finished}=require('node:stream/promises');
(async()=>{
  const out=[];
  const source=Readable.from([Buffer.from('a'),Buffer.from('b')],{objectMode:false,highWaterMark:1});
  const upper=new Transform({transform(chunk,encoding,callback){callback(null,Buffer.from(chunk.toString().toUpperCase()))}});
  const sink=new Writable({highWaterMark:1,write(chunk,encoding,callback){out.push(chunk.toString());callback()}});
  await pipeline(source,upper,sink);
  const controlled=new Writable({highWaterMark:2,write(chunk,encoding,callback){callback()}});
  const first=controlled.write(Buffer.from('x'));
  const second=controlled.write(Buffer.from('y'));
  controlled.end();
  await finished(controlled);
  const callbackSink=new Writable({write(chunk,encoding,callback){callback()}});
  callbackSink.end('z');
  const callbackDone=await new Promise((resolve,reject)=>finishedCallback(callbackSink,error=>error?reject(error):resolve(true)));
  const values=[];
  for await(const value of Readable.from([1,2,3])) values.push(value);
  const pass=new PassThrough();
  const passOut=[];
  pass.on('data',chunk=>passOut.push(chunk.toString()));
  pass.end('xy');
  await finished(pass);
  let failure;
  try {
    await pipeline(Readable.from(['x']),new Transform({transform(chunk,encoding,callback){callback(new Error('boom'))}}),new Writable({write(chunk,encoding,callback){callback()}}));
  } catch(error) { failure={name:error.name,message:error.message,code:error.code||null} }
  const abortAgain=new AbortController();
  const abortSource=Readable.from((async function*(){await new Promise(resolve=>setTimeout(resolve,20));yield 'x'})());
  const abortPromise=pipeline(abortSource,new Writable({write(chunk,encoding,callback){callback()}}),{signal:abortAgain.signal}).catch(error=>({name:error.name,message:error.message,code:error.code||null}));
  setTimeout(()=>abortAgain.abort(),1);
  const cancelledLater=await abortPromise;
  const array=new ArrayBuffer(4);
  new Uint8Array(array).set([1,2,3,4]);
  const shared=Buffer.from(array,1,2);
  shared[0]=9;
  const values16=Buffer.from(new Uint16Array([0x1234,0x1ff]));
  let dataView;
  try { dataView=Array.from(Buffer.from(new DataView(new Uint8Array([7,8]).buffer))) } catch(error) { dataView={name:error.name,code:error.code||null} }
  process.stdout.write(JSON.stringify({out,backpressure:[first,second],callbackDone,values,passOut,failure,cancelledLater,shared:Array.from(shared),array:Array.from(new Uint8Array(array)),values16:Array.from(values16),dataView}));
})().catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	iosWorkerFile(t, root, "stream.cjs", source)
	iosNode22Write(t, reference, "stream.cjs", source)
	want := iosNode22(t, reference, "stream.cjs")
	args, err := json.Marshal([]string{"stream.cjs"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := vm.startWorker("run", string(args))
	var result iosWorkerResult
	if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
		t.Fatalf("iPhone stream worker failed: %s: %v", raw, err)
	}
	if result.Stdout != want {
		t.Fatalf("Node 22 stream mismatch: Node=%q iPhone=%q", want, result.Stdout)
	}
}

func TestIOSNPMNode22StreamUnsupportedShape(t *testing.T) {
	root, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	reference := t.TempDir()
	source := `const {Readable,Writable}=require('node:stream');
(async()=>{
  const result=[];
  for(const value of [()=>Readable.from(null),()=>new Writable({highWaterMark:-1})]) {
    try { value(); result.push(null) } catch(error) { result.push({name:error.name,code:error.code||null}) }
  }
  process.stdout.write(JSON.stringify(result))
})().catch(error=>{process.stderr.write(String(error));process.exitCode=1})`
	iosWorkerFile(t, root, "stream-errors.cjs", source)
	iosNode22Write(t, reference, "stream-errors.cjs", source)
	want := iosNode22(t, reference, "stream-errors.cjs")
	args, err := json.Marshal([]string{"stream-errors.cjs"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := vm.startWorker("run", string(args))
	var result iosWorkerResult
	if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
		t.Fatalf("iPhone stream error worker failed: %s: %v", raw, err)
	}
	if result.Stdout != want {
		t.Fatalf("Node 22 stream error mismatch: Node=%q iPhone=%q", want, result.Stdout)
	}
}

func TestIOSNPMNode22TransformEndPropagation(t *testing.T) {
	root, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	reference := t.TempDir()
	source := `const {Readable,Writable,Transform}=require('node:stream'); const {pipeline}=require('node:stream/promises');
(async()=>{
  const run=async(values,options={})=>{
    const output=[];
    const transform=new Transform({...options,transform(chunk,encoding,callback){callback(null,Buffer.from(String(chunk).toUpperCase()))}});
    const sink=new Writable({write(chunk,encoding,callback){output.push(chunk.toString());callback()}});
    let timer;
    const result=await Promise.race([
      pipeline(Readable.from(values),transform,sink).then(()=>({done:true}),error=>({done:false,error:error.code||error.message})),
      new Promise(resolve=>{timer=setTimeout(()=>resolve({done:false,timeout:true}),75)})
    ]);
    clearTimeout(timer);
    return {...result,output};
  };
  const empty=await run([],{flush(callback){callback(null,Buffer.from('tail'))}});
  const one=await run(['x']);
  process.stdout.write(JSON.stringify({empty,one}));
})().catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	iosWorkerFile(t, root, "transform-end.cjs", source)
	iosNode22Write(t, reference, "transform-end.cjs", source)
	want := iosNode22(t, reference, "transform-end.cjs")
	args, err := json.Marshal([]string{"transform-end.cjs"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := vm.startWorker("run", string(args))
	var result iosWorkerResult
	if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
		t.Fatalf("iPhone transform worker failed: %s: %v", raw, err)
	}
	if result.Stdout != want {
		t.Fatalf("Node 22 Transform end mismatch: Node=%q iPhone=%q", want, result.Stdout)
	}
}

func TestIOSNPMNode22StreamBackpressureDrainDifferential(t *testing.T) {
	root, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	reference := t.TempDir()
	source := `const {Writable}=require('node:stream');
(async()=>{
  const run=async(ending)=>{
    const events=[];
    const sink=new Writable({highWaterMark:1,write(chunk,encoding,callback){setTimeout(callback,1)}});
    sink.on('drain',()=>events.push({event:'drain',length:sink.writableLength,needDrain:sink.writableNeedDrain}));
    let accepted;
    let needDrainAtReturn;
    const written=new Promise(resolve=>{
      accepted=sink.write('x',()=>{events.push({event:'write-callback',length:sink.writableLength,needDrain:sink.writableNeedDrain});resolve()});
      needDrainAtReturn=sink.writableNeedDrain;
    });
    let ended=Promise.resolve();
    if(ending) ended=new Promise(resolve=>sink.end(()=>{events.push({event:'end-callback',length:sink.writableLength,needDrain:sink.writableNeedDrain});resolve()}));
    await written;
    await ended;
    return {accepted,needDrainAtReturn,events};
  };
  const empty=async()=>{
    const events=[];
    const sink=new Writable({highWaterMark:0,write(chunk,encoding,callback){setTimeout(callback,1)}});
    sink.on('drain',()=>events.push({event:'drain',length:sink.writableLength,needDrain:sink.writableNeedDrain}));
    let accepted;
    let needDrainAtReturn;
    const written=new Promise(resolve=>{
      accepted=sink.write(Buffer.alloc(0),()=>{events.push({event:'write-callback',length:sink.writableLength,needDrain:sink.writableNeedDrain});resolve()});
      needDrainAtReturn=sink.writableNeedDrain;
    });
    await written;
    return {accepted,needDrainAtReturn,events};
  };
  const queued=async()=>{
    const events=[];
    const accepted=[];
    const needDrainAtReturn=[];
    const sink=new Writable({highWaterMark:2,write(chunk,encoding,callback){setTimeout(callback,1)}});
    sink.on('drain',()=>events.push({event:'drain',length:sink.writableLength,needDrain:sink.writableNeedDrain}));
    const written=['a','b','c'].map((chunk,index)=>new Promise(resolve=>{
      accepted.push(sink.write(chunk,()=>{events.push({event:'write-callback-'+index,length:sink.writableLength,needDrain:sink.writableNeedDrain});resolve()}));
      needDrainAtReturn.push(sink.writableNeedDrain);
    }));
    await Promise.all(written);
    return {accepted,needDrainAtReturn,events};
  };
  const drainEnds=async()=>{
    const events=[];
    const sink=new Writable({highWaterMark:1,write(chunk,encoding,callback){setTimeout(callback,1)}});
    let accepted;
    let needDrainAtReturn;
    const ended=new Promise(resolve=>sink.on('drain',()=>{
      events.push({event:'drain',length:sink.writableLength,needDrain:sink.writableNeedDrain});
      sink.end(()=>{events.push({event:'end-callback',writableFinished:sink.writableFinished});resolve()});
    }));
    const written=new Promise(resolve=>{
      accepted=sink.write('x',()=>{events.push({event:'write-callback',writableFinished:sink.writableFinished});resolve()});
      needDrainAtReturn=sink.writableNeedDrain;
    });
    let timer;
    const completed=await Promise.race([Promise.all([written,ended]).then(()=>true),new Promise(resolve=>{timer=setTimeout(()=>resolve(false),1000)})]);
    clearTimeout(timer);
    return {accepted,needDrainAtReturn,completed,events};
  };
  process.stdout.write(JSON.stringify({open:await run(false),ended:await run(true),empty:await empty(),queued:await queued(),drainEnds:await drainEnds()}));
})().catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	iosWorkerFile(t, root, "stream-backpressure.cjs", source)
	iosNode22Write(t, reference, "stream-backpressure.cjs", source)
	want := iosNode22(t, reference, "stream-backpressure.cjs")
	args, err := json.Marshal([]string{"stream-backpressure.cjs"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := vm.startWorker("run", string(args))
	var result iosWorkerResult
	if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
		t.Fatalf("iPhone stream backpressure worker failed: %s: %v", raw, err)
	}
	if result.Stdout != want {
		t.Fatalf("Node 22 stream backpressure mismatch: Node=%q iPhone=%q", want, result.Stdout)
	}
}
