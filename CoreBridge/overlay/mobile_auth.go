package plugin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
)

func mobileFailureKind(text string) string {
	if len(text) > 2048 {
		text = text[:2048]
	}
	text = strings.ToLower(text)
	switch {
	case strings.Contains(text, "timeout"), strings.Contains(text, "timed out"), strings.Contains(text, "deadline exceeded"):
		return "请求超时，请检查网络和代理后重试"
	case strings.Contains(text, "network"), strings.Contains(text, "connection"), strings.Contains(text, "fetch failed"), strings.Contains(text, "enotfound"):
		return "网络请求失败，请检查网络和代理"
	case strings.Contains(text, "aborterror"), strings.Contains(text, "cancelled"):
		return "操作已取消"
	case strings.Contains(text, "http 401"), strings.Contains(text, "http 403"), strings.Contains(text, "access_denied"), strings.Contains(text, "invalid_grant"):
		return "服务端拒绝授权，请确认登录方式与账户权限"
	case strings.Contains(text, "http 429"):
		return "服务端限流，请稍后再试"
	case strings.Contains(text, "dependency"), strings.Contains(text, "unsupported"), strings.Contains(text, "not defined"), strings.Contains(text, "not a function"), strings.Contains(text, "referenceerror"), strings.Contains(text, "不支持此依赖"):
		return "插件依赖或运行时接口不受支持"
	case strings.Contains(text, "out of memory"), strings.Contains(text, "memory limit"):
		return "插件运行内存超限"
	case strings.Contains(text, "invalid response"), strings.Contains(text, "syntaxerror"):
		return "插件返回格式异常"
	case strings.Contains(text, "typeerror"):
		return "插件接口或参数类型不匹配"
	case strings.Contains(text, "no callback"):
		return "插件未提供授权回调"
	default:
		return ""
	}
}

func mobileAuthorizationFailure(text string, returned bool) string {
	if len(text) > 2048 {
		text = text[:2048]
	}
	lower := strings.ToLower(text)
	const prefix = "浏览器授权启动失败："
	switch {
	case strings.Contains(lower, "文件选择器"), strings.Contains(lower, "file picker"), strings.Contains(lower, "file dialog"):
		return "此登录方式需要系统文件选择器，请改用其他登录方式或从插件页面导入文件"
	case strings.Contains(lower, "eaddrinuse"), strings.Contains(lower, "address already in use"):
		return prefix + "本地回调端口已被占用，请结束其他登录后重试"
	case strings.Contains(lower, "too many pending sign-ins"):
		return prefix + "待完成的授权过多，请取消其他登录后重试"
	case strings.Contains(lower, "not an oauth method"):
		return prefix + "插件未提供可调用的网页登录方法"
	case strings.Contains(lower, "invalid authorization response"):
		return prefix + "无法读取插件返回的授权信息"
	case strings.Contains(lower, "timeout.prototype."), strings.Contains(lower, "unref is not a function"), strings.Contains(lower, "settimeout is not"):
		return prefix + "插件定时器接口不兼容"
	case strings.Contains(lower, "failed to construct 'url'"), strings.Contains(lower, "invalid url"), strings.Contains(lower, "urlsearchparams"), strings.Contains(lower, "url.prototype."):
		return prefix + "插件构造授权地址或查询参数失败"
	case strings.Contains(lower, "before initialization"), strings.Contains(lower, "cannot read properties of"), strings.Contains(lower, "cannot convert undefined or null to object"):
		return prefix + "插件读取未初始化或缺失的参数失败"
	case strings.Contains(lower, "maximum call stack size exceeded"):
		return prefix + "插件调用栈超限"
	case strings.Contains(lower, "本机脚本执行失败"):
		return prefix + "插件调用本机接口失败"
	}
	if why := mobileFailureKind(text); why != "" {
		return prefix + why
	}
	if returned {
		return prefix + "插件未完成授权，登录方法返回失败"
	}
	if text == "" {
		return prefix + "登录方法未正常结束，运行时未提供异常信息"
	}
	return prefix + "插件执行登录方法时发生异常"
}

