let mobilePagePort = 0
let mobilePageServer = ''
function mobilePageListen(id, port) {
  if (!mobilePagePort || port !== mobilePagePort) return JSON.parse(mobileIO('httpListen', id, String(port)))
  if (mobilePageServer) throw Object.assign(new Error('Page port is already in use'), {code:'EADDRINUSE'})
  mobilePageServer = id
  return {id, port}
}
function mobilePageClose(id) {
  if (id !== mobilePageServer) return false
  mobilePageServer = ''
  return true
}
async function mobilePageDispatch(input) {
  const active = mobileHttpServers.get(mobilePageServer)
  if (!active || !mobilePageServer || input.port !== mobilePagePort) throw new Error('Page service unavailable')
  const bytes = Buffer.from(input.body || '', 'base64')
  const socket = Object.freeze({localAddress:'127.0.0.1',localPort:mobilePagePort,remoteAddress:'127.0.0.1'})
  const req = Object.assign(new mobileEvents(), {
    url:String(input.url), method:String(input.method), headers:input.headers || {}, socket, connection:socket,
    httpVersion:'1.1', complete:true, aborted:false, encoding:'',
    setEncoding(value) { this.encoding = String(value); return this },
    async *[Symbol.asyncIterator]() { if (bytes.length) yield this.encoding ? bytes.toString(this.encoding) : bytes }
  })
  const headers = Object.create(null)
  const chunks = []
  let size = 0
  let finish
  const completed = new Promise(resolve => { finish = resolve })
  const res = Object.assign(new mobileEvents(), {
    socket, statusCode:200, writableEnded:false, headersSent:false, finished:false,
    setHeader(name,value) {
      if (this.headersSent || /[\r\n]/.test(String(value))) throw new Error('Invalid header')
      headers[String(name).toLowerCase()] = String(value)
      return this
    },
    getHeader(name) { return headers[String(name).toLowerCase()] },
    getHeaders() { return {...headers} },
    hasHeader(name) { return this.getHeader(name) !== undefined },
    removeHeader(name) { delete headers[String(name).toLowerCase()] },
    writeHead(code, reason, values) {
      this.statusCode = Number(code)
      for (const [k,v] of Object.entries((typeof reason === 'string' ? values : reason) || {})) this.setHeader(k,v)
      this.headersSent = true
      return this
    },
    write(value,encoding,callback) {
      if (this.writableEnded) throw new Error('Write after end')
      this.headersSent = true
      const data = Buffer.from(value, typeof encoding === 'string' ? encoding : undefined)
      size += data.length
      if (size > 5*1024*1024) throw new Error('Response too large')
      chunks.push(data)
      if (typeof encoding === 'function') encoding()
      else if (typeof callback === 'function') callback()
      return true
    },
    end(value,encoding,callback) {
      if (this.writableEnded) return this
      if (value != null && typeof value !== 'function') this.write(value,encoding)
      this.headersSent = this.finished = this.writableEnded = true
      finish({status:this.statusCode, headers:{...headers}, body:Buffer.concat(chunks).toString('base64')})
      this.emit('finish')
      if (typeof callback === 'function') callback()
      if (typeof value === 'function') value()
      return this
    }
  })
  const handled = active.handler.call(active.server,req,res)
  if (bytes.length) req.emit('data', req.encoding ? bytes.toString(req.encoding) : bytes)
  req.emit('end')
  await handled
  return completed
}
