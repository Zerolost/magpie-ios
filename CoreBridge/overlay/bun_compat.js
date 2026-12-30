let mobileFetchProxy = ''
const mobileHeaderEntries = value => {
  const out = {}
  if (value instanceof MobileHeaders) return {...value.values}
  if (Array.isArray(value)) {
    for (const pair of value) if (Array.isArray(pair) && pair.length > 1) out[String(pair[0]).toLowerCase()] = String(pair[1])
  } else if (value && typeof value.forEach === 'function') {
    value.forEach((v, k) => { out[String(k).toLowerCase()] = String(v) })
  } else if (value && typeof value === 'object') {
    for (const [k, v] of Object.entries(value)) out[String(k).toLowerCase()] = String(v)
  }
  return out
}
class MobileHeaders {
  constructor(value = {}) { this.values = mobileHeaderEntries(value) }
  get(name) { return this.values[String(name).toLowerCase()] ?? null }
  set(name, value) { this.values[String(name).toLowerCase()] = String(value) }
  has(name) { return Object.prototype.hasOwnProperty.call(this.values, String(name).toLowerCase()) }
  delete(name) { delete this.values[String(name).toLowerCase()] }
  forEach(fn) { for (const [key, value] of Object.entries(this.values)) fn(value, key, this) }
  entries() { return Object.entries(this.values)[Symbol.iterator]() }
  [Symbol.iterator]() { return this.entries() }
}
if (!globalThis.DOMException) globalThis.DOMException = class extends Error {
  constructor(message, name = 'Error') { super(message); this.name = name }
}
const mobileAbortError = () => new DOMException('Operation cancelled','AbortError')
const mobileTimeoutError = () => new DOMException('Operation timed out','TimeoutError')
class MobileAbortSignal {
  constructor(deadline = Infinity, sources = []) {
    this.deadline = deadline
    this.sources = sources
    this.listeners = new Set()
    this.stopped = false
    this.timer = null
    this.check = () => { void this.aborted }
  }
  static timeout(ms) {
    if (!Number.isSafeInteger(ms) || ms < 0 || ms > 2147483647) throw new RangeError('Invalid timeout')
    return new MobileAbortSignal(Date.now() + ms)
  }
  static any(signals) {
    const all = Array.from(signals)
    return new MobileAbortSignal(all.reduce((end, item) => Math.min(end, item.deadline ?? Infinity), Infinity), all)
  }
  static abort(reason) { const item = new MobileAbortSignal(); item.stop(reason); return item }
  get aborted() {
    if (!this.stopped) {
      const source = this.sources.find(item => item.aborted)
      if (source) this.stop(source.reason)
      else if (Date.now() >= this.deadline) this.stop(mobileTimeoutError())
    }
    return this.stopped
  }
  get reason() { return this.aborted ? this.cause : undefined }
  throwIfAborted() { if (this.aborted) throw this.cause }
  addEventListener(name, fn) {
    if (name !== 'abort' || typeof fn !== 'function' || this.aborted) return
    if (!this.listeners.size) {
      for (const source of this.sources) source.addEventListener?.('abort',this.check)
      if (!this.sources.length && Number.isFinite(this.deadline)) this.timer = setTimeout(this.check,Math.max(0,this.deadline-Date.now()))
    }
    this.listeners.add(fn)
  }
  detach() {
    if (this.timer != null) clearTimeout(this.timer)
    this.timer = null
    for (const source of this.sources) source.removeEventListener?.('abort',this.check)
  }
  removeEventListener(name, fn) {
    if (name === 'abort' && this.listeners.delete(fn) && !this.listeners.size) this.detach()
  }
  stop(reason = mobileAbortError()) {
    if (this.stopped) return
    this.stopped = true
    this.cause = reason
    this.detach()
    const event = {type:'abort',target:this}
    for (const fn of this.listeners) fn.call(this,event)
    this.listeners.clear()
    if (typeof this.onabort === 'function') this.onabort(event)
  }
}
class MobileAbortController {
  constructor() { this.signal = new MobileAbortSignal() }
  abort(reason) { this.signal.stop(reason) }
}
class MobileURLSearchParams {
  constructor(value = '') {
    this.pairs = []
    if (typeof value === 'string') {
      const decode = part => decodeURIComponent(part.replace(/\+/g,' '))
      for (const pair of value.replace(/^\?/,'').split('&')) {
        if (!pair) continue
        const split = pair.indexOf('=')
        this.append(decode(split < 0 ? pair : pair.slice(0,split)),split < 0 ? '' : decode(pair.slice(split+1)))
      }
    } else {
      const entries = typeof value[Symbol.iterator] === 'function' ? value : Object.entries(value)
      for (const [name, item] of entries) this.append(name,item)
    }
  }
  get size() { return this.pairs.length }
  append(name,value) { this.pairs.push([String(name),String(value)]) }
  get(name) { return this.pairs.find(pair => pair[0] === String(name))?.[1] ?? null }
  getAll(name) { return this.pairs.filter(pair => pair[0] === String(name)).map(pair => pair[1]) }
  has(name) { return this.get(name) !== null }
  delete(name) { this.pairs = this.pairs.filter(pair => pair[0] !== String(name)) }
  set(name,value) {
    const index = this.pairs.findIndex(pair => pair[0] === String(name))
    if (index < 0) return this.append(name,value)
    this.delete(name)
    this.pairs.splice(index,0,[String(name),String(value)])
  }
  entries() { return this.pairs.map(pair => pair.slice())[Symbol.iterator]() }
  [Symbol.iterator]() { return this.entries() }
  forEach(fn) { for (const [name,value] of this.pairs) fn(value,name,this) }
  toString() {
    const encode = part => encodeURIComponent(part).replace(/%20/g,'+').replace(/[!'()~]/g,c => '%' + c.charCodeAt(0).toString(16).toUpperCase())
    return this.pairs.map(([key,value]) => encode(key)+'='+encode(value)).join('&')
  }
}
class MobileURL {
  constructor(input,base) {
    const parsed = JSON.parse(mobileIO('parseURL',String(input),base == null ? '' : String(base)))
    Object.assign(this,parsed)
    this.hash = parsed.fragment ? '#' + parsed.fragment : ''
    this.search = parsed.query ? '?' + parsed.query : ''
  }
  get href() { return this.prefix + this.search + this.hash }
  get search() { const text = this.searchParams.toString(); return text ? '?' + text : '' }
  set search(input) { this.searchParams = new globalThis.URLSearchParams(String(input)) }
  toString() { return this.href }
  toJSON() { return this.href }
}
globalThis.URLSearchParams = globalThis.URLSearchParams || MobileURLSearchParams
globalThis.URL = globalThis.URL || MobileURL
const Headers = globalThis.Headers
const Response = globalThis.Response
globalThis.AbortController = globalThis.AbortController || MobileAbortController
globalThis.AbortSignal = globalThis.AbortSignal || MobileAbortSignal
if (typeof AbortSignal.timeout !== 'function') AbortSignal.timeout = MobileAbortSignal.timeout
if (typeof AbortSignal.any !== 'function') AbortSignal.any = MobileAbortSignal.any
if (!globalThis.Request) globalThis.Request = class {
  constructor(input, init = {}) {
    this.url = String(input?.url || input)
    this.method = String(init.method || input?.method || 'GET').toUpperCase()
    this.headers = new Headers(init.headers ?? input?.headers)
    this.signal = init.signal ?? input?.signal ?? new AbortController().signal
    this.body = init.body ?? input?.body ?? null
  }
  clone() { return new Request(this) }
  async text() { return this.body == null ? '' : this.body instanceof ArrayBuffer || ArrayBuffer.isView(this.body) ? Buffer.from(this.body).toString() : String(this.body) }
  async json() { return JSON.parse(await this.text()) }
  async arrayBuffer() { return Buffer.from(this.body ?? '').buffer }
}
globalThis.fetch = async (input, init = {}) => {
  const abort = init.signal ?? input?.signal
  if (abort?.aborted) throw abort.reason ?? mobileAbortError()
  const url = typeof input === 'string' ? input : String(input?.url || input)
  const method = String(init.method || input?.method || 'GET')
  const headers = mobileHeaderEntries(input?.headers)
  Object.assign(headers, mobileHeaderEntries(init.headers))
  const value = init.body ?? input?.body ?? null
  let body = '', bodyBase64 = ''
  if (typeof value === 'string') body = value
  else if (value instanceof URLSearchParams) {
    body = value.toString()
    if (!headers['content-type']) headers['content-type'] = 'application/x-www-form-urlencoded;charset=UTF-8'
  }
  else if (value instanceof ArrayBuffer || ArrayBuffer.isView(value)) {
    const bytes = value instanceof ArrayBuffer ? new Uint8Array(value) : new Uint8Array(value.buffer, value.byteOffset, value.byteLength)
    bodyBase64 = mobileIO('base64Encode', mobileHex(bytes), 'base64')
  } else if (value != null && typeof input?.arrayBuffer === 'function') {
    const bytes = new Uint8Array(await input.arrayBuffer())
    bodyBase64 = mobileIO('base64Encode', mobileHex(bytes), 'base64')
  } else if (value != null && typeof value?.getReader === 'function') {
    const reader = value.getReader(), chunks = []
    let total = 0
    for (;;) {
      const part = await reader.read()
      if (part.done) break
      const chunk = part.value instanceof Uint8Array ? part.value : new Uint8Array(part.value)
      total += chunk.byteLength
      if (total > mobileBufferLimit) throw new RangeError('request body exceeds the buffer limit')
      chunks.push(chunk)
    }
    const bytes = new Uint8Array(total)
    let offset = 0
    for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.byteLength }
    bodyBase64 = mobileIO('base64Encode', mobileHex(bytes), 'base64')
  } else if (value != null) body = String(value)
  const request = {method, headers, body, bodyBase64, proxy:mobileFetchProxy}
  if (Number.isFinite(abort?.deadline)) request.timeoutMs = Math.max(1,Math.ceil(abort.deadline - Date.now()))
  const raw = await mobileIO('fetch', url, JSON.stringify(request))
  if (abort?.aborted) throw abort.reason ?? mobileAbortError()
  if (raw?.timeout) throw mobileTimeoutError()
  if (raw?.error) throw new Error(raw.error)
  return mobileResponse({...raw, url:raw?.url || url}, method)
}
const module = { exports: {} }
const schema = (type, more = {}) => {
  const value = {type, ...more}
  Object.defineProperties(value, {
    describe: {value(description) { value.description = description; return value }},
    optional: {value() { value.optionalValue = true; return value }},
    default: {value(defaultValue) { value.defaultValue = defaultValue; value.optionalValue = true; return value }}
  })
  return value
}
const tool = Object.assign(def => def, {schema: {
  string: () => schema('string'), number: () => schema('number'), boolean: () => schema('boolean'),
  enum: values => schema('string', {enum: values}), array: items => schema('array', {items})
}})
const Bun = Object.freeze({
  serve(config) {
    if (!workerArgs || typeof config?.fetch !== 'function' || config.tls || config.unix || config.websocket) throw new Error('Bun.serve requires a local HTTP worker')
    const server = http.createServer(async (req,res) => {
      let text = ''
      req.on('data',chunk=>{text+=chunk.toString()})
      const request = {
        url:'http://'+req.headers.host+req.url, method:req.method, headers:new Headers(req.headers),
        text:async()=>text, json:async()=>JSON.parse(text)
      }
      const response = await config.fetch(request)
      if (!response || typeof response.text !== 'function') throw new Error('Expected a Response')
      res.statusCode = response.status
      response.headers.forEach((value,name)=>res.setHeader(name,value))
      res.end(await response.text())
    })
    server.listen(config.port ?? 0,config.hostname ?? '127.0.0.1')
    const port = server.address().port
    return {port,hostname:'127.0.0.1',url:new URL('http://127.0.0.1:'+port+'/'),stop:()=>server.close()}
  },
  sleep: ms => new Promise((resolve, reject) => {
    const delay = Number(ms)
    if (!Number.isFinite(delay) || delay < 0 || delay > 30000) {
      reject(new Error('sleep duration invalid'))
      return
    }
    setTimeout(resolve, delay)
  }),
  nanoseconds: () => mobileIO('time'),
  randomUUIDv7: () => mobileIO('uuid7'),
  env: Object.freeze({}),
  escapeHTML: text => String(text).replace(/[&<>"']/g, c => ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#x27;'})[c]),
  file: (path, options) => mobileBunFile(path, options),
  readableStreamToArrayBuffer: stream => mobileStreamConsumers.arrayBuffer(stream),
  readableStreamToBytes: async stream => new Uint8Array(await mobileStreamConsumers.arrayBuffer(stream)),
  readableStreamToText: stream => mobileStreamConsumers.text(stream),
  readableStreamToJSON: stream => mobileStreamConsumers.json(stream),
  write: async (path, data) => {
    if (mobileBunFiles.has(path)) {
      const target = mobileBunFiles.get(path)
      if (target === null) throw new TypeError('Writing to a slice is unsupported')
      path = target
    }
    if (mobileBunFiles.has(data)) data = await data.bytes()
    else if (data instanceof Response) data = data.body === null ? new Uint8Array() : await mobileCollectBytes(data.body, 1 << 20)
    mobileFS.writeFileSync(path, data)
    return typeof data === 'string' ? Buffer.byteLength(data) : data.byteLength
  }
})
const mobileBunFiles = new WeakMap()
const mobileMimeTypes = Object.freeze({
  '.bin':'application/octet-stream', '.css':'text/css;charset=utf-8', '.csv':'text/csv;charset=utf-8',
  '.gif':'image/gif', '.gz':'application/gzip', '.htm':'text/html;charset=utf-8', '.html':'text/html;charset=utf-8',
  '.jpeg':'image/jpeg', '.jpg':'image/jpeg', '.js':'text/javascript;charset=utf-8', '.json':'application/json;charset=utf-8',
  '.pdf':'application/pdf', '.png':'image/png', '.svg':'image/svg+xml', '.wasm':'application/wasm', '.webp':'image/webp', '.zip':'application/zip'
})
const mobileBunFile = (path, options = {}) => {
  if (typeof path !== 'string' && !(path instanceof URL)) throw new TypeError('Expected a plugin path or file URL')
  if (!options || typeof options !== 'object' || Object.keys(options).some(key => key !== 'type')) throw new TypeError('Unsupported Bun.file options')
  const name = typeof path === 'string' ? path : mobileFileURL(path)
  const target = mobileFSPath(name).path
  const filename = mobilePath.basename(target)
  const stat = () => mobileFS.statSync(target, {throwIfNoEntry:false})
  const mime = options.type ?? mobileMimeTypes[mobilePath.extname(target).toLowerCase()] ?? 'text/plain;charset=utf-8'
  const view = (type, read, size, writable) => {
    const file = Object.freeze({
      name:filename, type:String(type), get size() { return size() }, get lastModified() { return stat()?.mtimeMs ?? 0 },
      exists: async () => mobileFS.existsSync(target) && mobileFSStat(target).isFile(),
      bytes: async () => new Uint8Array(read()),
      arrayBuffer: async () => (await file.bytes()).buffer,
      text: async () => new TextDecoder().decode(read()),
      json: async () => JSON.parse(await file.text()),
      stream(chunkSize = 65536) {
        if (!Number.isSafeInteger(chunkSize) || chunkSize < 1) throw new RangeError('Invalid chunk size')
        let bytes, offset = 0
        return new ReadableStream({pull(controller) {
          bytes ??= read()
          const end = Math.min(offset + chunkSize, bytes.length)
          if (end > offset) controller.enqueue(new Uint8Array(bytes.subarray(offset, end)))
          offset = end
          if (end === bytes.length) controller.close()
        }}, {highWaterMark:0})
      },
      slice(start = 0, end, contentType = '') {
        if (typeof start === 'string') { contentType = start; start = 0 }
        else if (typeof end === 'string') { contentType = end; end = undefined }
        const index = (value, length) => {
          const n = Math.trunc(Number(value)) || 0
          return n < 0 ? Math.max(0, length + n) : Math.min(length, n)
        }
        return view(contentType, () => read().subarray(start, end), () => {
          const length = size()
          return Math.max(0, (end === undefined ? length : index(end, length)) - index(start, length))
        }, false)
      }
    })
    mobileBunFiles.set(file, writable ? target : null)
    return file
  }
  return view(mime, () => mobileFS.readFileSync(target), () => stat()?.size ?? 0, true)
}
async function mobileCollectBytes(stream, limit = 2 << 20) {
  if (!stream || (typeof stream.getReader !== 'function' && typeof stream[Symbol.asyncIterator] !== 'function' && typeof stream[Symbol.iterator] !== 'function')) throw new TypeError('Expected a readable stream')
  const chunks = []
  let total = 0
  const add = part => {
    let bytes
    if (typeof part === 'string') bytes = mobileUtf8(part)
    else if (ArrayBuffer.isView(part)) bytes = new Uint8Array(part.buffer, part.byteOffset, part.byteLength)
    else if (part instanceof ArrayBuffer) bytes = new Uint8Array(part)
    else throw new TypeError('Expected a string or a binary stream chunk')
    if (bytes.length > limit - total) throw new RangeError('Stream byte limit exceeded')
    if (bytes.length) chunks.push(new Uint8Array(bytes))
    total += bytes.length
  }
  if (typeof stream.getReader === 'function') {
    const reader = stream.getReader()
    try {
      for (;;) {
        const part = await reader.read()
        if (part.done) break
        add(part.value)
      }
    } catch (error) {
      try { await reader.cancel(error) } catch {}
      throw error
    } finally {
      reader.releaseLock()
    }
  } else {
    for await (const part of stream) add(part)
  }
  return Buffer.concat(chunks, total)
}
const mobileStreamConsumers = Object.freeze({
  buffer: stream => mobileCollectBytes(stream),
  arrayBuffer: async stream => (await mobileCollectBytes(stream)).buffer,
  text: async stream => new TextDecoder().decode(await mobileCollectBytes(stream)),
  json: async stream => JSON.parse(await mobileStreamConsumers.text(stream))
})
const mobileBufferLimit = 32 << 20
const mobileSize = size => {
  if (!Number.isSafeInteger(size) || size < 0 || size > mobileBufferLimit) throw new RangeError('Invalid buffer length')
  return size
}
const mobileHex = value => Uint8Array.prototype.toHex.call(value)
const mobileEncoder = new TextEncoder()
const mobileUtf8 = value => mobileEncoder.encode(String(value))
const mobileResponse = (raw, method = 'GET') => {
  const status = Number(raw?.status || 200)
  const noBody = status === 204 || status === 205 || status === 304 || method.toUpperCase() === 'HEAD'
  const bytes = noBody ? null : raw?.bodyBase64 ? Buffer.from(raw.bodyBase64, 'base64') : Buffer.from(raw?.body || '')
  const response = new Response(bytes, {
    status,
    statusText: String(raw?.statusText || ''),
    headers: raw?.headers || {}
  })
  if (raw?.url) {
    try { Object.defineProperty(response, 'url', {value:String(raw.url), configurable:true}) } catch {}
  }
  return response
}
const mobileDecoder = new TextDecoder('utf-8', {ignoreBOM:true})
const mobileNormEnc = enc => {
  const s = String(enc || 'utf8').toLowerCase()
  if (s === 'utf-8' || s === 'utf') return 'utf8'
  if (s === 'binary') return 'latin1'
  if (s === 'utf-16le' || s === 'ucs2' || s === 'ucs-2') return 'utf16le'
  return s
}
const mobileInteger = (value, bits, signed) => {
  if (bits === 64) {
    const n = BigInt(value)
    if ((signed ? BigInt.asIntN(64, n) : BigInt.asUintN(64, n)) !== n) throw new RangeError('Integer out of range')
    return n
  }
  const n = Number(value), limit = 2 ** (signed ? bits - 1 : bits)
  if (n < (signed ? -limit : 0) || n >= limit) throw new RangeError('Integer out of range')
  return n
}
class MobileBuffer extends Uint8Array {
  static from(value, encodingOrOffset = 'utf8', length) {
    if (value instanceof MobileBuffer) return new MobileBuffer(value)
    if (value instanceof ArrayBuffer) {
      const off = typeof encodingOrOffset === 'number' ? encodingOrOffset : 0
      const len = typeof length === 'number' ? length : value.byteLength - off
      mobileSize(len)
      return new MobileBuffer(value, off, len)
    }
    if (ArrayBuffer.isView(value)) {
      if (value instanceof DataView) return new MobileBuffer(0)
      mobileSize(value.length)
      if (value instanceof Uint8Array) return new MobileBuffer(new Uint8Array(value.buffer, value.byteOffset, value.byteLength))
      const out = new MobileBuffer(value.length)
      for (let i = 0; i < value.length; i++) out[i] = Number(value[i]) & 255
      return out
    }
    if (Array.isArray(value)) return new MobileBuffer(value)
    if (typeof value === 'object' && value !== null && value.type === 'Buffer' && Array.isArray(value.data)) return new MobileBuffer(value.data)
    const text = String(value)
    const enc = mobileNormEnc(typeof encodingOrOffset === 'string' ? encodingOrOffset : 'utf8')
    if (enc === 'hex') {
      const even = text.length % 2 ? text.slice(0,-1) : text
      try { return new MobileBuffer(Uint8Array.fromHex(even).buffer) } catch (error) {
        if (!(error instanceof SyntaxError)) throw error
        const n = even.search(/[^0-9a-f]/i)
        return new MobileBuffer(Uint8Array.fromHex(even.slice(0, n - n % 2)).buffer)
      }
    }
    if (enc === 'base64' || enc === 'base64url') {
      const clean = text.replace(/\s+/g, '')
      if (!clean) return new MobileBuffer(0)
      return MobileBuffer.from(mobileIO('base64Decode', clean, enc), 'hex')
    }
    if (enc === 'latin1' || enc === 'ascii') {
      const out = new MobileBuffer(text.length)
      for (let i = 0; i < text.length; i++) out[i] = text.charCodeAt(i) & 0xff
      return out
    }
    if (enc === 'utf16le') {
      const out = new MobileBuffer(text.length * 2)
      for (let i = 0; i < text.length; i++) {
        const c = text.charCodeAt(i)
        out[i * 2] = c & 0xff
        out[i * 2 + 1] = c >>> 8
      }
      return out
    }
    if (enc !== 'utf8') throw new TypeError('Unknown encoding')
    return new MobileBuffer(mobileUtf8(text).buffer)
  }
  static alloc(size, fill = 0, encoding = 'utf8') {
    const out = new MobileBuffer(mobileSize(size))
    if (fill !== undefined && fill !== 0 && size > 0) {
      if (typeof fill === 'number') out.fill(fill & 255)
      else {
        const pat = MobileBuffer.isBuffer(fill) ? fill : MobileBuffer.from(fill, encoding)
        if (pat.length === 1) out.fill(pat[0])
        else if (pat.length > 1) {
          out.set(pat.subarray(0, size))
          for (let n = pat.length; n < size; n *= 2) out.copyWithin(n, 0, Math.min(n, size - n))
        }
      }
    }
    return out
  }
  static allocUnsafe(size) { return new MobileBuffer(mobileSize(size)) }
  static allocUnsafeSlow(size) { return new MobileBuffer(mobileSize(size)) }
  static concat(values, size) {
    const length = size === undefined ? values.reduce((n, item) => n + item.length, 0) : size
    const out = new MobileBuffer(mobileSize(length))
    let offset = 0
    for (const value of values) {
      if (!(value instanceof Uint8Array)) throw new TypeError('Expected byte array')
      const take = Math.min(length - offset, value.length)
      if (take > 0) out.set(take === value.length ? value : value.subarray(0,take),offset)
      offset += take
    }
    return out
  }
  static isBuffer(value) { return value instanceof MobileBuffer }
  static isEncoding(enc) { return typeof enc === 'string' && enc.length > 0 && ['utf8','hex','base64','base64url','latin1','ascii','utf16le'].includes(mobileNormEnc(enc)) }
  static byteLength(value, encoding = 'utf8') {
    if (ArrayBuffer.isView(value) || value instanceof ArrayBuffer) return value.byteLength
    const text = String(value), enc = mobileNormEnc(encoding)
    if (enc === 'utf16le') return text.length * 2
    if (enc === 'latin1' || enc === 'ascii') return text.length
    if (enc === 'hex') return Math.floor(text.length / 2)
    if (enc === 'base64' || enc === 'base64url') return Math.floor(text.replace(/\s+/g, '').replace(/=+$/, '').length * 3 / 4)
    return mobileUtf8(text).byteLength
  }
  static compare(a, b) {
    const x = a instanceof Uint8Array ? a : MobileBuffer.from(a)
    const y = b instanceof Uint8Array ? b : MobileBuffer.from(b)
    const len = Math.min(x.length, y.length)
    for (let i = 0; i < len; i++) if (x[i] !== y[i]) return x[i] < y[i] ? -1 : 1
    return x.length === y.length ? 0 : x.length < y.length ? -1 : 1
  }
  compare(target, targetStart = 0, targetEnd = target.length, sourceStart = 0, sourceEnd = this.length) {
    return MobileBuffer.compare(this.subarray(sourceStart, sourceEnd), target.subarray(targetStart, targetEnd))
  }
  subarray(start, end) {
    const view = super.subarray(start, end)
    Object.setPrototypeOf(view, MobileBuffer.prototype)
    return view
  }
  slice(start, end) { return this.subarray(start, end) }
  toString(encoding = 'utf8', start = 0, end = this.length) {
    start = Math.max(0, start)
    end = Math.max(0, end)
    const view = (start === 0 && end === this.length) ? this : super.subarray(start, end)
    const enc = mobileNormEnc(encoding)
    if (enc === 'hex') return mobileHex(view)
    if (enc === 'base64' || enc === 'base64url') return view.length ? mobileIO('base64Encode', mobileHex(view), enc) : ''
    if (enc === 'utf8') return mobileDecoder.decode(view)
    if (enc !== 'latin1' && enc !== 'ascii' && enc !== 'utf16le') throw new TypeError('Unknown encoding')
    const wide = enc === 'utf16le', mask = enc === 'ascii' ? 127 : 255
    const length = wide ? view.length - view.length % 2 : view.length
    const parts = [], codes = []
    for (let i = 0; i < length;) {
      codes.length = 0
      const end = Math.min(length, i + 2048)
      while (i < end) {
        const first = view[i++]
        codes.push(wide ? first | (view[i++] << 8) : first & mask)
      }
      parts.push(String.fromCharCode(...codes))
    }
    return parts.join('')
  }
  toJSON() { return {type: 'Buffer', data: Array.from(this)} }
  equals(value) { return value instanceof Uint8Array && this.length === value.length && this.every((byte, index) => byte === value[index]) }
  write(str, offset = 0, length, encoding = 'utf8') {
    if (typeof offset === 'string') { encoding = offset; offset = 0; length = this.length }
    else if (typeof length === 'string') { encoding = length; length = this.length - offset }
    if (!Number.isInteger(offset) || offset < 0 || offset > this.length || length !== undefined && (!Number.isInteger(length) || length < 0 || length > this.length)) throw new RangeError('Invalid buffer range')
    const maxLen = Math.min(length ?? this.length, this.length - offset)
    const enc = mobileNormEnc(encoding)
    if (maxLen === 0) {
      if (!MobileBuffer.isEncoding(enc)) throw new TypeError('Unknown encoding')
      return 0
    }
    if (enc === 'utf8') return mobileEncoder.encodeInto(String(str), this.subarray(offset, offset + maxLen)).written
    const src = MobileBuffer.from(String(str), enc)
    let n = Math.min(src.length, maxLen)
    if (enc === 'utf16le') n -= n % 2
    this.set(src.subarray(0, n), offset)
    return n
  }
  copy(target, targetStart = 0, sourceStart = 0, sourceEnd = this.length) {
    if (targetStart < 0 || sourceStart < 0 || sourceStart > this.length || sourceEnd < 0) throw new RangeError('Invalid copy range')
    const src = super.subarray(sourceStart, sourceEnd)
    const n = Math.min(src.length, Math.max(0, target.length - targetStart))
    if (n > 0) target.set(src.subarray(0, n), targetStart)
    return n
  }
  indexOf(val, byteOffset = 0, encoding = 'utf8') {
    if (typeof byteOffset === 'string') { encoding = byteOffset; byteOffset = 0 }
    byteOffset = Math.trunc(byteOffset) || 0
    if (byteOffset < 0) byteOffset = Math.max(0, this.length + byteOffset)
    if (typeof val === 'number') return super.indexOf(val & 255, byteOffset)
    const needle = val instanceof Uint8Array ? val : MobileBuffer.from(String(val), encoding)
    if (needle.length === 0) return Math.min(byteOffset, this.length)
    if (needle.length > this.length - byteOffset) return -1
    const last = needle.length - 1
    if (!last) return super.indexOf(needle[0], byteOffset)
    if (last >= 8 && this[byteOffset] === needle[0] && this[byteOffset + 1] === needle[0] && this[byteOffset + 2] === needle[0]) {
      let pivot = last
      while (pivot > 0 && pivot > last - 8 && needle[pivot] === needle[0]) pivot--
      if (needle[pivot] !== needle[0]) {
        const hit = super.indexOf(needle[pivot], byteOffset + pivot)
        if (hit < 0 || hit - pivot + last >= this.length) return -1
        byteOffset = hit - pivot
      }
    }
    let budget = Math.max(128, needle.length)
    for (let i = super.indexOf(needle[0], byteOffset); i >= 0 && i + last < this.length; i = super.indexOf(needle[0], i + 1)) {
      if (this[i + last] !== needle[last]) continue
      let j = 1
      while (j < last && this[i + j] === needle[j]) j++
      if (j >= last) return i
      if ((budget -= j) > 0) continue
      const anchor = j
      const end = this.length - needle.length + anchor
      let checked = 0
      for (let at = super.indexOf(needle[anchor], byteOffset + anchor); at >= 0 && at <= end; at = super.indexOf(needle[anchor], at + 1)) {
        if (++checked > 64) break
        const start = at - anchor
        let k = 0
        while (k < needle.length && this[start + k] === needle[k]) k++
        if (k === needle.length) return start
      }
      if (checked <= 64) return -1
      const prefix = new Uint32Array(Math.min(needle.length, 65536))
      for (let k = 1, p = 0; k < prefix.length; k++) {
        while (p && needle[k] !== needle[p]) p = prefix[p - 1]
        if (needle[k] === needle[p]) p++
        prefix[k] = p
      }
      for (let k = i + 1, p = 0; k < this.length; k++) {
        while (p && this[k] !== needle[p]) p = prefix[p - 1]
        if (this[k] === needle[p]) p++
        if (p === prefix.length) {
          const start = k + 1 - p
          if (start + needle.length > this.length) return -1
          let end = p
          while (end < needle.length && this[start + end] === needle[end]) end++
          if (end === needle.length) return start
          p = prefix[p - 1]
        }
      }
      return -1
    }
    return -1
  }
  includes(val, byteOffset = 0, encoding = 'utf8') { return this.indexOf(val, byteOffset, encoding) !== -1 }
  _dv(off) {
    if (!Number.isInteger(off) || off < 0) throw new RangeError('Invalid buffer offset')
    return new DataView(this.buffer, this.byteOffset, this.byteLength)
  }
  readUInt8(off = 0) { return this._dv(off).getUint8(off) }
  readInt8(off = 0) { return this._dv(off).getInt8(off) }
  readUInt16BE(off = 0) { return this._dv(off).getUint16(off, false) }
  readUInt16LE(off = 0) { return this._dv(off).getUint16(off, true) }
  readInt16BE(off = 0) { return this._dv(off).getInt16(off, false) }
  readInt16LE(off = 0) { return this._dv(off).getInt16(off, true) }
  readUInt32BE(off = 0) { return this._dv(off).getUint32(off, false) }
  readUInt32LE(off = 0) { return this._dv(off).getUint32(off, true) }
  readInt32BE(off = 0) { return this._dv(off).getInt32(off, false) }
  readInt32LE(off = 0) { return this._dv(off).getInt32(off, true) }
  readFloatBE(off = 0) { return this._dv(off).getFloat32(off, false) }
  readFloatLE(off = 0) { return this._dv(off).getFloat32(off, true) }
  readDoubleBE(off = 0) { return this._dv(off).getFloat64(off, false) }
  readDoubleLE(off = 0) { return this._dv(off).getFloat64(off, true) }
  readBigUInt64BE(off = 0) { return this._dv(off).getBigUint64(off, false) }
  readBigUInt64LE(off = 0) { return this._dv(off).getBigUint64(off, true) }
  readBigInt64BE(off = 0) { return this._dv(off).getBigInt64(off, false) }
  readBigInt64LE(off = 0) { return this._dv(off).getBigInt64(off, true) }
  writeUInt8(val, off = 0) { this._dv(off).setUint8(off, mobileInteger(val, 8, false)); return off + 1 }
  writeInt8(val, off = 0) { this._dv(off).setInt8(off, mobileInteger(val, 8, true)); return off + 1 }
  writeUInt16BE(val, off = 0) { this._dv(off).setUint16(off, mobileInteger(val, 16, false), false); return off + 2 }
  writeUInt16LE(val, off = 0) { this._dv(off).setUint16(off, mobileInteger(val, 16, false), true); return off + 2 }
  writeInt16BE(val, off = 0) { this._dv(off).setInt16(off, mobileInteger(val, 16, true), false); return off + 2 }
  writeInt16LE(val, off = 0) { this._dv(off).setInt16(off, mobileInteger(val, 16, true), true); return off + 2 }
  writeUInt32BE(val, off = 0) { this._dv(off).setUint32(off, mobileInteger(val, 32, false), false); return off + 4 }
  writeUInt32LE(val, off = 0) { this._dv(off).setUint32(off, mobileInteger(val, 32, false), true); return off + 4 }
  writeInt32BE(val, off = 0) { this._dv(off).setInt32(off, mobileInteger(val, 32, true), false); return off + 4 }
  writeInt32LE(val, off = 0) { this._dv(off).setInt32(off, mobileInteger(val, 32, true), true); return off + 4 }
  writeFloatBE(val, off = 0) { this._dv(off).setFloat32(off, val, false); return off + 4 }
  writeFloatLE(val, off = 0) { this._dv(off).setFloat32(off, val, true); return off + 4 }
  writeDoubleBE(val, off = 0) { this._dv(off).setFloat64(off, val, false); return off + 8 }
  writeDoubleLE(val, off = 0) { this._dv(off).setFloat64(off, val, true); return off + 8 }
  writeBigUInt64BE(val, off = 0) { this._dv(off).setBigUint64(off, mobileInteger(val, 64, false), false); return off + 8 }
  writeBigUInt64LE(val, off = 0) { this._dv(off).setBigUint64(off, mobileInteger(val, 64, false), true); return off + 8 }
  writeBigInt64BE(val, off = 0) { this._dv(off).setBigInt64(off, mobileInteger(val, 64, true), false); return off + 8 }
  writeBigInt64LE(val, off = 0) { this._dv(off).setBigInt64(off, mobileInteger(val, 64, true), true); return off + 8 }
  readUint8(off = 0) { return this.readUInt8(off) }
  readUint16BE(off = 0) { return this.readUInt16BE(off) }
  readUint16LE(off = 0) { return this.readUInt16LE(off) }
  readUint32BE(off = 0) { return this.readUInt32BE(off) }
  readUint32LE(off = 0) { return this.readUInt32LE(off) }
  writeUint8(v, off = 0) { return this.writeUInt8(v, off) }
  writeUint16BE(v, off = 0) { return this.writeUInt16BE(v, off) }
  writeUint16LE(v, off = 0) { return this.writeUInt16LE(v, off) }
  writeUint32BE(v, off = 0) { return this.writeUInt32BE(v, off) }
  writeUint32LE(v, off = 0) { return this.writeUInt32LE(v, off) }
}
const Buffer = MobileBuffer
globalThis.Buffer = Buffer
const mobileCryptoKeyIDs = new Set()
const mobileToBytes = (value, encoding) => {
  if (value instanceof Uint8Array) return value
  if (value instanceof ArrayBuffer) return new Uint8Array(value)
  if (ArrayBuffer.isView(value)) return new Uint8Array(value.buffer, value.byteOffset, value.byteLength)
  if (!Array.isArray(value) && typeof value !== 'string') throw new TypeError('Expected a string or byte array')
  return Buffer.from(value, encoding || 'utf8')
}
const mobileCryptoHex = (value, limit = 1 << 20) => {
  if (!(value instanceof ArrayBuffer) && !ArrayBuffer.isView(value)) throw new TypeError('Expected a BufferSource')
  if (value.byteLength > limit) throw new RangeError('Crypto input too large')
  return mobileHex(value instanceof ArrayBuffer ? new Uint8Array(value) : new Uint8Array(value.buffer, value.byteOffset, value.byteLength))
}
const mobileCheckTag = (ivBytes, size) => {
  if (!Number.isInteger(size) || size < 12 || size > 16 || ivBytes < 1 || ivBytes > 256 || ivBytes !== 12 && size !== 16) throw new RangeError('Invalid GCM parameters')
}
const mobileWebCrypto = (() => {
  const io = mobileIO
  const stringify = JSON.stringify
  const fromHex = Uint8Array.fromHex
  const keys = new WeakMap()
  const lookup = keys.get.bind(keys)
  const store = keys.set.bind(keys)
  const algName = alg => String(typeof alg === 'string' ? alg : alg?.name || '').toUpperCase()
  const hashName = a => {
    const hash = algName(a).replace('-', '').toLowerCase()
    if (!['sha1','sha256','sha384','sha512'].includes(hash)) throw new Error('Unsupported WebCrypto hash')
    return hash
  }
  const requireKey = (key, name, usage) => {
    const secret = lookup(key)
    if (!secret || secret.name !== name || !secret.usages[usage]) throw new Error('Invalid key or usage')
    return secret
  }
  const mac = (algorithm, key, data, usage) => {
    if (algName(algorithm) !== 'HMAC') throw new Error('Expected HMAC')
    const secret = requireKey(key, 'HMAC', usage)
    if (algorithm.hash !== undefined && hashName(algorithm.hash) !== secret.hash) throw new Error('Invalid HMAC hash')
    return io('hmac', secret.hash, secret.hex, mobileCryptoHex(data))
  }
  const cipher = (action, alg, key, data) => {
    const name = algName(alg)
    const secret = requireKey(key, name, action)
    const ivHex = mobileCryptoHex(alg.iv, 256)
    const gcm = name === 'AES-GCM'
    const algID = 'aes-' + secret.hex.length * 4 + (gcm ? '-gcm' : '-cbc')
    const input = {__proto__:null, action, alg:algID, keyHex:secret.hex, ivHex, dataHex:''}
    if (gcm) {
      const tagLen = alg.tagLength === undefined ? 16 : alg.tagLength / 8
      mobileCheckTag(ivHex.length / 2, tagLen)
      input.tagLen = tagLen
      input.aadHex = alg.additionalData === undefined ? '' : mobileCryptoHex(alg.additionalData)
      if (action === 'decrypt') {
        const hex = mobileCryptoHex(data, (1 << 20) + tagLen)
        if (hex.length < tagLen * 2) throw new Error('Ciphertext too short')
        input.dataHex = hex.slice(0, -2 * tagLen)
        input.tagHex = hex.slice(-2 * tagLen)
      } else input.dataHex = mobileCryptoHex(data)
    } else {
      if (ivHex.length !== 32) throw new Error('Invalid CBC IV')
      input.dataHex = mobileCryptoHex(data)
      input.autoPad = true
    }
    const res = JSON.parse(io('cipher', stringify(input)))
    return fromHex(res.dataHex + (gcm && action === 'encrypt' ? res.tagHex : '')).buffer
  }
  const subtle = Object.freeze({
    async digest(algorithm, data) {
      return fromHex(io('hash', hashName(algorithm), 'hex:' + mobileCryptoHex(data))).buffer
    },
    async importKey(format, keyData, algorithm, extractable, keyUsages) {
      const name = algName(algorithm)
      const allowed = name === 'HMAC' ? ['sign','verify'] : name === 'PBKDF2' ? ['deriveBits'] : name === 'AES-GCM' || name === 'AES-CBC' ? ['encrypt','decrypt'] : []
      const usages = Array.from(keyUsages || [])
      if (format !== 'raw' || !usages.length || usages.some(u => !allowed.includes(u))) throw new Error('Invalid key format, algorithm or usages')
      if (name === 'PBKDF2' && extractable) throw new Error('PBKDF2 keys cannot be exported')
      const hex = mobileCryptoHex(keyData, name === 'PBKDF2' ? 65536 : 1 << 20)
      const length = hex.length * 4
      const alg = {name}
      let hash
      if (name === 'HMAC') {
        hash = hashName(algorithm.hash)
        if (!length || algorithm.length !== undefined && algorithm.length !== length) throw new Error('Invalid HMAC key length')
        alg.hash = Object.freeze({name:hash.toUpperCase().replace('SHA','SHA-')})
        alg.length = length
      } else if (name !== 'PBKDF2') {
        if (![128,192,256].includes(length)) throw new Error('Invalid AES key length')
        alg.length = length
      }
      const key = Object.freeze({type:'secret', extractable:!!extractable, algorithm:Object.freeze(alg), usages:Object.freeze(usages)})
      const permissions = Object.create(null)
      for (const usage of usages) permissions[usage] = true
      store(key, {hex, name, hash, extractable:!!extractable, usages:permissions})
      return key
    },
    async exportKey(format, key) {
      const secret = lookup(key)
      if (format !== 'raw' || !secret?.extractable) throw new Error('Key is not exportable')
      return fromHex(secret.hex).buffer
    },
    async sign(algorithm, key, data) { return fromHex(mac(algorithm, key, data, 'sign')).buffer },
    async verify(algorithm, key, signature, data) {
      const expected = mac(algorithm, key, data, 'verify')
      const actual = mobileCryptoHex(signature)
      return expected.length === actual.length && Boolean(io('timingSafeEqual', expected, actual))
    },
    async encrypt(algorithm, key, data) { return cipher('encrypt', algorithm, key, data) },
    async decrypt(algorithm, key, data) { return cipher('decrypt', algorithm, key, data) },
    async deriveBits(algorithm, baseKey, length) {
      if (algName(algorithm) !== 'PBKDF2' || !Number.isInteger(length) || length <= 0 || length % 8 || !Number.isInteger(algorithm.iterations)) throw new Error('Invalid PBKDF2 parameters')
      const secret = requireKey(baseKey, 'PBKDF2', 'deriveBits')
      return fromHex(io('pbkdf2', secret.hex, mobileCryptoHex(algorithm.salt, 65536), String(algorithm.iterations), hashName(algorithm.hash), String(length / 8))).buffer
    }
  })
  const getRandomValues = arr => {
    if (!ArrayBuffer.isView(arr) || arr instanceof Float32Array || arr instanceof Float64Array || arr instanceof DataView) throw new TypeError('Expected an integer TypedArray')
    if (arr.byteLength > 65536) throw new RangeError('Random value quota exceeded')
    const bytes = new Uint8Array(arr.buffer, arr.byteOffset, arr.byteLength)
    let off = 0
    while (off < bytes.length) {
      const chunk = Math.min(4096, bytes.length - off)
      bytes.set(Buffer.from(mobileIO('randomHex', String(chunk)), 'hex'), off)
      off += chunk
    }
    return arr
  }
  return Object.freeze({subtle, getRandomValues, randomUUID: () => mobileIO('uuid')})
})()
const mobileCryptoParts = () => {
  const parts = []
  let remaining = 1 << 20, done = false
  return {
    add(data, enc) {
      if (done) throw new Error('Already finalized')
      const hex = mobileCryptoHex(mobileToBytes(data, enc), remaining)
      remaining -= hex.length / 2
      if (hex) parts.push(hex)
    },
    finish() {
      if (done) throw new Error('Already finalized')
      done = true
      const hex = parts.join('')
      parts.length = 0
      return hex
    }
  }
}
const mobileCipherStream = (action, algorithm, key, iv, options = {}) => {
  const keyHex = mobileCryptoHex(mobileToBytes(key), 32)
  const ivHex = iv == null ? '' : mobileCryptoHex(mobileToBytes(iv), 256)
  const alg = String(algorithm).toLowerCase()
  if (!crypto.getCiphers().includes(alg) || alg.split('-')[1] !== String(keyHex.length * 4)) throw new Error('Invalid cipher or key length')
  const gcm = alg.endsWith('-gcm')
  const parts = mobileCryptoParts()
  let aadHex = '', tagHex = '', outTag = null, autoPad = true, finalized = false
  const tagLen = options?.authTagLength ?? 16
  if (gcm) mobileCheckTag(ivHex.length / 2, tagLen)
  else if (ivHex.length !== 32) throw new Error('Invalid IV length')
  return {
    setAAD(buf) {
      if (finalized || !gcm) throw new Error('Invalid cipher state')
      aadHex = mobileCryptoHex(mobileToBytes(buf))
      return this
    },
    setAuthTag(buf, enc) {
      if (finalized || !gcm || action !== 'decrypt' || tagHex) throw new Error('Invalid cipher state')
      const hex = mobileCryptoHex(mobileToBytes(buf, enc), 16)
      if (hex.length !== 2 * tagLen) throw new Error('Invalid GCM tag length')
      tagHex = hex
      return this
    },
    getAuthTag() {
      if (!finalized || !outTag) throw new Error('Attempting to get auth tag in unsupported state')
      return outTag
    },
    setAutoPadding(v = true) { autoPad = !!v; return this },
    update(data, inputEncoding, outputEncoding) {
      if (finalized) throw new Error('Cipher already finalized')
      parts.add(data, inputEncoding)
      return outputEncoding ? '' : Buffer.alloc(0)
    },
    final(outputEncoding) {
      if (finalized) throw new Error('Cipher already finalized')
      finalized = true
      const dataHex = parts.finish()
      const res = JSON.parse(mobileIO('cipher', JSON.stringify({
        action, alg, keyHex, ivHex, dataHex, aadHex, tagHex, tagLen, autoPad
      })))
      if (res.tagHex) outTag = Buffer.from(res.tagHex, 'hex')
      const out = Buffer.from(res.dataHex || '', 'hex')
      return outputEncoding ? out.toString(outputEncoding) : out
    }
  }
}
const mobileP256KeyMeta = new WeakMap()
const mobileP256PEMBytes = value => {
  if (typeof value !== 'string') throw new TypeError('Invalid P-256 PEM key')
  const match = /^-----BEGIN (PUBLIC KEY|PRIVATE KEY)-----\r?\n([A-Za-z0-9+/=\r\n]+)-----END \1-----\r?\n?$/.exec(value)
  if (!match) throw new TypeError('Invalid P-256 PEM key')
  const bytes = Buffer.from(match[2].replace(/\s/g,''),'base64')
  if (!bytes.length) throw new TypeError('Invalid P-256 PEM key')
  return bytes
}
const mobileP256Export = (key, settings = {}) => {
  const meta = mobileP256KeyMeta.get(key)
  if (!meta || !settings || typeof settings !== 'object') throw new TypeError('Invalid P-256 key export options')
  const expected = meta.type === 'public' ? 'spki' : 'pkcs8'
  if (settings.type !== expected || settings.format !== 'pem' && settings.format !== 'der' || settings.cipher !== undefined || settings.passphrase !== undefined) throw new Error('Unsupported P-256 key encoding')
  return settings.format === 'pem' ? meta.pem : mobileP256PEMBytes(meta.pem)
}
const mobileP256KeyObject = (type, pem) => {
  const key = Object.freeze({type, asymmetricKeyType:'ec', export(settings) { return mobileP256Export(key,settings) }})
  mobileP256KeyMeta.set(key,{type,pem})
  return key
}
const mobileP256KeyPEM = value => {
  if (typeof value === 'string') return value
  if (value instanceof ArrayBuffer) return Buffer.from(new Uint8Array(value)).toString('utf8')
  if (ArrayBuffer.isView(value)) return Buffer.from(new Uint8Array(value.buffer,value.byteOffset,value.byteLength)).toString('utf8')
  throw new TypeError('Expected a P-256 PEM string or byte array')
}
const mobileP256KeyOption = value => {
  if (value && typeof value === 'object' && !mobileP256KeyMeta.has(value) && !ArrayBuffer.isView(value) && !(value instanceof ArrayBuffer) && 'key' in value) {
    if (value.dsaEncoding !== undefined && value.dsaEncoding !== 'der' || value.format !== undefined && value.format !== 'pem' || value.type !== undefined && value.type !== 'pkcs8' && value.type !== 'spki' || value.cipher !== undefined || value.passphrase !== undefined) throw new Error('Unsupported P-256 key options')
    value = value.key
  }
  const meta = mobileP256KeyMeta.get(value)
  return meta || {pem:mobileP256KeyPEM(value),type:''}
}
const mobileP256Digest = algorithm => {
  if (typeof algorithm !== 'string' || algorithm.toLowerCase() !== 'sha256') throw new Error('iOS P-256 supports sha256 only')
  return 'sha256'
}
const mobileP256GenerateKeyPair = options => {
  if (!options || options.namedCurve !== 'prime256v1') throw new Error('iOS P-256 requires prime256v1')
  const pair = JSON.parse(mobileIO('p256Generate'))
  if (typeof pair?.publicKeyPem !== 'string' || typeof pair?.privateKeyPem !== 'string' || pair.publicKeyPem.length > 2048 || pair.privateKeyPem.length > 2048) throw new Error('Invalid native P-256 key response')
  const publicKey = mobileP256KeyObject('public',pair.publicKeyPem)
  const privateKey = mobileP256KeyObject('private',pair.privateKeyPem)
  return {
    publicKey:options.publicKeyEncoding === undefined ? publicKey : mobileP256Export(publicKey,options.publicKeyEncoding),
    privateKey:options.privateKeyEncoding === undefined ? privateKey : mobileP256Export(privateKey,options.privateKeyEncoding)
  }
}
const mobileP256Sign = (algorithm, data, key) => {
  const digest = mobileP256Digest(algorithm)
  const material = mobileP256KeyOption(key)
  if (material.type === 'public') throw new TypeError('Signing requires a private P-256 key')
  return Buffer.from(mobileIO('p256Sign',digest,material.pem,mobileCryptoHex(mobileToBytes(data))),'hex')
}
const mobileP256Verify = (algorithm, data, key, signature) => {
  const digest = mobileP256Digest(algorithm)
  const material = mobileP256KeyOption(key)
  return Boolean(mobileIO('p256Verify',digest,material.pem,mobileCryptoHex(mobileToBytes(data)),mobileCryptoHex(mobileToBytes(signature),128)))
}
const crypto = Object.freeze({
  constants:Object.freeze({RSA_PKCS1_OAEP_PADDING:4,RSA_NO_PADDING:3}),
  webcrypto: mobileWebCrypto,
  subtle: mobileWebCrypto.subtle,
  getRandomValues: mobileWebCrypto.getRandomValues,
  randomUUID: () => mobileIO('uuid'),
  randomBytes(size, callback) {
    if (!Number.isSafeInteger(size) || size < 0 || size > 1 << 20) throw new RangeError('Invalid randomBytes size')
    const result = Buffer.alloc(size)
    for (let off = 0; off < size; off += 4096) {
      const chunk = Math.min(4096, size - off)
      result.set(Uint8Array.fromHex(mobileIO('randomHex', String(chunk))), off)
    }
    if (typeof callback === 'function') { Promise.resolve().then(() => callback(null, result)); return }
    return result
  },
  randomInt(min, max, callback) {
    if (typeof max === 'function') { callback = max; max = min; min = 0 }
    else if (max === undefined) { max = min; min = 0 }
    const range = max - min
    const space = 2 ** 48
    if (!Number.isSafeInteger(min) || !Number.isSafeInteger(max) || range <= 0 || range >= space) throw new RangeError('Invalid range')
    const limit = space - space % range
    let sample
    do { sample = parseInt(mobileIO('randomHex', '6'), 16) } while (sample >= limit)
    const val = min + sample % range
    if (typeof callback === 'function') { Promise.resolve().then(() => callback(null, val)); return }
    return val
  },
  timingSafeEqual(a, b) {
    const ba = mobileToBytes(a), bb = mobileToBytes(b)
    if (ba.length !== bb.length) throw new RangeError('Input buffers must have the same byte length')
    if (ba.length === 0) return true
    return Boolean(mobileIO('timingSafeEqual', mobileCryptoHex(ba), mobileCryptoHex(bb)))
  },
  createHash(algorithm) {
    const parts = mobileCryptoParts()
    return {
      update(value, encoding) { parts.add(value, encoding); return this },
      digest(encoding) {
        const hex = parts.finish()
        const result = Buffer.from(mobileIO('hash', String(algorithm), 'hex:' + hex), 'hex')
        return encoding ? result.toString(encoding) : result
      }
    }
  },
  createHmac(algorithm, key) {
    const keyHex = mobileCryptoHex(mobileToBytes(key))
    const parts = mobileCryptoParts()
    return {
      update(value, encoding) { parts.add(value, encoding); return this },
      digest(encoding) {
        const hex = parts.finish()
        const result = Buffer.from(mobileIO('hmac', String(algorithm), keyHex, hex), 'hex')
        return encoding ? result.toString(encoding) : result
      }
    }
  },
  createCipheriv(algorithm, key, iv, options) { return mobileCipherStream('encrypt', algorithm, key, iv, options) },
  createDecipheriv(algorithm, key, iv, options) { return mobileCipherStream('decrypt', algorithm, key, iv, options) },
  pbkdf2Sync(password, salt, iterations, keylen, digest = 'sha1') {
    return Buffer.from(mobileIO('pbkdf2', mobileCryptoHex(mobileToBytes(password), 65536), mobileCryptoHex(mobileToBytes(salt), 65536), String(Number(iterations)), String(digest), String(Number(keylen))), 'hex')
  },
  pbkdf2(password, salt, iterations, keylen, digest, callback) {
    if (typeof digest === 'function') { callback = digest; digest = 'sha1' }
    Promise.resolve().then(() => crypto.pbkdf2Sync(password, salt, iterations, keylen, digest)).then(res => callback(null, res), err => callback(err))
  },
  scryptSync(password, salt, keylen, options = {}) {
    const opts = {N: options.N ?? options.cost ?? 16384, r: options.r ?? options.blockSize ?? 8, p: options.p ?? options.parallelization ?? 1, maxmem: options.maxmem ?? (32 << 20)}
    return Buffer.from(mobileIO('scrypt', mobileCryptoHex(mobileToBytes(password), 65536), mobileCryptoHex(mobileToBytes(salt), 65536), String(Number(keylen)), JSON.stringify(opts)), 'hex')
  },
  scrypt(password, salt, keylen, options, callback) {
    if (typeof options === 'function') { callback = options; options = {} }
    Promise.resolve().then(() => crypto.scryptSync(password, salt, keylen, options)).then(res => callback(null, res), err => callback(err))
  },
  getHashes() { return ['md5', 'sha1', 'sha256', 'sha384', 'sha512'] },
  getCiphers() { return ['aes-128-gcm','aes-192-gcm','aes-256-gcm','aes-128-cbc','aes-192-cbc','aes-256-cbc','aes-128-ctr','aes-192-ctr','aes-256-ctr'] },
  sign(algorithm, data, key) { return mobileP256Sign(algorithm,data,key) },
  verify(algorithm, data, key, signature) { return mobileP256Verify(algorithm,data,key,signature) },
  generateKeyPairSync(algorithm, options = {}) {
    if (algorithm === 'ec') return mobileP256GenerateKeyPair(options)
    if (algorithm !== 'rsa' || Number(options.modulusLength || 2048) !== 2048) throw new Error('iOS supports RSA-2048 plugin sign-in keys')
    const pair = JSON.parse(mobileIO('rsaGenerate','2048'))
    mobileCryptoKeyIDs.add(String(pair.id))
    const publicKey = {export(settings = {}) {
      if (settings.type !== 'pkcs1' || settings.format !== 'der') throw new Error('iOS supports PKCS1 DER public keys')
      return Buffer.from(String(pair.public),'hex')
    }}
    return {privateKey:{__mobileRSAKeyID:String(pair.id)},publicKey}
  },
  privateDecrypt(options = {}, ciphertext) {
    const key = options.key?.__mobileRSAKeyID
    if (!key) throw new Error('iOS RSA private key is unavailable')
    const padding = options.padding === 3 ? 'none' : options.padding === 4 ? 'oaep' : ''
    const input = Buffer.isBuffer(ciphertext) ? ciphertext : Buffer.from(ciphertext)
    return Buffer.from(mobileIO('rsaDecrypt',String(key),padding,String(options.oaepHash || 'sha1'),mobileHex(input)),'hex')
  }
})
if (!globalThis.crypto) globalThis.crypto = mobileWebCrypto
const mobileHttpServers = new Map()
const http = Object.freeze({
  STATUS_CODES:Object.freeze({100:'Continue',101:'Switching Protocols',200:'OK',201:'Created',202:'Accepted',204:'No Content',206:'Partial Content',301:'Moved Permanently',302:'Found',303:'See Other',304:'Not Modified',307:'Temporary Redirect',308:'Permanent Redirect',400:'Bad Request',401:'Unauthorized',403:'Forbidden',404:'Not Found',405:'Method Not Allowed',408:'Request Timeout',409:'Conflict',410:'Gone',413:'Payload Too Large',415:'Unsupported Media Type',418:"I'm a Teapot",422:'Unprocessable Entity',429:'Too Many Requests',500:'Internal Server Error',501:'Not Implemented',502:'Bad Gateway',503:'Service Unavailable',504:'Gateway Timeout'}),
  createServer(handler) {
    let id = '', port = 0, closed = false
    class Server extends mobileEvents {
      get listening(){return !!id && !closed}
      listen(...args) {
        if (id || closed) throw new Error('Server already used')
        const config = args[0] && typeof args[0] === 'object' ? args[0] : null
        const requested = Number(config ? config.port ?? 0 : args[0] || 0)
        const host = config ? config.host || '127.0.0.1' : typeof args[1] === 'string' ? args[1] : '127.0.0.1'
        if (!Number.isInteger(requested) || requested < 0 || requested > 65535 || config?.path) throw new Error('Invalid listener')
        if (host !== '127.0.0.1' && host !== 'localhost') throw new Error('iOS callback server must bind to loopback')
        try {
          id = mobileIO('uuid')
          const result = mobilePageListen(id, requested)
          id = result.id
          port = Number(result.port)
          mobileHttpServers.set(id,{handler,server})
        } catch (error) {
          id = ''
          this.emit('error',error)
          return this
        }
        const callback = args.find(value => typeof value === 'function')
        if (callback) callback.call(this)
        Promise.resolve().then(()=>{if (this.listening) this.emit('listening')})
        return this
      }
      address() { return this.listening ? {address:'127.0.0.1',family:'IPv4',port} : null }
      close(callback) {
        if (!closed && id && !mobilePageClose(id)) mobileIO('httpClose',id)
        closed = true
        if (id) mobileHttpServers.delete(id)
        if (callback) callback()
        return this
      }
      closeAllConnections() { return this.close() }
    }
    const server = new Server()
    return server
  }
})
const workerArgs = mobileIO('workerArgv')
const workerStream = stream => Object.freeze({
  write(value, encoding, callback) {
    if (typeof encoding === 'function') { callback = encoding; encoding = undefined }
    if (callback !== undefined && typeof callback !== 'function') throw new TypeError('Invalid write callback')
    let result
    if (typeof value === 'string' && (!encoding || mobileNormEnc(encoding) === 'utf8')) {
      result = mobileIO('workerWrite', stream, value)
    } else {
      if (typeof value !== 'string' && !ArrayBuffer.isView(value)) throw new TypeError('Expected a string or byte view')
      const bytes = typeof value === 'string' ? Buffer.from(value, encoding) : new Uint8Array(value.buffer, value.byteOffset, value.byteLength)
      result = bytes.length > 65536 ? mobileIO('workerWrite', 'overflow', '') : mobileIO('workerWrite', stream + 'Hex', mobileHex(bytes))
    }
    if (callback) process.nextTick(callback)
    return result
  }
})
const workerLog = stream => (...values) => workerStream(stream).write(values.map(v=>typeof v==='object'?JSON.stringify(v):String(v)).join(' ')+'\n')
const console = workerArgs ? Object.freeze({log:workerLog('stdout'),info:workerLog('stdout'),debug:workerLog('stdout'),warn:workerLog('stderr'),error:workerLog('stderr')}) : Object.freeze({log(){}, warn(){}, info(){}, error(){}, debug(){}})
const mobileEvents = (() => {
  const events = Symbol('events')
  function EventEmitter() { this[events] = new Map() }
  function check(fn) {
    if (typeof fn !== 'function') throw new TypeError('Expected an event listener')
  }
  function add(target, key, fn, front, single) {
    check(fn)
    const map = target[events]
    if (map.has('newListener')) target.emit('newListener', key, fn)
    let listener = fn
    if (single) {
      let fired = false
      listener = (...args) => {
        if (fired) return
        fired = true
        target.removeListener(key, listener)
        return fn.apply(target, args)
      }
      listener.listener = fn
    }
    const list = map.get(key) || []
    if (front) list.unshift(listener)
    else list.push(listener)
    map.set(key, list)
    return target
  }
  const proto = EventEmitter.prototype
  Object.assign(proto, {
    on(key, fn) { return add(this, key, fn, false, false) },
    once(key, fn) { return add(this, key, fn, false, true) },
    prependListener(key, fn) { return add(this, key, fn, true, false) },
    prependOnceListener(key, fn) { return add(this, key, fn, true, true) },
    removeListener(key, fn) {
      check(fn)
      const map = this[events], list = map.get(key)
      if (!list) return this
      for (let i = list.length - 1; i >= 0; i--) {
        const item = list[i]
        if (item !== fn && item.listener !== fn) continue
        list.splice(i, 1)
        if (!list.length) map.delete(key)
        if (map.has('removeListener')) this.emit('removeListener', key, item.listener || item)
        break
      }
      return this
    },
    removeAllListeners(key) {
      const map = this[events]
      if (!map.has('removeListener')) {
        if (arguments.length) map.delete(key)
        else map.clear()
      } else if (arguments.length) {
        for (const item of this.rawListeners(key).reverse()) this.removeListener(key, item)
      } else {
        for (const name of this.eventNames()) if (name !== 'removeListener') this.removeAllListeners(name)
        this.removeAllListeners('removeListener')
        map.clear()
      }
      return this
    },
    eventNames() { return Array.from(this[events].keys()) },
    rawListeners(key) { return this[events].get(key)?.slice() || [] },
    listeners(key) { return this.rawListeners(key).map(item => item.listener || item) },
    listenerCount(key, fn) {
      const list = this[events].get(key) || []
      return fn === undefined ? list.length : list.filter(item => item === fn || item.listener === fn).length
    },
    emit(key, ...args) {
      const list = this[events].get(key)
      if (!list) {
        if (key !== 'error') return false
        if (args[0] instanceof Error) throw args[0]
        throw Object.assign(new Error('Unhandled error event'), {code:'ERR_UNHANDLED_ERROR', context:args[0]})
      }
      for (const fn of list.slice()) fn.apply(this, args)
      return true
    }
  })
  proto.addListener = proto.on
  proto.off = proto.removeListener
  function once(target, key, {signal} = {}) {
    return new Promise((resolve, reject) => {
      const emitter = typeof target?.once === 'function' && typeof target?.removeListener === 'function'
      const eventTarget = value => typeof value?.addEventListener === 'function' && typeof value?.removeEventListener === 'function'
      if (!emitter && !eventTarget(target)) throw new TypeError('Expected EventEmitter or EventTarget')
      if (signal !== undefined && (!eventTarget(signal) || typeof signal.aborted !== 'boolean')) throw new TypeError('Invalid abort signal')
      const cleanup = () => {
        if (emitter) {
          target.removeListener(key, done)
          if (key !== 'error') target.removeListener('error', fail)
        } else target.removeEventListener(key, done)
        signal?.removeEventListener('abort', abort)
      }
      const done = (...args) => { cleanup(); resolve(args) }
      const fail = error => { cleanup(); reject(error) }
      const abort = () => fail(Object.assign(new Error('The operation was aborted'), {name:'AbortError', code:'ABORT_ERR', cause:signal.reason}))
      if (signal?.aborted) return abort()
      if (emitter) {
        target.once(key, done)
        if (key !== 'error') target.once('error', fail)
      } else target.addEventListener(key, done, {once:true})
      signal?.addEventListener('abort', abort, {once:true})
      if (signal?.aborted) abort()
    })
  }
  return Object.freeze(Object.assign(EventEmitter, {EventEmitter, once, listenerCount:(target, key) => target.listenerCount(key)}))
})()
const mobileChildProcess = (() => {
  const unsupported = () => Object.assign(new Error('iOS 仅支持运行插件包内的独立脚本与受限选项'), {code:'ENOTSUP'})
  const allowed = ['encoding','maxBuffer','cwd','stdio','windowsHide','shell','detached']
  function encodingOf(value) {
    if (value == null || value === 'buffer') return null
    if (!Buffer.isEncoding(value)) throw Object.assign(new TypeError('Unknown encoding'), {code:'ERR_UNKNOWN_ENCODING'})
    return value
  }
  function start(mode, command, args, opts) {
    const py = command === 'python' || command === 'python3'
    if (!py && !['node','nodejs','bun',process.execPath].includes(command) || !Array.isArray(args) || !args.length || args.length > 64) throw unsupported()
    for (const arg of args) if (typeof arg !== 'string' || arg.includes('\0')) throw unsupported()
    if (!args[0] || args[0].startsWith('-') || !opts || typeof opts !== 'object' || Array.isArray(opts)) throw unsupported()
    for (const key of Object.keys(opts)) if (!allowed.includes(key) && !(py && key === 'input') && opts[key] !== undefined) throw unsupported()
    const {cwd, shell, detached, stdio, maxBuffer} = opts
    if (cwd !== undefined && cwd !== '/package' || shell || detached || opts.env !== undefined || opts.input !== undefined && (!py || typeof opts.input !== 'string')) throw unsupported()
    if (stdio != null && stdio !== 'pipe' && !(Array.isArray(stdio) && stdio.length === 3 && ['pipe','ignore'].includes(stdio[0]) && stdio[1] === 'pipe' && stdio[2] === 'pipe')) throw unsupported()
    if (maxBuffer !== undefined && (mode === 'spawn' || !(Number.isSafeInteger(maxBuffer) || maxBuffer === Infinity) || maxBuffer < 0)) throw unsupported()
    let result
    try {
      result = JSON.parse(py ? mobileIO('pythonRun', JSON.stringify(args), opts.input || '') : mobileIO('workerStart', mode, JSON.stringify(args)))
    } catch (error) {
      error.code = error.message?.startsWith('ENOBUFS:') ? 'ENOBUFS' : 'ERR_IOS_WORKER'
      throw error
    }
    if (!Number.isInteger(result.status)) throw unsupported()
    for (const key of ['stdout','stderr']) {
      const hex = result[key + 'Hex']
      result[key] = hex ? Buffer.from(hex, 'hex') : Buffer.from(result[key])
    }
    return result
  }
  const decode = (bytes, encoding) => encoding ? bytes.toString(encoding) : bytes
  function spawnSync(command, args, opts = {}) {
    try {
      const encoding = encodingOf(opts?.encoding)
      const result = start('run', command, args, opts)
      const stdout = decode(result.stdout, encoding), stderr = decode(result.stderr, encoding)
      const output = [null, stdout, stderr]
      if (opts.maxBuffer > 0 && result.stdout.length + result.stderr.length > opts.maxBuffer) {
        const error = Object.assign(new Error('spawnSync maxBuffer exceeded'), {code:'ENOBUFS'})
        return {error, status:null, signal:null, output, stdout, stderr}
      }
      return {status:result.status, signal:null, output, stdout, stderr}
    } catch (error) {
      return {error, status:null, signal:null, output:null, stdout:null, stderr:null}
    }
  }
  function execFileSync(command, args, opts) {
    const {error, ...result} = spawnSync(command, args, opts)
    if (error || result.status !== 0) throw Object.assign(error || new Error('Command failed: plugin worker'), result)
    return result.stdout
  }
  function channel(encoding) {
    return Object.assign(new mobileEvents(), {
      encoding,
      setEncoding(value) { this.encoding = encodingOf(value); return this }
    })
  }
  function child(result, encoding = null) {
    const stdout = channel(encoding), stderr = channel(encoding)
    const instance = Object.assign(new mobileEvents(), {
      stdout, stderr, stdin:null, stdio:[null, stdout, stderr], exitCode:null, signalCode:null, killed:false,
      kill(signal = 'SIGTERM') {
        if (this.killed || !result.handle || !['SIGTERM','SIGKILL'].includes(signal)) return false
        this.killed = mobileIO('workerStop', result.handle)
        if (this.killed) process.nextTick(() => finish(null, signal))
        return this.killed
      }
    })
    function finish(code, signal) {
      stdout.emit('end')
      stderr.emit('end')
      instance.exitCode = code
      instance.signalCode = signal
      instance.emit('exit', code, signal)
      instance.emit('close', code, signal)
    }
    if (result.handle) {
      instance.port = result.port
      instance.url = 'http://127.0.0.1:' + result.port
      instance.serviceHeaders = Object.freeze({'X-Magpie-Service':result.access})
    }
    process.nextTick(() => {
      if (result.error) {
        instance.emit('error', result.error)
        instance.emit('close', null, null)
        return
      }
      instance.emit('spawn')
      for (const key of ['stdout','stderr']) {
        if (result[key].length) instance[key].emit('data', decode(result[key], instance[key].encoding))
      }
      if (!result.handle) finish(result.status, null)
    })
    return instance
  }
  function execFile(command, args, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    if (callback != null && typeof callback !== 'function') throw new TypeError('Invalid execFile callback')
    opts = opts ?? {}
    const encoding = encodingOf(opts.encoding === undefined ? 'utf8' : opts.encoding)
    let result
    try { result = start('run', command, args, opts) }
    catch (error) {
      if (!callback) throw error
      const instance = child({error}, encoding)
      instance.once('error', err => callback(err, decode(Buffer.alloc(0), encoding), decode(Buffer.alloc(0), encoding)))
      return instance
    }
    let failure = null
    for (const key of ['stdout','stderr']) {
      if (result[key].length > opts.maxBuffer) {
        result[key] = result[key].subarray(0, opts.maxBuffer)
        failure = Object.assign(new RangeError(key + ' maxBuffer length exceeded'), {code:'ERR_CHILD_PROCESS_STDIO_MAXBUFFER'})
      }
    }
    if (failure && !callback) throw failure
    const instance = child(result, encoding)
    if (callback) {
      const stdout = decode(Buffer.from(result.stdout), encoding), stderr = decode(Buffer.from(result.stderr), encoding)
      if (!failure && result.status !== 0) failure = Object.assign(new Error('Command failed: plugin worker'), {code:result.status, killed:false, signal:null})
      instance.once('close', () => callback(failure, stdout, stderr))
    }
    return instance
  }
  execFile[Symbol.for('nodejs.util.promisify.custom')] = (...args) => {
    let handle
    const pending = new Promise((resolve, reject) => {
      handle = execFile(...args, (error, stdout, stderr) => {
        if (error) reject(Object.assign(error, {stdout, stderr}))
        else resolve({stdout, stderr})
      })
    })
    pending.child = handle
    return pending
  }
  return Object.freeze({
    spawn(command, args, opts = {}) { return child(start('spawn', command, args, opts)) },
    spawnSync, execFile, execFileSync
  })
})()
const structuredClone = value => value === undefined ? undefined : JSON.parse(JSON.stringify(value))
const mobilePathReceived = value => {
  if (value === null) return 'null'
  if (value === undefined) return 'undefined'
  if (typeof value === 'string') return `type string (${JSON.stringify(value)})`
  if (typeof value === 'number' || typeof value === 'boolean' || typeof value === 'bigint') return `type ${typeof value} (${String(value)}${typeof value === 'bigint' ? 'n' : ''})`
  if (typeof value === 'symbol') return 'type symbol'
  return `type ${typeof value}`
}
const mobilePathType = (name, value) => {
  const error = new TypeError(`The "${name}" argument must be of type string. Received ${mobilePathReceived(value)}`)
  error.code = 'ERR_INVALID_ARG_TYPE'
  throw error
}
const mobilePathString = (value, name = 'path') => {
  if (typeof value !== 'string') mobilePathType(name, value)
  return value
}
const mobilePathNormalizeParts = (value, allowAboveRoot, separator, isSeparator) => {
  const parts = []
  let start = 0
  for (let i = 0; i <= value.length; i++) {
    if (i < value.length && !isSeparator(value[i])) continue
    const part = value.slice(start, i)
    start = i + 1
    if (!part || part === '.') continue
    if (part === '..') {
      if (parts.length && parts[parts.length - 1] !== '..') parts.pop()
      else if (allowAboveRoot) parts.push('..')
    } else parts.push(part)
  }
  return parts.join(separator)
}
const mobilePathFormat = (separator, object) => {
  if (object === null || (typeof object !== 'object' && typeof object !== 'function')) {
    const error = new TypeError(`The "pathObject" argument must be of type object. Received ${mobilePathReceived(object)}`)
    error.code = 'ERR_INVALID_ARG_TYPE'
    throw error
  }
  const dir = object.dir || object.root
  const ext = object.ext ? (object.ext[0] === '.' ? object.ext : '.' + object.ext) : ''
  const base = object.base || ((object.name || '') + ext)
  return !dir ? base : dir === object.root ? dir + base : dir + separator + base
}
const mobilePathExtname = (path, offset, isSeparator) => {
  let startDot = -1, startPart = offset, end = -1, matchedSlash = true, preDotState = 0
  for (let i = path.length - 1; i >= offset; i--) {
    const code = path[i]
    if (isSeparator(code)) {
      if (!matchedSlash) { startPart = i + 1; break }
      continue
    }
    if (end === -1) { matchedSlash = false; end = i + 1 }
    if (code === '.') {
      if (startDot === -1) startDot = i
      else if (preDotState !== 1) preDotState = 1
    } else if (startDot !== -1) preDotState = -1
  }
  if (startDot === -1 || end === -1 || preDotState === 0 ||
      (preDotState === 1 && startDot === end - 1 && startDot === startPart + 1)) return ''
  return path.slice(startDot, end)
}
const mobilePathParsePosix = path => {
  const root = path.startsWith('/') ? '/' : ''
  const rootEnd = root.length
  let end = path.length
  while (end > rootEnd && path[end - 1] === '/') end--
  let start = end
  while (start > rootEnd && path[start - 1] !== '/') start--
  const base = path.slice(start, end)
  const ext = mobilePathExtname(path, start, c => c === '/')
  const dir = start > rootEnd ? path.slice(0, start - 1) : root
  return {root, dir, base, ext, name:ext ? base.slice(0, -ext.length) : base}
}
const mobilePathPosixNamespacedPath = value => value
const mobilePathPosix = {
  sep: '/', delimiter: ':',
  normalize(value) {
    const path = mobilePathString(value)
    if (!path) return '.'
    const absolute = path[0] === '/', trailing = path[path.length - 1] === '/'
    const tail = mobilePathNormalizeParts(path, !absolute, '/', c => c === '/')
    if (!tail) return absolute ? '/' : trailing ? './' : '.'
    return (absolute ? '/' : '') + tail + (trailing ? '/' : '')
  },
  isAbsolute(value) { const path = mobilePathString(value); return path.length > 0 && path[0] === '/' },
  join(...values) {
    const parts = []
    for (let i = 0; i < values.length; i++) {
      const part = mobilePathString(values[i], `paths[${i}]`)
      if (part) parts.push(part)
    }
    return parts.length ? mobilePathPosix.normalize(parts.join('/')) : '.'
  },
  resolve(...values) {
    let resolved = '', absolute = false
    for (let i = values.length - 1; i >= 0 && !absolute; i--) {
      const part = mobilePathString(values[i], `paths[${i}]`)
      if (!part) continue
      resolved = part + '/' + resolved
      absolute = part[0] === '/'
    }
    if (!absolute) {
      const cwd = workerArgs ? '/package' : '/data'
      resolved = cwd + '/' + resolved
      absolute = true
    }
    const tail = mobilePathNormalizeParts(resolved, !absolute, '/', c => c === '/')
    return absolute ? '/' + tail : tail || '.'
  },
  relative(from, to) {
    mobilePathString(from, 'from'); mobilePathString(to, 'to')
    if (from === to) return ''
    const a = mobilePathPosix.resolve(from).slice(1).split('/').filter(Boolean)
    const b = mobilePathPosix.resolve(to).slice(1).split('/').filter(Boolean)
    let i = 0
    while (i < a.length && i < b.length && a[i] === b[i]) i++
    return new Array(a.length - i).fill('..').concat(b.slice(i)).join('/')
  },
  dirname(value) {
    const path = mobilePathString(value)
    if (!path) return '.'
    const rooted = path[0] === '/'
    let end = -1, matchedSlash = true
    for (let i = path.length - 1; i >= 1; i--) {
      if (path[i] === '/') {
        if (!matchedSlash) { end = i; break }
      } else matchedSlash = false
    }
    if (end === -1) return rooted ? '/' : '.'
    if (rooted && end === 1) return '//'
    return path.slice(0, end)
  },
  basename(value, suffix) {
    const path = mobilePathString(value)
    if (suffix !== undefined) mobilePathString(suffix, 'suffix')
    let end = path.length
    while (end > 0 && path[end - 1] === '/') end--
    let start = end
    while (start > 0 && path[start - 1] !== '/') start--
    let base = path.slice(start, end)
    if (suffix && base.endsWith(suffix)) base = base.slice(0, -suffix.length)
    return base
  },
  extname(value) { return mobilePathExtname(mobilePathString(value), 0, c => c === '/') },
  parse(value) { return mobilePathParsePosix(mobilePathString(value)) },
  format(object) { return mobilePathFormat('/', object) },
  toNamespacedPath:mobilePathPosixNamespacedPath,
  _makeLong:mobilePathPosixNamespacedPath,
  get posix() { return mobilePathPosix },
  get win32() { return mobilePathWin32 }
}
Object.freeze(mobilePathPosix)
const mobileWinSeparator = c => c === '/' || c === '\\'
const mobileWinLetter = c => typeof c === 'string' && /^[A-Za-z]$/.test(c)
const mobileWinReservedNames = new Set(['CON','PRN','AUX','NUL', ...Array.from({length:9},(_,i)=>'COM'+(i+1)), ...Array.from({length:9},(_,i)=>'LPT'+(i+1)), 'COM¹','COM²','COM³','LPT¹','LPT²','LPT³'])
const mobileWinReserved = name => mobileWinReservedNames.has(name.toUpperCase())
const mobileWinRoot = path => {
  const len = path.length
  if (!len) return {device:'', rootEnd:0, absolute:false, unc:false}
  if (mobileWinSeparator(path[0])) {
    if (len > 1 && mobileWinSeparator(path[1])) {
      let serverEnd = 2
      while (serverEnd < len && !mobileWinSeparator(path[serverEnd])) serverEnd++
      if (serverEnd > 2 && serverEnd < len) {
        let shareStart = serverEnd
        while (shareStart < len && mobileWinSeparator(path[shareStart])) shareStart++
        let shareEnd = shareStart
        while (shareEnd < len && !mobileWinSeparator(path[shareEnd])) shareEnd++
        if (shareEnd > shareStart) {
          const server = path.slice(2, serverEnd)
          if (server === '.' || server === '?') return {device:'\\\\' + server, rootEnd:Math.min(4,len), absolute:true, unc:false, namespace:true}
          return {device:'\\\\' + server + '\\' + path.slice(shareStart,shareEnd), rootEnd:shareEnd, absolute:true, unc:true}
        }
      }
    }
    return {device:'', rootEnd:1, absolute:true, unc:false}
  }
  if (mobileWinLetter(path[0]) && path[1] === ':') {
    const absolute = len > 2 && mobileWinSeparator(path[2])
    return {device:path.slice(0,2), rootEnd:absolute ? 3 : 2, absolute, unc:false}
  }
  return {device:'', rootEnd:0, absolute:false, unc:false}
}
const mobileWinResolve = (...values) => {
  let device = '', tail = '', absolute = false
  for (let i = values.length - 1; i >= -1; i--) {
    let path
    if (i >= 0) {
      path = mobilePathString(values[i], `paths[${i}]`)
      if (!path) continue
    } else if (!device) path = workerArgs ? '\\package' : '\\data'
    else {
      path = workerArgs ? '\\package' : '\\data'
      if (path.slice(0,2).toLowerCase() !== device.toLowerCase() && path[2] === '\\') path = device + '\\'
    }
    const root = mobileWinRoot(path)
    if (root.device) {
      if (device && root.device.toLowerCase() !== device.toLowerCase()) continue
      if (!device) device = root.device
    }
    if (absolute) {
      if (device) break
    } else {
      tail = path.slice(root.rootEnd) + '\\' + tail
      absolute = root.absolute
      if (absolute && device) break
    }
  }
  const normalized = mobilePathNormalizeParts(tail, !absolute, '\\', mobileWinSeparator)
  if (absolute) return device ? device + '\\' + normalized : '\\' + normalized
  return device + normalized || '.'
}
const mobileWinNamespacedPath = value => {
  if (typeof value !== 'string' || !value) return value
  const resolved = mobileWinResolve(value)
  if (resolved.length <= 2) return value
  if (resolved[0] === '\\' && resolved[1] === '\\') {
    if (resolved[2] !== '?' && resolved[2] !== '.') return '\\\\?\\UNC\\' + resolved.slice(2)
    return resolved
  }
  if (mobileWinLetter(resolved[0]) && resolved[1] === ':' && resolved[2] === '\\') return '\\\\?\\' + resolved
  return resolved
}
const mobilePathWin32 = {
  sep:'\\', delimiter:';',
  normalize(value) {
    const path = mobilePathString(value)
    if (!path) return '.'
    const root = mobileWinRoot(path)
    const colon = path.indexOf(':')
    const reservedRoot = !root.device && colon > 0 && mobileWinReserved(path.slice(0,colon))
    const device = reservedRoot ? path.slice(0,colon + 1) : root.device
    const rootEnd = reservedRoot ? colon + 1 : root.rootEnd
    const trailing = mobileWinSeparator(path[path.length - 1])
    let tail = mobilePathNormalizeParts(path.slice(rootEnd), !root.absolute, '\\', mobileWinSeparator)
    if (!tail && !root.absolute) tail = '.'
    if (tail && trailing) tail += '\\'
    if (reservedRoot) return '.\\' + device + tail
    if (root.absolute) return root.device ? root.device + '\\' + tail : '\\' + tail
    return root.device + tail
  },
  resolve(...values) { return mobileWinResolve(...values) },
  isAbsolute(value) {
    const path = mobilePathString(value)
    return path.length > 0 && (mobileWinSeparator(path[0]) ||
      (path.length > 2 && mobileWinLetter(path[0]) && path[1] === ':' && mobileWinSeparator(path[2])))
  },
  join(...values) {
    if (!values.length) return '.'
    const parts = []
    for (let i = 0; i < values.length; i++) {
      const part = mobilePathString(values[i], `paths[${i}]`)
      if (part) parts.push(part)
    }
    if (!parts.length) return '.'
    let joined = parts.join('\\')
    const first = parts[0]
    let slashCount = 0, preserveUNC = false
    if (mobileWinSeparator(first[0])) {
      slashCount = 1
      if (first.length > 1 && mobileWinSeparator(first[1])) {
        slashCount = 2
        if (first.length > 2) {
          if (mobileWinSeparator(first[2])) slashCount++
          else preserveUNC = true
        }
      }
    }
    if (!preserveUNC) {
      while (slashCount < joined.length && mobileWinSeparator(joined[slashCount])) slashCount++
      if (slashCount >= 2) joined = '\\' + joined.slice(slashCount)
    }
    return mobilePathWin32.normalize(joined)
  },
  relative(from, to) {
    mobilePathString(from, 'from'); mobilePathString(to, 'to')
    if (from === to) return ''
    const fromAbs = mobileWinResolve(from), toAbs = mobileWinResolve(to)
    if (fromAbs.toLowerCase() === toAbs.toLowerCase()) return ''
    if (fromAbs === '\\' && toAbs[0] === '\\' && toAbs[1] !== '\\') return toAbs.slice(1)
    if (toAbs === '\\' && fromAbs[0] === '\\' && fromAbs[1] !== '\\') return new Array(fromAbs.split('\\').filter(Boolean).length).fill('..').join('\\')
    const a = fromAbs.split('\\').filter(Boolean), b = toAbs.split('\\').filter(Boolean)
    let i = 0
    while (i < a.length && i < b.length && a[i].toLowerCase() === b[i].toLowerCase()) i++
    if (i === 0) return toAbs
    return new Array(a.length - i).fill('..').concat(b.slice(i)).join('\\')
  },
  dirname(value) {
    const path = mobilePathString(value)
    if (!path) return '.'
    const root = mobileWinRoot(path)
    if (root.unc && root.rootEnd === path.length) return path
    const offset = root.unc && mobileWinSeparator(path[root.rootEnd]) ? root.rootEnd + 1 : root.rootEnd
    let end = -1, matchedSlash = true
    for (let i = path.length - 1; i >= offset; i--) {
      if (mobileWinSeparator(path[i])) {
        if (!matchedSlash) { end = i; break }
      } else matchedSlash = false
    }
    if (end === -1) return root.rootEnd ? path.slice(0, offset) : '.'
    return path.slice(0, end)
  },
  basename(value, suffix) {
    const path = mobilePathString(value)
    if (suffix !== undefined) mobilePathString(suffix, 'suffix')
    const start = mobileWinLetter(path[0]) && path[1] === ':' ? 2 : 0
    let end = path.length
    while (end > start && mobileWinSeparator(path[end - 1])) end--
    let component = start
    for (let i = end - 1; i >= start; i--) if (mobileWinSeparator(path[i])) { component = i + 1; break }
    let base = path.slice(component, end)
    if (suffix && base.endsWith(suffix)) base = base.slice(0, -suffix.length)
    return base
  },
  extname(value) {
    const path = mobilePathString(value)
    const start = mobileWinLetter(path[0]) && path[1] === ':' ? 2 : 0
    return mobilePathExtname(path, start, mobileWinSeparator)
  },
  parse(value) {
    const path = mobilePathString(value)
    const result = {root:'',dir:'',base:'',ext:'',name:''}
    if (!path) return result
    const root = mobileWinRoot(path)
    let rootEnd = root.rootEnd
    if (root.unc && rootEnd < path.length && mobileWinSeparator(path[rootEnd])) rootEnd++
    if ((root.device && rootEnd === path.length) || (root.unc && root.rootEnd === path.length)) {
      result.root = result.dir = path
      return result
    }
    result.root = path.slice(0, rootEnd)
    let end = path.length
    while (end > rootEnd && mobileWinSeparator(path[end - 1])) end--
    let start = end
    while (start > rootEnd && !mobileWinSeparator(path[start - 1])) start--
    const base = path.slice(start, end)
    const ext = mobilePathExtname(path, start, mobileWinSeparator)
    result.base = base
    result.ext = ext
    result.name = ext ? base.slice(0, -ext.length) : base
    result.dir = start > rootEnd ? path.slice(0, start - 1) : result.root
    return result
  },
  format(object) { return mobilePathFormat('\\', object) },
  get posix() { return mobilePathPosix },
  get win32() { return mobilePathWin32 },
  toNamespacedPath:mobileWinNamespacedPath,
  _makeLong:mobileWinNamespacedPath,
}
Object.freeze(mobilePathWin32)
const mobilePath = mobilePathPosix
const mobileFileURL = value => {
  const url = typeof value === 'string' ? new URL(value) : value
  if (!url || url.protocol !== 'file:' || url.host || url.search || url.hash || /%2f|%5c/i.test(url.pathname)) throw new TypeError('Invalid plugin URL')
  return decodeURIComponent(url.pathname)
}
const mobileHostInfo = JSON.parse(mobileIO('processInfo'))
const mobileSystemUnsupported = () => { throw Object.assign(new Error('iOS host information is unavailable'), {code:'ENOTSUP'}) }
const mobileSystemTmpdir = () => {
  if (workerArgs) throw mobilePathError('EACCES')
  const dir = '/data/.magpie-tmp'
  mobileFS.mkdirSync(dir, {recursive:true})
  const stat = mobileFS.statSync(dir)
  if (!stat.isDirectory()) throw mobilePathError('ENOTDIR')
  if ((stat.mode & 0o300) !== 0o300) throw mobilePathError('EACCES')
  return dir
}
const mobileSystemParallelism = () => {
  const count = JSON.parse(mobileIO('processInfo')).availableParallelism
  if (!Number.isSafeInteger(count) || count < 1) return mobileSystemUnsupported()
  return count
}
const mobileSystem = Object.freeze({
  homedir:()=>'/data', tmpdir:mobileSystemTmpdir, platform:()=> 'ios', arch:()=>mobileHostInfo.arch, EOL:'\n',
  hostname:mobileSystemUnsupported, type:()=> 'Darwin', release:()=>mobileHostInfo.release, version:mobileSystemUnsupported,
  machine:()=>mobileHostInfo.arch, endianness:()=> 'LE', cpus:mobileSystemUnsupported, totalmem:mobileSystemUnsupported,
  freemem:mobileSystemUnsupported, uptime:mobileSystemUnsupported, networkInterfaces:mobileSystemUnsupported,
  userInfo:mobileSystemUnsupported, availableParallelism:mobileSystemParallelism,
  constants:Object.freeze({signals:Object.freeze({SIGINT:2,SIGTERM:15,SIGKILL:9}), errno:Object.freeze({ENOENT:2,EACCES:13,EEXIST:17,ENOTDIR:20,EISDIR:21,EINVAL:22,EROFS:30,ENOTSUP:45})})
})
const mobileURLModule = Object.freeze({URL,URLSearchParams,domainToASCII:value=>mobileIO('domainASCII',String(value)),domainToUnicode:value=>mobileIO('domainUnicode',String(value)),fileURLToPath:mobileFileURL,pathToFileURL:value=>new URL('file://'+mobilePath.resolve(value).split('/').map(encodeURIComponent).join('/'))})
const mobilePathError = code => Object.assign(new Error('Plugin filesystem: '+code),{code})
const mobileFSCheck = raw => {
  if (typeof raw === 'string' && raw.startsWith('!FS:')) throw mobilePathError(raw.slice(4))
  return raw
}
const mobileFSPath = value => {
  const input = typeof value === 'string' ? value : mobileFileURL(value)
  if (!input || /[\\\0:]/.test(input) || input.split('/').includes('..')) throw mobilePathError('EACCES')
  const path = mobilePath.resolve(input)
  if (path === '/data') return {path, dir:true, dataRel:'.'}
  if (path === '/package') return {path, dir:true, resource:'.'}
  if (path === '/' || path === '/tmp') return {path, dir:true}
  if (path.startsWith('/package/')) return {path, resource:path.slice(9)}
  if (path.startsWith('/data/')) {
    const rel = path.slice(6)
    const parts = rel.split('/')
    if (parts.length > 8 || parts.some(p => !p || p === '.' || p === '..' || p.length > 128 || Buffer.byteLength(p) > 128)) throw mobilePathError('EACCES')
    return {path, key:rel, dataRel:rel}
  }
  throw mobilePathError('EACCES')
}
const mobileFSUtimesSeconds = value => {
  if (typeof value === 'string') {
    const seconds = Number(value)
    if (seconds == value) return String(seconds)
  }
  if (typeof value === 'number' && Number.isFinite(value)) return String(value < 0 ? Date.now() / 1000 : value)
  if (value instanceof Date) return String(value.getTime() / 1000)
  const error = new TypeError('The "time" argument must be an instance of Date or an Time in seconds.')
  error.code = 'ERR_INVALID_ARG_TYPE'
  throw error
}
const mobileFSUtimesPath = value => {
  if (!Buffer.isBuffer(value)) return mobileFSPath(value)
  try { return mobileFSPath(new TextDecoder('utf-8',{fatal:true}).decode(value)) } catch { throw mobilePathError('EACCES') }
}
const mobileFSUtimesSync = (value, atime, mtime) => {
  if (typeof value !== 'string' && !(value instanceof URL) && !Buffer.isBuffer(value)) {
    const error = new TypeError('The "path" argument must be of type string or an instance of Buffer or URL.')
    error.code = 'ERR_INVALID_ARG_TYPE'
    throw error
  }
  const a = mobileFSUtimesSeconds(atime)
  const m = mobileFSUtimesSeconds(mtime)
  const f = mobileFSUtimesPath(value)
  if (f.dataRel === undefined) throw mobilePathError('EROFS')
  mobileFSCheck(mobileIO('dataSync', f.dataRel, 'utimes', a, m))
}
const mobileFSUtimes = (value, atime, mtime, callback) => {
  if (typeof callback !== 'function') {
    const error = new TypeError('The "callback" argument must be of type function.')
    error.code = 'ERR_INVALID_ARG_TYPE'
    throw error
  }
  mobileFSPromises.utimes(value, atime, mtime).then(() => callback(null), error => callback(error))
}
const mobileFSStat = value => {
  const f = mobileFSPath(value)
  if (f.dir) return {isFile:()=>false,isDirectory:()=>true,isSymbolicLink:()=>false,size:0,mtimeMs:0,mtime:new Date(0)}
  const info = JSON.parse(mobileFSCheck(f.resource ? mobileIO('packageStat', f.resource) : mobileIO('dataStat', f.dataRel)))
  return {isFile:()=>!!info.file,isDirectory:()=>!!info.directory,isSymbolicLink:()=>false,size:Number(info.size||0),mode:(info.directory?0o40000:0o100000)|(info.mode??(info.directory?0o700:0o600)),mtimeMs:Number(info.mtimeMs||0),mtime:new Date(Number(info.mtimeMs||0))}
}
const mobileFSCpError = (code, message = 'Plugin filesystem: ' + code) => Object.assign(new Error(message), {code})
const mobileFSCpSync = (source, destination, rawOptions) => {
  if (rawOptions !== undefined && (!rawOptions || typeof rawOptions !== 'object' || Array.isArray(rawOptions))) {
    throw mobileFSCpError('ERR_INVALID_ARG_TYPE', 'The "options" argument must be of type object.')
  }
  const options = rawOptions || {}
  if (options.preserveTimestamps === true || options.dereference === true || options.verbatimSymlinks === true || options.filter !== undefined) {
    throw mobileFSCpError('ERR_FS_CP_UNSUPPORTED_OPTION', 'Plugin filesystem: cpSync does not support timestamps, symlink handling, or filters')
  }
  if (options.mode !== undefined && (!Number.isInteger(options.mode) || options.mode < 0 || options.mode > 7)) {
    const error = new RangeError('The value of "mode" is out of range. It must be >= 0 && <= 7.')
    error.code = 'ERR_OUT_OF_RANGE'
    throw error
  }
  const recursive = !!options.recursive
  const force = options.force === undefined ? true : !!options.force
  const errorOnExist = !!options.errorOnExist
  const sourcePath = mobileFSPath(source)
  const destinationPath = mobileFSPath(destination)
  if (sourcePath.dataRel === undefined || destinationPath.dataRel === undefined || sourcePath.dataRel === '.' || destinationPath.dataRel === '.') throw mobilePathError('EROFS')
  const sourceStat = mobileFSStat(source)
  let destinationStat
  try { destinationStat = mobileFSStat(destination) } catch (error) { if (error.code !== 'ENOENT') throw error }
  if (sourcePath.path === destinationPath.path || sourceStat.isDirectory() && destinationPath.path.startsWith(sourcePath.path + '/')) {
    throw mobileFSCpError('ERR_FS_CP_EINVAL', 'Plugin filesystem: source and destination cannot be the same or nested')
  }
  if (sourceStat.isDirectory() && !recursive) throw mobileFSCpError('ERR_FS_EISDIR', 'Plugin filesystem: recursive option not enabled for directory copy')
  if (sourceStat.isDirectory() && destinationStat && !destinationStat.isDirectory()) {
    throw mobileFSCpError('ERR_FS_CP_DIR_TO_NON_DIR', 'Plugin filesystem: cannot overwrite a non-directory with a directory')
  }
  if (!sourceStat.isDirectory() && destinationStat && destinationStat.isDirectory()) {
    throw mobileFSCpError('ERR_FS_CP_NON_DIR_TO_DIR', 'Plugin filesystem: cannot overwrite a directory with a non-directory')
  }
  if (!sourceStat.isDirectory() && destinationStat && !force && errorOnExist) {
    throw mobileFSCpError('ERR_FS_CP_EEXIST', 'Plugin filesystem: copy target already exists')
  }
  try {
    mobileFSCheck(mobileIO('dataSync', sourcePath.dataRel, 'cp', destinationPath.dataRel, recursive ? '1' : '0', force ? '1' : '0', errorOnExist ? '1' : '0'))
  } catch (error) {
    if (error.code === 'EINVAL') throw mobileFSCpError('ERR_FS_CP_EINVAL', 'Plugin filesystem: invalid copy path')
    if (error.code === 'EISDIR') throw mobileFSCpError('ERR_FS_CP_NON_DIR_TO_DIR', 'Plugin filesystem: cannot overwrite a directory with a non-directory')
    if (error.code === 'ENOTDIR' && sourceStat.isDirectory()) throw mobileFSCpError('ERR_FS_CP_DIR_TO_NON_DIR', 'Plugin filesystem: cannot overwrite a non-directory with a directory')
    if (error.code === 'EEXIST' && !force && errorOnExist) throw mobileFSCpError('ERR_FS_CP_EEXIST', 'Plugin filesystem: copy target already exists')
    throw error
  }
}
const mobileFSDirents = (list, withFileTypes) => withFileTypes
  ? list.map(e => ({name:e.name, isFile:()=>!!e.file, isDirectory:()=>!!e.dir, isSymbolicLink:()=>false}))
  : list.map(e => e.name)
const mobileFSEncoding = opts => String(typeof opts === 'string' ? opts : opts?.encoding || '').toLowerCase().replace('-','')
const mobileFSConstants = Object.freeze({F_OK:0, R_OK:4, W_OK:2, X_OK:1, O_RDONLY:0, O_WRONLY:1, O_RDWR:2, O_CREAT:64, O_EXCL:128, O_NOFOLLOW:256, O_TRUNC:512, O_APPEND:1024, O_DSYNC:4096, O_DIRECT:16384, O_DIRECTORY:65536, O_SYNC:1052672, COPYFILE_EXCL:1})
const mobileNodeConstants = Object.freeze(Object.assign({}, mobileSystem.constants.errno, mobileSystem.constants.signals, mobileFSConstants))
const mobilePunycode = (() => {
  const maxInt = 0x7fffffff
  const base = 36
  const tMin = 1
  const tMax = 26
  const skew = 38
  const damp = 700
  const initialBias = 72
  const initialN = 128
  const delimiter = '-'
  const fail = kind => { throw new RangeError('Invalid punycode: ' + kind) }
  const inputString = value => {
    if (typeof value !== 'string') throw new TypeError('Expected a string')
    return value
  }
  const ucs2Decode = value => {
    const input = inputString(value)
    const output = []
    for (let i = 0; i < input.length; i++) {
      const first = input.charCodeAt(i)
      if (first >= 0xd800 && first <= 0xdbff && i + 1 < input.length) {
        const second = input.charCodeAt(i + 1)
        if (second >= 0xdc00 && second <= 0xdfff) {
          output.push(((first & 0x3ff) << 10) + (second & 0x3ff) + 0x10000)
          i++
          continue
        }
      }
      output.push(first)
    }
    return output
  }
  const ucs2Encode = values => {
    if (values == null || typeof values.length !== 'number') throw new TypeError('Expected an array-like value')
    let output = ''
    for (let i = 0; i < values.length; i++) output += String.fromCodePoint(values[i])
    return output
  }
  const adapt = (inputDelta, points, firstTime) => {
    let delta = firstTime ? Math.floor(inputDelta / damp) : Math.floor(inputDelta / 2)
    delta += Math.floor(delta / points)
    let k = 0
    const limit = Math.floor(((base - tMin) * tMax) / 2)
    while (delta > limit) {
      delta = Math.floor(delta / (base - tMin))
      k += base
      if (k > maxInt) fail('overflow')
    }
    return k + Math.floor(((base - tMin + 1) * delta) / (delta + skew))
  }
  const digitToBasic = digit => String.fromCharCode(digit + (digit < 26 ? 97 : 22))
  const basicToDigit = code => {
    if (code >= 48 && code <= 57) return code - 22
    if (code >= 65 && code <= 90) return code - 65
    if (code >= 97 && code <= 122) return code - 97
    return base
  }
  const encode = value => {
    const input = ucs2Decode(value)
    const output = []
    let basic = 0
    for (const point of input) {
      if (point < 0x80) {
        output.push(String.fromCharCode(point))
        basic++
      }
    }
    let handled = basic
    if (basic > 0) output.push(delimiter)
    let n = initialN
    let delta = 0
    let bias = initialBias
    while (handled < input.length) {
      let minimum = maxInt
      for (const point of input) if (point >= n && point < minimum) minimum = point
      if (minimum === maxInt) fail('overflow')
      const step = (minimum - n) * (handled + 1)
      if (!Number.isSafeInteger(step) || step > maxInt - delta) fail('overflow')
      delta += step
      n = minimum
      for (const point of input) {
        if (point < n) {
          delta++
          if (delta > maxInt) fail('overflow')
        }
        if (point !== n) continue
        let quotient = delta
        for (let k = base; ; k += base) {
          const threshold = k <= bias ? tMin : k >= bias + tMax ? tMax : k - bias
          if (quotient < threshold) break
          const remainder = quotient - threshold
          const range = base - threshold
          output.push(digitToBasic(threshold + (remainder % range)))
          quotient = Math.floor(remainder / range)
          if (k > maxInt - base) fail('overflow')
        }
        output.push(digitToBasic(quotient))
        bias = adapt(delta, handled + 1, handled === basic)
        delta = 0
        handled++
      }
      delta++
      n++
      if (delta > maxInt) fail('overflow')
    }
    return output.join('')
  }
  const decode = value => {
    const input = inputString(value)
    const output = []
    const delimiterIndex = input.lastIndexOf(delimiter)
    let index = 0
    if (delimiterIndex >= 0) {
      for (let i = 0; i < delimiterIndex; i++) output.push(input.charCodeAt(i))
      index = delimiterIndex + 1
    }
    let n = initialN
    let bias = initialBias
    let cursor = 0
    while (index < input.length) {
      const oldCursor = cursor
      let weight = 1
      for (let k = base; ; k += base) {
        if (index >= input.length) fail('invalid input')
        const digit = basicToDigit(input.charCodeAt(index++))
        if (digit >= base) fail('invalid input')
        if (digit > Math.floor((maxInt - cursor) / weight)) fail('overflow')
        cursor += digit * weight
        const threshold = k <= bias ? tMin : k >= bias + tMax ? tMax : k - bias
        if (digit < threshold) break
        const range = base - threshold
        if (weight > Math.floor(maxInt / range) || k > maxInt - base) fail('overflow')
        weight *= range
      }
      const points = output.length + 1
      bias = adapt(cursor - oldCursor, points, oldCursor === 0)
      const increment = Math.floor(cursor / points)
      if (increment > 0x10ffff - n) fail('overflow')
      n += increment
      cursor %= points
      output.splice(cursor, 0, n)
      cursor++
    }
    return ucs2Encode(output)
  }
  const mapDomain = (value, mapper) => {
    const parts = inputString(value).split('@')
    const prefix = parts.length > 1 ? parts[0] + '@' : ''
    const domain = parts.pop().replace(/[\u3002\uff0e\uff61]/g, '.')
    return prefix + domain.split('.').map(mapper).join('.')
  }
  const toASCII = value => mapDomain(value, label => /[^\x00-\x7f]/.test(label) ? 'xn--' + encode(label) : label)
  const toUnicode = value => mapDomain(value, label => /^xn--/i.test(label) ? decode(label.slice(4).toLowerCase()) : label)
  const ucs2 = Object.freeze({decode:ucs2Decode, encode:ucs2Encode})
  return Object.freeze({version:'2.1.0', ucs2, decode, encode, toASCII, toUnicode})
})()

const mobileFSHandles = new Map()
let mobileFSNextFD = 100
const mobileFSInvalidFD = () => mobilePathError('EBADF')
const mobileFSGetHandle = fd => {
  if (!Number.isInteger(fd) || !mobileFSHandles.has(fd)) throw mobileFSInvalidFD()
  return mobileFSHandles.get(fd)
}
const mobileFSOpenFlags = value => {
  if (value === undefined) value = 'r'
  if (typeof value === 'number') {
    if (!Number.isInteger(value) || value < 0) throw mobilePathError('EINVAL')
    const access = value & 3
    if (access > 2) throw mobilePathError('EINVAL')
    const append = !!(value & mobileFSConstants.O_APPEND)
    const create = !!(value & mobileFSConstants.O_CREAT)
    const exclusive = !!(value & mobileFSConstants.O_EXCL)
    const truncate = !!(value & mobileFSConstants.O_TRUNC)
    const read = access === mobileFSConstants.O_RDONLY || access === mobileFSConstants.O_RDWR
    const write = access === mobileFSConstants.O_WRONLY || access === mobileFSConstants.O_RDWR || append || truncate
    if ((truncate || append) && !write) throw mobilePathError('EINVAL')
    return {read, write, append, create, exclusive, truncate, raw:value}
  }
  if (typeof value !== 'string' || !/^(?:r|rs|r\+|rs\+|w|wx|w\+|wx\+|a|ax|as|a\+|ax\+|as\+)$/.test(value)) throw mobilePathError('EINVAL')
  return {
    read:value[0] === 'r' || value.endsWith('+'), write:value[0] !== 'r' || value.endsWith('+'), append:value[0] === 'a',
    create:value[0] === 'w' || value[0] === 'a', exclusive:value.includes('x'), truncate:value[0] === 'w', raw:value
  }
}
const mobileFSBytes = (value, opts) => {
  const encoding = mobileFSEncoding(opts)
  if (typeof value === 'string') {
    if (encoding && !Buffer.isEncoding(encoding)) throw mobilePathError('EINVAL')
    return Buffer.from(value, encoding || 'utf8')
  }
  if (value instanceof ArrayBuffer) return Buffer.from(new Uint8Array(value))
  if (ArrayBuffer.isView(value)) return Buffer.from(new Uint8Array(value.buffer, value.byteOffset, value.byteLength))
  throw mobilePathError('EINVAL')
}
const mobileFSView = value => {
  if (value instanceof ArrayBuffer) return new Uint8Array(value)
  if (ArrayBuffer.isView(value) && !(value instanceof DataView)) return new Uint8Array(value.buffer, value.byteOffset, value.byteLength)
  throw mobilePathError('EINVAL')
}
const mobileFSRange = (value, fallback, limit) => {
  const result = value === undefined ? fallback : value
  if (!Number.isSafeInteger(result) || result < 0 || result > limit) throw mobilePathError('EINVAL')
  return result
}
const mobileFSOpenSync = (value, flags = 'r', mode = 0) => {
  const spec = mobileFSOpenFlags(flags)
  const f = mobileFSPath(value)
  if (spec.write && (!f.dataRel || f.dataRel === '.')) throw mobilePathError('EROFS')
  let info
  let existed = true
  try {
    info = mobileFSStat(value)
  } catch (error) {
    if (error.code !== 'ENOENT' || !spec.create) throw error
    existed = false
    mobileFS.writeFileSync(value, Buffer.alloc(0), {flag:'wx'})
    info = mobileFSStat(value)
  }
  if (existed && spec.exclusive) throw mobilePathError('EEXIST')
  if (info.isDirectory() && spec.write) throw mobilePathError('EISDIR')
  if (spec.truncate) mobileFS.writeFileSync(value, Buffer.alloc(0))
  let fd = mobileFSNextFD++
  while (mobileFSHandles.has(fd)) fd = mobileFSNextFD++
  mobileFSHandles.set(fd, {fd, path:f.path, read:spec.read, write:spec.write, append:spec.append, position:0, directory:info.isDirectory(), flags:spec.raw})
  return fd
}
const mobileFSCloseSync = fd => {
  mobileFSGetHandle(fd)
  mobileFSHandles.delete(fd)
}
const mobileFSHandleReadSync = (fd, buffer, offset, length, position) => {
  const state = mobileFSGetHandle(fd)
  if (!state.read) throw mobilePathError('EBADF')
  const target = mobileFSView(buffer)
  const off = mobileFSRange(offset, 0, target.byteLength)
  const len = mobileFSRange(length, target.byteLength - off, target.byteLength - off)
  const pos = position === undefined || position === null ? state.position : mobileFSRange(position, 0, Number.MAX_SAFE_INTEGER)
  const source = mobileFS.readFileSync(state.path)
  const count = Math.min(len, Math.max(0, source.byteLength - pos))
  if (count) target.set(source.subarray(pos, pos + count), off)
  if (position === undefined || position === null) state.position = pos + count
  return {bytesRead:count, buffer}
}
const mobileFSHandleWriteSync = (fd, value, offset, length, position, opts, forceAppend = false) => {
  const state = mobileFSGetHandle(fd)
  if (!state.write) throw mobilePathError('EBADF')
  if (state.directory) throw mobilePathError('EISDIR')
  const source = typeof value === 'string' ? mobileFSBytes(value, opts) : mobileFSView(value)
  const off = typeof value === 'string' ? 0 : mobileFSRange(offset, 0, source.byteLength)
  const len = typeof value === 'string' ? source.byteLength : mobileFSRange(length, source.byteLength - off, source.byteLength - off)
  const bytes = source.subarray(off, off + len)
  if (forceAppend || state.append) {
    mobileFS.appendFileSync(state.path, bytes)
    state.position = mobileFS.statSync(state.path).size
    return {bytesWritten:bytes.byteLength, buffer:value}
  }
  const pos = position === undefined || position === null ? state.position : mobileFSRange(position, 0, Number.MAX_SAFE_INTEGER)
  const current = mobileFS.readFileSync(state.path)
  const end = pos + bytes.byteLength
  if (!Number.isSafeInteger(end) || end > (1 << 20)) throw mobilePathError('EFBIG')
  const output = Buffer.alloc(Math.max(current.byteLength, end))
  output.set(current)
  if (bytes.byteLength) output.set(bytes, pos)
  mobileFS.writeFileSync(state.path, output)
  if (position === undefined || position === null) state.position = end
  return {bytesWritten:bytes.byteLength, buffer:value}
}
const mobileFSTruncatePathSync = (value, length = 0) => {
  const size = mobileFSRange(length, 0, 1 << 20)
  const f = mobileFSPath(value)
  if (!f.dataRel || f.dataRel === '.') throw mobilePathError('EROFS')
  const info = mobileFSStat(value)
  if (!info.isFile()) throw mobilePathError('EISDIR')
  const current = mobileFS.readFileSync(value)
  const output = Buffer.alloc(size)
  output.set(current.subarray(0, size))
  mobileFS.writeFileSync(value, output)
}
const mobileFSHandleReadFileSync = (fd, opts) => {
  const state = mobileFSGetHandle(fd)
  if (!state.read) throw mobilePathError('EBADF')
  const encoding = mobileFSEncoding(opts)
  if (encoding && !Buffer.isEncoding(encoding)) throw mobilePathError('EINVAL')
  const source = mobileFS.readFileSync(state.path)
  const output = Buffer.from(source.subarray(state.position))
  state.position = source.byteLength
  return encoding ? output.toString(encoding) : output
}
const mobileFSReadFileValue = (value, opts) => Number.isInteger(value) ? mobileFSHandleReadFileSync(value, opts) : mobileFS.readFileSync(value, opts)
const mobileFSWriteFileValue = (value, data, opts) => {
  if (!Number.isInteger(value)) return mobileFS.writeFileSync(value, data, opts)
  const bytes = mobileFSBytes(data, opts)
  mobileFSHandleWriteSync(value, bytes, 0, bytes.byteLength, null)
}
const mobileFSAppendFileValue = (value, data, opts) => {
  if (!Number.isInteger(value)) return mobileFS.appendFileSync(value, data, opts)
  const bytes = mobileFSBytes(data, opts)
  mobileFSHandleWriteSync(value, bytes, 0, bytes.byteLength, null, undefined, true)
}
const mobileFSCallback = (callback, operation) => {
  if (typeof callback !== 'function') throw new TypeError('Expected a callback')
  Promise.resolve().then(operation).then(value => callback(null, value), error => callback(error))
}
const mobileFSCallbackIO = (callback, operation) => {
  if (typeof callback !== 'function') throw new TypeError('Expected a callback')
  Promise.resolve().then(operation).then(result => callback(null, result.bytesRead ?? result.bytesWritten, result.buffer), error => callback(error))
}
const mobileFSCallbackVector = (callback, operation) => {
  if (typeof callback !== 'function') throw new TypeError('Expected a callback')
  Promise.resolve().then(operation).then(result => callback(null, result.bytesRead ?? result.bytesWritten, result.buffers), error => callback(error))
}
const mobileFSReadArgs = (buffer, offset, length, position) => {
  if (buffer && typeof buffer === 'object' && !ArrayBuffer.isView(buffer) && !(buffer instanceof ArrayBuffer)) {
    return {buffer:buffer.buffer, offset:buffer.offset, length:buffer.length, position:buffer.position}
  }
  return {buffer, offset, length, position}
}
const mobileFSWriteArgs = (value, offset, length, position) => {
  if (value && typeof value === 'object' && !ArrayBuffer.isView(value) && !(value instanceof ArrayBuffer)) {
    return {value:value.buffer, offset:value.offset, length:value.length, position:value.position, opts:value}
  }
  return {value, offset, length, position}
}
class FileHandle {
  constructor(fd) { this.fd = fd }
  _state() { return mobileFSGetHandle(this.fd) }
  async close() {
    if (this.fd === -1) return
    const fd = this.fd
    this.fd = -1
    if (mobileFSHandles.has(fd)) mobileFSCloseSync(fd)
  }
  async stat(opts) { return mobileFSStat(this._state().path) }
  async read(buffer, offset, length, position) {
    const args = mobileFSReadArgs(buffer, offset, length, position)
    return mobileFSHandleReadSync(this.fd, args.buffer, args.offset, args.length, args.position)
  }
  async readv(buffers, position) {
    if (!Array.isArray(buffers)) throw mobilePathError('EINVAL')
    let bytesRead = 0
    for (const buffer of buffers) {
      const result = mobileFSHandleReadSync(this.fd, buffer, 0, undefined, position === undefined || position === null ? null : position + bytesRead)
      bytesRead += result.bytesRead
      if (result.bytesRead < mobileFSView(buffer).byteLength) break
    }
    return {bytesRead, buffers}
  }
  async write(value, offset, length, position) {
    if (typeof value === 'string') {
      let pos = offset
      let opts
      if (offset && typeof offset === 'object') { pos = offset.position; opts = offset }
      else if (typeof length === 'string') opts = {encoding:length}
      return mobileFSHandleWriteSync(this.fd, value, 0, undefined, pos, opts)
    }
    const args = mobileFSWriteArgs(value, offset, length, position)
    return mobileFSHandleWriteSync(this.fd, args.value, args.offset, args.length, args.position, args.opts)
  }
  async writev(buffers, position) {
    if (!Array.isArray(buffers)) throw mobilePathError('EINVAL')
    let bytesWritten = 0
    for (const buffer of buffers) {
      const result = mobileFSHandleWriteSync(this.fd, buffer, 0, undefined, position === undefined || position === null ? null : position + bytesWritten)
      bytesWritten += result.bytesWritten
    }
    return {bytesWritten, buffers}
  }
  async readFile(opts) { return mobileFSHandleReadFileSync(this.fd, opts) }
  async writeFile(data, opts) {
    const bytes = mobileFSBytes(data, opts)
    mobileFSHandleWriteSync(this.fd, bytes, 0, bytes.byteLength, null)
  }
  async appendFile(data, opts) {
    const bytes = mobileFSBytes(data, opts)
    mobileFSHandleWriteSync(this.fd, bytes, 0, bytes.byteLength, null, undefined, true)
  }
  async truncate(length = 0) { const state = this._state(); if (!state.write) throw mobilePathError('EBADF'); mobileFSTruncatePathSync(state.path, length) }
  async sync() { mobileFS.fsyncSync(this.fd) }
  async chmod(mode) { mobileFS.chmodSync(this._state().path,mode) }
  async datasync() { mobileFS.fdatasyncSync(this.fd) }
  createReadStream(opts = {}) { this._state(); return mobileFSCreateReadStream(undefined, {...opts, fd:this}) }
  createWriteStream(opts = {}) { this._state(); return mobileFSCreateWriteStream(undefined, {...opts, fd:this}) }
}

const mobileFSStreamOptions = value => {
  if (value === undefined || value === null) return {}
  if (typeof value !== 'object' || Array.isArray(value)) throw mobilePathError('EINVAL')
  return value
}
const mobileFSStreamRange = (value, fallback) => {
  const result = value === undefined ? fallback : value
  if (!Number.isSafeInteger(result) || result < 0) throw mobilePathError('EINVAL')
  return result
}
const mobileFSStreamHandle = (fd, value, flags) => {
  if (fd !== undefined && fd !== null) return {fd:typeof fd === 'number' ? fd : fd.fd, own:false}
  return {fd:mobileFSOpenSync(value, flags), own:true}
}
const mobileFSCreateReadStream = (value, rawOptions = {}) => {
  const options = mobileFSStreamOptions(rawOptions)
  const start = mobileFSStreamRange(options.start, 0)
  const end = options.end === undefined ? null : mobileFSStreamRange(options.end, start)
  if (end !== null && end < start) throw mobilePathError('EINVAL')
  const autoClose = options.autoClose !== false
  let handle
  let snapshot
  let offset = start
  let done = false
  const fd = options.fd
  const stream = new mobileNodeStream.Readable({
    highWaterMark:options.highWaterMark === undefined ? 64 * 1024 : options.highWaterMark,
    read(size) {
      if (done) return
      Promise.resolve().then(() => {
      if (done || stream.destroyed) return
      try {
        if (!handle) {
          handle = mobileFSStreamHandle(fd, value, options.flags === undefined ? 'r' : options.flags)
          stream.fd = handle.fd
          stream.emit('open', handle.fd)
          stream.emit('ready')
        }
        const state = mobileFSGetHandle(handle.fd)
        if (!state.read) throw mobilePathError('EBADF')
        if (!snapshot) {
          snapshot = mobileFS.readFileSync(state.path)
          if (options.start === undefined) offset = state.position
        }
        const source = snapshot
        const limit = end === null ? source.byteLength : Math.min(source.byteLength, end + 1)
        if (offset >= limit) {
          done = true
          stream.push(null)
          if (autoClose) { mobileFSCloseSync(handle.fd); handle = null }
          return
        }
        const count = Math.min(Math.max(1, Number(size) || stream.readableHighWaterMark), limit - offset)
        const chunk = source.subarray(offset, offset + count)
        offset += chunk.byteLength
        if (options.start === undefined) state.position = offset
        stream.bytesRead += chunk.byteLength
        stream.push(chunk)
      } catch (error) {
        done = true
        stream.destroy(error)
      }
      })
    },
    destroy(error, callback) {
      snapshot = undefined
      if (autoClose && handle) {
        try { mobileFSCloseSync(handle.fd) } catch (closeError) { if (!error) error = closeError }
      }
      callback(error)
    }
  })
  stream.path = typeof value === 'string' ? value : value instanceof URL ? value : undefined
  stream.fd = null
  stream.bytesRead = 0
  stream.close = callback => {
    if (handle && autoClose) {
      try { mobileFSCloseSync(handle.fd); handle = null } catch (error) { if (typeof callback === 'function') return mobileFSCallback(callback, () => { throw error }) }
    }
    if (typeof callback === 'function') Promise.resolve().then(() => callback())
    return stream
  }
  if (options.encoding !== undefined) stream.setEncoding(options.encoding)
  if (options.signal) mobileNodeStream.addAbortSignal(options.signal, stream)
  return stream
}
const mobileFSCreateWriteStream = (value, rawOptions = {}) => {
  const options = mobileFSStreamOptions(rawOptions)
  const flags = options.flags === undefined ? 'w' : options.flags
  const autoClose = options.autoClose !== false
  const start = options.start === undefined ? null : mobileFSStreamRange(options.start, 0)
  let handle
  let initial = true
  const ensure = () => {
    if (handle) return
    handle = mobileFSStreamHandle(options.fd, value, flags)
    stream.fd = handle.fd
    const state = mobileFSGetHandle(handle.fd)
    if (start !== null && !state.append) state.position = start
    stream.emit('open', handle.fd)
    stream.emit('ready')
  }
  const stream = new mobileNodeStream.Writable({
    highWaterMark:options.highWaterMark === undefined ? 16 * 1024 : options.highWaterMark,
    write(chunk, encoding, callback) {
      try {
        ensure()
        const state = mobileFSGetHandle(handle.fd)
        const result = mobileFSHandleWriteSync(handle.fd, chunk, 0, undefined, null)
        stream.bytesWritten += result.bytesWritten
        initial = false
        callback()
      } catch (error) {
        callback(error)
      }
    },
    final(callback) {
      try {
        ensure()
        if (autoClose) { mobileFSCloseSync(handle.fd); handle = null }
        callback()
      } catch (error) {
        callback(error)
      }
    },
    destroy(error, callback) {
      if (autoClose && handle) {
        try { mobileFSCloseSync(handle.fd) } catch (closeError) { if (!error) error = closeError }
      }
      callback(error)
    }
  })
  stream.path = typeof value === 'string' ? value : value instanceof URL ? value : undefined
  stream.fd = null
  stream.bytesWritten = 0
  stream.close = callback => {
    if (handle && autoClose) {
      try { mobileFSCloseSync(handle.fd); handle = null } catch (error) { if (typeof callback === 'function') return mobileFSCallback(callback, () => { throw error }) }
    }
    if (typeof callback === 'function') Promise.resolve().then(() => callback())
    return stream
  }
  if (options.encoding !== undefined) stream.setDefaultEncoding(options.encoding)
  if (options.signal) mobileNodeStream.addAbortSignal(options.signal, stream)
  return stream
}

const mobileFS = Object.freeze({
  constants: mobileFSConstants,
  utimes:mobileFSUtimes,
  utimesSync:mobileFSUtimesSync,
  existsSync(value) { try { mobileFSStat(value); return true } catch { return false } },
  accessSync(value, mode = 0) {
    const f = mobileFSPath(value)
    mobileFSStat(value)
    if ((mode & 2) && !f.dataRel) throw mobilePathError('EROFS')
  },
  statSync(value,opts) { if (Number.isInteger(value)) return mobileFSStat(mobileFSGetHandle(value).path); try { return mobileFSStat(value) } catch (e) { if (opts?.throwIfNoEntry === false && e.code === 'ENOENT') return undefined; throw e } },
  lstatSync(value,opts) { return mobileFS.statSync(value,opts) },
  realpathSync(value) { mobileFSStat(value); return mobileFSPath(value).path },
  readFileSync(value,opts) {
    if (Number.isInteger(value)) return mobileFSReadFileValue(value,opts)
    const f = mobileFSPath(value), enc = mobileFSEncoding(opts)
    if (f.dir) throw mobilePathError('EISDIR')
    if (enc && !['utf8','hex','base64','base64url','latin1','binary','ascii','utf16le','ucs2'].includes(enc)) throw mobilePathError('EINVAL')
    if (f.resource) {
      if (enc === 'utf8') return mobileIO('packageText',f.resource)
      const buf = Buffer.from(mobileIO('packageRead',f.resource),'hex')
      return enc ? buf.toString(enc) : buf
    }
    const buf = Buffer.from(mobileFSCheck(mobileIO('dataReadHex', f.dataRel)), 'hex')
    return enc ? buf.toString(enc) : buf
  },
  writeFileSync(value,data,opts) {
    if (Number.isInteger(value)) return mobileFSWriteFileValue(value,data,opts)
    const f = mobileFSPath(value), enc = mobileFSEncoding(opts)
    if (!f.dataRel || f.dataRel === '.') throw mobilePathError('EROFS')
    if (enc && !Buffer.isEncoding(enc)) throw mobilePathError('EINVAL')
    const flag = opts?.flag || 'w'
    if (flag !== 'w' && flag !== 'a' && flag !== 'wx') throw mobilePathError('EINVAL')
    let bytes
    if (typeof data === 'string') bytes = Buffer.from(data, enc || 'utf8')
    else if (data instanceof ArrayBuffer) bytes = new Uint8Array(data)
    else if (ArrayBuffer.isView(data)) bytes = new Uint8Array(data.buffer, data.byteOffset, data.byteLength)
    else throw mobilePathError('EINVAL')
    if (bytes.length > 1 << 20) throw mobilePathError('EFBIG')
    const hex = mobileHex(bytes)
    if (flag === 'wx') mobileFSCheck(mobileIO('dataWriteHex', f.dataRel, hex, 'wx'))
    else mobileFSCheck(mobileIO(flag === 'a' ? 'dataAppendHex' : 'dataWriteHex', f.dataRel, hex))
  },
  appendFileSync(value,data,opts) {
    if (Number.isInteger(value)) return mobileFSAppendFileValue(value,data,opts)
    const options = typeof opts === 'string' ? {encoding: opts, flag: 'a'} : {...(opts || {}), flag: 'a'}
    mobileFS.writeFileSync(value, data, options)
  },
  chmodSync(value,mode) {
    const f = mobileFSPath(value)
    if (!f.dataRel) throw mobilePathError('EROFS')
    if (typeof mode === 'string' && /^[0-7]{1,4}$/.test(mode)) mode = parseInt(mode,8)
    if (!Number.isInteger(mode) || mode < 0 || mode > 0o777) throw mobilePathError('EINVAL')
    mobileFSCheck(mobileIO('dataChmod', f.dataRel, String(mode)))
  },
  chmod(value,mode,cb) { return mobileFSCallback(cb,()=>mobileFS.chmodSync(value,mode)) },
  mkdtempSync(prefix,opts) {
    if (typeof prefix !== 'string') throw new TypeError('Expected directory prefix')
    for (let i=0;i<12;i++) {
      const dir = prefix + mobileIO('randomHex','3')
      try { mobileFS.mkdirSync(dir) } catch (error) { if (error.code === 'EEXIST') continue; throw error }
      return mobileFSEncoding(opts)==='buffer'?Buffer.from(dir):dir
    }
    throw mobilePathError('EEXIST')
  },
  mkdtemp(prefix,opts,cb) {
    if (typeof opts === 'function') { cb = opts; opts = undefined }
    return mobileFSCallback(cb,()=>mobileFS.mkdtempSync(prefix,opts))
  },
  mkdirSync(value,opts) {
    const f = mobileFSPath(value)
    if (!f.dataRel) throw mobilePathError('EROFS')
    const recursive = typeof opts === 'object' && !!opts?.recursive
    mobileFSCheck(mobileIO('dataMkdir', f.dataRel, recursive ? '1' : '0'))
    return recursive ? f.path : undefined
  },
  readdirSync(value,opts) {
    const f = mobileFSPath(value)
    const withFileTypes = typeof opts === 'object' && !!opts?.withFileTypes
    if (f.resource !== undefined) {
      const list = JSON.parse(mobileFSCheck(mobileIO('packageReaddir', f.resource)))
      return mobileFSDirents(list, withFileTypes)
    }
    if (f.dataRel !== undefined) {
      const list = JSON.parse(mobileFSCheck(mobileIO('dataReaddir', f.dataRel)))
      return mobileFSDirents(list, withFileTypes)
    }
    if (f.path === '/') return mobileFSDirents([{name:'data',dir:true},{name:'package',dir:true},{name:'tmp',dir:true}], withFileTypes)
    if (f.path === '/tmp') return []
    throw mobilePathError('EACCES')
  },
  unlinkSync(value) {
    const f = mobileFSPath(value)
    if (!f.dataRel || f.dataRel === '.') throw mobilePathError('EROFS')
    mobileFSCheck(mobileIO('dataUnlink', f.dataRel))
  },
  rmSync(value,opts) {
    const f = mobileFSPath(value)
    if (!f.dataRel || f.dataRel === '.') throw mobilePathError('EROFS')
    mobileFSCheck(mobileIO('dataRm', f.dataRel, opts?.recursive ? '1' : '0', opts?.force ? '1' : '0'))
  },
  rmdirSync(value,opts) {
    const f = mobileFSPath(value)
    if (!f.dataRel || f.dataRel === '.') throw mobilePathError('EROFS')
    const st = mobileFSStat(value)
    if (!st.isDirectory()) throw mobilePathError('ENOTDIR')
    if (!opts?.recursive && mobileFS.readdirSync(value).length > 0) throw mobilePathError('ENOTEMPTY')
    mobileFSCheck(mobileIO('dataRm', f.dataRel, opts?.recursive ? '1' : '0', '0'))
  },
  renameSync(oldPath,newPath) {
    const f1 = mobileFSPath(oldPath), f2 = mobileFSPath(newPath)
    if (!f1.dataRel || f1.dataRel === '.' || !f2.dataRel || f2.dataRel === '.') throw mobilePathError('EROFS')
    mobileFSCheck(mobileIO('dataRename', f1.dataRel, f2.dataRel))
  },
  copyFileSync(src,dest,mode=0) {
    const buf = mobileFS.readFileSync(src)
    mobileFS.writeFileSync(dest, buf, mode & mobileFSConstants.COPYFILE_EXCL ? {flag:'wx'} : undefined)
  },
  cpSync(source,destination,options) { return mobileFSCpSync(source,destination,options) },
  openSync(value, flags = 'r', mode = 0) { return mobileFSOpenSync(value, flags, mode) },
  closeSync(fd) { return mobileFSCloseSync(fd) },
  fstatSync(fd, opts) { return mobileFSStat(mobileFSGetHandle(fd).path) },
  readSync(fd, buffer, offset, length, position) {
    return mobileFSHandleReadSync(fd, buffer, offset, length, position).bytesRead
  },
  writeSync(fd, value, offset, length, position) {
    if (typeof value === 'string') {
      const pos = typeof offset === 'number' || offset === null || offset === undefined ? offset : null
      const encoding = typeof length === 'string' ? {encoding:length} : undefined
      return mobileFSHandleWriteSync(fd, value, 0, undefined, pos, encoding).bytesWritten
    }
    const args = mobileFSWriteArgs(value, offset, length, position)
    return mobileFSHandleWriteSync(fd, args.value, args.offset, args.length, args.position, args.opts).bytesWritten
  },
  readvSync(fd, buffers, position) {
    if (!Array.isArray(buffers)) throw mobilePathError('EINVAL')
    let bytesRead = 0
    for (const buffer of buffers) {
      const result = mobileFSHandleReadSync(fd, buffer, 0, undefined, position === undefined || position === null ? null : position + bytesRead)
      bytesRead += result.bytesRead
      if (result.bytesRead < mobileFSView(buffer).byteLength) break
    }
    return {bytesRead, buffers}
  },
  writevSync(fd, buffers, position) {
    if (!Array.isArray(buffers)) throw mobilePathError('EINVAL')
    let bytesWritten = 0
    for (const buffer of buffers) {
      const result = mobileFSHandleWriteSync(fd, buffer, 0, undefined, position === undefined || position === null ? null : position + bytesWritten)
      bytesWritten += result.bytesWritten
    }
    return {bytesWritten, buffers}
  },
  ftruncateSync(fd, length = 0) {
    const state = mobileFSGetHandle(fd)
    if (!state.write) throw mobilePathError('EBADF')
    return mobileFSTruncatePathSync(state.path, length)
  },
  truncateSync(value, length = 0) { return mobileFSTruncatePathSync(value, length) },
  fsyncSync(fd) {
    const file = mobileFSPath(mobileFSGetHandle(fd).path)
    if (!file.dataRel) throw mobilePathError('EROFS')
    mobileFSCheck(mobileIO('dataSync',file.dataRel))
  },
  fdatasyncSync(fd) { mobileFS.fsyncSync(fd) },
  exists(value, callback) {
    if (typeof callback !== 'function') throw new TypeError('Expected a callback')
    Promise.resolve().then(() => mobileFS.existsSync(value)).then(callback)
  },
  access(value, mode, callback) {
    if (typeof mode === 'function') { callback = mode; mode = 0 }
    return mobileFSCallback(callback, () => mobileFS.accessSync(value, mode))
  },
  readFile(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFSReadFileValue(value, opts))
  },
  writeFile(value, data, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFSWriteFileValue(value, data, opts))
  },
  appendFile(value, data, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFSAppendFileValue(value, data, opts))
  },
  stat(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.statSync(value, opts))
  },
  lstat(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.lstatSync(value, opts))
  },
  fstat(fd, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.fstatSync(fd, opts))
  },
  realpath(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.realpathSync(value, opts))
  },
  mkdir(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.mkdirSync(value, opts))
  },
  readdir(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.readdirSync(value, opts))
  },
  unlink(value, callback) { return mobileFSCallback(callback, () => mobileFS.unlinkSync(value)) },
  rm(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.rmSync(value, opts))
  },
  rmdir(value, opts, callback) {
    if (typeof opts === 'function') { callback = opts; opts = undefined }
    return mobileFSCallback(callback, () => mobileFS.rmdirSync(value, opts))
  },
  rename(oldPath, newPath, callback) { return mobileFSCallback(callback, () => mobileFS.renameSync(oldPath, newPath)) },
  copyFile(src, dest, mode, callback) {
    if (typeof mode === 'function') { callback = mode; mode = 0 }
    return mobileFSCallback(callback, () => mobileFS.copyFileSync(src, dest, mode))
  },
  truncate(value, length, callback) {
    if (typeof length === 'function') { callback = length; length = 0 }
    return mobileFSCallback(callback, () => mobileFS.truncateSync(value, length))
  },
  ftruncate(fd, length, callback) {
    if (typeof length === 'function') { callback = length; length = 0 }
    return mobileFSCallback(callback, () => mobileFS.ftruncateSync(fd, length))
  },
  fsync(fd, callback) { return mobileFSCallback(callback, () => mobileFS.fsyncSync(fd)) },
  fdatasync(fd, callback) { return mobileFSCallback(callback, () => mobileFS.fdatasyncSync(fd)) },
  open(value, flags, mode, callback) {
    if (typeof flags === 'function') { callback = flags; flags = 'r'; mode = 0 }
    else if (typeof mode === 'function') { callback = mode; mode = 0 }
    return mobileFSCallback(callback, () => mobileFSOpenSync(value, flags, mode))
  },
  close(fd, callback) { return mobileFSCallback(callback, () => mobileFSCloseSync(fd)) },
  read(fd, buffer, offset, length, position, callback) {
    if (typeof position === 'function') { callback = position; position = null }
    const args = mobileFSReadArgs(buffer, offset, length, position)
    return mobileFSCallbackIO(callback, () => mobileFSHandleReadSync(fd, args.buffer, args.offset, args.length, args.position))
  },
  write(fd, value, offset, length, position, callback) {
    if (typeof position === 'function') { callback = position; position = null }
    if (typeof value === 'string') {
      const pos = typeof offset === 'number' || offset === null || offset === undefined ? offset : null
      const encoding = typeof length === 'string' ? {encoding:length} : undefined
      return mobileFSCallback(callback, () => mobileFSHandleWriteSync(fd, value, 0, undefined, pos, encoding))
    }
    const args = mobileFSWriteArgs(value, offset, length, position)
    return mobileFSCallbackIO(callback, () => mobileFSHandleWriteSync(fd, args.value, args.offset, args.length, args.position, args.opts))
  },
  readv(fd, buffers, position, callback) {
    if (typeof position === 'function') { callback = position; position = null }
    return mobileFSCallbackVector(callback, () => mobileFS.readvSync(fd, buffers, position))
  },
  writev(fd, buffers, position, callback) {
    if (typeof position === 'function') { callback = position; position = null }
    return mobileFSCallbackVector(callback, () => mobileFS.writevSync(fd, buffers, position))
  },
  createReadStream(value, opts) { return mobileFSCreateReadStream(value, opts) },
  createWriteStream(value, opts) { return mobileFSCreateWriteStream(value, opts) },
  get promises() { return mobileFSPromises }
})
const mobileFSPromises = Object.freeze({
  constants: mobileFSConstants,
  utimes:async (value,atime,mtime)=>mobileFS.utimesSync(value,atime,mtime),
  access:async (...args)=>mobileFS.accessSync(...args),
  readFile:async (...args)=>mobileFS.readFileSync(...args),
  writeFile:async (...args)=>mobileFS.writeFileSync(...args),
  appendFile:async (...args)=>mobileFS.appendFileSync(...args),
  stat:async (...args)=>mobileFS.statSync(...args),
  lstat:async (...args)=>mobileFS.lstatSync(...args),
  realpath:async (...args)=>mobileFS.realpathSync(...args),
  chmod:async (...args)=>mobileFS.chmodSync(...args),
  mkdtemp:async (...args)=>mobileFS.mkdtempSync(...args),
  mkdir:async (...args)=>mobileFS.mkdirSync(...args),
  readdir:async (...args)=>mobileFS.readdirSync(...args),
  unlink:async (...args)=>mobileFS.unlinkSync(...args),
  rm:async (...args)=>mobileFS.rmSync(...args),
  rmdir:async (...args)=>mobileFS.rmdirSync(...args),
  rename:async (...args)=>mobileFS.renameSync(...args),
  copyFile:async (...args)=>mobileFS.copyFileSync(...args),
  cp:async (...args)=>mobileFSCpSync(...args),
  open:async(value, flags = 'r', mode = 0) => new FileHandle(mobileFSOpenSync(value, flags, mode)),
})
const mobileProcessReceived = value => {
  if (value === null) return 'null'
  if (value === undefined) return 'undefined'
  const kind = typeof value
  if (kind === 'string') return `type string (${JSON.stringify(value)})`
  if (kind === 'number' || kind === 'boolean' || kind === 'bigint') return `type ${kind} (${String(value)}${kind === 'bigint' ? 'n' : ''})`
  if (kind === 'symbol') return 'type symbol'
  return `type ${kind}`
}
const mobileProcessArgumentError = (name, expected, value) => Object.assign(new TypeError(`The "${name}" argument must be of type ${expected}. Received ${mobileProcessReceived(value)}`), {code:'ERR_INVALID_ARG_TYPE'})
const mobileProcessNextTick = (callback, ...args) => {
  if (typeof callback !== 'function') throw mobileProcessArgumentError('callback', 'function', callback)
  mobileIO('nextTick', () => callback(...args))
}
let mobileProcessExitCode
const mobileProcessExitCodeValue = value => {
  if (value === undefined || value === null) return undefined
  let code = value
  if (typeof value === 'string') {
    if (!value.trim()) throw mobileProcessArgumentError('code', 'number', value)
    code = Number(value)
    if (Number.isNaN(code)) throw mobileProcessArgumentError('code', 'number', value)
  }
  if (typeof code !== 'number') throw mobileProcessArgumentError('code', 'number', value)
  if (!Number.isInteger(code)) throw Object.assign(new RangeError(`The value of "code" is out of range. It must be an integer. Received ${String(code)}`), {code:'ERR_OUT_OF_RANGE'})
  return code
}
const process = Object.freeze({platform:'ios',arch:mobileHostInfo.arch,cwd:()=>workerArgs?'/package':'/data',env:Object.freeze({}),execPath:mobileHostInfo.execPath,argv:workerArgs?JSON.parse(workerArgs):[mobileHostInfo.execPath],nextTick:mobileProcessNextTick,
  get exitCode() { return mobileProcessExitCode },
  set exitCode(value) {
    const code = mobileProcessExitCodeValue(value)
    if (workerArgs) mobileIO('workerWrite', 'exitCode', String((code ?? 0) & 255))
    mobileProcessExitCode = code
  },
  ...(workerArgs ? {
    stdout:workerStream('stdout'), stderr:workerStream('stderr'),
    exit(value) {
      const code = arguments.length ? mobileProcessExitCodeValue(value) : mobileProcessExitCode
      mobileIO('workerWrite', 'exit', String((code ?? 0) & 255))
      throw new Error('Worker exit did not interrupt')
    }
  } : {})
})
const mobileZlib = (() => {
  const limit = 2 << 20
  const constants = Object.freeze({
    Z_NO_COMPRESSION: 0, Z_BEST_SPEED: 1, Z_BEST_COMPRESSION: 9, Z_DEFAULT_COMPRESSION: -1,
    Z_DATA_ERROR: -3, Z_FINISH: 4, BROTLI_PARAM_QUALITY: 1
  })
  const tooLarge = () => Object.assign(new RangeError('zlib buffer limit exceeded'), {code:'ERR_BUFFER_TOO_LARGE'})
  const encode = (input, remaining = limit) => {
    let bytes
    if (typeof input === 'string') {
      if (input.length > remaining) throw tooLarge()
      bytes = Buffer.from(input)
    } else if (input instanceof ArrayBuffer) bytes = new Uint8Array(input)
    else if (ArrayBuffer.isView(input)) bytes = new Uint8Array(input.buffer, input.byteOffset, input.byteLength)
    else throw new TypeError('Expected a string, ArrayBuffer or ArrayBuffer view')
    if (bytes.length > remaining) throw tooLarge()
    if (typeof bytes.toHex === 'function') return bytes.toHex()
    const parts = []
    for (let i = 0; i < bytes.length; i += 8192) parts.push(mobileHex(bytes.subarray(i, i + 8192)))
    return parts.join('')
  }
  const run = (op, hex, options = {}) => {
    if (!options || typeof options !== 'object') throw new TypeError('Invalid zlib options')
    const brotli = op === 'brotliCompress'
    const level = brotli ? options.params?.[constants.BROTLI_PARAM_QUALITY] : options.level
    const max = options.maxOutputLength === undefined ? limit : options.maxOutputLength
    if (!Number.isSafeInteger(max) || max < 1) throw new RangeError('Invalid maxOutputLength')
    if (level !== undefined && (!Number.isInteger(level) || level < (brotli ? 0 : -1) || level > (brotli ? 11 : 9))) throw new RangeError('Invalid compression level')
    if (options.dictionary != null || options.info || (options.finishFlush !== undefined && options.finishFlush !== constants.Z_FINISH)) throw new Error('Unsupported zlib option')
    const raw = mobileIO('zlib', op, hex, String(level ?? -1), String(Math.min(max, limit)))
    if (raw === '!ERR_BUFFER_TOO_LARGE') throw tooLarge()
    if (raw.startsWith('!')) throw Object.assign(new Error('Invalid compressed data'), {code:raw.slice(1)})
    const result = Buffer.alloc(raw.length / 2)
    if (typeof result.setFromHex === 'function') result.setFromHex(raw)
    else for (let i = 0; i < raw.length; i += 16384) result.set(Buffer.from(raw.slice(i, i + 16384), 'hex'), i / 2)
    return result
  }
  const api = {constants, ...constants}
  for (const op of ['gzip','gunzip','deflate','inflate','deflateRaw','inflateRaw','unzip','brotliCompress','brotliDecompress']) {
    api[op + 'Sync'] = (input, options) => run(op, encode(input), options)
    api[op] = (input, options, callback) => {
      if (typeof options === 'function') { callback = options; options = undefined }
      if (typeof callback !== 'function') throw new TypeError('Expected a callback')
      Promise.resolve().then(() => api[op + 'Sync'](input, options)).then(value => callback(null, value), callback)
    }
  }
  const create = (op, options) => {
    const parts = [], listeners = Object.create(null)
    let remaining = limit, ended = false, output, failure, finish
    const ready = new Promise(resolve => { finish = resolve })
    const emit = (event, value) => {
      for (const fn of (listeners[event] || []).slice()) fn(value)
    }
    const stream = {
      on(event, fn) {
        if (!listeners[event]) listeners[event] = []
        listeners[event].push(fn)
        return stream
      },
      once(event, fn) {
        const one = value => { stream.removeListener(event, one); fn(value) }
        return stream.on(event, one)
      },
      removeListener(event, fn) {
        if (listeners[event]) listeners[event] = listeners[event].filter(item => item !== fn)
        return stream
      },
      write(chunk) {
        if (ended) throw new Error('write after end')
        try {
          const part = encode(chunk, remaining)
          if (part.length) parts.push(part)
          remaining -= part.length / 2
          return true
        } catch (error) {
          stream.destroy(error)
          return false
        }
      },
      end(chunk) {
        if (ended || (chunk != null && !stream.write(chunk))) return stream
        try { output = run(op, parts.join(''), options) }
        catch (error) { return stream.destroy(error) }
        parts.length = 0
        ended = true
        finish()
        if (output.length) emit('data', output)
        emit('finish')
        emit('end')
        return stream
      },
      destroy(error) {
        if (ended) return stream
        ended = true
        failure = error
        parts.length = 0
        finish()
        if (error) emit('error', error)
        emit('close')
        return stream
      },
      [Symbol.asyncIterator]() {
        let offset = 0
        return {async next() {
          await ready
          if (failure) throw failure
          if (!output || offset >= output.length) return {done:true}
          const start = offset
          offset = Math.min(start + 16384, output.length)
          return {done:false, value:output.subarray(start, offset)}
        }}
      }
    }
    return stream
  }
  for (const [op, name] of Object.entries({gzip:'Gzip',gunzip:'Gunzip',deflate:'Deflate',inflate:'Inflate',deflateRaw:'DeflateRaw',inflateRaw:'InflateRaw',unzip:'Unzip',brotliCompress:'BrotliCompress',brotliDecompress:'BrotliDecompress'})) {
    api['create' + name] = options => create(op, options)
  }
  return Object.freeze(api)
})()