func mobileFailure(op, text string) error {
	if op == "providerAuthorize" {
		return errors.New(mobileAuthorizationFailure(text, false))
	}
	stage := map[string]string{
		"module": "模块初始化", "providerInit": "服务商初始化", "providerList": "服务商列表加载",
		"providerInfo": "登录方式读取", "providerPrompt": "登录问题读取", "providerValidate": "登录输入校验",
		"providerCallback": "登录回调", "providerAPIKey": "密钥登录",
		"providerLoad": "服务商加载器执行", "providerFetch": "服务商请求", "providerOptions": "服务商选项加载",
		"providerCheckin": "服务商签到", "providerUsage": "服务商用量读取", "providerCalls": "服务商调用记录读取",
		"providerAction": "用量卡片操作", "providerCheck": "服务商账户检查", "providerKeepSignedIn": "服务商续期",
		"providerImportFiles": "服务商账户导入", "providerCancel": "取消授权",
		"list": "工具列表加载", "tool": "工具执行",
	}[op]
	if stage == "" {
		stage = "本机插件执行"
	}
	why := mobileFailureKind(text)
	if why == "" {
		switch op {
		case "providerCallback", "providerAPIKey":
			why = "插件未完成授权，请确认登录方式并重新登录"
		case "module", "providerInit":
			why = "请检查模块入口、配置和所需依赖"
		default:
			why = "请检查插件接口和配置"
		}
	}
	return fmt.Errorf("%s失败：%s", stage, why)
}

func mobileNetworkFailure(err error) error {
	var network net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return context.DeadlineExceeded
	default:
		return errors.New("network request failed")
	}
}

func (vm *mobileVM) bindAuth(op string, input any) {
	vm.authScope = nil
	payload, ok := input.(map[string]any)
	if !ok || vm.validationOnly || vm.worker != nil {
		return
	}
	switch op {
	case "providerLoad", "providerFetch", "providerUsage", "providerCheckin", "providerCheck", "providerCalls", "providerAction", "providerKeepSignedIn":
		provider := mobileString(payload["provider"])
		key := mobileString(payload["authAccount"])
		if provider != "" && key != "" && ProviderOf(key) == provider {
			vm.authScope = map[string]string{provider: key}
		}
	case "providerList":
		accounts, _ := payload["providerAccounts"].(map[string]any)
		vm.authScope = map[string]string{}
		for id, value := range accounts {
			if key := mobileString(value); key != "" && ProviderOf(key) == id {
				vm.authScope[id] = key
			}
		}
	}
	if len(vm.authScope) > 0 {
		vm.authBefore = make(map[string]map[string]any, len(vm.authScope))
		for id := range vm.authScope {
			auth, _ := payload["auth"].(map[string]any)
			if op == "providerList" {
				auths, _ := payload["providerAuths"].(map[string]any)
				auth, _ = auths[id].(map[string]any)
			}
			vm.authBefore[id] = auth
		}
	}
}

func mobileSignInAuth(result map[string]any, fallback string) map[string]any {
	if mobileString(result["type"]) != "success" {
		return nil
	}
	refresh, access := mobileString(result["refresh"]), mobileString(result["access"])
	if strings.TrimSpace(refresh) != "" || strings.TrimSpace(access) != "" {
		auth := map[string]any{"type": "oauth", "refresh": refresh}
		for key, value := range result {
			switch key {
			case "type", "provider", "refresh", "key", "error":
			default:
				auth[key] = value
			}
		}
		return auth
	}
	key := mobileString(result["key"])
	if key == "" {
		key = fallback
	}
	if strings.TrimSpace(key) == "" {
		return nil
	}
	auth := map[string]any{"type": "api", "key": key}
	if metadata, ok := result["metadata"].(map[string]any); ok && len(metadata) != 0 {
		auth["metadata"] = metadata
	}
	return auth
}

func mobileAuthDestination(provider, account, again string, auth map[string]any) string {
	if again == "" || again == NewAccount || ProviderOf(again) != provider || account == again {
		return account
	}
	previous := Auths(provider)[again]
	if previous == nil {
		return account
	}
	who := func(record map[string]any) string {
		meta, _ := record["metadata"].(map[string]any)
		return firstNonEmpty(mobileString(record["accountId"]), mobileString(meta["email"]), mobileString(record["email"]))
	}
	if id := who(auth); id != "" && id == who(previous) {
		old, next := mobileString(previous["uid"]), mobileString(auth["uid"])
		if old == "" || next == "" || old == next {
			return again
		}
	}
	return account
}
