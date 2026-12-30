package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"github.com/yetone/magpie/internal/lastgood"
	"github.com/yetone/magpie/internal/netproxy"
)

type mobileProviderReach struct {
	tried   bool
	reached bool
}

type mobileProviderReachKey struct{}

func (h *mobileProviderRuntime) accountCall(ctx context.Context, e Entry, provider, method string, input map[string]any, out any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	account := mobileString(input["account"])
	if method == "reload" {
		return h.vm.call(ctx, "providerReload", map[string]string{"provider": provider, "account": account}, nil)
	}
	payload := mobileProviderPayload(e, nil, provider, account)
	key := mobileString(payload["authAccount"])
	if key == "" && (account != "" || method != "load") {
		return errors.New("所选插件账户已不可用，请重新选择")
	}
	ctx = netproxy.IOSWithOwner(ctx, provider, "account:"+key)
	payload["proxy"] = mobileString(input["proxy"])
	var op string
	var result any
	var reach mobileProviderReach
	switch method {
	case "load":
		op, result = "providerLoad", &Options{}
	case "checkin":
		op, result = "providerCheckin", &Checkin{}
	case "usage":
		op, result = "providerUsage", &Usage{}
		for _, k := range []string{"asked", "printOnly", "usageCmdOnly", "timed"} {
			if input[k] == true {
				payload[k] = true
			}
		}
	case "calls":
		op, result = "providerCalls", &struct {
			Calls []OutsideCall `json:"calls"`
		}{}
		payload["since"] = mobileNumber(input["since"])
	case "action":
		op, result = "providerAction", &ActionResult{}
		payload["id"] = mobileString(input["id"])
	case "check":
		op, result = "providerCheck", &Checked{}
		ctx = context.WithValue(ctx, mobileProviderReachKey{}, &reach)
	case "keepSignedIn":
		op, result = "providerKeepSignedIn", &KeptSignedIn{}
	default:
		return errMobile
	}
	if err := h.vm.call(ctx, op, payload, result); err != nil {
		return err
	}
	if reach.tried && !reach.reached {
		return mobileFailure(op, "network")
	}
	return mobileDecodeOutput(result, out)
}

func mobileProviderCancel(ctx context.Context, id string) error {
	mobileOAuthSessions.Lock()
	session, ok := mobileOAuthSessions.byID[id]
	delete(mobileOAuthSessions.byID, id)
	mobileOAuthSessions.Unlock()
	if !ok {
		return nil
	}
	session.closeListeners()
	return session.runtime.call(ctx, "providerCancel", map[string]any{"session": id, "proxy": session.proxy}, nil)
}

func (h *mobileProviderRuntime) importFiles(ctx context.Context, e Entry, provider string, input map[string]any, out any) error {
	texts, ok := input["texts"].([]any)
	if !ok {
		return errors.New("插件账户导入参数无效")
	}
	payload := map[string]any{"provider": provider, "texts": texts, "proxy": mobileString(input["proxy"]), "authAccount": mobileProviderAccount(provider, NewAccount, "", false)}
	var answer struct {
		Single  bool `json:"single"`
		Results []struct {
			User   string         `json:"user"`
			Record map[string]any `json:"record"`
		} `json:"results"`
	}
	if err := h.call(ctx, "providerImportFiles", payload, &answer); err != nil {
		return err
	}
	rows := make([]Imported, 0, len(answer.Results))
	for _, item := range answer.Results {
		if err := ctx.Err(); err != nil {
			return err
		}
		itemRecord := item.Record
		dest := mobileString(itemRecord["provider"])
		if dest == "" {
			dest = provider
		}
		row := Imported{User: item.User, Status: "failed"}
		auth := mobileSignInAuth(itemRecord, "")
		if auth == nil || !slices.Contains(h.providers, dest) {
			row.Error = mobileFailure("providerImportFiles", mobileString(itemRecord["error"])).Error()
		} else {
			key, updated, err := mobileProviderImport(ctx, dest, "", auth, answer.Single && provider == dest)
			if err != nil {
				return err
			}
			row.Account, row.Provider, row.Status = key, dest, "added"
			if updated {
				row.Status = "updated"
			}
		}
		rows = append(rows, row)
	}
	return mobileDecodeOutput(map[string]any{"results": rows}, out)
}