class MobileStringDecoder {
  constructor(encoding = 'utf8') {
    if (!Buffer.isEncoding(encoding)) throw new TypeError('Unsupported encoding')
    this.encoding = mobileNormEnc(encoding)
    if (this.encoding === 'utf8') this.decoder = new TextDecoder('utf-8', {ignoreBOM:true})
    this.pending = null
  }
  write(value) {
    if (typeof value === 'string') return value
    if (!ArrayBuffer.isView(value)) throw new TypeError('Expected bytes')
    if (this.decoder) return this.decoder.decode(value, {stream:true})
    const view = new MobileBuffer(value.buffer, value.byteOffset, value.byteLength)
    const data = this.pending ? Buffer.concat([this.pending, view]) : view
    let cut = data.length
    if (this.encoding === 'utf16le') {
      const pendingSize = this.pending?.length || 0
      const needed = pendingSize > 1 ? 4 : pendingSize ? 2 : 0
      if (cut < needed) cut = 0
      else if (cut % 2) cut--
      else if (cut > needed && (data[cut - 1] & 0xfc) === 0xd8) cut -= 2
    } else if (this.encoding === 'base64' || this.encoding === 'base64url') cut -= cut % 3
    this.pending = cut < data.length ? Buffer.from(data.subarray(cut)) : null
    return data.toString(this.encoding, 0, cut)
  }
  end(value) {
    const text = value === undefined ? '' : this.write(value)
    if (this.decoder) return text + this.decoder.decode()
    const rest = this.pending
    this.pending = null
    return rest ? text + rest.toString(this.encoding) : text
  }
}

