# Native 界面偏好局部修复

## 范围与验证约束

仅修改 Native/NativeRootView.swift、Native/NativeWebView.swift、Native/NativeInterfacePreferences.swift 及相应 Unit/UI tests，保留工作区已有未提交内容。不运行 build、XCTest、shell 测试，不修改 CoreBridge、CI、工程、版本或 README，不提交、推送或分发。

## 代码证据与计划

- NativeWebScreen 将未知 motion raw 值解析成 nil 动画；Root、设置、更新页以及 typed AppStorage 工具栏已回退 balanced。将 Root/WebScreen 对齐现有 typed AppStorage 语义，继续由 NativeMotionStyle 统一处理 Reduce Motion/off。
- Root 的 `appearance.scheme ?? model.pageTheme.scheme` 把合法的 system(nil) 与解析失败混淆，导致宿主跟随当前网页的显式主题。
- NativePageTheme.script 只读取每个文档的 data-theme，经可信源、主框架和连接身份校验回传到各自 NativePageSession。宿主外观偏好不应反写连接的服务器设置或存储。
- 修复宿主 system 为真正的系统继承；light/dark 在 WK trait 与当前文档增加临时渲染覆盖，system 释放覆盖并恢复该文档自己的主题。保留现有网页主题消息桥、连接数据隔离与动画实现。
- 增补偏好回退、强制外观/释放、网页主题桥及连接隔离回归用例；仅静态核对，实际测试交主对话统一执行。

## 状态

实施中；尚未运行任何测试或构建。
