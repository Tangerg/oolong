---
title: 可运行示例
description: 从当前示例目录查找完整命令及其测试。
contentType: Reference
---

# 可运行示例

语言：[English](../../guides/examples.md) | 简体中文

## 按顺序学习

先运行 [hello](https://github.com/Tangerg/oolong/tree/main/examples/hello)，再看 [picker](https://github.com/Tangerg/oolong/tree/main/examples/picker)、[content](https://github.com/Tangerg/oolong/tree/main/examples/content)、[streaming](https://github.com/Tangerg/oolong/tree/main/examples/streaming) 和 [agent](https://github.com/Tangerg/oolong/tree/main/examples/agent)。每个命令都有 `main_test.go`，示例与应用消费相同公开 API。

## 命令目录

在仓库根目录执行以下命令。表格来自包含 `main.go` 的目录，仓库示例检查拒绝缺少可运行覆盖的条目。

| 命令 | 证据 | 运行 |
| --- | --- | --- |
| `agent` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/agent) | `go run ./examples/agent` |
| `composer` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/composer) | `go run ./examples/composer` |
| `content` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/content) | `go run ./examples/content` |
| `dashboard` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/dashboard) | `go run ./examples/dashboard` |
| `files` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/files) | `go run ./examples/files` |
| `form` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/form) | `go run ./examples/form` |
| `hello` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/hello) | `go run ./examples/hello` |
| `image` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/image) | `go run ./examples/image` |
| `keys` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/keys) | `go run ./examples/keys` |
| `latex` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/latex) | `go run ./examples/latex` |
| `markdown` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/markdown) | `go run ./examples/markdown` |
| `mermaid` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/mermaid) | `go run ./examples/mermaid` |
| `picker` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/picker) | `go run ./examples/picker` |
| `read` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/read) | `go run ./examples/read` |
| `run` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/run) | `go run ./examples/run` |
| `state` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/state) | `go run ./examples/state` |
| `streaming` | [源码与测试](https://github.com/Tangerg/oolong/tree/main/examples/streaming) | `go run ./examples/streaming` |

## 命令输出接纳

用 `go build -o run ./examples/run` 构建命令，Windows 使用 `-o run.exe`。输入或输出重定向时，指定的可执行文件直接使用原始标准输入、标准输出和标准错误，保留二进制数据、参数边界和退出码。例如，`printf "one\ntwo\n" | ./run -- grep two` 输出 `two`。Shell 内建命令使用对应的解释器和引用规则，例如 `./run -- sh -c pwd` 或 `.\run.exe -- cmd.exe /d /c ver`。找不到可执行文件时返回 127。权限不足、当前目录查找被拒绝或可执行文件格式无效时返回 126。输入和输出都连接终端时，内联界面接管键盘并显示合并的子进程输出。按 Ctrl+C 离开界面会返回已完成命令的退出码；内联运行在完成前被中断时返回 130。

内联界面将未结束的逻辑行限制为 64 KiB 解码后文字/链接字符串及 1,024 个样式/链接 span。这些限额约束换行前尚未进入 publication 的内容。解码器统一核算该行；CR 进度输出不会重置预算，过长 OSC 8 目标会在留存前被拒绝。超限会以明确失败停止命令，保留可见的已接受开放前缀，并排空 owner 已接受的完成输出。EOF 解码使用相同限额。共享解码合同见[文字解码](../core/text.md#解码有界命令输出)。

## 前台编辑器

`run` 示例按宿主 shell 语法解释 `EDITOR`：Unix 使用 `sh`，Windows 使用 `cmd.exe`。`code --wait` 等配置和带引号的可执行路径都可以包含参数。路径含空格时，按对应 shell 的规则引用；示例不会猜测整个值是否为一个路径。空值在 Unix 上选择 `vi`，在 Windows 上选择 `notepad.exe`。临时文件名单独传入，不参与命令语法，编辑器失败仍保留为进程错误。

## 测试与依赖

运行 `go -C examples test ./...` 验证进程内示例合同。场景与 PTY 边界参见[测试指南](testing.md)。示例不是第二套框架：可复用行为属于 base，外观属于 kit，产品策略留在各命令中。