const [mobileTimers, resetMobileTimers] = (() => {
  const pending = new Map(), listeners = new Set()
  const {setTimeout, clearTimeout, setInterval, setImmediate, clearImmediate} = globalThis
  const schedule = (start, stop) => (...args) => {
    const handle = start(...args)
    pending.set(handle, stop)
    return handle
  }
  const cancel = stop => handle => {
    stop(handle)
    if (pending.get(handle) === stop) pending.delete(handle)
  }
  const clear = cancel(clearTimeout)
  const timers = {
    setTimeout:schedule(setTimeout, clearTimeout), clearTimeout:clear,
    setInterval:schedule(setInterval, clearTimeout), clearInterval:clear,
    setImmediate:schedule(setImmediate, clearImmediate), clearImmediate:cancel(clearImmediate)
  }
  Object.assign(globalThis, timers)
  function wait(ms = 1, value, {signal} = {}, immediate = false) {
    return new Promise((resolve, reject) => {
      let handle, active = true
      const detach = () => {
        active = false
        if (listeners.delete(detach)) signal.removeEventListener('abort', abort)
      }
      const abort = () => {
        if (!active) return
        if (handle != null) (immediate ? timers.clearImmediate : clear)(handle)
        detach()
        reject(Object.assign(new Error('The operation was aborted'), {name:'AbortError', code:'ABORT_ERR', cause:signal.reason}))
      }
      const finish = () => {
        pending.delete(handle)
        detach()
        resolve(value)
      }
      try {
        if (signal) {
          if (signal.aborted) return abort()
          if (typeof signal.addEventListener !== 'function' || typeof signal.removeEventListener !== 'function') throw new TypeError('Invalid AbortSignal')
          listeners.add(detach)
          signal.addEventListener('abort', abort, {once:true})
          if (!active || signal.aborted) return abort()
        }
        handle = immediate ? timers.setImmediate(finish) : timers.setTimeout(finish, ms)
      } catch (error) {
        detach()
        reject(error)
      }
    })
  }
  const promises = Object.freeze({
    setTimeout:(ms,value,opts) => wait(ms,value,opts),
    setImmediate:(value,opts) => wait(1,value,opts,true),
    scheduler:Object.freeze({wait:(ms,opts) => wait(ms,undefined,opts), yield:() => wait(1)})
  })
  const reset = () => {
    for (const detach of Array.from(listeners)) {
      try { detach() } catch {}
    }
    pending.forEach((stop, handle) => stop(handle))
    pending.clear()
  }
  return [Object.freeze({...timers, promises}), reset]
})()
const mobileTimersPromises = mobileTimers.promises
const mobileNodeStream = (() => {
  const MAX_BYTES = 1 << 20
  const MAX_OBJECTS = 1024
  const later = fn => Promise.resolve().then(fn)
  const streamError = (message, code) => Object.assign(new Error(message), {code})
  const abortError = reason => Object.assign(new Error('The operation was aborted'), {name:'AbortError', code:'ABORT_ERR', cause:reason})
  const highWaterMark = (value, objectMode, fallback) => {
    if (value === undefined) return fallback
    if (typeof value !== 'number' || Number.isNaN(value) || value < 0) throw Object.assign(new TypeError('highWaterMark must be a non-negative number'), {code:'ERR_INVALID_ARG_VALUE'})
    if (!Number.isFinite(value)) throw Object.assign(new RangeError('highWaterMark must be a finite number'), {code:'ERR_OUT_OF_RANGE'})
    return Math.min(Math.floor(value), objectMode ? MAX_OBJECTS : MAX_BYTES)
  }
  const sizeOf = (value, objectMode) => objectMode ? 1 : value.byteLength
  const normalize = (value, encoding, objectMode) => {
    if (objectMode) {
      if (value === null || value === undefined) throw Object.assign(new TypeError('The chunk must not be null or undefined'), {code:'ERR_STREAM_NULL_VALUES'})
      return value
    }
    if (typeof value === 'string') return Buffer.from(value, encoding || 'utf8')
    if (value instanceof DataView) throw Object.assign(new TypeError('The chunk must be a string, Buffer, Uint8Array, or ArrayBuffer'), {code:'ERR_INVALID_ARG_TYPE'})
    if (value instanceof ArrayBuffer || ArrayBuffer.isView(value)) return Buffer.from(value)
    throw Object.assign(new TypeError('The chunk must be a string, Buffer, Uint8Array, or ArrayBuffer'), {code:'ERR_INVALID_ARG_TYPE'})
  }
  const emitError = (stream, error) => stream.emit('error', error)
  const invokeHook = (stream, hook, error, callback) => {
    if (typeof hook !== 'function') return callback()
    let called = false
    const done = hookError => {
      if (called) return
      called = true
      callback(hookError)
    }
    try {
      const result = hook.call(stream, error, done)
      if (result && typeof result.then === 'function') result.then(() => done(), done)
    } catch (hookError) {
      done(hookError)
    }
  }
  const notifyWaiters = (stream, error) => {
    const waiters = stream._awaiters.splice(0)
    for (const waiter of waiters) error ? waiter.reject(error) : waiter.resolve()
  }
  const closeError = () => streamError('Premature close', 'ERR_STREAM_PREMATURE_CLOSE')
  const destroyError = () => streamError('Cannot call write after a stream was destroyed', 'ERR_STREAM_DESTROYED')
  function destroyNode(stream, error, callback) {
    if (stream._destroyed) {
      if (callback) later(() => callback(stream._error))
      return stream
    }
    stream._destroyed = true
    stream.destroyed = true
    stream._error = error || null
    if (stream._isReadable) {
      stream._ended = true
      stream.readable = false
      notifyWaiters(stream, error || (stream.readableEnded ? undefined : closeError()))
    }
    if (stream._isWritable) {
      stream._ending = true
      stream.writable = false
      const failure = error || destroyError()
      if (stream._currentItem && !stream._currentItem.called) {
        stream._currentItem.called = true
        stream._currentItem.callback(failure)
      }
      for (const item of stream._writeQueue.splice(0)) {
        stream._length -= item.size
        if (!item.called) {
          item.called = true
          item.callback(failure)
        }
      }
      for (const callback of (stream._endCallbacks || []).splice(0)) callback(failure)
      stream._length = Math.max(0, stream._length)
    }
    const hook = stream._destroyHook
    invokeHook(stream, hook, error || null, hookError => {
      if (hookError && !stream._error) stream._error = hookError
      later(() => {
        if (stream._closed) return
        stream._closed = true
        const failure = stream._error || hookError
        if (failure) emitError(stream, failure)
        stream.emit('close')
        if (callback) callback(failure)
      })
    })
    return stream
  }
  const requestRead = stream => {
    if (stream._destroyed || stream._ended || stream._reading) return
    stream._reading = true
    let result
    try {
      result = stream._read(stream.readableHighWaterMark)
    } catch (error) {
      stream._reading = false
      destroyNode(stream, error)
      return
    }
    if (result && typeof result.then === 'function') result.then(() => {
      if (stream._reading) stream._reading = false
    }, error => {
      stream._reading = false
      destroyNode(stream, error)
    })
  }
  const maybeEnd = stream => {
    if (!stream._ended || stream._queueSize || stream._endEmitted || stream._destroyed) return
    stream._endEmitted = true
    stream.readable = false
    later(() => {
      if (stream._destroyed) return
      stream.readableEnded = true
      stream.emit('end')
      notifyWaiters(stream)
      if (stream._autoDestroy && !stream._isWritable) destroyNode(stream)
    })
  }
  const drainReadable = stream => {
    if (!stream._flowing || stream._destroyed) return
    for (;;) {
      if (!stream._flowing || stream._destroyed) return
      const value = stream.read()
      if (value === null) return
      stream.emit('data', value)
    }
  }
  const readableRead = (stream, amount) => {
    if (!stream._queue.length) {
      requestRead(stream)
      maybeEnd(stream)
      return null
    }
    let value
    if (stream.readableObjectMode || amount === undefined || !Number.isFinite(Number(amount)) || Number(amount) <= 0) {
      value = stream._queue.shift()
      stream._queueSize -= sizeOf(value, stream.readableObjectMode)
    } else {
      const target = Math.max(1, Math.floor(Number(amount)))
      const first = stream._queue[0]
      if (first.byteLength <= target) {
        value = stream._queue.shift()
        stream._queueSize -= first.byteLength
      } else {
        value = first.subarray(0, target)
        stream._queue[0] = first.subarray(target)
        stream._queueSize -= target
      }
    }
    if (stream._readableDecoder) {
      let text = stream._readableDecoder.write(value)
      if (!stream._queue.length && stream._ended) text += stream._readableDecoder.end()
      if (!text) return readableRead(stream, amount)
      value = text
    }
    if (stream._queueSize < stream.readableHighWaterMark && !stream._ended) requestRead(stream)
    maybeEnd(stream)
    return value
  }
  const readWait = stream => new Promise((resolve, reject) => stream._awaiters.push({resolve, reject}))
  const pipe = (source, destination, options = {}) => {
    if (!destination || typeof destination.write !== 'function' || typeof destination.end !== 'function') throw new TypeError('The destination must be a writable stream')
    const record = {active:true, destination}
    const cleanup = () => {
      if (!record.active) return
      record.active = false
      source.removeListener('data', ondata)
      source.removeListener('end', onend)
      source.removeListener('error', onerror)
      destination.removeListener('drain', ondrain)
      destination.removeListener('close', cleanup)
      source._pipes.delete(record)
    }
    const ondata = value => {
      if (!record.active) return
      let accepted
      try { accepted = destination.write(value) } catch (error) {
        if (typeof destination.destroy === 'function') destination.destroy(error)
        return
      }
      if (!accepted) source.pause()
    }
    const ondrain = () => source.resume()
    const onend = () => {
      try {
        if (options.end !== false) destination.end()
      } catch (error) {
        if (typeof destination.destroy === 'function') destination.destroy(error)
      }
      cleanup()
    }
    const onerror = error => {
      if (options.destroy !== false && typeof destination.destroy === 'function') destination.destroy(error)
      cleanup()
    }
    record.cleanup = cleanup
    source._pipes.add(record)
    source.on('data', ondata)
    source.once('end', onend)
    source.on('error', onerror)
    destination.on('drain', ondrain)
    destination.once('close', cleanup)
    return destination
  }
  class Readable extends mobileEvents {
    constructor(options = {}) {
      super()
      if (!options || typeof options !== 'object' || Array.isArray(options)) throw new TypeError('Invalid readable options')
      this._isReadable = true
      this._isWritable = false
      this._destroyed = false
      this.destroyed = false
      this._error = null
      this._closed = false
      this._ended = false
      this._endEmitted = false
      this._reading = false
      this._queue = []
      this._queueSize = 0
      this._awaiters = []
      this._pipes = new Set()
      this._flowing = null
      this._autoDestroy = options.autoDestroy !== false
      this.readableObjectMode = !!options.readableObjectMode || !!options.objectMode
      this.readableHighWaterMark = highWaterMark(options.highWaterMark, this.readableObjectMode, this.readableObjectMode ? 16 : 16384)
      this.readable = true
      this.readableEnded = false
      this._readableDecoder = null
      this._read = typeof options.read === 'function' ? options.read : () => {}
      this._destroyHook = typeof options.destroy === 'function' ? options.destroy : null
      Object.defineProperty(this, 'readableLength', {enumerable:true, get:() => this._queueSize})
      Object.defineProperty(this, 'readableFlowing', {enumerable:true, get:() => this._flowing})
    }
    push(value, encoding) {
      if (value === null) {
        if (this._ended) return false
        this._ended = true
        this._reading = false
        notifyWaiters(this)
        maybeEnd(this)
        return false
      }
      if (this._ended) throw streamError('stream.push() after EOF', 'ERR_STREAM_PUSH_AFTER_EOF')
      const item = normalize(value, encoding, this.readableObjectMode)
      const size = sizeOf(item, this.readableObjectMode)
      this._reading = false
      if (!size) return true
      if (this._queueSize + size > (this.readableObjectMode ? MAX_OBJECTS : MAX_BYTES)) {
        const failure = streamError('Readable buffer limit exceeded', 'ERR_STREAM_BUFFER_LIMIT')
        destroyNode(this, failure)
        return false
      }
      this._queue.push(item)
      this._queueSize += size
      this._reading = false
      notifyWaiters(this)
      if (this._flowing) drainReadable(this)
      else if (this.listenerCount('readable')) this.emit('readable')
      return this._queueSize < this.readableHighWaterMark
    }
    read(size) { return readableRead(this, size) }
    pause() { this._flowing = false; return this }
    resume() { this._flowing = true; requestRead(this); drainReadable(this); return this }
    setEncoding(encoding) {
      if (this.readableObjectMode) throw new TypeError('Encoding is unavailable in object mode')
      this._readableDecoder = new MobileStringDecoder(encoding)
      return this
    }
    pipe(destination, options) { return pipe(this, destination, options) }
    unpipe(destination) {
      for (const record of Array.from(this._pipes)) {
        if (destination === undefined || record.destination === destination) record.cleanup?.()
      }
      return this
    }
    on(event, listener) {
      const result = super.on(event, listener)
      if (event === 'data') { this._flowing = true; requestRead(this); drainReadable(this) }
      else if (event === 'readable') requestRead(this)
      return result
    }
    once(event, listener) {
      const result = super.once(event, listener)
      if (event === 'data') { this._flowing = true; requestRead(this); drainReadable(this) }
      else if (event === 'readable') requestRead(this)
      return result
    }
    destroy(error, callback) { return destroyNode(this, error, callback) }
    [Symbol.asyncIterator]() {
      const stream = this
      return {
        async next() {
          for (;;) {
            const value = stream.read()
            if (value !== null) return {done:false, value}
            if (stream._error) throw stream._error
            if (stream.readableEnded || stream._destroyed) {
              if (stream._error) throw stream._error
              return {done:true}
            }
            await readWait(stream)
          }
        },
        async return() { stream.destroy(); return {done:true} },
        async throw(error) { stream.destroy(error); throw error }
      }
    }
    static from(iterable, options = {}) {
      if (iterable === null || iterable === undefined) throw Object.assign(new TypeError('The first argument must be iterable'), {code:'ERR_INVALID_ARG_TYPE'})
      const opts = {...(options || {})}
      if (!Object.prototype.hasOwnProperty.call(opts, 'objectMode')) opts.objectMode = true
      let source = iterable
      if (typeof iterable === 'string' || iterable instanceof ArrayBuffer || ArrayBuffer.isView(iterable)) source = [iterable]
      const asyncMethod = source?.[Symbol.asyncIterator]
      const syncMethod = source?.[Symbol.iterator]
      if (typeof asyncMethod !== 'function' && typeof syncMethod !== 'function') throw new TypeError('The first argument must be iterable')
      const iterator = typeof asyncMethod === 'function' ? asyncMethod.call(source) : syncMethod.call(source)
      if (!iterator || typeof iterator.next !== 'function') throw new TypeError('The iterator is invalid')
      const stream = new Readable(opts)
      let pulling = false
      let done = false
      const previousDestroy = stream._destroyHook
      stream._read = () => {
        if (pulling || done || stream._destroyed) return
        pulling = true
        Promise.resolve().then(() => iterator.next()).then(result => {
          pulling = false
          if (stream._destroyed) return
          try {
            if (!result || result.done) { done = true; stream.push(null); return }
            stream.push(result.value)
          } catch (error) {
            stream.destroy(error)
          }
        }, error => {
          pulling = false
          stream.destroy(error)
        })
      }
      stream._destroyHook = (error, callback) => {
        let closing
        try { closing = typeof iterator.return === 'function' ? iterator.return() : undefined } catch (closeError) { closing = Promise.reject(closeError) }
        Promise.resolve(closing).then(() => {
          if (previousDestroy) invokeHook(stream, previousDestroy, error, callback)
          else callback()
        }, callback)
      }
      return stream
    }
  }
  const initWritable = (stream, options) => {
    stream._isWritable = true
    stream._writeQueue = []
    stream._currentItem = null
    stream._length = 0
    stream._writing = false
    stream._writeCallbackPending = false
    stream._ending = false
    stream._finalCalled = false
    stream._finished = false
    stream._corked = 0
    stream.writableObjectMode = !!options.writableObjectMode || !!options.objectMode
    stream.writableHighWaterMark = highWaterMark(options.writableHighWaterMark ?? options.highWaterMark, stream.writableObjectMode, stream.writableObjectMode ? 16 : 16384)
    stream.writable = true
    stream.writableEnded = false
    stream.writableFinished = false
    stream.writableNeedDrain = false
    stream._writeHook = typeof options.write === 'function' ? options.write : (_chunk, _encoding, callback) => callback()
    stream._finalHook = typeof options.final === 'function' ? options.final : null
    stream._destroyHook = typeof options.destroy === 'function' ? options.destroy : stream._destroyHook || null
    Object.defineProperties(stream, {
      writableLength: {enumerable:true, get:() => stream._length},
      writableCorked: {enumerable:true, get:() => stream._corked}
    })
  }
  const finishWritable = stream => {
    if (stream._destroyed || stream._finished || !stream._ending || stream._writing || stream._writeCallbackPending || stream._writeQueue.length) return
    if (stream._finalCalled) return
    stream._finalCalled = true
    const complete = error => {
      if (error) { destroyNode(stream, error); return }
      stream._finished = true
      stream.writableFinished = true
      stream.writable = false
      stream.emit('finish')
      const callbacks = stream._endCallbacks.splice(0)
      for (const callback of callbacks) callback()
      if (stream._autoDestroy) {
        if (stream._isReadable && !stream.readableEnded) stream.once('end', () => destroyNode(stream))
        else destroyNode(stream)
      }
    }
    if (stream._finalHook) {
      let called = false
      const callback = error => {
        if (called) return
        called = true
        complete(error)
      }
      try {
        const result = stream._finalHook.call(stream, callback)
        if (result && typeof result.then === 'function') result.then(() => callback(), callback)
      } catch (error) { callback(error) }
    } else complete()
  }
  const processWritable = stream => {
    if (stream._destroyed || stream._writing || stream._corked || !stream._writeQueue.length) {
      finishWritable(stream)
      return
    }
    const item = stream._writeQueue.shift()
    stream._currentItem = item
    stream._writing = true
    const complete = error => {
      if (item.called) return
      item.called = true
      const lengthReleased = synchronous
      if (lengthReleased) stream._length = Math.max(0, stream._length - item.size)
      later(() => {
        if (stream._destroyed && !error) return
        stream._writing = false
        stream._currentItem = null
        if (!lengthReleased) stream._length = Math.max(0, stream._length - item.size)
        stream._writeCallbackPending = true
        try {
          if (!error && stream.writableNeedDrain && stream._length === 0) {
            stream.writableNeedDrain = false
            if (!stream._ending) stream.emit('drain')
          }
          item.callback(error)
        } finally { stream._writeCallbackPending = false }
        if (error) { destroyNode(stream, error); return }
        if (stream._writeQueue.length) processWritable(stream)
        else finishWritable(stream)
      })
    }
    let synchronous = true
    try {
      const result = stream._writeHook.call(stream, item.chunk, item.encoding, complete)
      if (result && typeof result.then === 'function') result.then(() => complete(), complete)
    } catch (error) { complete(error) }
    finally { synchronous = false }
  }
  const writeImpl = (stream, value, encoding, callback) => {
    if (typeof encoding === 'function') { callback = encoding; encoding = undefined }
    if (callback !== undefined && typeof callback !== 'function') throw new TypeError('Callback must be a function')
    callback ||= () => {}
    if (stream._destroyed || stream._ending) {
      const failure = stream._destroyed ? destroyError() : streamError('write after end', 'ERR_STREAM_WRITE_AFTER_END')
      later(() => { callback(failure); emitError(stream, failure) })
      return false
    }
    let chunk
    try { chunk = normalize(value, encoding || stream._defaultEncoding || 'utf8', stream.writableObjectMode) } catch (error) {
      throw error
    }
    const size = sizeOf(chunk, stream.writableObjectMode)
    if (stream._length + size > (stream.writableObjectMode ? MAX_OBJECTS : MAX_BYTES)) {
      const failure = streamError('Writable buffer limit exceeded', 'ERR_STREAM_BUFFER_LIMIT')
      later(() => { callback(failure); destroyNode(stream, failure) })
      return false
    }
    stream._writeQueue.push({chunk, encoding:encoding || stream._defaultEncoding || 'utf8', callback, size, called:false})
    stream._length += size
    const accepted = stream._length < stream.writableHighWaterMark || (size === 0 && stream._length === 0)
    if (!accepted) stream.writableNeedDrain = true
    processWritable(stream)
    return accepted
  }
  const endImpl = (stream, value, encoding, callback) => {
    if (typeof value === 'function') { callback = value; value = undefined; encoding = undefined }
    else if (typeof encoding === 'function') { callback = encoding; encoding = undefined }
    if (callback !== undefined && typeof callback !== 'function') throw new TypeError('Callback must be a function')
    if (stream.writableEnded) return stream
    if (value !== undefined && value !== null) writeImpl(stream, value, encoding)
    stream.writableEnded = true
    stream._ending = true
    if (callback) stream._endCallbacks.push(callback)
    processWritable(stream)
    return stream
  }
  class Writable extends mobileEvents {
    constructor(options = {}) {
      super()
      if (!options || typeof options !== 'object' || Array.isArray(options)) throw new TypeError('Invalid writable options')
      this._isReadable = false
      this._destroyed = false
      this.destroyed = false
      this._error = null
      this._closed = false
      this._autoDestroy = options.autoDestroy !== false
      this._endCallbacks = []
      initWritable(this, options)
    }
    write(value, encoding, callback) { return writeImpl(this, value, encoding, callback) }
    end(value, encoding, callback) { return endImpl(this, value, encoding, callback) }
    cork() { this._corked++; return this }
    uncork() { if (this._corked) this._corked--; if (!this._corked) processWritable(this); return this }
    setDefaultEncoding(encoding) { if (!Buffer.isEncoding(encoding)) throw new TypeError('Unknown encoding'); this._defaultEncoding = encoding; return this }
    destroy(error, callback) { return destroyNode(this, error, callback) }
  }
  class Duplex extends Readable {
    constructor(options = {}) {
      super(options)
      this._autoDestroy = options.autoDestroy !== false
      this._endCallbacks = []
      initWritable(this, options)
      this.allowHalfOpen = options.allowHalfOpen !== false
    }
    write(value, encoding, callback) { return writeImpl(this, value, encoding, callback) }
    end(value, encoding, callback) { return endImpl(this, value, encoding, callback) }
    cork() { this._corked++; return this }
    uncork() { if (this._corked) this._corked--; if (!this._corked) processWritable(this); return this }
    setDefaultEncoding(encoding) { if (!Buffer.isEncoding(encoding)) throw new TypeError('Unknown encoding'); this._defaultEncoding = encoding; return this }
    destroy(error, callback) { return destroyNode(this, error, callback) }
  }
  class Transform extends Duplex {
    constructor(options = {}) {
      super(options)
      this._transformHook = typeof options.transform === 'function' ? options.transform : (chunk, _encoding, callback) => callback(null, chunk)
      const flush = typeof options.flush === 'function' ? options.flush : null
      this._writeHook = (chunk, encoding, callback) => {
        let called = false
        const done = (error, value) => {
          if (called) return
          called = true
          try {
            if (!error && value !== undefined && value !== null) this.push(value)
            callback(error)
          } catch (pushError) { callback(pushError) }
        }
        try {
          const result = this._transformHook.call(this, chunk, encoding, done)
          if (result && typeof result.then === 'function') result.then(value => done(null, value), done)
        } catch (error) { done(error) }
      }
      this._finalHook = callback => {
        if (!flush) { this.push(null); callback(); return }
        let called = false
        const done = (error, value) => {
          if (called) return
          called = true
          try {
            if (!error && value !== undefined && value !== null) this.push(value)
            if (!error) this.push(null)
            callback(error)
          } catch (pushError) { callback(pushError) }
        }
        try {
          const result = flush.call(this, done)
          if (result && typeof result.then === 'function') result.then(value => done(null, value), done)
        } catch (error) { done(error) }
      }
    }
  }
  class PassThrough extends Transform {
    constructor(options = {}) {
      super({...options, transform:(_chunk, _encoding, callback) => callback(null, _chunk)})
    }
  }
  const isStream = value => !!value && (value._isReadable || value._isWritable) && typeof value.on === 'function'
  const addAbortSignal = (signal, stream) => {
    if (!signal || typeof signal.addEventListener !== 'function' || typeof signal.aborted !== 'boolean') throw new TypeError('signal must be an AbortSignal')
    if (!isStream(stream) || typeof stream.destroy !== 'function') throw new TypeError('stream must be a stream')
    const abort = () => stream.destroy(abortError(signal.reason))
    if (signal.aborted) abort()
    else {
      signal.addEventListener('abort', abort, {once:true})
      stream.once('close', () => signal.removeEventListener('abort', abort))
    }
    return stream
  }
  const finished = (stream, options, callback) => {
    if (typeof options === 'function') { callback = options; options = {} }
    options ||= {}
    if (!isStream(stream) || typeof callback !== 'function') throw new TypeError('Invalid stream or callback')
    const wantReadable = options.readable !== false && stream._isReadable
    const wantWritable = options.writable !== false && stream._isWritable
    let readableDone = !wantReadable
    let writableDone = !wantWritable
    let settled = false
    let removed = false
    const cleanup = () => {
      if (removed) return
      removed = true
      stream.removeListener('end', onend)
      stream.removeListener('finish', onfinish)
      stream.removeListener('close', onclose)
      stream.removeListener('error', onerror)
      options.signal?.removeEventListener?.('abort', onabort)
    }
    const complete = error => {
      if (settled) return
      settled = true
      if (options.cleanup === true) cleanup()
      callback(error)
    }
    const check = () => {
      if (readableDone && writableDone) complete()
    }
    const onend = () => { readableDone = true; check() }
    const onfinish = () => { writableDone = true; check() }
    const onerror = error => complete(error)
    const onclose = () => {
      if (!settled && !(readableDone && writableDone)) complete(closeError())
    }
    const onabort = () => complete(options.signal.reason || abortError())
    stream.on('end', onend)
    stream.on('finish', onfinish)
    stream.on('close', onclose)
    stream.on('error', onerror)
    if (options.signal) {
      if (options.signal.aborted) onabort()
      else options.signal.addEventListener('abort', onabort, {once:true})
    }
    if (stream.readableEnded) readableDone = true
    if (stream.writableFinished) writableDone = true
    if (stream._error) later(() => complete(stream._error))
    else later(check)
    return cleanup
  }
  const parsePipeline = args => {
    const list = Array.from(args)
    const callback = typeof list[list.length - 1] === 'function' ? list.pop() : null
    let options = {}
    const tail = list[list.length - 1]
    if (tail && typeof tail === 'object' && !isStream(tail) && (Object.prototype.hasOwnProperty.call(tail, 'signal') || Object.prototype.hasOwnProperty.call(tail, 'end') || Object.prototype.hasOwnProperty.call(tail, 'cleanup'))) options = list.pop()
    if (list.length < 2) throw Object.assign(new TypeError('pipeline requires at least two streams'), {code:'ERR_MISSING_ARGS'})
    return {list, options, callback}
  }
  const toReadable = value => isStream(value) && value._isReadable ? value : Readable.from(value)
  const runPipeline = (args, callback) => {
    const parsed = parsePipeline(args)
    const streams = parsed.list.map((value, index) => index === 0 ? toReadable(value) : value)
    if (streams.some(value => !isStream(value))) throw Object.assign(new TypeError('pipeline stages must be streams or iterables'), {code:'ERR_INVALID_ARG_TYPE'})
    const last = streams[streams.length - 1]
    if (!last._isWritable) throw Object.assign(new TypeError('The last pipeline stage must be writable'), {code:'ERR_INVALID_ARG_TYPE'})
    let settled = false
    const cleanups = []
    const abort = parsed.options.signal ? () => finish(abortError(parsed.options.signal.reason)) : null
    const cleanup = () => {
      while (cleanups.length) {
        try { cleanups.pop()() } catch {}
      }
      if (parsed.options.signal && abort) parsed.options.signal.removeEventListener?.('abort', abort)
    }
    const finish = error => {
      if (settled) return
      settled = true
      if (error) for (const stream of streams) if (typeof stream.destroy === 'function' && !stream.destroyed) {
        stream.once('error', () => {})
        stream.destroy(error)
      }
      cleanup()
      callback?.(error)
    }
    const fail = error => finish(error)
    for (const stream of streams) {
      const onerror = error => fail(error)
      stream.on('error', onerror)
      cleanups.push(() => stream.removeListener('error', onerror))
    }
    if (parsed.options.signal) {
      if (parsed.options.signal.aborted) abort()
      else parsed.options.signal.addEventListener('abort', abort, {once:true})
    }
    if (!settled) {
      try {
        for (let index = 0; index < streams.length - 1; index++) streams[index].pipe(streams[index + 1], {end:true})
      } catch (error) { fail(error) }
    }
    if (!settled) cleanups.push(finished(last, {readable:last._isReadable, writable:last._isWritable, cleanup:true}, finish))
    return last
  }
  const pipeline = (...args) => {
    const parsed = parsePipeline(args)
    return runPipeline(args, parsed.callback || (() => {}))
  }
  const pipelinePromise = (...args) => new Promise((resolve, reject) => {
    try {
      runPipeline(args, error => error ? reject(error) : resolve())
    } catch (error) { reject(error) }
  })
  const promises = Object.freeze({pipeline:pipelinePromise, finished:(stream, options) => new Promise((resolve, reject) => {
    try { finished(stream, options || {}, error => error ? reject(error) : resolve()) } catch (error) { reject(error) }
  })})
  return Object.freeze({Readable, Writable, Duplex, Transform, PassThrough, Stream:Duplex, finished, pipeline, addAbortSignal,
    destroy:(stream, error, callback) => {
      if (!isStream(stream) || typeof stream.destroy !== 'function') throw new TypeError('stream must be a stream')
      return stream.destroy(error, callback)
    },
    isDestroyed:stream => !!stream?.destroyed, isReadable:stream => !!stream?.readable && !stream?.destroyed, isWritable:stream => !!stream?.writable && !stream?.destroyed,
    promises})
})()
const mobileNodeStreamPromises = mobileNodeStream.promises
const [mobileNet, resetMobileSockets, mobileSocketID] = (() => {
  const isIPv4 = value => {
    if (typeof value !== 'string' || value.length > 15) return false
    const octets = value.split('.')
    return octets.length === 4 && octets.every(s => /^(0|[1-9][0-9]{0,2})$/.test(s) && Number(s) < 256)
  }
  const isIPv6 = value => {
    if (typeof value !== 'string' || value.length > 300 || !value.includes(':')) return false
    const zone = value.indexOf('%')
    if (zone >= 0) {
      if (!/^[0-9a-zA-Z.:-]+$/.test(value.slice(zone+1))) return false
      value = value.slice(0,zone)
    }
    if (value.length > 45) return false
    if (value.includes('.')) {
      const last = value.lastIndexOf(':')
      if (last < 0 || !isIPv4(value.slice(last+1))) return false
      value = value.slice(0,last) + ':0:0'
    }
    const sides = value.split('::')
    if (sides.length > 2) return false
    const groups = sides.flatMap(side => side ? side.split(':') : [])
    return (sides.length === 2 ? groups.length < 8 : groups.length === 8) && groups.every(s => /^[0-9a-fA-F]{1,4}$/.test(s))
  }
  const available = !workerArgs && mobileIO('socketAvailable')
  const servers = new Map(), pairs = new Set(), state = Symbol('socket')
  const later = fn => Promise.resolve().then(fn)
  const failure = code => Object.assign(new Error('iOS plugin loopback socket: ' + code), {code})
  function unsupported() { throw failure('ENOTSUP') }
  function io(op, ...args) {
    const value = mobileIO(op, ...args)
    if (value.startsWith('!')) throw failure(value.slice(1))
    return value
  }
  function options(value, keys) {
    if (!available || !value || typeof value !== 'object' || Array.isArray(value) ||
        Reflect.ownKeys(value).some(key => !keys.includes(key))) unsupported()
  }
  function address(args, listen) {
    const callback = typeof args[args.length - 1] === 'function' ? args.pop() : undefined
    let port, host
    if (args.length === 1) {
      options(args[0], ['port','host'])
      if (!Object.prototype.hasOwnProperty.call(args[0],'port') || !Object.prototype.hasOwnProperty.call(args[0],'host')) unsupported()
      port = args[0].port
      host = args[0].host
    } else if (args.length === 2) [port, host] = args
    else unsupported()
    if (!Number.isInteger(port) || port < (listen ? 0 : 1) || port > 65535 ||
        (host !== '127.0.0.1' && host !== 'localhost')) unsupported()
    return {host,port,callback}
  }
  function finishServer(server) {
    if (server.closing && !server.connections) {
      later(() => {
        if (!server.closing) return
        server.closing = false
        server.emit('close')
      })
    }
  }
  class Server extends mobileEvents {
    constructor(config = {}, handler) {
      super()
      if (typeof config === 'function' && handler === undefined) { handler = config; config = {} }
      options(config, [])
      this.port = this.connections = 0
      this.closing = false
      if (handler !== undefined) this.on('connection', handler)
    }
    get listening() { return servers.get(this.port) === this }
    address() { return this.listening ? {address:'127.0.0.1',family:'IPv4',port:this.port} : null }
    listen(...args) {
      if (this.listening || this.closing) throw failure('ERR_SERVER_ALREADY_LISTEN')
      const {host,port,callback} = address(args, true)
      this.port = Number(io('socketListen',host,String(port)))
      servers.set(this.port,this)
      later(() => {
        if (!this.listening) return
        this.emit('listening')
        if (callback) callback.call(this)
      })
      return this
    }
    close(callback) {
      if (!this.listening) throw failure('ERR_SERVER_NOT_RUNNING')
      if (callback !== undefined) this.once('close', callback)
      io('socketClose','127.0.0.1',String(this.port))
      servers.delete(this.port)
      this.closing = true
      finishServer(this)
      return this
    }
  }
  function release(pair, notify = true, origin, error) {
    if (!pairs.delete(pair)) return
    pair.server.connections--
    for (const socket of pair.ends) {
      socket[state] = null
      socket.connecting = false
      socket.destroyed = true
      socket.closing = notify
    }
    if (!notify) {
      pair.server.closing = false
      return
    }
    io('socketDestroy',pair.id)
    later(() => {
      for (const socket of pair.ends) {
        socket.closing = false
        if (socket === origin && error) socket.emit('error',error)
        socket.emit('close',!!error)
      }
      finishServer(pair.server)
    })
  }
  function reset() {
    for (const pair of pairs) release(pair, false)
    servers.clear()
  }
  function pump(socket) {
    const link = socket[state]
    if (!link || link.pending || !link.input.length) return
    link.pending = true
    later(() => {
      link.pending = false
      if (socket[state] !== link) return
      const bytes = link.input[0]
      if (bytes && !socket.listenerCount('data')) return
      link.input.shift()
      if (bytes) {
        socket.bytesRead += bytes.length
        const data = socket.decoder ? socket.decoder.write(bytes) : bytes
        if (data.length) socket.emit('data', data)
        pump(socket)
      } else {
        link.eof = true
        const tail = socket.decoder?.end()
        if (tail) socket.emit('data',tail)
        socket.emit('end')
        if (socket[state] !== link) return
        if (!link.ended) socket.end()
        if (link.other[state]?.eof) release(link.pair)
      }
    })
  }
  function writeLink(socket) {
    const link = socket[state]
    if (!link) throw failure('ENOTCONN')
    if (link.ended) throw failure('ERR_STREAM_WRITE_AFTER_END')
    return link
  }
  function transfer(socket, link, bytes) {
    const end = bytes === null
    let raw
    try {
      raw = io(end ? 'socketEnd' : 'socketWrite',link.pair.id,link.side,end ? '' : mobileHex(bytes))
    } catch (error) {
      if (error.code === 'ECONNRESET') release(link.pair)
      throw error
    }
    if (end) link.ended = true
    else socket.bytesWritten += bytes.length
    if (end || raw.length) {
      link.other[state].input.push(end ? null : Buffer.from(raw,'hex'))
      pump(link.other)
    }
  }
  class Socket extends mobileEvents {
    constructor(config = {}) {
      super()
      options(config, [])
      this[state] = null
      this.destroyed = this.connecting = this.closing = false
      this.bytesRead = this.bytesWritten = 0
    }
    get writable() { return !!this[state] && !this[state].ended }
    get readable() { return !!this[state] && !this[state].eof }
    connect(...args) {
      if (this[state] || this.closing) throw failure('EISCONN')
      const {host,port,callback} = address(args, false)
      const server = servers.get(port)
      if (!server) throw failure('ECONNREFUSED')
      const peer = new Socket()
      const pair = {id:io('socketConnect',host,String(port)),server,ends:[this,peer]}
      pairs.add(pair)
      server.connections++
      for (const [i,socket] of pair.ends.entries()) {
        socket[state] = {pair,side:String(i),other:pair.ends[1-i],input:[],ended:false,eof:false}
        socket.destroyed = false
        if (socket.decoder) socket.decoder = new MobileStringDecoder(socket.decoder.encoding)
        socket.bytesRead = socket.bytesWritten = 0
        socket.remoteAddress = socket.localAddress = '127.0.0.1'
        socket.remoteFamily = socket.localFamily = 'IPv4'
      }
      this.remotePort = peer.localPort = port
      this.connecting = true
      later(() => {
        if (!pairs.has(pair)) return
        this.connecting = false
        server.emit('connection',peer)
        if (!pairs.has(pair)) return
        this.emit('connect')
        if (callback && pairs.has(pair)) callback.call(this)
      })
      return this
    }
    on(key,fn) { super.on(key,fn); if (key === 'data') pump(this); return this }
    addListener(key,fn) { return this.on(key,fn) }
    once(key,fn) { super.once(key,fn); if (key === 'data') pump(this); return this }
    setEncoding(value) {
      if (value !== 'utf8' && value !== 'utf-8' && value !== 'hex') unsupported()
      this.decoder = new MobileStringDecoder(value)
      return this
    }
    write(data,encoding,callback) {
      const link = writeLink(this)
      if (typeof encoding === 'function') { callback = encoding; encoding = undefined }
      if (callback !== undefined && typeof callback !== 'function') unsupported()
      if (encoding !== undefined && encoding !== 'utf8' && encoding !== 'utf-8') unsupported()
      if (typeof data !== 'string' && !(data instanceof Uint8Array)) unsupported()
      if (data.length > 16384) throw failure('ENOBUFS')
      const bytes = typeof data === 'string' ? Buffer.from(data) : data
      if (bytes.length > 16384) throw failure('ENOBUFS')
      transfer(this,link,bytes)
      if (callback) later(() => callback())
      return true
    }
    end(data,encoding,callback) {
      const link = writeLink(this)
      if (typeof data === 'function') { callback = data; data = undefined }
      if (typeof encoding === 'function') { callback = encoding; encoding = undefined }
      if (callback !== undefined && typeof callback !== 'function') unsupported()
      if (data !== undefined && data !== null) this.write(data,encoding)
      transfer(this,link,null)
      later(() => { this.emit('finish'); if (callback) callback.call(this) })
      return this
    }
    destroy(error) {
      if (this[state]) release(this[state].pair,true,this,error)
      else if (!this.destroyed) {
        this.destroyed = this.closing = true
        later(() => {
          this.closing = false
          if (error) this.emit('error',error)
          this.emit('close',!!error)
        })
      }
      return this
    }
  }
  function connect(...args) { return new Socket().connect(...args) }
  return [Object.freeze({
    isIP: value => isIPv4(value) ? 4 : isIPv6(value) ? 6 : 0, isIPv4, isIPv6,
    connect, createConnection:connect, createServer:(...args) => new Server(...args), Socket, Server
  }),reset,socket => socket[state]?.pair.id]
})()

