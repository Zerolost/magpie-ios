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
