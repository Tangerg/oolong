---
title: 构建有界流式内容
description: 保持临时 Markdown 可修订，一次性组合最终化与发布。
contentType: How-to
---

# 构建有界流式内容

语言：[English](../../guides/streaming.md) | 简体中文

## 跟随完整纵向实现

运行 `go run ./examples/streaming`，阅读带测试的[流式示例](https://github.com/Tangerg/oolong/tree/main/examples/streaming)。调用 `program.InlineConfig.Run`，在 `Build` 中将运行时的发布器传给 Transcript，再挂载其稳定元素。正文仍需按当前宽度排版时，发布器返回 `publication.ErrLayoutNotReady`。捕获使用当前宽度的不可变排版结果。排版完成后，队列对相应的记录调用 `transcript.RetryPublication()`。终端容量恢复时，发布器直接通知订阅者。

按源字节预算创建 `content.StreamDocument`，只调用一次 `Transcript.AddDocument`。所有者侧接收调用 `Append`，源结束调用 `End(cause)`。显式调度 `document.Snapshot().Prepare(ctx, renderer)`，通过 `Scope.Start` 将类型化结果带回 `document.Accept`。

`scope.StartStream(program.StreamWork{Limit: limit, Produce: produce, Consume: consume})` 启动字节生产任务。生产者向传入的 `io.Writer` 写入，返回数据源或写入错误。生产者和它的缓冲区各占一个资源名额。

`Task.Cancel` 会中断阻塞中的写入，返回已接收的字节数和 `context.Canceled`。后续写入不再接收字节。作用域存续期间，UI 按序收到此前接收的字节，以及携带 `Produce` 返回结果的唯一结束批次。关闭作用域会撤销待交付批次，阻塞中的写入返回 `program.ErrStopped`。

共享的 `examples/internal/docprep` 队列一次只运行一个准备任务，每份文档最多保留一个待处理请求。轮到请求执行时再取快照，渲染器就能沿用刚刚接受的正文。新内容到达期间，先前的预览仍可显示。如果每收到一块内容就取消上次预览，用户可能要到 EOF 才能看到正文。

显示条件改变时，调用 `document.Refresh()` 并再次提交准备请求。源修订号保持不变。`document.IsCurrent(snapshot)` 会一起检查文档、源版本和显示条件。即使旧结果已经定稿，新结果到达前 `document.NeedsPreparation()` 仍返回 true。把旧显示条件下的结果交给 `Accept` 会得到 `content.ErrStalePreparation`。

`Task.Cancel` 只发出取消请求。前一个 `Run` 实际返回、所有者收到结果后，队列才会启动下一个准备任务。接收各块内容期间应保留作用域，关闭它会撤销结果交付。

## 绘制前准备目标宽度

`markdown.Look.Renderer` 创建的渲染器会返回被动的 `markdown.Snapshot`，它实现了 `grid.WidthPreparer`。调用 `Append` 或 `End` 后，渲染器可复用最近一次仍有效的正文。`Refresh` 和 `Finish` 会清除这项复用依据，让外部资源变化或源内容修正能更新任意块。Markdown 渲染器核对原始输入的前缀，只规范化剩余输入。它复用已定型的块和上一次准备宽度下的排版。由同一段落拆出的正文、表格和链接定义会一起定型。

后续内容可以直接使用已定型的链接定义。新输入中的定义可能改变前文的链接或列表间距，因此会触发全文解析。续写改变列表排版时也会重新解析全文。

解析完成后还需要按宽度排版。在 worker 中调用 `grid.PrepareWidth(ctx, body, width)`，预先完成换行和文本行投影。`grid.PreparedLayout(body, width)` 只读取已经准备的不可变投影，不启动工作；即使有界宽度缓存随后被替换，永久捕获仍持有自己取得的投影。没有实现 `WidthPreparer` 的正文在任何宽度下都是它自己的投影，因此同一个调度器适用于所有渲染器。

安装一个签名为 `func(width, height int) (bool, error)` 的 `Runtime.SetFramePreparation` 检查，使用 compositor 提供的尺寸检查 Transcript 保留的正文。宽度变化时调度后台准备并返回 `(false, nil)`，由任务交付或 `Refresh` 唤醒所有者再试。就绪时返回 `(true, nil)`；不可恢复的准备失败返回 error，让 `Run` 结束并报告原因。检查不能阻塞，只负责就绪条件：scene 仍拥有候选几何和帧的原子准入，`StreamDocument` 仍拥有源修订与 EOF。旧宽度结果可以保留已解析语法，由队列准备请求的宽度，无需制造新的源修订或重新解析。

有序重绘请求等待准备就绪并实际写出后才确认成功。如果后续输入无法进入有界事件队列或剩余字节预算不足，所有者以 `program.ErrRepaintBackpressure` 和零尺寸结算等待中的重绘，再恢复 FIFO 输入交付。这种显式拒绝让有界输入源在准备始终未就绪时也能继续推进。读取器真正观察到输入源 EOF 后，所有者会以 `program.ErrStopped` 结算仍在等待的重绘，再按序处理已经准入的输入前缀，最后返回输入源结果。退出时不等待交付资格已经撤销的 worker。如果准备仍在等待且还有待写的永久捕获，这些捕获按 FIFO 顺序替换旧活动块，临时活动界面随之丢弃，防止旧视图里已经退休的条目再次输出。没有待写捕获时，退出则结束并保留已经准入的活动块。

## EOF 是语义边界

传输 chunk 是任意字节切分，可以截断 UTF-8、围栏、列表、原始 HTML 块或前向引用。因此完整 Markdown 在源 EOF 和最终准备前始终是预览。无论 chunk 如何切分，最终单元格、链接和样式都必须与整源渲染一致。

即使没有新字节，`End` 也会推进修订号。源继续增长时，先前的预览仍可替换更旧的正文。只有最终修订对应的结果才能让文档定稿。收到 `ErrStalePreparation` 时应丢弃结果。此时文档已接受该版本或更新的版本，或是刷新显示、修正源内容时撤销了该快照。`ErrForeignPreparation` 表示快照来自另一份文档。

## 保留策略组合发布准入

Transcript 从队首依次处理已完成条目，`KeepCompleted` 保留这段序列中最近的几条。显式设置的 `MaxItems` 必须为下一个条目留出空间。没有发布器时，正数 `KeepCompleted` 会在本地回收更早的条目，此时零值 `MaxItems` 允许任意数量的未完成条目。两项都为零且没有发布器时，采用默认预算，所有条目保留交互能力。

配置 `Publisher` 后，零值 `KeepCompleted` 按顺序发布所有符合条件的条目。默认保留部分结果和失败结果。启用 `PublishPartial` 后也可以发布这些结果，该选项要求配置发布器。此时没有正文的失败结果会获得立即写出的空回执，同时保留原错误。

显示完成状态时读取 `transcript.PublicationError()`。单纯等待容量或布局时它返回 nil。内联运行时会通知捕获宽度变化和写入进度。输入结束后应继续准备帧，让保留的正文能够按新宽度排版。发布器接收后，条目释放正文和订阅，已保存的条目引用仍可读取回执。

使用回执区分责任移交与物理写入。发生写入失败或 `UnknownPartial` 后，不要追加补偿性重复内容，因为已接受字节可能已经显示。发布器接受内容、终端完成写入时，相应的所有者会更新记录和回执。

## 分阶段限制资源

| 阶段 | 所有者与策略 |
| --- | --- |
| 有序输入字节 | `ByteIngress` 拥有独立容量和协作式写入背压 |
| 保留的源 | `StreamConfig.MaxSourceBytes` 默认 4 MiB，超出时原子拒绝 |
| 预览准备 | 一个实际 worker、每份文档最新的待处理请求、显式有限准入预算 |
| 宽度布局与文本投影 | 一个派生 Markdown 宽度缓存，由帧就绪检查与不可变捕获消费 |
| 保留的活动引用 | `TranscriptConfig.MaxItems` 默认 64，本地保留且 `KeepCompleted` 为正数时默认不设上限，不静默逐出 |
| 永久捕获 | 按字节限制单项捕获，原生 painter 需要活动帧 |
| 待发与已进入写入器的责任 | 发布器限制 item 与总字节，仅在实际写入完成后释放 |
| 编码后的终端帧 | 运行时和写入器边界验证实际编码载荷 |

源上限错误不会静默将 Markdown 降级为纯文本，也不会把语法未完成的前缀声明为最终内容。应用可以报告上限、携带明确的部分失败原因结束，或显式选择其他产品表示。

最终准备无法执行时，`document.Abort(cause)` 在一次通知内结束文档。已有源错误保存在 `SourceError`，准备失败记录在 `PrepareError`。用 `document.Current().Err()` 读取完整结果。

## 保留阅读意图

Transcript 默认跟随新内容。用户手动滚动后，只要投影文本等价，就通过逻辑阅读锚点跨重排保持位置。选区基于内容身份与逻辑位置，而非物理行号。固定标题、选区与指针映射共享候选布局。