const mobileQuerystring = (() => {
  function unescape(value) {
    const text = String(value)
    try { return decodeURIComponent(text) } catch {}
    const byte = i => {
      if (text[i] !== '%') return -1
      const hex = text.slice(i + 1, i + 3)
      return /^[\da-f]{2}$/i.test(hex) ? parseInt(hex, 16) : -1
    }
    const parts = []
    let start = 0, i = 0
    while (i < text.length) {
      const first = byte(i)
      if (first < 0) { i++; continue }
      if (i > start) parts.push(text.slice(start, i))
      i += 3
      let remaining = first < 0x80 ? 0 : first < 0xc2 || first > 0xf4 ? -1 : first < 0xe0 ? 1 : first < 0xf0 ? 2 : 3
      let point = first & (0x7f >> (remaining > 0 ? remaining + 1 : 0))
      let min = first === 0xe0 ? 0xa0 : first === 0xf0 ? 0x90 : 0x80
      let max = first === 0xed ? 0x9f : first === 0xf4 ? 0x8f : 0xbf
      while (remaining > 0) {
        const next = byte(i)
        if (next < min || next > max) break
        point = (point << 6) | (next & 63)
        min = 0x80
        max = 0xbf
        remaining--
        i += 3
      }
      parts.push(remaining === 0 ? String.fromCodePoint(point) : '\ufffd')
      start = i
    }
    return parts.join('') + text.slice(start)
  }
  function parse(text, sep, eq, options) {
    const out = Object.create(null)
    if (typeof text !== 'string' || !text) return out
    sep = String(sep || '&') || '&'
    eq = String(eq || '=') || '='
    const limit = typeof options?.maxKeys === 'number' ? options.maxKeys : 1000
    const decode = typeof options?.decodeURIComponent === 'function' ? options.decodeURIComponent : unescape
    function read(value) {
      value = value.replace(/\+/g, decode === unescape ? ' ' : '%20')
      try { return decode(value) } catch { return unescape(value) }
    }
    let start = 0, count = 0
    while (start < text.length && (!(limit > 0) || count < limit)) {
      const end = text.indexOf(sep, start)
      const pair = end < 0 ? text.slice(start) : text.slice(start, end)
      if (pair) {
        const split = pair.indexOf(eq)
        const key = read(split < 0 ? pair : pair.slice(0, split))
        const value = read(split < 0 ? '' : pair.slice(split + eq.length))
        if (out[key] === undefined) out[key] = value
        else if (Array.isArray(out[key])) out[key].push(value)
        else out[key] = [out[key], value]
      }
      count++
      if (end < 0) break
      start = end + sep.length
    }
    return out
  }
  function stringify(obj, sep, eq, options) {
    if (!obj || typeof obj !== 'object') return ''
    const encode = typeof options?.encodeURIComponent === 'function' ? options.encodeURIComponent : encodeURIComponent
    const pairs = []
    for (const key of Object.keys(obj)) {
      const value = obj[key], prefix = encode(key) + (eq || '=')
      for (const item of Array.isArray(value) ? value : [value]) {
        const scalar = typeof item === 'string' || typeof item === 'boolean' || typeof item === 'bigint' || Number.isFinite(item)
        pairs.push(prefix + encode(scalar ? String(item) : ''))
      }
    }
    return pairs.join(sep || '&')
  }
  return Object.freeze({parse, decode:parse, stringify, encode:stringify, escape:encodeURIComponent, unescape})
})()

