package plugin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func mobileAccountFixture(t *testing.T, source string) context.Context {
	t.Helper()
	root := mobileProviderFixture(t, source)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Remove(ctx, entry.Spec) })
	return ctx
}

func TestMobileProviderCheckinDispatch(t *testing.T) {
	ctx := mobileAccountFixture(t, `export default async ({client,magpie}) => ({
  config(c) { c.provider.unit = {name:'Unit',options:{tier:2}} },
  provider:{id:'unit',async models(info,{auth,signal}) {
    signal.throwIfAborted()
    return {[auth?.key || 'base']:{name:'Unit'}}
  }},
  auth:{provider:'unit',methods:[{type:'api'}],async checkin(getAuth,info) {
    const a = await getAuth()
    await Promise.resolve()
    const active = magpie.account('unit')
    if (!magpie.checkinActionRequired || info.name !== 'Unit' || info.options.tier !== 2 || !info.models[a.key] || active !== a.slot) throw Error('context')
    if (a.key === 'throws') throw new Error('private-fixture')
    if (a.key === 'missing') return undefined
    const copy = await getAuth()
    copy.key = 'local'
    if ((await getAuth()).key !== a.key) throw Error('clone')
    await client.auth.set({path:{id:'unit'},body:{...a,seen:true}})
    if (!(await getAuth()).seen) throw Error('writeback')
    return {outcome:a.key,credit:a.key==='claimed'?3.5:-1,streak:1.6,signIn:'kept',message:'a'.repeat(400),until:1700000000000}
  }}
})`)
	put := func(key, outcome string) {
		t.Helper()
		if err := mobileStoreAuth(ctx, "unit", key, map[string]any{"type": "api", "slot": key, "key": outcome}, false); err != nil {
			t.Fatal(err)
		}
	}
	put("unit", "done")
	for _, outcome := range []string{"claimed", "done", "ineligible", "inactive", "captcha", "action_required", "failed", "unknown", "missing", "throws"} {
		put("unit#2", outcome)
		got, err := AccountCheckin(ctx, "unit", "unit#2")
		switch outcome {
		case "throws":
			if err == nil || strings.Contains(err.Error(), "private-fixture") {
				t.Fatal("rejection lost or disclosed")
			}
		case "missing", "unknown":
			if err != nil || got.Outcome != "failed" || got.Credit != 0 || got.Message == "" {
				t.Fatalf("bad malformed outcome: %v", err)
			}
		default:
			var credit float64
			if outcome == "claimed" {
				credit = 3.5
			}
			if err != nil || got.Outcome != outcome || got.Credit != credit || got.Streak != 2 || got.Until != "2023-11-14T22:13:20.000Z" || len(got.Message) != 300 {
				t.Fatalf("outcome %q: got %q err=%v", outcome, got.Outcome, err)
			}
		}
	}
	if Auths("unit")["unit"]["seen"] != nil {
		t.Fatal("another account was touched")
	}
	for _, key := range []string{"other", "unit#gone"} {
		if _, err := AccountCheckin(ctx, "unit", key); err == nil {
			t.Fatal("missing account was replaced by the default")
		}
	}
	if result, err := AccountCheckin(ctx, "unit", ""); err != nil || result.Outcome != "done" || Auths("unit")["unit"]["seen"] != true {
		t.Fatalf("default account: %v", err)
	}
	if err := Call(ctx, "constructor", map[string]any{"provider": "unit"}, nil); err == nil {
		t.Fatal("unknown operation was accepted")
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := AccountCheckin(stopped, "unit", "unit"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestMobileProviderAccountMethods(t *testing.T) {
	ctx := mobileAccountFixture(t, `export default async ({magpie}) => ({
  provider:{id:'unit',models:{model:{id:'model'}}},
  auth:{provider:'unit',methods:[{type:'api'}],refreshLead:1000,usageCmdOnly:true,
    options:[{key:'Feature',label:'Feature',default:true}],
    async refresh(old,provider) {
      if (provider !== 'unit' || old.access !== 'old') throw Error('wrong account')
      return {access:'new',expires:Date.now()+3600000}
    },
    async usage(get,info,opts) {
      if ((await get()).access !== 'new' || !magpie.cardActions || !opts.signal || !info.models.model) throw Error('scope')
      return {kind:'balance',plan:opts.timed?'timed':opts.usageCmdOnly && opts.printOnly?'cmd':opts.asked?'asked':'default',
        windows:[{name:'Balance',balance:1,marker:101,resetsAt:1700000000}],
        actions:[{id:'bad.action',label:'bad'},{id:'safe',label:'Safe'},{id:'safe',label:'Duplicate'}]}
    },
    async action(get,info,{id,signal}) { signal.throwIfAborted();return {message:id,url:'http://unsafe.invalid/'} },
    async calls(get,info,{since,own,signal}) {
      if (since !== 12000 || !own || !signal) throw Error('calls options')
      return {calls:[{rid:'r',t:13000,in:12.6,own:true},{t:4},{rid:'notime'}]}
    },
    async import(texts,{signal}) {
      if (texts.length!==1 || !signal) throw Error('files')
      return [{type:'success',key:texts[0],metadata:{email:'fixture@example.invalid'}},{type:'failed',error:'private-fixture'}]
    }
  }
})`)
	key, err := Import(ctx, "unit", map[string]any{"type": "oauth", "access": "old", "refresh": "fixture", "expires": 1})
	if err != nil || key == "" {
		t.Fatalf("import: %v", err)
	}
	kept, err := KeepSignedIn(ctx, "unit", key)
	if err != nil || !kept.Due || !kept.Renewed || Auths("unit")[key]["access"] != "new" || Auths("unit")[key]["refresh"] != "fixture" {
		t.Fatalf("renewal: %v", err)
	}
	if next, err := KeepSignedIn(ctx, "unit", key); err != nil || next.Due {
		t.Fatalf("duplicate renewal: %v", err)
	}
	var rows []Provider
	if err := Call(ctx, "providers", nil, &rows); err != nil || len(rows) != 1 || rows[0].Checkin || !rows[0].Usage || !rows[0].Calls || !rows[0].Actions || !rows[0].Renews || !rows[0].Importable || !rows[0].UsageCmdOnly || rows[0].RenewLead != 1000 || len(rows[0].Options) != 1 {
		t.Fatalf("method discovery: %v", err)
	}
	if _, err := AccountCheckin(ctx, "unit", key); err == nil {
		t.Fatal("checkin without a hook succeeded")
	}
	for want, read := range map[string]func(context.Context, string, string) (Usage, error){"cmd": AccountUsageCmdOnly, "asked": AccountUsageAsked, "timed": AccountUsageTimed} {
		u, err := read(ctx, "unit", key)
		if err != nil || u.Plan != want || u.Kind != "balance" || len(u.Actions) != 1 || len(u.Windows) != 1 || u.Windows[0].Used != nil || u.Windows[0].Marker == nil || *u.Windows[0].Marker != 100 || u.Windows[0].ResetsAt != "2023-11-14T22:13:20.000Z" {
			t.Fatalf("usage %s: %v", want, err)
		}
	}
	if _, err := AccountAction(ctx, "unit", key, "other"); err == nil {
		t.Fatal("unlisted action succeeded")
	}
	if r, err := AccountAction(ctx, "unit", key, "safe"); err != nil || r.Message != "safe" || r.URL != "" {
		t.Fatalf("action: %v", err)
	}
	if calls, err := AccountCalls(ctx, "unit", key, time.UnixMilli(12000)); err != nil || len(calls) != 1 || calls[0].In != 13 || calls[0].Cost != nil || !calls[0].Own {
		t.Fatalf("calls: %v", err)
	}
	if checked, err := Check(ctx, "unit", key); err != nil || len(checked.Models) != 1 || checked.Usage == nil {
		t.Fatalf("check: %v", err)
	}
	for _, status := range []string{"added", "updated"} {
		items, err := ImportFiles(ctx, "unit", []string{"", "record"})
		if err != nil || len(items) != 2 || items[0].Status != status || items[1].Status != "failed" || strings.Contains(items[1].Error, "private-fixture") {
			t.Fatalf("import files: %v", err)
		}
	}
	if _, err := Take(ctx, "unit", []string{"other"}); err == nil {
		t.Fatal("cross-provider take accepted")
	}
	taken, err := Take(ctx, "unit", []string{key})
	if err != nil || taken[key]["access"] != "new" || len(Auths("unit")) != 1 {
		t.Fatalf("take: %v", err)
	}
	if err := Restore(ctx, "unit", key, taken[key]); err != nil || len(Auths("unit")) != 2 {
		t.Fatalf("restore: %v", err)
	}
	if err := Call(ctx, "signOut", map[string]string{"provider": "unit", "account": ""}, nil); err != nil || len(Auths("unit")) != 0 {
		t.Fatalf("sign out: %v", err)
	}
}

func TestMobileProviderCheckRejectsUnreachableFallback(t *testing.T) {
	ctx := mobileAccountFixture(t, `export default async () => ({auth:{provider:'unit',methods:[]},provider:{id:'unit',async models(){try{await fetch('https://offline.invalid/models')}catch{} return {cached:{}}}}})`)
	old := mobileProviderClient
	defer func() { mobileProviderClient = old }()
	mobileProviderClient = &http.Client{Transport: mobileTraceRoundTrip(func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("network unavailable")
	})}
	key, err := Import(ctx, "unit", map[string]any{"type": "api", "key": "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Check(ctx, "unit", key); err == nil {
		t.Fatal("unreachable cached model list certified an account")
	}
}
