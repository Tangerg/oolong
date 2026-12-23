---
title: 按所有者排查问题
description: 先找到失败合同，再决定是否需要重试或同步。
contentType: Troubleshooting
---

# 按所有者排查问题

语言：[English](../../guides/troubleshooting.md) | 简体中文

## 内容可见但尚未永久发布

检查 `StreamDocument.Current`：源 EOF、准备修订和结果状态不同。源结束时调用 `End`，并为最终内容安排准备。预览有意保持不可发布。检查 Transcript 保留策略、item 错误和发布回执。部分结果必须有明确策略。

## 查询看到比终端更新的状态

分别观察模型、布局与 written 进度。准备后的布局可能等待写入准入，已接受帧也可能等待物理写入。测试需要终端外观时，应等待相关 written sequence。不要在观察回调中强制渲染。

## Target 或选区过时

Target 标识一个挂载代次。移除或虚拟窗口变化后，使用 locator 重新解析意图。逻辑选区标识内容身份和修订；编辑或不同文本投影可能使其失效。不要把旧字节端点重新解释为替换文档中的单元格。

## 发布被拒绝

读取 `transcript.PublicationError()` 了解当前拒收原因。直接返回的 `publication.ErrCapacity` 和 `publication.ErrLayoutNotReady` 表示等待。输入结束后保留 `preparation.Queue` 的作用域，并在每帧绘制前询问 `queue.Ready`，排版完成时队列会重试发布。不经队列自行排版后，需要自己调用 `RetryPublication()`。加宽窗口可能减少行数并解除 `grid.ErrCaptureLimit`，仍超限时可缩小正文或提高单项预算。`errors.ErrUnsupported` 可能表示原生绘制器或超过目标宽度的原子。`ErrClosed` 保留关闭原因。重复提交已经接收且部分写出的结果可能造成重复输出。

## 取消后工作仍忙碌

取消是协作请求。分别检查工作结果与交付状态。如果 `Run` 忽略 context 或阻塞在外部代码中，Oolong 不能如实将其标成完成。即使如此，关闭作用域仍会撤销向已卸载界面应用迟到结果的资格。
