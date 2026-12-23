---
title: 渲染富内容
description: 保持格式实现可选，在绘制前准备被动结果。
contentType: How-to
---

# 渲染富内容

语言：[English](../../guides/content.md) | 简体中文

## 显式选择语法

运行 `go run ./examples/content`；[内容示例](https://github.com/Tangerg/oolong/tree/main/examples/content) 组合独立的 Markdown、高亮和数学渲染器。`core/content.Registry` 将显式格式分派给已注册渲染器，不根据输入文本猜测语法。

渲染器消费 context、完整源字符串和调用方此前对同一内容的结果，返回被动 `grid.Drawable` 和错误。`Registry.Render` 这类一次性渲染传入 nil；不保留任何内容的渲染器忽略该参数。有用内容可以伴随错误返回。应用决定是否展示准备失败的部分内容；忽略错误会抹掉真实失败事实。

## 准备完整快照

`look.Renderer()` 固定外观并返回中性的 `content.Renderer`。`Look.Glyphs` 取自 `markdown.GlyphsFor(locale)`，locale 使用宿主报告的值，与公式使用的 `latex.GlyphsFor` 一致：明确的非 UTF locale 得到 ASCII 标记。每次准备保留先前结果中已定型的块，只渲染其余部分，详见[流式内容](streaming.md)。结果文档可以绘制和重排，但不暴露会修订已接受结果的语义 setter。

`preparation.Queue` 在 worker 中执行 `SourceSnapshot.Prepare`，应用也可以自行将其作为 `program.Work[content.Prepared]` 执行。`StreamDocument.Accept` 验证来源身份、修订与 EOF 状态，迟到的工作线程不能覆盖新内容。自定义渲染器必须移交只读语义结果；布局缓存不授予修改源的权限。

## 组合可选渲染器

Markdown 解析最多接受 256 个同时打开的块，包含段落和列表项。结构由 Goldmark 拥有；超过边界时，在继续嵌套或递归遍历块之前返回 `ErrBlockNestingLimit`。代码围栏中的引用标记仍是普通正文。这是块嵌套预算，不代表对全部行内语法或所有解析成本的限制。被拒绝的解析不返回 drawable，已结束的 `StreamDocument` 会以准备错误报告 `Failed`。

Markdown 链接只允许 `http`、`https` 和 `mailto` 目标。地址形式的标签必须与目标指向同一规范化网站主机或完整邮箱收件人集合。校验使用文字渲染器的可见文本投影，因此被丢弃的控制字符不能掩盖待判断的地址。不同或歧义的标签不携带隐藏的点击目标；即使 `Look.Target` 使用零值样式，也会显示实际目标。

Markdown 表格在测量前，将单元格与配置的规则图案准备为独立文字字段。边缘结合字符与前置字符获得保留原样式和链接的空格基底，让补白与分隔符保有自己的列。每列除了可读下限，还为最宽的不可分割字素预留空间；这些下限无法同时容纳时，表格采用记录布局，不丢弃单元格内容。

给 `look.RenderCode` 赋值后，代码围栏会传入语言和源码。给 `look.RenderMath` 赋值后，块级公式会传入源码。两个回调都收到整份文档的 context。回调为 nil 或显式返回 `markdown.ErrUnhandled` 时显示源码。扩展错误会标明块的位置，并保留可读结果。块之间发生取消时会停止调用后续扩展并返回取消原因。[内容示例](https://github.com/Tangerg/oolong/tree/main/examples/content) 将同一 context 传给已配置的渲染器。

`latex.Render` 接收有深度上限的表达式正文，不接受数学模式分隔符或文档命令。解析器统一拥有所支持命令的参数、上下标和分组规则，所有不支持输入的诊断都经 `Formula.Err` 返回，渲染不会写 stdout 或 stderr。`08`、`1e`、`0x` 和引号等普通数学文字按表达式语法处理，不采用 Go 字面量规则。文字原子保留完整显示字素，因此组合 emoji 和结合符号在布局与绘制时使用相同几何。数学模式忽略空白；文本样式参数保留普通空白。原子间距遵循 TeX 的原子类别，TeX 的细、中、粗间距各占一列：`\sin x` 的算子与操作数分开，没有左操作数的减号紧贴操作数，上下标省去 TeX 只留给非上下标列表的间距。`alpha` 这类 ASCII 拼写与相邻字母之间保留一列。百分号注释在所有模式中连同行尾一起消费。这是面向终端的表达式子集，不是 TeX 文档引擎。

文本参数（包括 `\texttt`）保留字面标点，`\texttt{file-name.txt}` 输出 `file-name.txt`。参数仍解析分组、转义字符、注释和已支持的嵌套命令；`\texttt` 不是 verbatim 输入。文本参数中的原始 `^` 或 `_` 返回错误并保留源码；字面下划线写成 `\_`，上下标放在显式的数学参数中。数学字体命令为自身参数选择数学语义，退出后恢复外层文本上下文。`\operatorname` 保留数学间距与上下标，同时让 `* - / : ' .` 使用文本含义。算子名称中的普通空格遵循数学规则，需要显式空格时使用 `\operatorname{lim\ sup}`。算子内嵌套的数学字体命令继续使用该算子的标点上下文。

这些模式有意替代此前仅区分空白的行为。旧调用方需要转义文本下划线，将上下标放入数学参数，并显式声明算子名称中的空格。文本注释被丢弃的行尾不再产生额外空格。[LaTeX 文本与数学字体](https://www.latex-project.org/help/documentation/usrguide-historic.pdf) · [AMS 算子名称](https://www.latex-project.org/help/documentation/amsldoc.pdf) · [TeX 注释扫描，第 347、350 节](https://ctan.math.illinois.edu/info/knuth-pdf/tex/tex.pdf)

数学语法原子通过显式 `text.Line` 边界保留各自的单元格位置。在 `👩{‍💻}^2` 中，女人和笔记本分别占据两个独立的两列原子，上标跟随分组内的笔记本；单个原子内的完整 `👩‍💻` 仍是一个相连字素。`Formula.Source` 保留原表达式，`Rows` 保留渲染后的原子几何。将这些行序列化为 `Line.String()` 会提供可复制文本，但不承诺保留几何。`\exp` 等命名算子遵循同一语法，不要求花括号参数，也不会把随后脚标当成参数消耗。

自定义 `latex.Glyphs` 时，间距以实际显示的符号为准。如果根号过滤控制字符后显示为 `sqrt`，它与前面的字母之间会保留空格。被完全过滤的根号或定界符不会给空脚标增加空白行。分数始终为分子、分母预留位置，即使其中一项为空。

终端原生图片仍是活动资源。复制其单元格矩形不构成永久图片发布协议：`grid.Capture` 对原生 painter 返回 `errors.ErrUnsupported`。应用可以显式选择文本最终表示。

同步调用 `doc, err := markdown.Render(ctx, source, look)` 得到与注册渲染器相同类型的不可变快照。调用 `doc.Draw(view)` 即可绘制。

用 `prepare := look.Incremental()` 保留同一份外观。第一次调用 `prepare(ctx, source, nil)`，后续传入上次返回的 `*markdown.Snapshot`。扩展失败时可以同时得到可读内容和错误。将正文组合进其他部件时也要传递错误，便于流式文档记录不完整的结果。

返回的每个列表项 `Block` 将子内容和标记保存在一起。高度为零的扩展不会消耗标记；标记会出现在当前宽度下第一个可见子块旁边。整项不可见时，仍保留一行标记。嵌套的 `ExtensionError.Block` 是外层块在 `doc.Blocks()` 中的下标。`Rows` 保留标记对应的列偏移，不把列表装饰加入可搜索或复制的正文。

对于异步准备的扩展内容，用 `children := snapshot.Embedded()` 按源码顺序获取可绘制对象，包括嵌套列表中的对象。替换已完成的项后，调用 `snapshot.WithEmbedded(children)` 生成新的展示快照，无需重新解析源码。保留原快照用于增量渲染，早先的帧仍使用各自的布局。

## 预览与导出 Mermaid 图表

用 `mermaid.Parse(source, mermaid.Config{})` 解析完整源码。`diagram.Text(columns)` 生成适合当前列宽的 Unicode 字符图，`diagram.SVG()` 返回独立矢量图，`diagram.WritePNG(w)` 写出透明 PNG。三种输出共用解析结果，SVG 和 PNG 共用矢量布局。`Config.Theme` 可指定适合终端明暗背景的 Sketch 主题。导出时禁用源码中的链接和外部图片。

源码按 UTF-8 字节计，含注释最多 64 KiB。流程图最多允许 500 条边。超过任一上限，解析会返回错误码为 `CodeLimit` 的 `*sketch.Error`。图片超过 1600 万像素时，`WritePNG` 返回 `raster.ErrTooLarge`，仍可导出 SVG。若目标只写入部分字节却没有报告错误，`WritePNG` 返回 `io.ErrShortWrite`。

运行 `go run ./examples/mermaid`。支持 Kitty 活动图像且已知单元格像素尺寸的终端显示 PNG，其余终端按宽度显示字符图。显式使用非 UTF 编码的终端显示源码，两种格式均可导出。按 **t** 可在图形终端切换到字符预览，**c** 复制源码，**o** 打开 SVG，**p** 复制 SVG 路径，**n** 导出 PNG 并复制路径。退出后仍可使用已导出的文件。

在作用域工作线程中准备输出。关闭作用域会撤销结果交付。已经执行的 Sketch 解析、布局或栅格化调用会同步运行到返回。示例限制同时计算的预览数量，退出时等待工作线程和已受理的图片上传结束。

Sketch 跟随 Pele 1.13.0。矢量布局会度量宽字符，字符图保留中文标签。SVG 的字形由查看器提供。PNG 的内置字体缺少中日韩字形，会将缺字绘制为方框。需要阅读这些标签时可使用字符图或 SVG。图表语法、布局和命名主题由 Sketch 提供。[Sketch 源码与兼容说明](https://github.com/Gaurav-Gosain/tuios/tree/c593cfbd7425a0e67ea47f8bd4ef570a6e889103/sketch)

## 如实表达复制能力

渲染行通过 `text.Row.Content` 提供 `text.Line` 投影，同时携带软折行元数据和可选的、从一开始计数的 `SourceLine`。显式字素边界会保留到折行、行快照、选择与搜索几何中。`Line.String()` 提供复制或匹配所需的字节，不承担边界的序列化。在不声称拥有通用 Markdown 源映射的情况下，这些信息支持逻辑复制和重排。格式诊断属于准备阶段，解析器、网络或外部渲染器不会在 `Paint` 或 `HeightForWidth` 中执行。

每份 Markdown 快照拥有自己的宽度布局缓存。调用方换用新渲染的快照后，已持有旧快照的读者可以继续读取。如果子块高度和间隔行的总和超过 int 范围，布局会在替换有效缓存前被拒绝。嵌入的 drawable 仍遵循其自身的并发约束。