function mobileDeepStrictEqual(actual, expected) {
  const left = new Map(), right = new Map()
  const keys = obj => Object.keys(obj).concat(Object.getOwnPropertySymbols(obj).filter(key => Object.prototype.propertyIsEnumerable.call(obj, key)))
  function collection(a, b) {
    if (a.size !== b.size) return false
    const map = a instanceof Map, used = new Set()
    for (const key of a.keys()) {
      if (!key || typeof key !== 'object') {
        if (!b.has(key) || (map && !same(a.get(key), b.get(key)))) return false
        continue
      }
      let found = false
      for (const other of b.keys()) {
        if (used.has(other) || !same(key, other) || (map && !same(a.get(key), b.get(other)))) continue
        used.add(other)
        found = true
        break
      }
      if (!found) return false
    }
    return true
  }
  function same(a, b) {
    if (Object.is(a, b)) return true
    if (!a || !b || typeof a !== 'object' || typeof b !== 'object' || Object.getPrototypeOf(a) !== Object.getPrototypeOf(b)) return false
    if (left.has(a) || right.has(b)) return left.get(a) === b && right.get(b) === a
    if (left.size >= 128) throw new RangeError('Comparison nesting limit exceeded')
    const tag = Object.prototype.toString.call(a)
    if (tag !== Object.prototype.toString.call(b)) return false
    left.set(a, b)
    right.set(b, a)
    try {
      if (Array.isArray(a)) {
        if (a.length !== b.length) return false
      } else if (a instanceof Map || a instanceof Set) {
        if (!collection(a, b)) return false
      } else if (a instanceof RegExp) {
        if (a.source !== b.source || a.flags !== b.flags || a.lastIndex !== b.lastIndex) return false
      } else if (a instanceof Date) {
        if (!Object.is(a.getTime(), b.getTime())) return false
      } else if (a instanceof Error) {
        if (a.name !== b.name || a.message !== b.message || !same(a.cause, b.cause)) return false
      } else if (ArrayBuffer.isView(a) || a instanceof ArrayBuffer) {
        if (a.byteLength !== b.byteLength) return false
        const bytes = value => ArrayBuffer.isView(value) ? new Uint8Array(value.buffer, value.byteOffset, value.byteLength) : new Uint8Array(value)
        const x = bytes(a), y = bytes(b)
        for (let i = 0; i < x.length; i++) if (x[i] !== y[i]) return false
      } else if (a instanceof Number || a instanceof String || a instanceof Boolean) {
        if (!Object.is(a.valueOf(), b.valueOf())) return false
      } else if (tag !== '[object Object]') return false
      const own = keys(a)
      return own.length === keys(b).length && own.every(key => Object.prototype.propertyIsEnumerable.call(b, key) && same(a[key], b[key]))
    } finally {
      left.delete(a)
      right.delete(b)
    }
  }
  return same(actual, expected)
}

