import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {runInNewContext} from 'node:vm'

const source = readFileSync('build/core/source/internal/gui/assets/plugins.js','utf8')
const between = (start,end) => {
  const from = source.indexOf(start)
  const to = source.indexOf(end,from+1)
  assert.ok(from >= 0 && to > from)
  return source.slice(from,to)
}
const queue = []
const notices = []
const errors = []
const rows = []
const noop = () => {}
const a = {spec:'example'}
const b = {spec:'remaining'}
const before = {plugins:[a,b]}
const after = {plugins:[b]}
const window = {dispatchEvent:event => notices.push(event.type)}
const context = {
  window, Event:class { constructor(type) { this.type = type } }, performance, before,
  api(path) { return new Promise((resolve,reject) => queue.push({path,resolve,reject})) },
  statusErr:e => errors.push(e.message), draw:noop, merge:noop, askNPM:noop, askGit:noop,
  awaitNamed:noop, midway:()=>false, state:{}, view:'plugins', renderProviders:noop
}
const plugin = runInNewContext(`
  let mine=before,failed='',providers=null,backAt=0
  const busy=new Map(),heads={}
  ${between('  const loading =','  let editing =')}
  ${between('  const seen =','  const ghListing =')}
  ${between('  async function refresh(', '  // A plugin installed')}
  ${between('  async function act(', '  // Check for updates:')}
  ;({act,loadMine,rows:()=>mine.plugins})`,context)
context.draw = () => rows.push(plugin.rows().map(item=>item.spec).join(','))
const take = path => {
  const index = queue.findIndex(item=>item.path===path)
  assert.ok(index>=0,path)
  return queue.splice(index,1)[0]
}
const pending = plugin.loadMine()
const stale = take('plugins')
const deletion = plugin.act(a.spec,'remove',a)
take('plugins/remove').resolve(after)
await new Promise(resolve=>setImmediate(resolve))
assert.equal(rows.at(-1),b.spec)
assert.equal(queue.filter(item=>item.path==='plugins').length,0)
take('providers').reject(new Error('provider unavailable'))
await deletion
stale.resolve(before)
await pending
assert.equal(plugin.rows(),after.plugins)
assert.deepEqual(notices,['magpie-plugin-change'])
for (const [op,current] of [['remove',after],['batch-remove',{plugins:[]}]]) {
  const action = plugin.act(b.spec,op,b)
  take('plugins/'+op).reject(new Error('cleanup failure'))
  await new Promise(resolve=>setImmediate(resolve))
  take('plugins').resolve(current)
  await new Promise(resolve=>setImmediate(resolve))
  take('providers').resolve({plugins:[]})
  await action
  assert.equal(plugin.rows(),current.plugins)
  assert.equal(errors.at(-1),'cleanup failure')
}
const count = notices.length
const sibling = window.magpieRefreshInstalled()
take('plugins').resolve(before)
await sibling
assert.equal(plugin.rows(),before.plugins)
assert.equal(notices.length,count)
const unreadable = window.magpieRefreshInstalled()
take('plugins').reject(new Error('unreadable'))
await unreadable
assert.equal(plugin.rows(),before.plugins)
assert.equal(queue.length,0)
