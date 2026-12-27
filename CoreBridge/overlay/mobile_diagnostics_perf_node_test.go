package plugin

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func iosDiagnosticsPerfNode22(t *testing.T, directory string, args ...string) string {
	t.Helper()
	binary, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node 22 is required for this differential test")
	}
	version, err := exec.Command(binary, "--version").Output()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(version)), "v22.") {
		t.Skip("Node 22 is required for this differential test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node 22 reference failed: %v: %s", err, output)
	}
	return string(output)
}

func iosDiagnosticsPerfMain(t *testing.T, source string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	vm, err := mobileLoad(ctx, source, "")
	if err != nil {
		t.Fatalf("load diagnostics/perf_hooks main fixture: %v", err)
	}
	var result struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatalf("run diagnostics/perf_hooks main fixture: %v", err)
	}
	return result.Body
}

func iosDiagnosticsPerfWorker(t *testing.T, body string) string {
	t.Helper()
	root, _ := iosWorkerFixture(t, `const output=await (async()=>{`+body+`})();return {output:JSON.stringify(output)}`)
	answer, err := mobileRunTool(context.Background(), root, "run", json.RawMessage(`{}`), "test")
	if err != nil {
		t.Fatalf("run diagnostics/perf_hooks worker fixture: %v", err)
	}
	return answer.Text
}

const iosDiagnosticsPerfProbe = `
const errorCode = fn => {
  try { fn(); return 'ok' } catch (error) { return error && (error.code || error.name) || 'unknown' }
}
const dc = require('node:diagnostics_channel')
const dcNode = require('diagnostics_channel')
const ph = require('node:perf_hooks')
const phNode = require('perf_hooks')

const channel = dc.channel('magpie.diagnostics.fixture')
const direct = new dc.Channel('magpie.direct.fixture')
const symbolName = Symbol('magpie-symbol')
const symbolChannel = dc.channel(symbolName)
const channelMessages = []
const subscriber = message => channelMessages.push({kind:message.kind, value:message.value})
channel.subscribe(subscriber)
const channelInitial = channel.hasSubscribers
channel.publish({kind:'first', value:1})
channel.subscribe(subscriber)
channel.publish({kind:'duplicate-subscribe', value:2})
const channelRemoved = channel.unsubscribe(subscriber)
const channelRemovedAgain = channel.unsubscribe(subscriber)
const channelFinal = channel.hasSubscribers
const topMessages = []
const topSubscriber = message => topMessages.push(message.value)
dc.subscribe('magpie.top-level.fixture', topSubscriber)
const topHasSubscribers = dc.hasSubscribers('magpie.top-level.fixture')
dc.channel('magpie.top-level.fixture').publish({value:3})
const topRemoved = dc.unsubscribe('magpie.top-level.fixture', topSubscriber)
const topRemovedAgain = dc.unsubscribe('magpie.top-level.fixture', topSubscriber)
const topHasAfter = dc.hasSubscribers('magpie.top-level.fixture')

const diagnostics = {
  aliases: dc === dcNode,
  channelAlias: channel === dc.channel('magpie.diagnostics.fixture'),
  directName: direct.name,
  symbolNameType: typeof symbolChannel.name,
  symbolAlias: symbolChannel === dc.channel(symbolName),
  initialHasSubscribers: channelInitial,
  messages: channelMessages,
  removed: channelRemoved,
  removedAgain: channelRemovedAgain,
  finalHasSubscribers: channelFinal,
  topMessages,
  topHasSubscribers,
  topRemoved,
  topRemovedAgain,
  topHasAfter,
  invalidChannel: errorCode(() => dc.channel(1)),
  invalidSubscribe: errorCode(() => channel.subscribe(null)),
  invalidTrace: errorCode(() => dc.tracingChannel(1))
}

const perf = ph.performance
perf.clearMarks()
perf.clearMeasures()
const entry = item => ({
  name:item.name,
  entryType:item.entryType,
  startTime:item.startTime,
  duration:item.duration,
  detail:item.detail === undefined ? null : item.detail
})
const markA = perf.mark('magpie-mark-a', {startTime:10, detail:{role:'a'}})
const markB = perf.mark('magpie-mark-b', {startTime:25, detail:{role:'b'}})
const measureAB = perf.measure('magpie-measure-ab', {start:10, end:25, detail:{role:'ab'}})
const measureDuration = perf.measure('magpie-measure-duration', {start:25, duration:5, detail:{role:'duration'}})
const measureMarks = perf.measure('magpie-measure-marks', 'magpie-mark-a', 'magpie-mark-b')
const initialEntries = perf.getEntries().filter(item => item.name.startsWith('magpie-')).map(entry)
const byName = perf.getEntriesByName('magpie-mark-a').map(entry)
const byType = perf.getEntriesByType('measure').filter(item => item.name.startsWith('magpie-')).map(entry)

const observed = []
const observer = new ph.PerformanceObserver(list => {
  observed.push(list.getEntries().map(entry))
})
observer.observe({entryTypes:['mark','measure']})
perf.mark('magpie-observed-mark', {startTime:40})
perf.measure('magpie-observed-measure', {start:40, end:42})
const takenNow = observer.takeRecords().map(entry)
observer.disconnect()

const perfHooks = {
  aliases: ph === phNode,
  performanceAlias: ph.performance === globalThis.performance,
  nowType: typeof perf.now(),
  nowNonNegative: perf.now() >= 0,
  timeOriginType: typeof perf.timeOrigin,
  markInstance: markA instanceof ph.PerformanceMark,
  measureInstance: measureAB instanceof ph.PerformanceMeasure,
  initialEntries,
  byName,
  byType,
  takenNow,
  supportedEntryTypes:['mark','measure'].map(type => ph.PerformanceObserver.supportedEntryTypes.includes(type)),
  invalidMark:errorCode(() => perf.mark(1)),
  missingMeasure:errorCode(() => perf.measure('magpie-missing', 'magpie-no-such-mark'))
}

return {diagnostics, perfHooks}
`

func TestIOSNode22DiagnosticsChannelPerfHooksDifferential(t *testing.T) {
	reference := t.TempDir()
	nodeSource := `(async()=>{` + iosDiagnosticsPerfProbe + `})().then(value=>process.stdout.write(JSON.stringify(value))).catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	want := iosDiagnosticsPerfNode22(t, reference, "-e", nodeSource)
	mainSource := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{` + iosDiagnosticsPerfProbe + `})())`
	gotMain := iosDiagnosticsPerfMain(t, mainSource)
	if gotMain != want {
		t.Fatalf("Node 22 diagnostics/perf_hooks main mismatch: Node=%s iPhone=%s", want, gotMain)
	}
	gotWorker := iosDiagnosticsPerfWorker(t, iosDiagnosticsPerfProbe)
	if gotWorker != want {
		t.Fatalf("Node 22 diagnostics/perf_hooks worker mismatch: Node=%s iPhone=%s", want, gotWorker)
	}
}