const mobileUtil = (() => {
  function promisify(fn) {
    if (typeof fn !== 'function') throw new TypeError('Expected a callback function')
    const custom = fn[promisify.custom]
    if (custom !== undefined) {
      if (typeof custom !== 'function') throw new TypeError('Invalid custom promisifier')
      return custom
    }
    function wrapped(...args) {
      return new Promise((resolve, reject) => {
        fn.call(this, ...args, (err, value) => err ? reject(err) : resolve(value))
      })
    }
    Object.defineProperty(wrapped, promisify.custom, {value:wrapped})
    return wrapped
  }
  promisify.custom = Symbol.for('nodejs.util.promisify.custom')
  function inherits(child, parent) {
    if (typeof child !== 'function' || typeof parent !== 'function' || !parent.prototype || !child.prototype) throw new TypeError('Expected constructors')
    Object.defineProperty(child, 'super_', {value:parent, configurable:true, writable:true})
    Object.setPrototypeOf(child.prototype, parent.prototype)
  }
  const types = Object.freeze({
    isArrayBuffer: value => value instanceof ArrayBuffer,
    isAnyArrayBuffer: value => value instanceof ArrayBuffer || (typeof SharedArrayBuffer !== 'undefined' && value instanceof SharedArrayBuffer),
    isArrayBufferView: value => ArrayBuffer.isView(value),
    isDataView: value => value instanceof DataView,
    isTypedArray: value => ArrayBuffer.isView(value) && !(value instanceof DataView),
    isUint8Array: value => value instanceof Uint8Array,
    isNativeError: value => value instanceof Error,
    isPromise: value => value instanceof Promise,
    isDate: value => value instanceof Date,
    isRegExp: value => value instanceof RegExp,
    isMap: value => value instanceof Map,
    isSet: value => value instanceof Set
  })
  function inspect(value, options = {}) {
    const seen = new Set()
    let remaining = 100
    function render(item, depth) {
      if (typeof item === 'string') return "'" + item.slice(0,1024).replace(/['\\\n\r\t]/g, c => c === "'" ? "\\'" : JSON.stringify(c).slice(1,-1)) + (item.length > 1024 ? "…'" : "'")
      if (typeof item === 'function') return '[Function' + (item.name ? ': '+item.name : '') + ']'
      if (item === null || typeof item !== 'object' || item instanceof RegExp || item instanceof Date || item instanceof Error) return String(item)
      if (seen.has(item)) return '[Circular]'
      const array = Array.isArray(item)
      if (depth < 0) return array ? '[Array]' : '[Object]'
      seen.add(item)
      const parts = []
      for (const key in item) {
        if (!Object.prototype.hasOwnProperty.call(item, key)) continue
        if (--remaining < 0) { parts.push('…'); break }
        const field = Object.getOwnPropertyDescriptor(item, key)
        parts.push((array ? '' : key.slice(0,128)+': ') + (field.get || field.set ? '[Accessor]' : render(field.value, depth-1)))
      }
      seen.delete(item)
      return (array ? '[' : '{') + (parts.length ? ' '+parts.join(', ')+' ' : '') + (array ? ']' : '}')
    }
    return render(value, Number.isInteger(options?.depth) ? Math.min(options.depth, 5) : 2)
  }
  inspect.custom = Symbol.for('nodejs.util.inspect.custom')
  function format(...args) {
    const text = value => typeof value === 'string' ? value : inspect(value)
    if (args.length < 2 || typeof args[0] !== 'string') return args.map(text).join(' ')
    let i = 1
    const first = args[0].replace(/%[%sdifjoO]/g, token => {
      if (token === '%%') return '%'
      if (i >= args.length) return token
      const value = args[i++]
      if (token === '%s') return String(value)
      if (token === '%d') return String(Number(value))
      if (token === '%i') return String(parseInt(value))
      if (token === '%f') return String(parseFloat(value))
      if (token === '%j') return JSON.stringify(value)
      return inspect(value)
    })
    return [first, ...args.slice(i).map(text)].join(' ')
  }
  const stripVTControlCharacters = value => {
    if (typeof value !== 'string') throw Object.assign(new TypeError('Expected a string'),{code:'ERR_INVALID_ARG_TYPE'})
    return value.replace(/(?:\x1b\]|\x9d)[^\x07\x1b]*(?:\x07|\x1b\\)|(?:\x1b\[|\x9b)[0-?]*[ -/]*[@-~]|\x1b[ -/]*[@-~]/g,'')
  }
  const parseArgs = (config={}) => {
    const invalid = (code, message) => { throw Object.assign(new TypeError(message),{code}) }
    const {args=process.argv.slice(2),options={},strict=true,allowPositionals=!strict,allowNegative=false,tokens:keep=false}=config
    if (!Array.isArray(args)||!args.every(x=>typeof x==='string')) invalid('ERR_INVALID_ARG_TYPE','Expected string arguments')
    const values=Object.create(null), positionals=[], tokens=[], short=new Map()
    const specs=new Map(Object.entries(options))
    for(const [name,spec] of specs){
      if(!['string','boolean'].includes(spec?.type)) invalid('ERR_INVALID_ARG_TYPE','Expected boolean or string option type')
      if(spec.short!==undefined){
        if(typeof spec.short!=='string'||spec.short.length!==1)invalid('ERR_INVALID_ARG_VALUE','Expected single short alias')
        if(!short.has(spec.short))short.set(spec.short,name)
      }
    }
    let stopped=false
    for(let i=0;i<args.length;i++){
      const raw=args[i], index=i
      if(!stopped&&raw==='--'){ stopped=true; if(keep)tokens.push({kind:'option-terminator',index}); continue }
      if(stopped||raw==='-'||raw[0]!=='-'){
        if(!allowPositionals)invalid('ERR_PARSE_ARGS_UNEXPECTED_POSITIONAL','Unexpected positional')
        positionals.push(raw)
        if(keep)tokens.push({kind:'positional',index,value:raw})
        continue
      }
      const long=raw.startsWith('--'), equal=long?raw.indexOf('='):-1
      for(let j=1;j<raw.length;j++){
        const rawName=long?(equal<0?raw:raw.slice(0,equal)):'-'+raw[j]
        let name=long?rawName.slice(2):short.get(raw[j])||raw[j]
        const negative=long&&allowNegative&&!specs.has(name)&&name.startsWith('no-')&&specs.get(name.slice(3))?.type==='boolean'
        if(negative)name=name.slice(3)
        const spec=specs.get(name)
        if(strict&&!spec)invalid('ERR_PARSE_ARGS_UNKNOWN_OPTION','Unknown option '+rawName)
        let value,inlineValue
        if(equal>=0){value=raw.slice(equal+1);inlineValue=true}
        else if(spec?.type==='string'){
          if(!long&&j+1<raw.length){value=raw.slice(j+1);inlineValue=true}
          else if(i+1<args.length){ value=args[++i];inlineValue=false }
          if(strict&&(value===undefined||(!inlineValue&&value.length>1&&value[0]==='-')))invalid('ERR_PARSE_ARGS_INVALID_OPTION_VALUE','Expected a string value')
        }
        if(strict&&spec?.type==='boolean'&&value!==undefined)invalid('ERR_PARSE_ARGS_INVALID_OPTION_VALUE','Unexpected argument value')
        if(keep)tokens.push({kind:'option',name,rawName,index,value,inlineValue})
        if(name!=='__proto__'){
          const result=value===undefined?!negative:value
          if(spec?.multiple)(values[name]??=[]).push(result)
          else values[name]=result
        }
        if(long||spec?.type==='string')break
      }
    }
    for(const [name,spec] of specs)if(name!=='__proto__'&&values[name]===undefined&&spec.default!==undefined)values[name]=Array.isArray(spec.default)?spec.default.slice():spec.default
    return keep?{values,positionals,tokens}:{values,positionals}
  }
  return Object.freeze({parseArgs, stripVTControlCharacters, promisify, inherits, types, format, inspect, isBuffer:Buffer.isBuffer, isDeepStrictEqual:mobileDeepStrictEqual,
    TextEncoder:globalThis.TextEncoder, TextDecoder:globalThis.TextDecoder})
})()

const mobileDiagnosticsChannel = (() => {
  const channelMap = new Map()
  const invalid = (name, value) => Object.assign(new TypeError(`The "${name}" argument must be a string or symbol`), {code:'ERR_INVALID_ARG_TYPE', received:value})
  const checkName = name => {
    if (typeof name !== 'string' && typeof name !== 'symbol') throw invalid('channel', name)
    return name
  }
  const checkSubscriber = subscriber => {
    if (typeof subscriber !== 'function') throw Object.assign(new TypeError('The "subscription" argument must be a function'), {code:'ERR_INVALID_ARG_TYPE'})
  }
  class Channel {
    constructor(name) {
      this.name = name
      this._subscribers = []
      this._stores = new Map()
    }
    get hasSubscribers() { return this._subscribers.length > 0 }
    subscribe(subscriber) {
      checkSubscriber(subscriber)
      this._subscribers.push(subscriber)
    }
    unsubscribe(subscriber) {
      checkSubscriber(subscriber)
      const index = this._subscribers.indexOf(subscriber)
      if (index < 0) return false
      this._subscribers.splice(index, 1)
      return true
    }
    bindStore(store, transform) {
      if (!store || typeof store.run !== 'function') throw Object.assign(new TypeError('The "store" argument must support run()'), {code:'ERR_INVALID_ARG_TYPE'})
      if (transform !== undefined && typeof transform !== 'function') throw Object.assign(new TypeError('The "transform" argument must be a function'), {code:'ERR_INVALID_ARG_TYPE'})
      this._stores.set(store, transform)
    }
    unbindStore(store) { return this._stores.delete(store) }
    runStores(context, fn, thisArg, ...args) {
      if (typeof fn !== 'function') throw Object.assign(new TypeError('The "fn" argument must be a function'), {code:'ERR_INVALID_ARG_TYPE'})
      let run = () => fn.apply(thisArg, args)
      for (const [store, transform] of this._stores) {
        const next = run
        run = () => store.run(transform ? transform(context) : context, next)
      }
      return run()
    }
    publish(message) {
      for (const subscriber of Array.from(this._subscribers)) this.runStores(message, subscriber, undefined, message)
    }
  }
  const channel = name => {
    const key = checkName(name)
    let item = channelMap.get(key)
    if (!item) { item = new Channel(key); channelMap.set(key, item) }
    return item
  }
  class TracingChannel {
    constructor(name) {
      const names = ['start', 'end', 'asyncStart', 'asyncEnd', 'error']
      if (typeof name === 'string') {
        for (const key of names) this[key] = channel(`tracing:${name}:${key}`)
      } else if (name && typeof name === 'object') {
        for (const key of names) {
          if (!(name[key] instanceof Channel)) throw Object.assign(new TypeError(`The "nameOrChannels.${key}" property must be a Channel`), {code:'ERR_INVALID_ARG_TYPE'})
          this[key] = name[key]
        }
      } else throw Object.assign(new TypeError('The "nameOrChannels" argument must be a string or object'), {code:'ERR_INVALID_ARG_TYPE'})
    }
    get hasSubscribers() { return this.start.hasSubscribers || this.end.hasSubscribers || this.asyncStart.hasSubscribers || this.asyncEnd.hasSubscribers || this.error.hasSubscribers }
    traceSync(fn, context = {}, thisArg, ...args) {
      if (typeof fn !== 'function') throw Object.assign(new TypeError('The "fn" argument must be a function'), {code:'ERR_INVALID_ARG_TYPE'})
      const data = context && typeof context === 'object' ? {...context} : {}
      this.start.publish(data)
      try {
        const result = fn.apply(thisArg, args)
        this.end.publish({...data, result})
        return result
      } catch (error) {
        this.error.publish({...data, error})
        this.end.publish({...data, error})
        throw error
      }
    }
    tracePromise(fn, context = {}, thisArg, ...args) {
      if (typeof fn !== 'function') throw Object.assign(new TypeError('The "fn" argument must be a function'), {code:'ERR_INVALID_ARG_TYPE'})
      const data = context && typeof context === 'object' ? {...context} : {}
      this.start.publish(data)
      let result
      try { result = fn.apply(thisArg, args) } catch (error) {
        this.error.publish({...data, error})
        this.end.publish({...data, error})
        throw error
      }
      this.asyncStart.publish(data)
      return Promise.resolve(result).then(value => {
        this.asyncEnd.publish({...data, result:value})
        this.end.publish({...data, result:value})
        return value
      }, error => {
        this.error.publish({...data, error})
        this.asyncEnd.publish({...data, error})
        this.end.publish({...data, error})
        throw error
      })
    }
    traceCallback(fn, context = {}, thisArg, ...args) {
      if (typeof fn !== 'function') throw Object.assign(new TypeError('The "fn" argument must be a function'), {code:'ERR_INVALID_ARG_TYPE'})
      const callback = args[args.length - 1]
      if (typeof callback !== 'function') throw Object.assign(new TypeError('The "callback" argument must be a function'), {code:'ERR_INVALID_ARG_TYPE'})
      const data = context && typeof context === 'object' ? {...context} : {}
      const wrapped = (...values) => {
        const error = values[0]
        if (error) this.error.publish({...data, error})
        else this.asyncEnd.publish({...data, result:values[1]})
        this.end.publish(error ? {...data, error} : {...data, result:values[1]})
        return callback.apply(thisArg, values)
      }
      this.start.publish(data)
      this.asyncStart.publish(data)
      try { return fn.apply(thisArg, [...args.slice(0, -1), wrapped]) } catch (error) {
        this.error.publish({...data, error})
        this.asyncEnd.publish({...data, error})
        this.end.publish({...data, error})
        throw error
      }
    }
  }
  const subscribe = (name, subscriber) => channel(name).subscribe(subscriber)
  const unsubscribe = (name, subscriber) => channel(name).unsubscribe(subscriber)
  const hasSubscribers = name => channel(name).hasSubscribers
  const tracingChannel = name => new TracingChannel(name)
  return Object.freeze({Channel, channel, hasSubscribers, subscribe, unsubscribe, tracingChannel})
})()

const mobilePerfHooks = (() => {
  const nativeClock = globalThis.performance
  const fallbackStart = Date.now()
  const rawNow = nativeClock && typeof nativeClock.now === 'function' ? () => nativeClock.now() : () => Date.now() - fallbackStart
  const timeOrigin = nativeClock && Number.isFinite(nativeClock.timeOrigin) ? nativeClock.timeOrigin : fallbackStart
  let lastNow = 0
  const now = () => {
    const value = Number(rawNow())
    if (Number.isFinite(value)) lastNow = Math.max(lastNow, value, 0)
    return lastNow
  }
  const token = Symbol('performance-entry')
  const entryData = new WeakMap()
  const entries = []
  const observers = new Set()
  const observerData = new WeakMap()
  const entryListData = new WeakMap()
  const invalid = (name, value) => Object.assign(new TypeError(`The "${name}" argument has an invalid type or value`), {code:'ERR_INVALID_ARG_TYPE', received:value})
  const timestamp = (value, name) => {
    const number = Number(value)
    if (!Number.isFinite(number) || number < 0) throw Object.assign(new RangeError(`The "${name}" timestamp must be a finite non-negative number`), {code:'ERR_PERFORMANCE_INVALID_TIMESTAMP'})
    return number
  }
  const ordered = list => list.slice().sort((a, b) => a.startTime - b.startTime)
  const scheduleObserver = (observer, state) => {
    if (state.scheduled) return
    state.scheduled = true
    Promise.resolve().then(() => {
      state.scheduled = false
      if (!state.types.size || !state.queue.length) return
      const records = ordered(state.queue)
      state.queue = []
      observer.callback(new PerformanceObserverEntryList(token, records), observer)
    })
  }
  class PerformanceEntry {
    constructor(key, name, type, startTime, duration, detail) {
      if (key !== token) throw Object.assign(new TypeError('Illegal constructor'), {code:'ERR_ILLEGAL_CONSTRUCTOR'})
      entryData.set(this, {name, type, startTime, duration, detail})
    }
    get name() { return entryData.get(this).name }
    get entryType() { return entryData.get(this).type }
    get startTime() { return entryData.get(this).startTime }
    get duration() { return entryData.get(this).duration }
    get detail() { return entryData.get(this).detail }
    toJSON() {
      const data = entryData.get(this)
      const result = {name:data.name, entryType:data.type, startTime:data.startTime, duration:data.duration}
      if (data.detail !== undefined) result.detail = data.detail
      return result
    }
  }
  class PerformanceMark extends PerformanceEntry {
    constructor(key, name, startTime, detail) { super(key, name, 'mark', startTime, 0, detail) }
  }
  class PerformanceMeasure extends PerformanceEntry {
    constructor(key, name, startTime, duration, detail) { super(key, name, 'measure', startTime, duration, detail) }
  }
  class PerformanceResourceTiming extends PerformanceEntry {
    constructor(key, name, startTime, duration, detail) { super(key, name, 'resource', startTime, duration, detail) }
  }
  const enqueue = entry => {
    entries.push(entry)
    for (const observer of observers) {
      const state = observerData.get(observer)
      if (!state.types.has(entry.entryType)) continue
      state.queue.push(entry)
      scheduleObserver(observer, state)
    }
    return entry
  }
  class PerformanceObserverEntryList {
    constructor(key, list) {
      if (key !== token) throw Object.assign(new TypeError('Illegal constructor'), {code:'ERR_ILLEGAL_CONSTRUCTOR'})
      entryListData.set(this, ordered(list))
    }
    getEntries() { return entryListData.get(this).slice() }
    getEntriesByName(name, type) { return entryListData.get(this).filter(item => item.name === name && (type === undefined || item.entryType === type)) }
    getEntriesByType(type) { return entryListData.get(this).filter(item => item.entryType === type) }
  }
  class PerformanceObserver {
    constructor(callback) {
      if (typeof callback !== 'function') throw invalid('callback', callback)
      this.callback = callback
      observerData.set(this, {types:new Set(), queue:[], scheduled:false})
    }
    observe(options = {}) {
      if (!options || typeof options !== 'object') throw invalid('options', options)
      if (options.type !== undefined && options.entryTypes !== undefined) throw Object.assign(new TypeError('Specify either type or entryTypes'), {code:'ERR_INVALID_ARG_VALUE'})
      let types
      if (options.type !== undefined) types = [options.type]
      else if (Array.isArray(options.entryTypes)) types = options.entryTypes
      else throw Object.assign(new TypeError('An entry type or entryTypes array is required'), {code:'ERR_PERFORMANCE_INVALID_OPTION'})
      if (!types.length || types.some(type => typeof type !== 'string')) throw Object.assign(new TypeError('Invalid performance entry types'), {code:'ERR_PERFORMANCE_INVALID_OPTION'})
      const supported = new Set(PerformanceObserver.supportedEntryTypes)
      const next = new Set(types.filter(type => supported.has(type)))
      const state = observerData.get(this)
      state.types = next
      observers.add(this)
      if (options.buffered) for (const entry of entries) if (next.has(entry.entryType)) state.queue.push(entry)
      if (state.queue.length) scheduleObserver(this, state)
    }
    disconnect() {
      const state = observerData.get(this)
      observers.delete(this)
      state.types.clear()
      state.queue = []
      state.scheduled = false
    }
    takeRecords() {
      const state = observerData.get(this)
      const result = ordered(state.queue)
      state.queue = []
      return result
    }
  }
  Object.defineProperty(PerformanceObserver, 'supportedEntryTypes', {value:Object.freeze(['mark', 'measure', 'function'])})
  const nodeTiming = Object.freeze({
    name:'node', entryType:'node', startTime:0,
    get duration() { return now() },
    nodeStart:0, v8Start:0, bootstrapComplete:0, environment:0, loopStart:0, loopExit:-1, idleTime:0,
    toJSON() { return {name:'node', entryType:'node', startTime:0, duration:now(), nodeStart:0, v8Start:0, bootstrapComplete:0, environment:0, loopStart:0, loopExit:-1, idleTime:0} }
  })
  const resolveMark = name => {
    let mark
    for (let i = entries.length - 1; i >= 0; i--) {
      if (entries[i].entryType === 'mark' && entries[i].name === name) { mark = entries[i]; break }
    }
    if (!mark) throw Object.assign(new SyntaxError(`The mark "${String(name)}" does not exist`), {code:12})
    return mark.startTime
  }
  class Performance {
    constructor(key) {
      if (key !== token) throw Object.assign(new TypeError('Illegal constructor'), {code:'ERR_ILLEGAL_CONSTRUCTOR'})
    }
    now() { return now() }
    get timeOrigin() { return timeOrigin }
    get nodeTiming() { return nodeTiming }
    clearMarks(name) { for (let i = entries.length - 1; i >= 0; i--) if (entries[i].entryType === 'mark' && (name === undefined || entries[i].name === name)) entries.splice(i, 1) }
    clearMeasures(name) { for (let i = entries.length - 1; i >= 0; i--) if (entries[i].entryType === 'measure' && (name === undefined || entries[i].name === name)) entries.splice(i, 1) }
    clearResourceTimings() { for (let i = entries.length - 1; i >= 0; i--) if (entries[i].entryType === 'resource') entries.splice(i, 1) }
    getEntries() { return ordered(entries) }
    getEntriesByName(name, type) { return ordered(entries).filter(item => item.name === name && (type === undefined || item.entryType === type)) }
    getEntriesByType(type) { return ordered(entries).filter(item => item.entryType === type) }
    mark(name, options = {}) {
      name = String(name)
      if (options === null || typeof options !== 'object') throw invalid('options', options)
      const start = options.startTime === undefined ? now() : timestamp(options.startTime, 'startTime')
      return enqueue(new PerformanceMark(token, name, start, options.detail))
    }
    measure(name, startOrOptions, endMark) {
      if (typeof name !== 'string') throw invalid('name', name)
      let start = 0, end = now(), detail
      if (startOrOptions === undefined && endMark !== undefined) end = resolveMark(endMark)
      if (typeof startOrOptions === 'string') {
        start = resolveMark(startOrOptions)
        if (endMark !== undefined) end = resolveMark(endMark)
      } else if (startOrOptions !== undefined) {
        if (!startOrOptions || typeof startOrOptions !== 'object') throw invalid('startOrOptions', startOrOptions)
        const options = startOrOptions
        detail = options.detail
        const startValue = options.start !== undefined ? options.start : options.startMark
        const endValue = options.end !== undefined ? options.end : options.endMark
        const hasDuration = options.duration !== undefined
        const duration = hasDuration ? timestamp(options.duration, 'duration') : undefined
        if (hasDuration && startValue !== undefined && endValue !== undefined) throw Object.assign(new TypeError('Specify at most two of start, end, and duration'), {code:'ERR_PERFORMANCE_MEASURE_INVALID_OPTIONS'})
        if (startValue !== undefined) start = typeof startValue === 'string' ? resolveMark(startValue) : timestamp(startValue, 'start')
        if (endValue !== undefined) end = typeof endValue === 'string' ? resolveMark(endValue) : timestamp(endValue, 'end')
        if (hasDuration && startValue !== undefined) end = start + duration
        else if (hasDuration && endValue !== undefined) start = end - duration
      }
      start = timestamp(start, 'start')
      end = timestamp(end, 'end')
      return enqueue(new PerformanceMeasure(token, name, start, end - start, detail))
    }
    setResourceTimingBufferSize(size) {
      if (!Number.isSafeInteger(size) || size < 0) throw Object.assign(new RangeError('Invalid resource timing buffer size'), {code:'ERR_OUT_OF_RANGE'})
    }
    markResourceTiming() { throw Object.assign(new Error('Resource timing is unavailable'), {code:'ENOTSUP'}) }
    eventLoopUtilization(previous) {
      const current = {idle:0, active:0, utilization:0}
      if (!previous || typeof previous !== 'object') return current
      const idle = Math.max(0, current.idle - Number(previous.idle || 0))
      const active = Math.max(0, current.active - Number(previous.active || 0))
      return {idle, active, utilization:idle + active ? active / (idle + active) : 0}
    }
    timerify(fn, options = {}) {
      if (typeof fn !== 'function') throw invalid('fn', fn)
      if (options === null || typeof options !== 'object') throw invalid('options', options)
      const histogram = options.histogram
      if (histogram !== undefined && (!histogram || typeof histogram.record !== 'function')) throw invalid('histogram', histogram)
      const wrapped = function(...args) {
        const start = now()
        const record = () => {
          const duration = Math.max(0, now() - start)
          enqueue(new PerformanceEntry(token, fn.name || '', 'function', start, duration, args.slice()))
          if (histogram) histogram.record(Math.max(1, Math.round(duration * 1e6)))
        }
        let result
        try { result = fn.apply(this, args) } catch (error) { record(); throw error }
        if (result && typeof result.then === 'function') return Promise.resolve(result).then(value => { record(); return value }, error => { record(); throw error })
        record()
        return result
      }
      try { Object.defineProperty(wrapped, 'name', {value:fn.name, configurable:true}); Object.defineProperty(wrapped, 'length', {value:fn.length, configurable:true}) } catch {}
      return wrapped
    }
    toJSON() { return {timeOrigin} }
  }
  if (nativeClock && typeof nativeClock === 'object') {
    try { Object.setPrototypeOf(Performance.prototype, Object.getPrototypeOf(nativeClock)) } catch {}
  }
  const performance = new Performance(token)
  const createHistogram = (options = {}) => {
    if (!options || typeof options !== 'object') throw invalid('options', options)
    const lowest = options.lowest === undefined ? 1 : options.lowest
    const highest = options.highest === undefined ? Number.MAX_SAFE_INTEGER : options.highest
    const figures = options.figures === undefined ? 3 : options.figures
    if (!Number.isSafeInteger(lowest) || lowest < 1) throw Object.assign(new RangeError('lowest must be a positive safe integer'), {code:'ERR_OUT_OF_RANGE'})
    if (!Number.isSafeInteger(highest) || highest < lowest) throw Object.assign(new RangeError('highest must be a safe integer not less than lowest'), {code:'ERR_OUT_OF_RANGE'})
    if (!Number.isInteger(figures) || figures < 1 || figures > 5) throw Object.assign(new RangeError('figures must be an integer from 1 through 5'), {code:'ERR_OUT_OF_RANGE'})
    const values = new Map()
    const sorted = []
    let count = 0, mean = 0, m2 = 0, minimum = Infinity, maximum = 0, exceeds = 0
    let lastRecord = Math.round(now() * 1e6)
    const locate = value => {
      let low = 0, high = sorted.length
      while (low < high) { const mid = (low + high) >>> 1; if (sorted[mid] < value) low = mid + 1; else high = mid }
      return low
    }
    const record = value => {
      if (typeof value === 'bigint') value = Number(value)
      if (!Number.isSafeInteger(value) || value < lowest || value > highest) {
        if (typeof value === 'number' && value > highest) exceeds++
        throw Object.assign(new RangeError('The recorded value is outside the histogram range'), {code:'ERR_OUT_OF_RANGE'})
      }
      count++
      const delta = value - mean
      mean += delta / count
      m2 += delta * (value - mean)
      minimum = Math.min(minimum, value)
      maximum = Math.max(maximum, value)
      let key = value
      if (!values.has(key) && sorted.length >= 8192) {
        const index = locate(value)
        if (index === 0) key = sorted[0]
        else if (index === sorted.length) key = sorted[index - 1]
        else key = value - sorted[index - 1] <= sorted[index] - value ? sorted[index - 1] : sorted[index]
      }
      if (!values.has(key)) { sorted.splice(locate(key), 0, key); values.set(key, 0) }
      values.set(key, values.get(key) + 1)
    }
    const percentile = percent => {
      if (typeof percent !== 'number' || !Number.isFinite(percent) || percent <= 0 || percent > 100) throw Object.assign(new RangeError('percentile must be greater than 0 and at most 100'), {code:'ERR_OUT_OF_RANGE'})
      if (!count) return 0
      const target = Math.max(1, Math.ceil(percent / 100 * count))
      let seen = 0
      for (const key of sorted) { seen += values.get(key); if (seen >= target) return key }
      return sorted[sorted.length - 1]
    }
    const object = {
      record,
      recordDelta() { const current = Math.round(now() * 1e6); record(Math.max(1, current - lastRecord)); lastRecord = current },
      add(other) {
        if (!other || typeof other.getEntries !== 'function') throw invalid('other', other)
        for (const [value, occurrences] of other.getEntries()) for (let i = 0; i < occurrences; i++) record(value)
      },
      percentile,
      reset() { values.clear(); sorted.length = 0; count = 0; mean = 0; m2 = 0; minimum = Infinity; maximum = 0; exceeds = 0; lastRecord = Math.round(now() * 1e6) },
      getEntries() { return sorted.map(value => [value, values.get(value)]) },
      toJSON() { return {count, min:minimum === Infinity ? Number.MAX_SAFE_INTEGER : minimum, max:maximum, mean:count ? mean : NaN, stddev:count ? Math.sqrt(Math.max(0, m2 / count)) : NaN, exceeds} }
    }
    Object.defineProperties(object, {
      count:{get:() => count}, countBigInt:{get:() => BigInt(count)},
      min:{get:() => minimum === Infinity ? Number.MAX_SAFE_INTEGER : minimum}, minBigInt:{get:() => BigInt(minimum === Infinity ? Number.MAX_SAFE_INTEGER : minimum)},
      max:{get:() => maximum}, maxBigInt:{get:() => BigInt(maximum)},
      mean:{get:() => count ? mean : NaN}, stddev:{get:() => count ? Math.sqrt(Math.max(0, m2 / count)) : NaN},
      exceeds:{get:() => exceeds}, exceedsBigInt:{get:() => BigInt(exceeds)},
      percentiles:{get:() => { const result = new Map(); if (!count) result.set(100, 0); else { result.set(0, minimum); for (let p = 50; p < 100; p = 100 - (100 - p) / 2) result.set(p, percentile(p)); result.set(100, percentile(100)) } return result }},
      percentilesBigInt:{get:() => new Map(Array.from(object.percentiles, ([p, value]) => [p, BigInt(value)]))}
    })
    return object
  }
  const monitorEventLoopDelay = (options = {}) => {
    if (!options || typeof options !== 'object') throw invalid('options', options)
    const resolution = options.resolution === undefined ? 10 : options.resolution
    if (!Number.isInteger(resolution) || resolution < 1 || resolution > 2147483647) throw Object.assign(new RangeError('resolution must be a positive integer'), {code:'ERR_OUT_OF_RANGE'})
    const histogram = createHistogram()
    let enabled = false, handle = null, expected = 0
    histogram.enable = () => {
      if (enabled) return false
      enabled = true
      expected = now() + resolution
      handle = mobileTimers.setInterval(() => {
        const current = now()
        histogram.record(Math.max(1, Math.round(Math.max(0, current - expected) * 1e6)))
        expected = current + resolution
      }, resolution)
      return true
    }
    histogram.disable = () => {
      if (!enabled) return false
      enabled = false
      if (handle !== null) mobileTimers.clearInterval(handle)
      handle = null
      return true
    }
    return histogram
  }
  const constants = Object.freeze({
    NODE_PERFORMANCE_GC_MAJOR:4, NODE_PERFORMANCE_GC_MINOR:1, NODE_PERFORMANCE_GC_INCREMENTAL:8, NODE_PERFORMANCE_GC_WEAKCB:16,
    NODE_PERFORMANCE_GC_FLAGS_NO:0, NODE_PERFORMANCE_GC_FLAGS_CONSTRUCT_RETAINED:2, NODE_PERFORMANCE_GC_FLAGS_FORCED:4,
    NODE_PERFORMANCE_GC_FLAGS_SYNCHRONOUS_PHANTOM_PROCESSING:8, NODE_PERFORMANCE_GC_FLAGS_ALL_AVAILABLE_GARBAGE:16,
    NODE_PERFORMANCE_GC_FLAGS_ALL_EXTERNAL_MEMORY:32, NODE_PERFORMANCE_GC_FLAGS_SCHEDULE_IDLE:64
  })
  try { globalThis.performance = performance } catch {}
  return Object.freeze({Performance, PerformanceEntry, PerformanceMark, PerformanceMeasure, PerformanceObserver, PerformanceObserverEntryList, PerformanceResourceTiming, monitorEventLoopDelay, createHistogram, performance, constants})
})()

const mobileStrictAssert = (() => {
  class AssertionError extends Error {
    constructor({actual, expected, operator, message}) {
      super(message == null ? 'Assertion failed: ' + operator : String(message))
      this.name = 'AssertionError'
      this.code = 'ERR_ASSERTION'
      this.generatedMessage = message == null
      this.actual = actual
      this.expected = expected
      this.operator = operator
    }
  }
  function failure(operator, actual, expected, message) {
    if (message instanceof Error) throw message
    throw new AssertionError({actual, expected, operator, message})
  }
  function ok(value, message) {
    if (!value) failure('==', value, true, message)
  }
  function compare(operator, equal, positive) {
    return function(actual, expected, message) {
      if (arguments.length < 2) throw new TypeError('Expected two values')
      if (equal(actual, expected) !== positive) failure(operator, actual, expected, message)
    }
  }
  const strictEqual = compare('strictEqual', Object.is, true)
  const notStrictEqual = compare('notStrictEqual', Object.is, false)
  const deepStrictEqual = compare('deepStrictEqual', mobileDeepStrictEqual, true)
  const notDeepStrictEqual = compare('notDeepStrictEqual', mobileDeepStrictEqual, false)
  function matches(error, expected) {
    if (expected instanceof RegExp) return expected.test(String(error))
    if (typeof expected === 'function') {
      if (expected.prototype && error instanceof expected) return true
      return expected !== Error && !(expected.prototype instanceof Error) && expected(error) === true
    }
    if (expected && typeof expected === 'object') {
      const keys = Object.keys(expected)
      if (expected instanceof Error) keys.push('name', 'message')
      if (!keys.length) throw new TypeError('Expected a non-empty error pattern')
      return error != null && keys.every(key => key in Object(error) && (expected[key] instanceof RegExp ? expected[key].test(error[key]) : mobileDeepStrictEqual(error[key], expected[key])))
    }
    throw new TypeError('Invalid expected error')
  }
  const missing = Symbol('no error')
  function check(operator, error, expected, message) {
    if (typeof expected === 'string') {
      message = expected
      expected = undefined
    }
    if (error === missing) failure(operator, undefined, expected, message)
    if (expected !== undefined && !matches(error, expected)) {
      if (typeof expected === 'function') throw error
      failure(operator, error, expected, message)
    }
  }
  function throws(fn, expected, message) {
    if (typeof fn !== 'function') throw new TypeError('Expected a function')
    let error = missing
    try { fn() } catch (e) { error = e }
    check('throws', error, expected, message)
  }
  async function rejects(value, expected, message) {
    const promise = typeof value === 'function' ? value() : value
    if (typeof promise?.then !== 'function') throw new TypeError('Expected a promise')
    let error = missing
    try { await promise } catch (e) { error = e }
    check('rejects', error, expected, message)
  }
  function match(actual, expected, message) {
    if (!(expected instanceof RegExp)) throw new TypeError('Expected a regular expression')
    if (typeof actual !== 'string' || !expected.test(actual)) failure('match', actual, expected, message)
  }
  return Object.freeze(Object.assign(ok, {
    ok, strict:ok, AssertionError, fail:message => failure('fail', undefined, undefined, message),
    strictEqual, equal:strictEqual, notStrictEqual, notEqual:notStrictEqual,
    deepStrictEqual, deepEqual:deepStrictEqual, notDeepStrictEqual, notDeepEqual:notDeepStrictEqual,
    throws, rejects, match
  }))
})()

const mobileAssert = (() => {
  const {AssertionError, ok, fail, strictEqual, notStrictEqual, deepStrictEqual, notDeepStrictEqual, throws, rejects, match} = mobileStrictAssert
  const looseEqual = (a, b, msg) => { if (a != b) throw new AssertionError({actual:a, expected:b, operator:'==', message:msg}) }
  const notLooseEqual = (a, b, msg) => { if (a == b) throw new AssertionError({actual:a, expected:b, operator:'!=', message:msg}) }
  const doesNotThrow = (fn, msg) => { try { fn() } catch (e) { throw new AssertionError({actual:e, expected:undefined, operator:'doesNotThrow', message:msg || 'Got unwanted exception'}) } }
  const doesNotReject = async (val, msg) => { const p = typeof val === 'function' ? val() : val; try { await p } catch (e) { throw new AssertionError({actual:e, expected:undefined, operator:'doesNotReject', message:msg || 'Got unwanted rejection'}) } }
  const ifError = val => { if (val !== null && val !== undefined) throw val }
  const assertFn = (val, msg) => ok(val, msg)
  return Object.freeze(Object.assign(assertFn, {
    ok, strict: mobileStrictAssert, AssertionError, fail,
    equal: looseEqual, notEqual: notLooseEqual,
    strictEqual, notStrictEqual,
    deepEqual: deepStrictEqual, notDeepEqual: notDeepStrictEqual,
    deepStrictEqual, notDeepStrictEqual,
    throws, rejects, doesNotThrow, doesNotReject, match, ifError
  }))
})()

const mobileHttpClient = protocol => {
  const invalid = (code,message) => Object.assign(new TypeError(message),{code})
  const validateHeaderName = key => {
    if (typeof key!=='string' || !/^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/.test(key)) throw invalid('ERR_INVALID_HTTP_TOKEN','Invalid HTTP name')
  }
  const validateHeaderValue = (key,value) => {
    if (value===undefined) throw invalid('ERR_HTTP_INVALID_HEADER_VALUE','Missing HTTP header')
    if (/[^\t\x20-\x7e\x80-\xff]/.test(String(value))) throw invalid('ERR_INVALID_CHAR','Invalid HTTP value')
  }
  class ClientRequest extends mobileEvents {
    constructor(input,options,callback) {
      super()
      if (typeof options==='function') {callback=options;options={}}
      const uri = typeof input==='string' || input instanceof URL ? new URL(String(input)) : null
      const opts = {...(uri ? {} : input),...options}
      if ((opts.protocol||uri?.protocol||protocol)!==protocol || (uri && uri.protocol!==protocol)) throw invalid('ERR_INVALID_PROTOCOL','Unexpected protocol')
      if (opts.socketPath || opts.createConnection || opts.rejectUnauthorized===false || opts.agent || opts.key || opts.cert || opts.ca || opts.lookup) throw invalid('ENOTSUP','Custom networking requires a remote instance')
      const hostname = opts.hostname || opts.host || uri?.hostname || 'localhost'
      const port = opts.port ?? uri?.port
      this.host = hostname
      this.protocol = protocol
      this.path = opts.path || (uri ? uri.pathname + uri.search : '/')
      if (!this.path.startsWith('/') || /[\r\n ]/.test(this.path) || /[\s@/?#\\]/.test(hostname) || (port && !/^\d+$/.test(String(port)))) throw invalid('ERR_INVALID_URL','Invalid HTTP destination')
      const host = hostname.includes(':') && !hostname.startsWith('[') ? '['+hostname+']' : hostname
      this.target = protocol+'//'+host+(port ? ':'+port : '')+this.path
      if (uri && /^\w+:\/\/[^/]*@/.test(uri.href)) throw invalid('ERR_INVALID_URL','Credentials in URLs are unsupported')
      this.method = String(opts.method||'GET').toUpperCase()
      validateHeaderName(this.method)
      this.chunks=[]
      this.size=0
      this.headers=Object.create(null)
      this.names=Object.create(null)
      this.timeout=Number(opts.timeout || 0)
      this.destroyed=this.aborted=this.finished=this.headersSent=this.writableEnded=false
      for (const [k,v] of Object.entries(opts.headers||{})) this.setHeader(k,v)
      if (opts.auth && !this.hasHeader('authorization')) this.setHeader('Authorization','Basic '+Buffer.from(opts.auth).toString('base64'))
      if (callback) this.once('response',callback)
      this.signal=opts.signal
      this.cancel=()=>this.destroy(Object.assign(mobileAbortError(),{cause:opts.signal?.reason}))
      if (this.signal?.aborted) Promise.resolve().then(this.cancel)
      else this.signal?.addEventListener?.('abort',this.cancel,{once:true})
    }
    setHeader(k,v) {
      if(this.headersSent) throw invalid('ERR_HTTP_HEADERS_SENT','Headers already sent')
      validateHeaderName(k)
      validateHeaderValue(k,v)
      this.names[k.toLowerCase()]=k
      this.headers[k.toLowerCase()]=v
      return this
    }
    getHeader(k) {return this.headers[k.toLowerCase()]}
    getHeaderNames() {return Object.keys(this.headers)}
    getRawHeaderNames() {return Object.values(this.names)}
    hasHeader(k) {return this.getHeader(k)!==undefined}
    getHeaders() {return Object.assign(Object.create(null),this.headers)}
    removeHeader(k) {
      if(this.headersSent) throw invalid('ERR_HTTP_HEADERS_SENT','Headers already sent')
      delete this.names[k.toLowerCase()]
      delete this.headers[k.toLowerCase()]
    }
    setTimeout(ms,fn) {
      if(!Number.isFinite(ms)||ms<0) throw new RangeError('Invalid timeout')
      this.timeout=ms
      if(fn)this.once('timeout',fn)
      return this
    }
    abort() {
      if(this.destroyed)return
      this.aborted=true
      Promise.resolve().then(()=>this.emit('abort'))
      this.destroy()
    }
    destroy(error) {
      if(this.destroyed)return this
      this.destroyed=true
      this.chunks=[]
      this.signal?.removeEventListener?.('abort',this.cancel)
      Promise.resolve().then(()=>{if(error)this.emit('error',error);this.emit('close')})
      return this
    }
    write(data,encoding,callback) {
      if(this.finished || this.destroyed) throw invalid('ERR_STREAM_WRITE_AFTER_END','Request ended')
      if(typeof encoding==='function'){callback=encoding;encoding=undefined}
      const bytes=Buffer.from(data,encoding)
      if(this.size+bytes.length>mobileBufferLimit) throw new RangeError('Request exceeds byte limit')
      this.headersSent=true
      this.size+=bytes.length
      if(bytes.length)this.chunks.push(bytes)
      if(callback)Promise.resolve().then(()=>callback())
      return true
    }
    end(data,encoding,callback) {
      if(typeof data==='function'){callback=data;data=undefined}
      if(typeof encoding==='function'){callback=encoding;encoding=undefined}
      if(callback)this.once('finish',callback)
      if(this.finished || this.destroyed)return this
      if(data!=null)this.write(data,encoding)
      this.finished=this.writableEnded=this.headersSent=true
      Promise.resolve().then(()=>this.send()).catch(e=>this.destroy(e))
      return this
    }
    async send() {
      if(this.destroyed)return
      const headers=Object.create(null)
      for (const [k,v] of Object.entries(this.headers)) headers[k]=Array.isArray(v)?v.join(k==='cookie'?'; ':', '):String(v)
      const options={headers,method:this.method,manualRedirect:true,http2:!!this.h2,proxy:mobileFetchProxy,timeoutMs:Math.ceil(this.timeout)}
      if(this.chunks.length) options.bodyBase64=Buffer.concat(this.chunks).toString('base64')
      this.chunks=[]
      this.emit('finish')
      if(this.destroyed)return
      const raw=await mobileIO('fetch',this.target,JSON.stringify(options))
      if(this.destroyed)return
      if(raw?.timeout){this.emit('timeout');throw mobileTimeoutError()}
      if(raw?.error)throw new Error(raw.error)
      const bytes=Buffer.from(raw.bodyBase64||'','base64')
      const chunks=function*(){
        for(let start=0;start<bytes.length;start+=16384) yield bytes.subarray(start,Math.min(start+16384,bytes.length))
        res.complete=true
      }
      const res=mobileNodeStream.Readable.from(chunks(),{objectMode:false})
      res.statusCode=raw.status
      res.statusMessage=raw.statusText
      res.httpVersion=String(raw.proto||'').replace(/^HTTP\//,'')
      res.headers=Object.create(null)
      res.rawHeaders=Array.from(raw.rawHeaders||[])
      res.complete=false
      res.req=this
      for(let i=0;i<res.rawHeaders.length;i+=2){
        const key=res.rawHeaders[i].toLowerCase(), value=res.rawHeaders[i+1]
        if(key==='set-cookie') (res.headers[key]??=[]).push(value)
        else if(key in res.headers) res.headers[key]+=(key==='cookie'?'; ':', ')+value
        else res.headers[key]=value
      }
      res.once('close',()=>this.destroy())
      if(this.h2){
        if(res.httpVersion!=='2.0')throw new Error('HTTP/2 unavailable')
        this.pause=()=>{res.pause();return this}
        this.resume=()=>{res.resume();return this}
        this.emit('response',{...res.headers,':status':res.statusCode})
        if(this.destroyed)return
        res.on('error',e=>this.destroy(e)).on('end',()=>this.emit('end')).on('data',data=>{if(!this.destroyed)this.emit('data',data)})
      }else if(!this.emit('response',res))res.resume()
    }
  }
  const request=(...args)=>new ClientRequest(...args)
  const get=(...args)=>request(...args).end()
  return Object.freeze({request,get,ClientRequest,validateHeaderName,validateHeaderValue})
}
const mobileHttpModule=Object.freeze({...http,...mobileHttpClient('http:')})
const mobileHttpsModule=mobileHttpClient('https:')

const mobileDNS=(()=>{
  const error=(code,hostname)=>Object.assign(new Error('getaddrinfo '+code),{code,syscall:'getaddrinfo',hostname})
  const lookup=async(hostname,options={})=>{
    if(typeof options==='number')options={family:options}
    if(!options || typeof options!=='object')throw error('ERR_INVALID_ARG_TYPE',hostname)
    const family=options.family==='IPv4'?4:options.family==='IPv6'?6:options.family??0
    if(![0,4,6].includes(family))throw error('ERR_INVALID_ARG_VALUE',hostname)
    if(typeof hostname!=='string')throw error('ERR_INVALID_ARG_TYPE',hostname)
    if(!hostname)return options.all?[]:{address:null,family:family||4}
    const order=options.order??(options.verbatim===false?'ipv4first':'verbatim')
    if(!['ipv4first','ipv6first','verbatim'].includes(order))throw error('ERR_INVALID_ARG_VALUE',hostname)
    const net=require('node:net')
    if(net.isIP(hostname)){
      const result={address:hostname,family:net.isIP(hostname)}
      return options.all?[result]:result
    }
    const raw=mobileIO('lookupHost',hostname,family?'ip'+family:'ip',mobileFetchProxy)
    if(!raw.startsWith('['))throw error(raw,hostname)
    const list=JSON.parse(raw).map(address=>({address,family:net.isIP(address)}))
    if(order!=='verbatim')list.sort((a,b)=>order==='ipv4first'?a.family-b.family:b.family-a.family)
    return options.all?list:list[0]
  }
  return Object.freeze({promises:Object.freeze({lookup}),lookup(host,opts,cb){
    if(typeof opts==='function'){cb=opts;opts={}}
    if(typeof cb!=='function')throw error('ERR_INVALID_ARG_TYPE',host)
    lookup(host,opts).then(r=>Array.isArray(r)?cb(null,r):cb(null,r.address,r.family),e=>cb(e))
  }})
})()
const mobileHTTP2=(()=>{
  const constants=Object.freeze({HTTP2_HEADER_STATUS:':status',HTTP2_HEADER_METHOD:':method',HTTP2_HEADER_PATH:':path',HTTP2_HEADER_SCHEME:':scheme',HTTP2_HEADER_AUTHORITY:':authority',HTTP2_METHOD_GET:'GET',HTTP2_METHOD_POST:'POST',NGHTTP2_NO_ERROR:0,NGHTTP2_CANCEL:8,NGHTTP2_INTERNAL_ERROR:2})
  const error=code=>Object.assign(new Error(code),{code})
  function connect(origin,options={},listener){
    if(typeof options==='function'){listener=options;options={}}
    const url=new URL(String(origin))
    if(url.protocol!=='https:' || options.createConnection || options.rejectUnauthorized===false || options.cert || options.ca || options.key || options.servername || listener)throw error('ERR_HTTP2_UNSUPPORTED_PROTOCOL')
    const session=new mobileEvents(), pending=new Set()
    session.closed=session.destroyed=false
    const close=()=>{if(session.closed && !pending.size && !session.destroyed){session.destroyed=true;session.emit('close')}}
    session.close=fn=>{if(fn)session.once('close',fn);session.closed=true;close()}
    session.destroy=e=>{session.closed=true;for(const item of pending)item.destroy(e);close()}
    session.request=(h={},opts={})=>{
      if(session.closed)throw error('ERR_HTTP2_INVALID_SESSION')
      if(pending.size>=16)throw error('ERR_HTTP2_OUT_OF_STREAMS')
      const headers=Object.create(null)
      for(const [key,value] of Object.entries(h)){
        if(!key.startsWith(':'))headers[key]=value
        else if(![':method',':path',':scheme',':authority'].includes(key))throw error('ERR_HTTP2_INVALID_PSEUDOHEADER')
      }
      if((h[':scheme'] && h[':scheme']!=='https') || (h[':authority'] && h[':authority']!==url.host))throw error('ERR_HTTP2_INVALID_ORIGIN')
      const method=h[':method']||'GET'
      const req=mobileHttpsModule.request(url,{headers,method,path:h[':path']||'/',signal:opts.signal})
      req.h2=true
      pending.add(req)
      req.close=(code=0,fn)=>{if(fn)req.once('close',fn);req.rstCode=code;req.destroy()}
      req.once('close',()=>{pending.delete(req);close()})
      req.once('finish',()=>{if(req.openTimer)clearTimeout(req.openTimer)})
      if(opts.endStream??['GET','HEAD','DELETE'].includes(method))req.end()
      else {
        req.openTimer=setTimeout(()=>{if(!req.writableEnded)req.destroy(error('ERR_HTTP2_UNSUPPORTED_STREAM'))},50)
        req.once('close',()=>clearTimeout(req.openTimer))
      }
      return req
    }
    return session
  }
  return Object.freeze({connect,constants})
})()

const mobileReadline=(()=>{
  class Interface extends mobileEvents {
    constructor(options,output){
      super()
      if(options?.on)options={input:options,output}
      if(!options?.input?.on)throw new TypeError('Expected readable input')
      if(options.terminal===true)throw Object.assign(new Error('Interactive terminals unavailable'),{code:'ENOTSUP'})
      this.input=options.input
      this.output=options.output
      this.terminal=false
      this.closed=false
      this.line=''
      this._prompt=options.prompt??'> '
      this._decoder=new MobileStringDecoder('utf8')
      this._pending=null
      this._cr=false
      this._line=value=>{
        if(this._pending){const fn=this._pending.answer;this._pending.clear();fn(value)}
        else this.emit('line',value)
      }
      this._consume=chunk=>{
        if(this.closed)return
        const text=typeof chunk==='string'?chunk:this._decoder.write(chunk)
        if(!text.length)return
        let start=this._cr&&text[0]==='\n'?1:0
        this._cr=false
        for(let i=start;i<text.length&&!this.closed;i++){
          if(text[i]!=='\r'&&text[i]!=='\n')continue
          const value=this.line+text.slice(start,i)
          this.line=''
          if(text[i]==='\r'){
            if(text[i+1]==='\n')i++
            else if(i+1===text.length)this._cr=true
          }
          start=i+1
          this._line(value)
        }
        this.line+=text.slice(start)
        if(this.line.length>1048576)this._error(new RangeError('Input line exceeds limit'))
      }
      this._end=()=>{
        this.line+=this._decoder.end()
        if(this.line)this._line(this.line)
        this.line=''
        this.close()
      }
      this._error=e=>{try{this.emit('error',e)}finally{this.close()}}
      this.input.once('end',this._end).on('error',this._error).on('data',this._consume)
    }
    setPrompt(value){this._prompt=String(value)}
    getPrompt(){return this._prompt}
    prompt(){this.output?.write(this._prompt);this.input.resume()}
    pause(){this.input.pause();this.emit('pause');return this}
    resume(){this.input.resume();this.emit('resume');return this}
    question(query,opts,answer){
      if(typeof opts==='function'){answer=opts;opts={}}
      if(this.closed||this._pending)throw Object.assign(new Error('Question unavailable'),{code:'ERR_USE_AFTER_CLOSE'})
      if(typeof answer!=='function')throw new TypeError('Missing callback')
      if(opts?.signal?.aborted)return
      const clear=()=>{this._pending=null;opts?.signal?.removeEventListener('abort',clear)}
      this._pending={clear,answer}
      opts?.signal?.addEventListener('abort',clear,{once:true})
      this.output?.write(query)
      this.input.resume()
    }
    close(){
      if(this.closed)return
      this.closed=true
      this._pending?.clear()
      this.input.removeListener('data',this._consume).removeListener('end',this._end).removeListener('error',this._error)
      this.input.pause()
      this.emit('close')
    }
    [Symbol.asyncIterator](){
      const queue=[],waiters=[]
      let done=this.closed,failure=null
      const line=value=>{if(waiters.length)waiters.shift().resolve({value,done:false});else queue.push(value);if(queue.length>=512)this.input.pause()}
      const end=()=>{done=true;for(const w of waiters.splice(0))failure?w.reject(failure):w.resolve({done:true});this.off('line',line).off('error',error).off('close',end)}
      const error=e=>{failure=e;end()}
      if(!done)this.on('line',line).on('error',error).on('close',end)
      return {
        [Symbol.asyncIterator](){return this},
        next:async()=>{
          if(queue.length){const value=queue.shift();if(queue.length===128&&!done)this.input.resume();return {value,done:false}}
          if(failure)throw failure
          if(done)return {done:true}
          return new Promise((resolve,reject)=>waiters.push({resolve,reject}))
        },
        return:async()=>{this.close();return {done:true}}
      }
    }
  }
  class PromiseInterface extends Interface {
    question(query,options={}){
      return new Promise((resolve,reject)=>{
        const cleanup=()=>{this.off('close',abort);options.signal?.removeEventListener('abort',abort)}
        const abort=()=>{cleanup();reject(mobileAbortError())}
        if(options.signal?.aborted)return abort()
        this.once('close',abort)
        options.signal?.addEventListener('abort',abort,{once:true})
        try{super.question(query,options,v=>{cleanup();resolve(v)})}catch(e){cleanup();reject(e)}
      })
    }
  }
  const promises=Object.freeze({Interface:PromiseInterface,createInterface:opts=>new PromiseInterface(opts)})
  return Object.freeze({Interface,createInterface:(...args)=>new Interface(...args),promises})
})()

const mobileExtraBuiltins = (() => {
  const stores = new Map()
  const localStorageState = new WeakMap()
  const resources = new WeakMap()
  const activeHooks = new Set()
  const rootResource = Object.freeze({})
  resources.set(rootResource, {id:1, trigger:0})
  let currentResource = rootResource
  let nextAsyncId = 1
  const invokeHooks = (name, ...args) => {
    for (const hook of Array.from(activeHooks)) {
      const callback = hook.callbacks[name]
      if (typeof callback === 'function') Reflect.apply(callback, undefined, args)
    }
  }
  const restoreStores = snapshot => {
    stores.clear()
    for (const [storage, value] of snapshot) if (!localStorageState.get(storage)?.disabled) stores.set(storage, value)
  }
  const runWithStores = (snapshot, fn, thisArg, args) => {
    const previous = new Map(stores)
    restoreStores(snapshot)
    try { return Reflect.apply(fn, thisArg, args) }
    finally { restoreStores(previous) }
  }
  const captureStores = () => new Map(stores)
  const requireFunction = (value, name) => {
    if (typeof value !== 'function') throw Object.assign(new TypeError(`The "${name}" argument must be a function`), {code:'ERR_INVALID_ARG_TYPE'})
    return value
  }
  class AsyncLocalStorage {
    constructor() { localStorageState.set(this, {disabled:false}) }
    getStore() {
      const state = localStorageState.get(this)
      return state && !state.disabled && stores.has(this) ? stores.get(this) : undefined
    }
    run(store, callback, ...args) {
      requireFunction(callback, 'callback')
      const state = localStorageState.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      const had = stores.has(this)
      const previous = stores.get(this)
      state.disabled = false
      stores.set(this, store)
      try { return Reflect.apply(callback, undefined, args) }
      finally {
        if (state.disabled) stores.delete(this)
        else if (had) stores.set(this, previous)
        else stores.delete(this)
      }
    }
    exit(callback, ...args) {
      requireFunction(callback, 'callback')
      const state = localStorageState.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      const had = stores.has(this)
      const previous = stores.get(this)
      stores.delete(this)
      try { return Reflect.apply(callback, undefined, args) }
      finally {
        if (state.disabled) stores.delete(this)
        else if (had) stores.set(this, previous)
      }
    }
    enterWith(store) {
      const state = localStorageState.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      state.disabled = false
      stores.set(this, store)
    }
    disable() {
      const state = localStorageState.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      state.disabled = true
      stores.delete(this)
    }
    static bind(callback) { return AsyncResource.bind(callback) }
    static snapshot() {
      const resource = new AsyncResource('AsyncLocalStorage.snapshot')
      return (callback, ...args) => {
        requireFunction(callback, 'callback')
        return resource.runInAsyncScope(callback, undefined, ...args)
      }
    }
  }
  class AsyncResource {
    constructor(type, options = {}) {
      if (typeof type !== 'string') throw Object.assign(new TypeError('The "type" argument must be a string'), {code:'ERR_INVALID_ARG_TYPE'})
      if (options === null || typeof options !== 'object') throw Object.assign(new TypeError('The "options" argument must be an object'), {code:'ERR_INVALID_ARG_TYPE'})
      const trigger = options.triggerAsyncId === undefined ? executionAsyncId() : options.triggerAsyncId
      if (!Number.isSafeInteger(trigger) || trigger < 0) throw Object.assign(new RangeError('The "triggerAsyncId" argument must be a non-negative safe integer'), {code:'ERR_OUT_OF_RANGE'})
      const state = {id:++nextAsyncId, trigger, type, stores:captureStores(), destroyed:false}
      resources.set(this, state)
      invokeHooks('init', state.id, type, trigger, this)
    }
    runInAsyncScope(callback, thisArg, ...args) {
      requireFunction(callback, 'fn')
      const state = resources.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      return runWithStores(state.stores, () => {
        const previous = currentResource
        currentResource = this
        try {
          invokeHooks('before', state.id)
          return Reflect.apply(callback, thisArg, args)
        } finally {
          try { invokeHooks('after', state.id) }
          finally { currentResource = previous }
        }
      }, undefined, [])
    }
    emitDestroy() {
      const state = resources.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      if (!state.destroyed) {
        state.destroyed = true
        invokeHooks('destroy', state.id)
      }
      return this
    }
    asyncId() {
      const state = resources.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      return state.id
    }
    triggerAsyncId() {
      const state = resources.get(this)
      if (!state) throw new TypeError('Illegal invocation')
      return state.trigger
    }
    bind(callback, thisArg) {
      requireFunction(callback, 'fn')
      const resource = this
      const bound = function(...args) {
        return resource.runInAsyncScope(callback, thisArg === undefined ? this : thisArg, ...args)
      }
      Object.defineProperty(bound, 'asyncResource', {value:resource})
      return bound
    }
    static bind(callback, type = 'bound-anonymous-fn', thisArg) {
      requireFunction(callback, 'fn')
      const resource = new AsyncResource(type)
      const bound = function(...args) {
        return resource.runInAsyncScope(callback, thisArg === undefined ? this : thisArg, ...args)
      }
      Object.defineProperty(bound, 'asyncResource', {value:resource})
      return bound
    }
  }
  const createHook = callbacks => {
    if (callbacks === null || typeof callbacks !== 'object') throw Object.assign(new TypeError('The "callbacks" argument must be an object'), {code:'ERR_INVALID_ARG_TYPE'})
    const state = {callbacks, enabled:false}
    const hook = {
      enable() {
        if (!state.enabled) {
          state.enabled = true
          activeHooks.add(state)
        }
        return hook
      },
      disable() {
        state.enabled = false
        activeHooks.delete(state)
        return hook
      }
    }
    return hook
  }
  const executionAsyncId = () => {
    const state = resources.get(currentResource)
    return state ? state.id : 0
  }
  const triggerAsyncId = () => {
    const state = resources.get(currentResource)
    return state ? state.trigger : 0
  }
  const executionAsyncResource = () => currentResource
  return Object.freeze({
    async_hooks:Object.freeze({AsyncLocalStorage, AsyncResource, createHook, executionAsyncId, executionAsyncResource, triggerAsyncId})
  })
})()

const require = (() => {
  const builtins = Object.assign(Object.create(null), {
    ...mobileExtraBuiltins, tls:mobileTLS, readline:mobileReadline, 'readline/promises':mobileReadline.promises, tty:Object.freeze({isatty:()=>false}), crypto, http:mobileHttpModule, https:mobileHttpsModule, http2:mobileHTTP2, dns:mobileDNS, 'dns/promises':mobileDNS.promises, fs:mobileFS, 'fs/promises':mobileFSPromises, os:mobileSystem,
    path:mobilePath, 'path/posix':mobilePathPosix, 'path/win32':mobilePathWin32, url:mobileURLModule,
    buffer:Object.freeze({Buffer, SlowBuffer:function SlowBuffer(size) { return Buffer.alloc(size) }, constants:Object.freeze({MAX_LENGTH:mobileBufferLimit, MAX_STRING_LENGTH:536870888})}),
    console, constants:mobileNodeConstants,
    diagnostics_channel:mobileDiagnosticsChannel, perf_hooks:mobilePerfHooks,
    zlib:mobileZlib, stream:mobileNodeStream, 'stream/promises':mobileNodeStreamPromises, 'stream/web':Object.freeze({ReadableStream:globalThis.ReadableStream,WritableStream:globalThis.WritableStream,TransformStream:globalThis.TransformStream,ByteLengthQueuingStrategy:globalThis.ByteLengthQueuingStrategy,CountQueuingStrategy:globalThis.CountQueuingStrategy,TextEncoderStream:globalThis.TextEncoderStream,TextDecoderStream:globalThis.TextDecoderStream}), 'stream/consumers':mobileStreamConsumers, module:{}, net:mobileNet, util:mobileUtil, sys:mobileUtil, punycode:mobilePunycode, 'util/types':mobileUtil.types,
    process, timers:mobileTimers, 'timers/promises':mobileTimersPromises, string_decoder:Object.freeze({StringDecoder:MobileStringDecoder}),
    events:mobileEvents, querystring:mobileQuerystring, assert:mobileAssert, 'assert/strict':mobileStrictAssert
  })
  if (!workerArgs) builtins.child_process = mobileChildProcess
  const lookup = name => typeof name === 'string' ? builtins[name.startsWith('node:') ? name.slice(5) : name] : undefined
  const isBuiltin = name => lookup(name) !== undefined
  const load = name => {
    const builtin = lookup(name)
    if (builtin !== undefined) return builtin
    if (name === 'bun') return Bun
    if (!workerArgs && name === '@opencode-ai/plugin') return {tool}
    if (!workerArgs && name === '@opencode-ai/plugin/bun/node:crypto') return crypto
    throw new Error('本机暂不支持此依赖，请切换到远程实例')
  }
  load.resolve = name => { load(name); return name }
  const createRequire = source => {
    if (typeof source !== 'string' && !(source instanceof URL)) throw new TypeError('Invalid plugin module URL')
    const file = typeof source === 'string' && source.startsWith('file:') ? mobileFileURL(source) : source
    const target = mobileFSPath(file)
    if (!target.resource || target.dir) throw new TypeError('Invalid plugin module path')
    return load
  }
  builtins.module = Object.freeze({
    createRequire, isBuiltin, builtinModules:Object.freeze(Object.keys(builtins)),
    get Module() { return builtins.module }
  })
  return Object.freeze(load)
})()
module.require = require
;(function(module, exports, require) {
__IOS_BUNDLE__
})(module, module.exports, require)
const api = module.exports
const hook = name => api[name] || api.default?.[name]
const toolTable = Object.create(null)
let context
const signal = Object.freeze({get aborted(){ return mobileIO('cancelled') }, throwIfAborted(){ if (this.aborted) throw new Error('cancelled') }})
const attach = ctx => ({...ctx, signal, report(code, bytes){ mobileIO('report', code, bytes || 0) }})
const paramSchema = args => {
  if (args?.type === 'object') return args
  const properties = {}, required = []
  for (const [name, spec] of Object.entries(args || {})) {
    if (!spec || typeof spec.type !== 'string') throw new Error('不支持的工具参数')
    const field = {type:spec.type}
    for (const key of ['description', 'enum', 'items']) if (Object.prototype.hasOwnProperty.call(spec, key)) field[key] = spec[key]
    if (Object.prototype.hasOwnProperty.call(spec, 'defaultValue')) field.default = spec.defaultValue
    properties[name] = field
    if (!spec.optionalValue) required.push(name)
  }
  return {type:'object', properties, required}
}
async function tools(options) {
  const tools = []
  for (const name of Object.keys(toolTable)) delete toolTable[name]
  const results = [api]
  if (providerHooks.length) {
    results.push(...providerHooks.map(row => row.hooks))
  } else {
    const factories = []
    const seen = new Set()
    const seenFactories = new Set()
    const addFactory = factory => {
      if (!seenFactories.has(factory)) {
        seenFactories.add(factory)
        factories.push(factory)
      }
    }
    const input = {magpie: {option: (_, key) => options[key], options: () => options}}
    const def = api.default
    if (def && typeof def === 'object' && ('server' in def || 'id' in def || 'tui' in def)) {
      if (typeof def.server === 'function') addFactory(def.server)
    } else {
      for (const value of Object.values(api)) {
        if (seen.has(value)) continue
        seen.add(value)
        if (typeof value === 'function') addFactory(value)
        else if (value && typeof value === 'object' && typeof value.server === 'function') addFactory(value.server)
        else if (value && typeof value === 'object') results.push(value)
      }
    }
    for (const factory of factories) results.push(await factory(input, options))
  }
  for (const result of results) {
    for (const [name, def] of Object.entries(result?.tool || {})) {
      if (!/^[\w-]{1,64}$/.test(name) || typeof def?.execute !== 'function' || toolTable[name]) continue
      const schema = paramSchema(def.args)
      tools.push({name, description: String(def.description || ''), schema})
      toolTable[name] = {def, schema}
    }
  }
  return tools
}
let providerHooks = []
let providerConfig = {}
let providerOptions = {}
let providerSpec = ''
const providerFactories = () => {
  const out = [], seen = new Set()
  const add = fn => { if (typeof fn === 'function' && !seen.has(fn)) { seen.add(fn); out.push(fn) } }
  const def = api.default
  if (typeof api === 'function') add(api)
  if (def && typeof def === 'object' && ('server' in def || 'id' in def || 'tui' in def)) add(def.server)
  else for (const value of Object.values(api)) {
    if (typeof value === 'function') add(value)
    else if (value && typeof value.server === 'function') add(value.server)
  }
  return out
}
let providerScope = null
let providerController = null
function providerSignal() {
  signal.throwIfAborted()
  if (!providerController) providerController = new AbortController()
  return providerController.signal
}
let providerChoices = {}
const providerAccount = id => providerScope?.provider === id ? providerScope.authAccount || id : id
const providerCurrentAuth = id => providerScope && providerScope.provider === id && providerScope.auth?.type ? structuredClone(providerScope.auth) : undefined
const providerClient = () => ({
  auth: {
    get: async opts => ({data:providerCurrentAuth(opts?.path?.id ?? opts?.id ?? providerScope?.provider)}),
    set: async opts => {
      const id = opts?.path?.id ?? opts?.id ?? opts?.providerID
      const body = opts?.body ?? opts?.auth
      if (!providerScope && typeof id === 'string' && body && typeof body === 'object' && mobilePageRegistering) {
        mobileIO('pageAccount',id,JSON.stringify(body))
        return {data:true}
      }
      if (!providerScope?.authAccount || id !== providerScope.provider || !body || typeof body !== 'object') throw new Error('auth.set requires the active account')
      const raw = JSON.stringify(body)
      mobileIO('authSet', id, providerScope.authAccount, raw)
      providerScope.auth = JSON.parse(raw)
      return {data:true}
    },
    remove: async () => { throw new Error('iOS bundled provider auth removal is unsupported') },
    lock: async (opts, fn) => fn(providerCurrentAuth(opts?.path?.id ?? opts?.id))
  },
  config: {get: async () => ({data:providerConfig})},
  tui: {showToast: async () => ({data:true})},
  app: {log: async () => ({data:true})}
})
const providerOptionRows = auth => {
  const rows = []
  for (const opt of Array.isArray(auth?.options) ? auth.options : []) {
    if (rows.length === 16) break
    const key = providerText(opt?.key), label = providerShown(opt?.label,60)
    if (!/^[A-Za-z0-9_-]{1,40}$/.test(key) || !label || rows.some(row => row.key === key)) continue
    rows.push({key,label,description:providerShown(opt.description,300),default:opt.default === true,confirm:providerShown(opt.confirm,300),
      labels:providerWords(opt.labels,60),descriptions:providerWords(opt.descriptions,300),confirms:providerWords(opt.confirms,300),
      filtersModels:opt.filtersModels === true,placement:opt.placement === 'top' ? 'top' : undefined})
  }
  return rows
}
const providerOptionValues = id => {
  const values = {}
  for (const option of providerOptionRows(providerAuth(id)?.hooks.auth)) {
    const typed = providerScope?.provider === id ? providerScope.typed?.[option.key] : undefined
    const value = typeof typed === 'boolean' ? typed : providerChoices?.[id]?.[option.key]
    values[option.key] = typeof value === 'boolean' ? value : option.default
  }
  return values
}
const providerInput = () => ({
  client:providerClient(),
  project:{id:'magpie',worktree:'/package',time:{created:Date.now()}},
  directory:'/package',
  worktree:'/package',
  experimental_workspace:{register() {}},
  serverUrl:new URL('http://127.0.0.1:4096'),
  $:async () => { throw new Error('iOS bundled provider shell is unsupported') },
  magpie:{account:providerAccount,option:(id,key) => providerOptionValues(id)[key] ?? providerOptions[key],options:id => id ? providerOptionValues(id) : {...providerOptions},checkinActionRequired:true,cardActions:true}
})
const providerAuth = id => providerHooks.find(row => row.hooks?.auth?.provider === id)
const providerHook = id => providerHooks.find(row => row.hooks?.provider?.id === id)
const providerMetadata = id => {
  const row = providerAuth(id), auth = row?.hooks?.auth || {}
  const hook = providerHook(id)?.hooks?.provider || {}
  const cfg = providerConfig?.provider?.[id] || {}
  return {id, name:hook.name || cfg.name || id, npm:hook.npm || cfg.npm || '', api:hook.api || cfg.api || '', website:hook.website || cfg.website || '', single:auth.single === true, auth, hook, cfg, spec:row?.spec || providerSpec}
}
async function providerInit(payload = {}) {
  providerSpec = String(payload.spec || '')
  providerOptions = {...(payload.options || {})}
  providerChoices = payload.choices || {}
  const initial = payload.config && typeof payload.config === 'object' ? structuredClone(payload.config) : {}
  if (!initial.provider) initial.provider = {}
  providerConfig = initial
  providerHooks = []
  const input = providerInput()
  const def = api.default ?? api
  const direct = def && typeof def === 'object' && (def.auth?.provider || def.provider?.id) ? [def] : []
  if (direct.length) providerHooks.push({hooks:direct[0],spec:providerSpec})
  for (const factory of direct.length && def === api ? [] : providerFactories()) {
    const hooks = await factory(input, providerOptions)
    if (hooks && typeof hooks === 'object') providerHooks.push({hooks,spec:providerSpec})
  }
  for (const row of providerHooks) if (typeof row.hooks.config === 'function') await row.hooks.config(providerConfig)
  return [...new Set(providerHooks.map(row => row.hooks?.auth?.provider).filter(id => typeof id === 'string' && id.length > 0))]
}
const providerSignInMethods = auth => (Array.isArray(auth?.methods) ? auth.methods : []).filter(method => method?.type === 'api' || method?.type === 'oauth')
const providerMethods = auth => providerSignInMethods(auth).map(method => ({
  type:String(method?.type || ''), label:String(method?.label || ''), labels:method?.labels,
  placeholder:method?.placeholder,
  keyless:method?.type === 'api' && typeof method.authorize === 'function' && method.keyless === true,
  keyAsked:method?.type === 'api' && typeof method.authorize === 'function' && Array.isArray(method.prompts) && method.prompts.some(p => p?.type === 'password')
}))
const providerModels = (models, provider) => Object.entries(models || {}).filter(([, model]) => model && model.status !== 'deprecated').map(([key, model]) => {
  const api = typeof model.api === 'object' && model.api ? model.api : {}
  const limit = model.limit || {}
  const capabilities = model.capabilities || {}
  const input = capabilities.input || {}
  const output = capabilities.output || {}
  const modelId = String(model.id || key)
  return {
    id:modelId, name:String(model.name || modelId), npm:api.npm || provider.npm || '', url:api.url || '', apiId:api.id || modelId,
    context:Number(limit.context || 0), input:Number(limit.input || 0), output:Number(limit.output || 0),
    reasoning:capabilities.reasoning === true, image:input.image === true, imageSaid:typeof input.image === 'boolean',
    inputs:Object.keys(input).filter(kind => input[kind] === true), outputs:Object.keys(output).filter(kind => output[kind] === true),
    inputsSaid:Object.keys(input).length > 0, outputsSaid:Object.keys(output).length > 0,
    variants:Object.keys(model.variants || {}), free:model.free === true, cost:model.cost,
    temperature:typeof model.temperature === 'boolean' ? model.temperature : undefined,
    released:model.release_date || '', fast:model.fast === true, tag:typeof model.tag === 'string' ? model.tag : '',
    also:Array.isArray(model.also) ? model.also : [], former:Array.isArray(model.former) ? model.former : []
  }
})
async function providerList(payload = {}) {
  const rows = []
  for (const id of [...new Set(providerHooks.map(row => row.hooks?.auth?.provider).filter(v => typeof v === 'string' && v))]) {
    const provider = providerMetadata(id)
    const methodRows = providerMethods(provider.auth)
    const auth = payload.providerAuths?.[id] || {}
    const account = payload.providerAccounts?.[id] || ''
    const cfg = provider.cfg
    let models = cfg.models || provider.hook.models || {}
    const local = Array.isArray(payload.local) && payload.local.includes(id)
    const stopped = (Array.isArray(payload.off) && payload.off.includes(id)) || (local && (!account || provider.hook.localModels !== true))
    const other = Array.isArray(payload.only) && !payload.only.includes(providerSpec) && !payload.with?.includes(id) && !payload.ask?.includes(id)
    let fellBack = stopped || other
    if (typeof models === 'function') models = {}
    if (!stopped && !other && typeof provider.hook.models === 'function') {
      const refresh = Array.isArray(payload.refresh) && payload.refresh.includes(id)
      const proxy = payload.proxies?.[id]?.[account] ?? payload.proxies?.[id]?.[''] ?? payload.proxy ?? ''
      mobileFetchProxy = String(proxy || '')
      providerScope = {provider:id,authAccount:account,auth,typed:refresh ? payload.typed?.[id] : undefined}
      try {
        if (!local) await providerFresh(provider)
        const result = await providerDetails(provider,false,local ? {local:true} : refresh ? {refresh:true} : {})
        models = result.info.models
        fellBack = result.fellBack
      } finally {
        providerScope = payload
        mobileFetchProxy = ''
      }
    }
    const a = provider.auth, renews = typeof a.refresh === 'function' && a.keepAlive !== false
    const limit = value => Number.isInteger(value) && value > 0 ? Math.min(value,1000) : 0
    rows.push({
      fellBack, quiet:stopped || other, listError:fellBack && !stopped && !other ? '插件未能获取服务商模型列表' : '',
      id, spec:provider.spec, name:provider.name, npm:provider.npm, api:provider.api, website:providerWebURL(provider.website),
      keysUrl:providerWebURL(a.keysUrl,true) || providerWebURL(cfg.keysUrl,true),
      methods:methodRows, single:provider.single, usage:typeof a.usage === 'function', usageCmdOnly:a.usageCmdOnly === true,
      checkin:typeof a.checkin === 'function', calls:typeof a.calls === 'function',actions:typeof a.action === 'function' && typeof a.usage === 'function',
      renews,renewLead:renews ? providerInteger(providerLead(a)) : 0,rotating:a.rotating === true,options:providerOptionRows(a),
      importable:typeof a.import === 'function',importFrom:providerShown(a.importFrom,300),importFroms:providerWords(a.importFroms,300),
      maxConcurrency:limit(a.maxConcurrency),maxAccounts:limit(a.maxAccounts),decide:cfg.decide === true,searches:cfg.searches === true,
      deferredTools:cfg.deferredTools === true,passthrough:cfg.passthrough === true,compaction:cfg.compaction === true,seals:cfg.seals === true,
      models:providerModels(models, provider)
    })
  }
  return rows
}
const providerLoaderInfo = provider => {
  const {id,name,npm,api,website,cfg,hook} = provider
  const models = cfg.models || (typeof hook.models === 'object' ? hook.models : {})
  return structuredClone({id,name,npm,api,website,source:'config',env:cfg.env || [],models,options:cfg.options || {}})
}
const providerLoader = async provider => {
  if (typeof provider.auth.loader !== 'function' || !providerScope?.auth?.type) return {}
  return await provider.auth.loader(async () => providerCurrentAuth(provider.id),providerLoaderInfo(provider)) || {}
}
let providerLoadCache = null
async function providerLoad(payload = {}) {
  mobileFetchProxy = String(payload.proxy || '')
  const provider = providerMetadata(payload.provider)
  if (!provider.auth.provider) throw new Error('provider auth hook is unavailable')
  providerLoadCache = null
  await providerFresh(provider)
  const result = await providerLoader(provider)
  if (payload.fetchPair && typeof result.fetch === 'function') providerLoadCache = {provider:provider.id, account:String(payload.authAccount || payload.account || ''), result}
  const apiKey = result.apiKey || (payload.auth?.type === 'api' ? payload.auth.key : '') || ''
  const headers = mobileHeaderEntries(result.headers)
  return {baseURL:typeof result.baseURL === 'string' ? result.baseURL : '', apiKey:String(apiKey), headers, fetch:typeof result.fetch === 'function'}
}
async function providerFetch(payload = {}) {
  mobileFetchProxy = String(payload.proxy || '')
  const provider = providerMetadata(payload.provider)
  const account = String(payload.authAccount || payload.account || '')
  let result = providerLoadCache?.provider === provider.id && providerLoadCache?.account === account ? providerLoadCache.result : null
  providerLoadCache = null
  if (!result) result = await providerLoader(provider)
  if (typeof result?.fetch !== 'function') return {response:null}
  const input = payload.fetchRequest || {}
  const requestHeaders = new MobileHeaders(result.headers)
  for (const [key, value] of Object.entries(input.headers || {})) requestHeaders.set(key, value)
  const method = String(input.method || 'POST')
  const init = {method, headers:requestHeaders, signal:providerSignal()}
  if (method !== 'GET' && method !== 'HEAD') {
    if (input.bodyBase64) init.body = Buffer.from(mobileIO('base64Decode', input.bodyBase64, 'base64'), 'hex')
    else if (input.body) init.body = String(input.body)
  }
  const response = await result.fetch(String(input.url || result.baseURL || provider.api || ''), init)
  try {
    if (!response || typeof response.status !== 'number' || !response.headers || typeof response.arrayBuffer !== 'function') throw new Error('provider loader fetch returned an invalid response')
    const bytes = new Uint8Array(await response.arrayBuffer())
    const bodyBase64 = mobileIO('base64Encode', mobileHex(bytes), 'base64')
    return {response:{status:response.status,statusText:String(response.statusText || ''),url:String(response.url || input.url || ''),headers:mobileHeaderEntries(response.headers),bodyBase64}}
  } catch (error) {
    mobileIO('failure','invalid loader response','loader_response')
    throw error
  }
}
const providerText = value => typeof value === 'string' ? value : ''
const providerShown = (value, limit) => providerText(value).trim().slice(0,limit)
const providerNumber = value => Number.isFinite(value) ? Math.max(0,value) : 0
const providerInteger = value => Math.min(Number.MAX_SAFE_INTEGER, Math.round(providerNumber(value)))
const providerDate = (value, seconds = false) => {
  const time = typeof value === 'number' ? value * (seconds && value < 1e11 ? 1000 : 1) : Date.parse(providerText(value))
  return Number.isFinite(time) && Math.abs(time) <= 8640000000000000 && (seconds || time > 0) ? new Date(time).toISOString() : ''
}
const providerWords = (map, limit) => {
  if (!map || typeof map !== 'object' || Array.isArray(map)) return undefined
  const items = Object.entries(map).map(([lang,text]) => [lang.trim(),providerShown(text,limit)]).filter(([lang,text]) => lang && lang.length <= 16 && text)
  return items.length ? Object.fromEntries(items.slice(0,16)) : undefined
}
const providerWebURL = (value, keys = false) => {
  const raw = providerText(value).trim()
  if (!raw || raw.length > 2048 || !/^https?:\/\//i.test(raw) || /[\\\s]/.test(raw) || raw.split('/')[2].includes('@')) return ''
  try {
    const url = new URL(raw)
    return url.hostname && (url.protocol === 'https:' || keys && url.protocol === 'http:') ? url.href : ''
  } catch { return '' }
}
const providerSignInState = value => ['expired','kept','renewed'].includes(value) ? value : ''
const providerTellSignIn = value => {
  if (providerSignInState(value) && providerScope?.authAccount) mobileIO('providerSignIn',providerScope.provider,providerScope.authAccount,value)
}
const providerLead = auth => Number.isFinite(auth.refreshLead) && auth.refreshLead >= 0 ? Math.min(auth.refreshLead,86400000) : 300000
const providerRenewals = new Map()
const providerCards = new Map()
const providerIdentity = auth => JSON.stringify([auth?.type,auth?.key,auth?.access,auth?.refresh])
const providerFresh = async (provider, background = false) => {
  const auth = provider.auth, stored = providerCurrentAuth(provider.id), key = providerScope.authAccount
  const expires = Number(stored?.expires)
  const result = {due:false,renewed:false,waiting:false,gone:false,error:''}
  if (!key || stored?.type !== 'oauth' || typeof auth.refresh !== 'function' || background && auth.keepAlive === false || !Number.isFinite(expires) || expires <= 0 || Date.now() < expires - providerLead(auth)) return result
  result.due = true
  const identity = providerIdentity(stored)
  const last = providerRenewals.get(key)
  const previous = last?.identity === identity ? last : undefined
  if (previous && !previous.pending && (previous.gone || Date.now() < previous.retry)) return {...result,waiting:true,gone:previous.gone,error:previous.error}
  let pending = previous?.pending
  try {
    const fields = pending || await auth.refresh(structuredClone(stored),provider.id)
    signal.throwIfAborted()
    if (!fields || typeof fields !== 'object' || Array.isArray(fields)) throw new Error('invalid response')
    const next = {...stored,...fields,type:stored.type}
    if (providerIdentity(next) === identity && next.expires === stored.expires) throw new Error('invalid response')
    pending = fields
    await providerClient().auth.set({path:{id:provider.id},body:next})
    providerRenewals.delete(key)
    result.renewed = true
    providerLoadCache = null
  } catch (error) {
    signal.throwIfAborted()
    const count = (previous?.count || 0) + 1
    result.gone = error?.signIn === 'expired'
    result.error = result.gone ? '服务商拒绝续期，请重新登录' : '服务商续期未完成'
    providerRenewals.set(key,{identity,count,pending,retry:Date.now()+Math.min(30000 * 2 ** Math.min(count-1,20),1800000),gone:result.gone,error:result.error})
    if (result.gone) providerTellSignIn('expired')
  }
  return result
}
async function providerDetails(provider, strict = false, hints = {}) {
  const info = providerLoaderInfo(provider)
  let refused = '', fellBack = false
  if (typeof provider.hook.models === 'function') {
    try {
      const models = await provider.hook.models(structuredClone(info), {auth:providerCurrentAuth(provider.id), signal:providerSignal(), ...hints})
      if (models && typeof models === 'object') info.models = models
      fellBack = models?.[Symbol.for('magpie.fellBack')] === true || hints.local && !Object.keys(models || {}).length || false
    } catch (error) {
      signal.throwIfAborted()
      providerTellSignIn(error?.signIn)
      if (error?.signIn === 'expired') refused = '服务商拒绝登录，请重新登录'
      if (strict && !refused) throw error
      fellBack = true
    }
  }
  return {info:structuredClone(info),refused,fellBack}
}
async function providerCheckin(provider, getAuth, info) {
  let r
  try {
    r = await provider.auth.checkin(getAuth,info) ?? {}
  } catch (error) {
    providerTellSignIn(error?.signIn)
    throw error
  }
  providerTellSignIn(r.signIn)
  const until = providerDate(r.until)
  const message = providerText(r.message).slice(0,300)
  if (!['claimed','done','ineligible','inactive','captcha','action_required','failed'].includes(r.outcome)) {
    const said = r.outcome == null ? 'no outcome' : typeof r.outcome === 'string' ? JSON.stringify(r.outcome.slice(0,80)) : 'an invalid outcome'
    return {outcome:'failed',credit:0,streak:0,message:`the plugin answered ${said}${message ? ': '+message : ''}`.slice(0,300),until}
  }
  return {outcome:r.outcome,credit:providerNumber(r.credit),streak:providerInteger(r.streak),message,until}
}
function providerActions(provider, items) {
  const actions = []
  if (typeof provider.auth.action === 'function' && Array.isArray(items)) {
    for (const item of items) {
      const id = providerText(item?.id), label = providerShown(item?.label,40)
      if (!/^[a-z0-9_-]{1,40}$/.test(id) || !label || actions.some(row => row.id === id)) continue
      actions.push({id,label,confirm:providerShown(item.confirm,300),labels:providerWords(item.labels,40),confirms:providerWords(item.confirms,300)})
      if (actions.length === 4) break
    }
  }
  providerCards.set(providerScope.authAccount,{identity:providerIdentity(providerScope.auth),ids:actions.map(row => row.id)})
  return actions
}
async function providerUsage(provider,getAuth,info,payload) {
  const opts = {signal:providerSignal()}
  for (const key of ['asked','timed','usageCmdOnly','printOnly']) if (payload[key] === true) opts[key] = true
  const u = await provider.auth.usage(getAuth,info,opts) ?? {}
  const when = value => providerDate(value,true)
  const ids = list => Array.isArray(list) ? list.filter(item => typeof item === 'string') : []
  const text = providerText, num = providerNumber
  const r = u.resets
  return {
    notRead:u.notRead === true,kind:['subscription','plan','balance'].includes(u.kind) ? u.kind : '',
    plan:text(u.plan),until:when(u.until),renew:['auto','off'].includes(u.renew) ? u.renew : '',balance:text(u.balance),error:text(u.error),user:text(u.user),signIn:providerSignInState(u.signIn),
    resets:r && typeof r === 'object' ? {
      count:providerInteger(r.count),until:when(r.until),byWindow:!!r.byWindow,fiveHour:providerInteger(r.fiveHour),weekly:providerInteger(r.weekly),team:!!r.team,
      each:(Array.isArray(r.each) ? r.each : []).filter(x => x && typeof x === 'object').map(x => {
        const id = text(x.id).trim()
        return {id:id.length <= 200 ? id : '',until:when(x.until),window:['fiveHour','weekly'].includes(x.window) ? x.window : ''}
      })
    } : null,
    windows:(Array.isArray(u.windows) ? u.windows : []).map(w => ({
      name:text(w?.name),used:w?.used == null ? null : num(w.used),resetsAt:when(w?.resetsAt),startsAt:when(w?.startsAt),resetSecs:providerInteger(w?.resetSecs),
      display:text(w?.display),amount:num(w?.amount),limit:num(w?.limit),unit:text(w?.unit),span:num(w?.span),model:text(w?.model),models:ids(w?.models),notModels:ids(w?.notModels),
      family:text(w?.family),pool:text(w?.pool),aside:!!w?.aside,runsOutAt:when(w?.runsOutAt),runsOut:num(w?.runsOut),outlasts:num(w?.outlasts),credits:!!w?.credits,free:!!w?.free,
      balance:Number.isFinite(w?.balance) ? num(w.balance) : null,balanceText:text(w?.balanceText),marker:Number.isFinite(w?.marker) ? Math.min(100,num(w.marker)) : null
    })),
    actions:providerActions(provider,u.actions)
  }
}
async function providerAccountMethod(op,payload) {
  const provider = providerMetadata(payload.provider), auth = provider.auth
  const key = payload.authAccount, getAuth = async () => providerCurrentAuth(provider.id)
  if (!auth.provider || !key || !providerCurrentAuth(provider.id)) throw new Error('not signed in')
  if (op === 'providerKeepSignedIn') return providerFresh(provider,true)
  if ((op === 'providerCheckin' && typeof auth.checkin !== 'function') || (op === 'providerUsage' && typeof auth.usage !== 'function') || (op === 'providerCalls' && typeof auth.calls !== 'function') || (op === 'providerAction' && (typeof auth.action !== 'function' || typeof auth.usage !== 'function'))) throw new Error('unsupported provider operation')
  await providerFresh(provider)
  const {info,refused} = await providerDetails(provider,op === 'providerCheck')
  signal.throwIfAborted()
  if (op === 'providerCheckin') return providerCheckin(provider,getAuth,info)
  if (op === 'providerUsage') return providerUsage(provider,getAuth,info,payload)
  if (op === 'providerCheck') {
    if (typeof auth.loader === 'function') await auth.loader(getAuth,structuredClone(info))
    const usage = typeof auth.usage === 'function' ? await providerUsage(provider,getAuth,structuredClone(info),{}) : null
    return {models:Object.keys(info.models),usage,refused}
  }
  if (op === 'providerCalls') {
    const result = await auth.calls(getAuth,info,{since:Number(payload.since)||0,own:true,signal:providerSignal()})
    const n = providerInteger
    return {calls:(Array.isArray(result?.calls) ? result.calls : []).filter(c => providerText(c?.rid) && providerNumber(c?.t)>0).map(c => ({
      rid:c.rid,t:n(c.t),model:providerText(c.model),in:n(c.in),out:n(c.out),cache_read:n(c.cache_read),cache_write:n(c.cache_write),
      cost:Number.isFinite(c.cost) && c.cost >= 0 ? c.cost : null,session:providerText(c.session),own:c.own === true
    }))}
  }
  if (op === 'providerAction') {
    const id = payload.id
    if (providerCards.get(key)?.identity !== providerIdentity(providerScope.auth)) await providerUsage(provider,getAuth,structuredClone(info),{})
    if (!providerCards.get(key)?.ids.includes(id)) throw new Error('unknown card action')
    const result = await auth.action(getAuth,info,{id,signal:providerSignal()})
    return {message:providerText(result?.message).slice(0,300),messages:providerWords(result?.messages,300),url:providerWebURL(result?.url)}
  }
  throw new Error('unsupported provider operation')
}
async function providerImportFiles(payload) {
  const {auth,single} = providerMetadata(payload.provider)
  if (typeof auth.import !== 'function') throw new Error('unsupported provider import')
  const got = await auth.import(payload.texts.filter(text => typeof text === 'string' && text.trim()),{signal})
  signal.throwIfAborted()
  const results = (Array.isArray(got) ? got : got ? [got] : []).slice(0,100).map(row => {
    const user = providerText(row?.accountId ?? row?.metadata?.email ?? row?.email).slice(0,200)
    return {user,record:row?.type === 'success' ? row : {type:'failed',error:providerText(row?.error)}}
  })
  return {single,results}
}
const providerSessions = new Map()
const providerApplies = (prompt, inputs) => {
  if (prompt.when) {
    const value = inputs[prompt.when.key]
    if (value === undefined) return false
    const equal = value === prompt.when.value
    if (prompt.when.op === 'eq' ? !equal : equal) return false
  }
  return typeof prompt.condition !== 'function' || prompt.condition(inputs)
}
async function providerPrompt(payload = {}) {
  const provider = providerMetadata(payload.provider)
  const index = Number(payload.method || 0)
  const method = providerSignInMethods(provider.auth)[index]
  if (!method) throw new Error('no sign-in method')
  const inputs = payload.inputs || {}
  if (typeof method.ask === 'function') return {prompt:(await method.ask(inputs)) || null}
  for (const prompt of method.prompts || []) {
    if (Object.prototype.hasOwnProperty.call(inputs, prompt.key) || !providerApplies(prompt, inputs)) continue
    return {prompt:{type:prompt.type,key:prompt.key,message:prompt.message,messages:prompt.messages,placeholder:prompt.placeholder || '',options:prompt.type === 'select' ? (prompt.options || []).map(option => ({label:option.label,value:option.value,hint:option.hint || '',labels:option.labels,hints:option.hints})) : undefined}}
  }
  return {prompt:null}
}
async function providerValidate(payload = {}) {
  const provider = providerMetadata(payload.provider)
  const method = providerSignInMethods(provider.auth)[Number(payload.method || 0)]
  const prompt = method?.prompts?.find(item => item.key === payload.key)
  const result = typeof prompt?.validate === 'function' ? await prompt.validate(String(payload.value || '')) : null
  return {error:result ? '插件未通过输入校验，请检查格式后重试' : null}
}
function providerReleaseResources(servers, keys) {
  for (const serverID of servers || []) {
    const registered = mobileHttpServers.get(serverID)
    if (registered) registered.server.close()
  }
  for (const keyID of keys || []) {
    mobileIO('rsaForget',keyID)
    mobileCryptoKeyIDs.delete(keyID)
  }
}
function providerPruneSessions() {
  const now = Date.now()
  for (const [id, session] of providerSessions) {
    if (now - session.created > 600000) {
      providerSessions.delete(id)
      providerReleaseResources(session.servers,session.cryptoKeys)
    }
  }
  if (providerSessions.size >= 16) throw new Error('too many pending sign-ins')
}
const providerAuthContext = payload => ({signal:new AbortController().signal,...(payload.againAuth?.type ? {account:structuredClone(payload.againAuth)} : {})})
async function providerAuthorize(payload = {}) {
  providerPruneSessions()
  mobileFetchProxy = String(payload.proxy || '')
  const provider = providerMetadata(payload.provider)
  const index = Number(payload.method || 0)
  const method = providerSignInMethods(provider.auth)[index]
  if (!method || method.type !== 'oauth' || typeof method.authorize !== 'function') throw new Error('not an oauth method')
  const inputs = method.prompts?.length || typeof method.ask === 'function' ? payload.inputs || {} : undefined
  const previousServers = new Set(mobileHttpServers.keys())
  const previousKeys = new Set(mobileCryptoKeyIDs)
  const callbackServers = () => [...mobileHttpServers.keys()].filter(id => id !== mobilePageServer && !previousServers.has(id))
  const newKeys = () => [...mobileCryptoKeyIDs].filter(id => !previousKeys.has(id))
  let registered = false
  try {
    const result = await method.authorize(inputs, providerAuthContext(payload))
    let response
    try {
      if (result?.type === 'failed') return {ok:false,error:String(result.error?.message || result.error || '').slice(0,2048)}
      if (!result || typeof result.callback !== 'function') return {ok:false,error:'no callback'}
      response = {ok:true,url:String(result.url || ''),instructions:String(result.instructions || ''),method:result.method === 'code' ? 'code' : 'auto',opened:result.opened === true}
    } catch {
      throw new Error('invalid authorization response')
    }
    const session = mobileIO('uuid')
    providerSessions.set(session,{provider:provider.id,index,authorization:result,servers:callbackServers(),cryptoKeys:newKeys(),created:Date.now()})
    registered = true
    return {...response,session}
  } finally {
    if (!registered) providerReleaseResources(callbackServers(),newKeys())
  }
}
async function providerDispatchHTTP(serverID, raw) {
  const registered = mobileHttpServers.get(serverID)
  if (!registered) return
  const event = JSON.parse(raw)
  const request = {
    url:String(event.url || '/'), method:String(event.method || 'GET'), headers:event.headers || {},
    on(name, callback) {
      if (name === 'data' && event.body) callback(Buffer.from(String(event.body)))
      if (name === 'end') callback()
      return this
    },
    [Symbol.asyncIterator]() {
      let body=event.body
      return {next(){if(!body) return Promise.resolve({done:true});const value=Buffer.from(body);body='';return Promise.resolve({done:false,value})}}
    },
    setEncoding() { return this }
  }
  let headers = {}, body = '', ended = false
  const response = {
    statusCode:200,
    setHeader(name,value) { headers[String(name)] = String(value); return this },
    writeHead(code, values = {}) { this.statusCode = Number(code); headers = {...headers,...values}; return this },
    write(value) { body += Buffer.isBuffer(value) ? value.toString() : String(value); return true },
    end(value = '') {
      if (ended) return this
      if (value != null) body += Buffer.isBuffer(value) ? value.toString() : String(value)
      mobileIO('httpRespond',serverID,String(event.id),String(response.statusCode),JSON.stringify(headers),body)
      ended = true
      return this
    }
  }
  try {
    await registered.handler(request,response)
  } catch (error) {
    if (!ended) { response.statusCode = 500; headers = {}; body = 'Callback failed'; response.end() }
    throw error
  }
  if (!ended) response.end()
  return response.statusCode
}
let mobilePageRegistering = false
async function mobilePageCallback(payload) {
  const registered = mobileHttpServers.get(payload.server)
  if (!registered || payload.server === mobilePageServer) throw new Error('No page listener')
  const event = JSON.parse(payload.raw)
  const query = new URL(event.url, 'http://localhost').searchParams
  mobilePageRegistering = payload.register === true
  let status
  try {
    status = await providerDispatchHTTP(payload.server,payload.raw)
  } finally {
    mobilePageRegistering = false
  }
  if (status >= 200 && status < 300 && query.get('state') && (query.get('code') || query.get('error'))) registered.server.close()
}
async function providerCallback(payload = {}) {
  mobileFetchProxy = String(payload.proxy || '')
  const id = String(payload.session || '')
  const session = providerSessions.get(id)
  if (!session) throw new Error('no such sign-in')
  providerSessions.delete(id)
  const code = session.authorization.method === 'code' ? String(payload.code || '') : undefined
  try {
    signal.throwIfAborted()
    const controller = new AbortController()
    const callback = Promise.resolve().then(() => session.authorization.callback(code,{signal:controller.signal}))
    let settled = false
    callback.then(() => { settled = true }, () => { settled = true })
    while (!settled) {
      if (signal.aborted) {
        controller.abort()
        throw mobileAbortError()
      }
      for (const serverID of session.servers) {
        const raw = mobileIO('httpPoll',serverID)
        if (raw) await providerDispatchHTTP(serverID,raw)
      }
      if (!settled) await new Promise(resolve => setTimeout(resolve,25))
    }
    const result = await callback
    return result && typeof result === 'object' ? result : {type:'failed',error:'sign-in returned no result'}
  } finally {
    providerReleaseResources(session.servers,session.cryptoKeys)
  }
}
function providerSelectedAnswers(method, inputs, metadata) {
  const result = {...(metadata || {})}
  for (const [key, value] of Object.entries(inputs || {})) {
    if (method.prompts?.some(prompt => prompt?.key === key && prompt.type === 'select')) result[key] = value
  }
  return result
}
async function providerAPIKey(payload = {}) {
  mobileFetchProxy = String(payload.proxy || '')
  const provider = providerMetadata(payload.provider)
  const index = Number(payload.method || 0)
  const method = providerSignInMethods(provider.auth)[index]
  if (!method || method.type !== 'api') throw new Error('not an API key method')
  if (typeof method.authorize !== 'function') return {type:'success',key:String(payload.key || ''),metadata:providerSelectedAnswers(method,payload.inputs)}
  const result = await method.authorize(payload.inputs || {}, providerAuthContext(payload))
  if (!result || typeof result !== 'object') return {type:'failed',error:'API key authorization returned no result'}
  return {...result,metadata:providerSelectedAnswers(method,payload.inputs,result.metadata)}
}
async function providerInfo(payload = {}) {
  const provider = providerMetadata(payload.provider)
  return {id:provider.id,single:provider.single,methods:providerMethods(provider.auth)}
}
async function providerSetOptions(payload = {}) {
  providerChoices = payload.options && typeof payload.options === 'object' ? payload.options : {}
  providerLoadCache = null
  return true
}

export async function mobile(op, payload = {}) {
  resetMobileTimers()
  resetMobileSockets()
  try {
    return await mobileInvoke(op, payload)
  } finally {
    resetMobileTimers()
    resetMobileSockets()
  }
}

async function mobileInvoke(op, payload) {
  if (!op.startsWith('provider')) return mobileDispatch(op,payload)
  providerScope = payload
  mobileFetchProxy = String(payload?.proxy || '')
  try {
    return await mobileDispatch(op,payload)
  } catch (error) {
    try { mobileIO('failure',String(error?.name || '') + ' ' + String(error?.message || error || '').slice(0,2048)) } catch {}
    throw new Error('Provider operation failed')
  } finally {
    const controller = providerController
    providerController = null
    providerScope = null
    mobileFetchProxy = ''
    if (controller && signal.aborted) controller.abort()
  }
}

async function mobileDispatch(op, payload = {}) {
  if (op === 'workerHTTP' && workerArgs) return providerDispatchHTTP(payload.server,payload.raw)
  if (op === 'moduleCallback') return mobilePageCallback(payload)
  if (op === 'moduleHTTP') return mobilePageDispatch(payload)
  if (op === 'providerInit') { mobilePagePort = Number(payload.servicePort || 0); return providerInit(payload) }
  if (op === 'providerOptions') return providerSetOptions(payload)
  if (op === 'providerInfo') return providerInfo(payload)
  if (op === 'providerList') return providerList(payload)
  if (op === 'providerLoad') return providerLoad(payload)
  if (op === 'providerFetch') return providerFetch(payload)
  if (op === 'providerAPIKey') return providerAPIKey(payload)
  if (op === 'providerPrompt') return providerPrompt(payload)
  if (op === 'providerValidate') return providerValidate(payload)
  if (op === 'providerAuthorize') return providerAuthorize(payload)
  if (op === 'providerCallback') return providerCallback(payload)
  if (op === 'providerImportFiles') return providerImportFiles(payload)
  if (op === 'providerCancel') {
    const session = providerSessions.get(payload.session)
    if (!session) return null
    providerSessions.delete(payload.session)
    try {
      if (typeof session.authorization.cancel === 'function') await session.authorization.cancel()
    } finally {
      providerReleaseResources(session.servers,session.cryptoKeys)
    }
    return null
  }
  if (op === 'providerReload') {
    providerLoadCache = null
    for (const cache of [providerCards,providerRenewals]) {
      for (const key of cache.keys()) if (payload.account ? key === payload.account : key === payload.provider || key.startsWith(payload.provider+'#')) cache.delete(key)
    }
    return null
  }
  if (['providerCheckin','providerUsage','providerCalls','providerAction','providerCheck','providerKeepSignedIn'].includes(op)) return providerAccountMethod(op,payload)
  if (op.startsWith('provider')) throw new Error('unsupported provider operation')
  if (op === 'describe') return ['onRequest','onResponse','onSignIn'].filter(name => typeof hook(name) === 'function')
  if (op === 'list') return tools(payload.options)
  if (op === 'tool') {
    await tools(payload.options)
    const item = toolTable[payload.name]
    if (!item) throw new Error('工具不可用')
    const {args, agent} = payload
    const {def, schema} = item
    for (const [key, prop] of Object.entries(schema.properties || {})) {
      if (args[key] === undefined && 'default' in prop) args[key] = prop.default
      const value = args[key]
      if (value === undefined && !schema.required?.includes(key)) continue
      if (prop.type === 'array' ? !Array.isArray(value) : prop.type === 'integer' ? !Number.isInteger(value) : prop.type && typeof value !== prop.type) throw new Error('参数类型无效')
      if (prop.enum && !prop.enum.includes(value)) throw new Error('参数值无效')
    }
    const out = await def.execute(args, {agent, abort:signal, metadata(){}, sessionID:'', messageID:''})
    return {text:typeof out === 'string' ? out : typeof out?.output === 'string' ? out.output : JSON.stringify(out)}
  }
  if (op === 'onRequest') {
    if (typeof hook(op) !== 'function') return {skip:true}
    context = attach({...payload.info, options:payload.options, state:{}})
    const body = await hook(op)(payload.body, context)
    return {changed:body !== undefined, body, observe:typeof hook('onResponse') === 'function'}
  }
  if (op === 'onResponse') {
    Object.assign(context, {success:payload.success, request:payload.request})
    await hook(op)(payload.reply, context)
  } else if (typeof hook('onSignIn') === 'function') {
    await hook('onSignIn')(payload.event, attach({options:payload.options}))
  }
  return true
}
