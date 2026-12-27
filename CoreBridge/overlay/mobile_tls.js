const mobileTLS = (() => {
  const states = new WeakMap()
  const wrapped = new WeakSet()
  const allowed = new Set(['host', 'port', 'socket', 'servername', 'rejectUnauthorized', 'minVersion', 'maxVersion', 'ALPNProtocols', 'signal', 'timeout'])
  const failure = code => Object.assign(new Error('iOS plugin TLS: ' + code), { code })
  const unsupported = () => { throw failure('ENOTSUP') }
  function check(opts) {
    if (!opts || typeof opts !== 'object' || Array.isArray(opts) || Reflect.ownKeys(opts).some(k => !allowed.has(k))) unsupported()
    if (opts.rejectUnauthorized !== undefined && opts.rejectUnauthorized !== true) unsupported()
    if (opts.host !== undefined && opts.host !== 'localhost' && opts.host !== '127.0.0.1') unsupported()
    if (opts.port !== undefined && (!Number.isInteger(opts.port) || opts.port < 1 || opts.port > 65535)) unsupported()
    if (opts.timeout !== undefined && (!Number.isSafeInteger(opts.timeout) || opts.timeout < 0 || opts.timeout > 2147483647)) unsupported()
    if (opts.servername !== undefined && (typeof opts.servername !== 'string' || !opts.servername)) unsupported()
    if (opts.ALPNProtocols !== undefined && (!Array.isArray(opts.ALPNProtocols) || opts.ALPNProtocols.some(v => typeof v !== 'string'))) unsupported()
    for (const version of [opts.minVersion, opts.maxVersion]) {
      if (version !== undefined && version !== 'TLSv1.2' && version !== 'TLSv1.3') unsupported()
    }
    if (opts.signal !== undefined && typeof opts.signal?.addEventListener !== 'function') unsupported()
  }
  function advance(socket, operation, raw = '') {
    const s = states.get(socket)
    if (socket.destroyed) return
    if (s.timeout && (operation === 'input' || operation === 'write')) socket.setTimeout(s.timeout)
    const value = mobileIO('socketTLS', s.id, operation, raw)
    if (value.startsWith('!')) throw failure(value.slice(1))
    for (const event of JSON.parse(value) || []) {
      if (socket.destroyed) return
      switch (event.type) {
        case 'send': {
          const bytes = Buffer.from(event.data, 'hex')
          for (let i = 0; i < bytes.length; i += 16384) s.raw.write(bytes.subarray(i, i + 16384))
          break
        }
        case 'secure': {
          clearTimeout(s.handshake)
          s.secure = event
          s.queued = 0
          socket.authorized = true
          socket.secureConnecting = false
          socket.alpnProtocol = event.alpn || false
          for (const fn of s.pending.splice(0)) fn()
          socket.emit('secureConnect')
          break
        }
        case 'data': {
          const bytes = Buffer.from(event.data, 'hex')
          socket.bytesRead += bytes.length
          const chunk = socket.decoder ? socket.decoder.write(bytes) : bytes
          if (chunk.length) socket.emit('data', chunk)
          break
        }
        case 'end': {
          s.eof = true
          const tail = socket.decoder?.end()
          if (tail) socket.emit('data', tail)
          socket.emit('end')
          if (socket.writable) socket.end()
          break
        }
        case 'error':
          if (!s.secure) socket.authorizationError = event.data
          socket.destroy(failure(event.data))
          break
        default: throw failure('EPROTO')
      }
    }
  }
  class TLSSocket extends mobileNet.Socket {
    constructor(raw, options = {}) {
      super()
      check(options)
      if (!(raw instanceof mobileNet.Socket) || raw instanceof TLSSocket || raw.decoder || !raw.writable || !raw.readable) unsupported()
      const id = mobileSocketID(raw)
      if (!id || wrapped.has(raw)) unsupported()
      wrapped.add(raw)
      const { signal, timeout, minVersion, maxVersion, ALPNProtocols } = options
      const servername = options.servername ?? options.host ?? raw.remoteAddress
      const config = JSON.stringify({ servername, minVersion, maxVersion, ALPNProtocols })
      const s = { raw, id, pending: [], queued: 0, eof: false, ended: false, signal }
      states.set(this, s)
      this.encrypted = this.secureConnecting = true
      this.authorized = false
      this.authorizationError = null
      this.alpnProtocol = false
      this.servername = servername
      this.connecting = raw.connecting
      for (const key of ['remoteAddress', 'remotePort', 'remoteFamily', 'localAddress', 'localPort', 'localFamily']) this[key] = raw[key]
      const handle = (op, data) => {
        try { advance(this, op, data) } catch (error) { this.destroy(error) }
      }
      const start = () => {
        if (this.destroyed) return
        this.connecting = false
        this.emit('connect')
        handle('start', config)
      }
      s.abort = () => this.destroy(failure('ABORT_ERR'))
      s.handshake = setTimeout(() => this.destroy(failure('ERR_TLS_HANDSHAKE_TIMEOUT')), 10000)
      if (timeout) this.setTimeout(timeout)
      if (signal?.aborted) Promise.resolve().then(s.abort)
      else signal?.addEventListener('abort', s.abort, { once: true })
      raw.once('error', error => this.destroy(error))
      const receive = bytes => handle('input', mobileHex(bytes))
      raw.once('close', () => {
        wrapped.delete(raw)
        raw.removeListener('data', receive)
        if (!this.destroyed) this.destroy(s.eof ? undefined : failure('ECONNRESET'))
      })
      raw.on('data', receive)
      raw.once('end', () => { if (!s.eof) handle('eof') })
      if (raw.connecting) raw.once('connect', start)
      else Promise.resolve().then(start)
    }
    connect() { unsupported() }
    get writable() {
      const s = states.get(this)
      return !this.destroyed && !s.ended && s.raw.writable && s.id === mobileSocketID(s.raw)
    }
    get readable() {
      const s = states.get(this)
      return !this.destroyed && !s.eof && s.raw.readable && s.id === mobileSocketID(s.raw)
    }
    getProtocol() { return states.get(this).secure?.protocol ?? null }
    getCipher() {
      const info = states.get(this).secure
      return info ? { name: info.cipher, standardName: info.cipher, version: info.protocol } : null
    }
    setTimeout(ms, callback) {
      if (!Number.isSafeInteger(ms) || ms < 0 || ms > 2147483647) unsupported()
      const s = states.get(this)
      clearTimeout(s.timer)
      if (callback) this.once('timeout', callback)
      s.timeout = ms
      if (ms && !this.destroyed) s.timer = setTimeout(() => this.emit('timeout'), ms)
      return this
    }
    write(data, encoding, callback) {
      if (!this.writable) throw failure('ERR_STREAM_WRITE_AFTER_END')
      if (typeof encoding === 'function') { callback = encoding; encoding = undefined }
      if (callback !== undefined && typeof callback !== 'function') unsupported()
      if (typeof data !== 'string' && !(data instanceof Uint8Array)) unsupported()
      const bytes = Buffer.from(data, encoding)
      const s = states.get(this)
      if (bytes.length > 16384 || s.queued + bytes.length > 524288 || s.pending.length >= 512) throw failure('ENOBUFS')
      const send = () => {
        if (bytes.length) advance(this, 'write', mobileHex(bytes))
        this.bytesWritten += bytes.length
        if (callback) Promise.resolve().then(() => callback())
      }
      if (s.secure) send()
      else {
        s.queued += bytes.length
        s.pending.push(send)
      }
      return true
    }
    end(data, encoding, callback) {
      if (!this.writable) throw failure('ERR_STREAM_WRITE_AFTER_END')
      if (typeof data === 'function') { callback = data; data = undefined }
      if (typeof encoding === 'function') { callback = encoding; encoding = undefined }
      if (callback) this.once('finish', callback)
      if (data != null) this.write(data, encoding)
      const s = states.get(this)
      s.ended = true
      const finish = () => {
        advance(this, 'end')
        s.raw.end(() => this.emit('finish'))
      }
      if (s.secure) finish()
      else s.pending.push(finish)
      return this
    }
    destroy(error) {
      if (this.destroyed) return this
      const s = states.get(this)
      this.destroyed = true
      this.connecting = this.secureConnecting = false
      clearTimeout(s.handshake)
      clearTimeout(s.timer)
      s.signal?.removeEventListener('abort', s.abort)
      s.pending.length = 0
      s.raw.destroy()
      Promise.resolve().then(() => {
        if (error) this.emit('error', error)
        this.emit('close', !!error)
      })
      return this
    }
  }
  function connect(...args) {
    const callback = typeof args[args.length - 1] === 'function' ? args.pop() : undefined
    const port = typeof args[0] === 'number' ? args.shift() : undefined
    const host = typeof args[0] === 'string' ? args.shift() : undefined
    if (args.length > 1) unsupported()
    const opts = args.length ? args[0] : {}
    check(opts)
    const options = { ...opts, port: port ?? opts.port, host: host ?? opts.host }
    check(options)
    const raw = options.socket ?? mobileNet.connect(options.port, options.host ?? 'localhost')
    const socket = new TLSSocket(raw, options)
    if (callback) socket.once('secureConnect', callback)
    return socket
  }
  return Object.freeze({ connect, TLSSocket, DEFAULT_MIN_VERSION: 'TLSv1.2', DEFAULT_MAX_VERSION: 'TLSv1.3' })
})()