var mobileRecordImports sync.Mutex

func mobileProviderImport(ctx context.Context, provider, key string, auth map[string]any, single bool) (string, bool, error) {
	mobileRecordImports.Lock()
	defer mobileRecordImports.Unlock()
	if auth == nil || (mobileString(auth["type"]) == "api" && mobileString(auth["key"]) == "") || (mobileString(auth["type"]) == "oauth" && mobileString(auth["access"]) == "" && mobileString(auth["refresh"]) == "") {
		return "", false, errors.New("插件认证记录格式无效")
	}
	all := Auths(provider)
	if key == "" {
		key = mobileProviderAccount(provider, NewAccount, "", single)
		identity := func(a map[string]any) (string, string) {
			meta, _ := a["metadata"].(map[string]any)
			return firstNonEmpty(mobileString(a["accountId"]), mobileString(meta["email"]), mobileString(a["email"])), firstNonEmpty(mobileString(a["refresh"]), mobileString(a["access"]), mobileString(a["key"]))
		}
		name, secret := identity(auth)
		for k, old := range all {
			other, previous := identity(old)
			uid, was := mobileString(auth["uid"]), mobileString(old["uid"])
			if name == other && (name != "" && (uid == "" || was == "" || uid == was) || name == "" && secret != "" && secret == previous) {
				key = k
				break
			}
		}
	}
	return key, all[key] != nil, mobileStoreAuth(ctx, provider, key, auth, false)
}

func mobileProviderRecords(ctx context.Context, provider, method string, input map[string]any, out any) error {
	if ProviderOf(provider) != provider || provider == NewAccount || strings.TrimSpace(provider) == "" {
		return errMobile
	}
	if method == "import" {
		auth, _ := input["auth"].(map[string]any)
		key, _, err := mobileProviderImport(ctx, provider, mobileString(input["key"]), auth, false)
		if err != nil {
			return err
		}
		return mobileDecodeOutput(map[string]string{"account": key}, out)
	}
	selected := make(map[string]bool)
	if method == "take" && input["accounts"] != nil {
		keys, ok := input["accounts"].([]any)
		if !ok {
			return errMobile
		}
		for _, item := range keys {
			key := mobileString(item)
			if ProviderOf(key) != provider {
				return errMobile
			}
			selected[key] = true
		}
	}
	if method == "signOut" {
		key, ok := input["account"].(string)
		if !ok || key != "" && ProviderOf(key) != provider {
			return errMobile
		}
		if key != "" {
			selected[key] = true
		}
	}
	mobileStorage.Lock()
	defer mobileStorage.Unlock()
	unlock := lockAuth()
	defer unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	all := map[string]json.RawMessage{}
	data, err := readAuthFile()
	if err == nil {
		if json.Unmarshal(data, &all) != nil || all == nil {
			return errors.New("本机插件认证记录格式异常，已保留原文件")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	taken := map[string]map[string]any{}
	for key, raw := range all {
		if ProviderOf(key) != provider || len(selected) > 0 && !selected[key] {
			continue
		}
		var auth map[string]any
		if json.Unmarshal(raw, &auth) != nil || auth == nil {
			return errMobile
		}
		taken[key] = auth
		delete(all, key)
	}
	if len(taken) > 0 {
		data, err = json.MarshalIndent(all, "", "  ")
		if err != nil || lastgood.Keep(AuthPath(), validAuth, 0o600) != nil {
			return errors.New("本机认证记录备份失败，已取消写入")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := writeWhole(AuthPath(), append(data, '\n')); err != nil {
			return err
		}
		for key := range taken {
			addedOrRemoved(provider, key)
		}
	}
	if method == "take" {
		return mobileDecodeOutput(map[string]any{"auths": taken}, out)
	}
	return nil
}
