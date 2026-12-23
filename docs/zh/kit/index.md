---
title: 外观与组合
description: 应用主题或替换皮肤，同时保留行为和动作身份。
contentType: Conceptual
---

# 外观与组合

语言：[English](../../kit/index.md) | 简体中文

## 行为之上的默认外观

Kit 提供主题、字形选择、被动内容块和常用复合控件。它组合 base 控制器与 scene group，不另建焦点路由、选择模型或语义注册表。平台 → Base UI → shadcn 式层次由普通、可版本化 Go 包表达。

## 稳定的行为部件

交互组件使用显式 `Config` 创建。`Controller()` 返回实际行为所有者。`Element()` 返回其 scene 挂载元素；包含多个实际部件的复合组件则返回场景 group。重复调用不会创建新元素。

构造后始终通过指针持有 live 皮肤。已安装的控制器回调保留该外观所有者；复制结构体会让副本的可编辑字段与真正被测量、绘制的对象分离。这些类型声明不可复制契约，由 `go vet` 检查。需要独立组件时，使用 Config 重新构造；被动内容和不可变主题快照仍保留普通值语义。

通过所有者命令修改保留的外观，例如 `panel.SetFrame(next)`、`dialog.SetWhere(next)`、`editor.SetPrompt(next)`。Getter 返回观察值；修改返回的 `Frame` 不会改变组件。Setter 与行为变更使用相同场景阶段约束，并发布呈现失效。`Box`、`Label`、`Image` 等被动值仍使用普通值构造；由保留它的所有者通过 setter 接受更新。

自定义皮肤可以在挂载前填入 base 元素的绘制与测量槽。挂载期间修改这些槽会被拒绝。Theme 和 glyph 输入只改变外观，不能决定字段焦点、已提交值或动作可用性。

主题自带字形，接收主题的组件同时得到两者。`kit.Suited(ground, locale)` 一次读取终端报告的两个事实：它的颜色，以及它的 locale 能否显示制表符。`Paragraph` 和 `Label` 接收样式而不是主题；需要截断标记时，将 `theme.Glyphs.Ellipsis` 传给它们的 `Ellipsis` 字段。空标记表示静默截断。测量与绘制使用同一个标记；更改 Paragraph 的标记也会改变其布局缓存身份。

固定单元格的部件使用 `kit.CellGlyph`：包括 `Border` 的所有边和角点、`Glyphs` 中对应的字段、仪表标记、滑块与滚动条部件，以及 sparkline 的高度级别。通过 `kit.NewCellGlyph(text)` 构造自定义标记，并处理 `kit.ErrInvalidCellGlyph`：非空标记必须是一个可打印字素，恰好占一个终端列；零值表示不绘制标记。宽度约束由该值负责，组件组合它时无需在绘制阶段重复校验。因此 Box 的测量与绘制对每条边占用的单元格保持一致，绘制内容不会擦除宽边框字形的一部分。

`Glyphs.Rule` 是标签页和 Transcript 固定标题所用横向规则线的字符串图案，按实际宽度测量，可以包含多列或多个字素。`Tabs.SetNoRule(true)` 移除标签下方的那一行；换用其他图案属于主题或 scope 覆盖。`Glyphs.Horizontal` 只提供单列横向边框标记。`Glyphs.Spinner` 是一个字符串，每个字符是一帧。自定义字形集合时，通过 `NewCellGlyph` 构造边框标记，向接收文字的消费者传递已验证标记时调用 `CellGlyph.String()`。其他按实际宽度测量的文字（包括占多列的 ASCII 省略号）仍使用字符串。

`kit.Frame` 保存 `Box` 或 `Panel` 围绕内容的线条、标签和内边距。它的 `Border` 从主题字形中选择线条：留空使用圆角，也可以设为 `kit.Glyphs.Square` 或 `kit.NoBorder`。因此面板显示期间，线条会跟随主题更新。`EditorConfig.Prompt` 以同样方式选择文字，`kit.Glyphs.Prompt` 是主题的标记加一个空格。

`kit.Dress(control, scope)` 为 base 控件提供外观，列表、树、选项、字段或其他任何 `base.Themed` 控件都可以，控件已经在屏幕上时也可以。此后控件按主题绘制，并在主题变化时重绘。控件保留自己的元素、按键和行绘制函数，后者从收到的视图中读取外观。表单把外观分享给它的字段，字段再分享给它的控件；自带外观的不受影响。

`NewDataTable` 按列显示列表的条目。一列的全部内容都写在一个 `kit.DataColumn` 里：标题 `Title`、宽度 `Size`、条目在这一列读作什么 `Text`，以及两个条目如何比较 `Compare`。需要画文字以外的内容（例如进度条）时设置 `Cell`。点击标题按该列排序，再次点击则反转方向。`Controller()` 返回 `base.List`，条目、光标和顺序都归它所有。每帧只计算一次列宽。`layout.Measured` 要读取每一行才能找到最宽的单元格，因此很长的列表宜使用固定或弹性宽度。

设置列表就是各列都没有标题的表格，此时不会绘制标题行。给它一列名称、一列值，再设置 `Keys: base.DefaultSettingsKeys()` 和 `Actions: base.DefaultSettingsActions()`。[dashboard 示例](https://github.com/Tangerg/oolong/tree/main/examples/dashboard) 中两种表格各有一个。`kit.Table` 只绘制各行，没有光标，也不能选择顺序，只要有 `grid.View` 就能使用。

替换绘制槽后仍保留控制器的类型化集合动作和带修订的条目地址。显示错误的那一行不属于指针可以选择的行，语义观察读取同一个错误。详见[类型化控制器动作](../base/index.md#类型化集合与控制器动作)。

Box 标题和页脚的最小宽度、可用文字宽度与对齐起点，都由同一个边框标签内缩策略推导。截断与对齐始终保留角点及其相邻边框。

所有基于 base 控制器的 kit 配置都通过 `Behavior` 组合对应的 base 配置：`ButtonConfig`、`CompletionConfig`、`DataTableConfig`、`DialogConfig`、`EditorConfig`、`FormConfig`、`SliderConfig`、`TabsConfig` 和 `TranscriptConfig`。例如，`kit.SliderConfig{Behavior: base.SliderConfig{Minimum: 0, Maximum: 100}, Scope: scope}` 只在控制器配置中定义数值范围，kit 只补充外观与纯格式化能力。`Behavior` 中属于皮肤自身外观槽位的字段（例如 `FormConfig.Behavior.Look`）必须留空，设置会触发构造错误。

`NewPicker` 为 `base.Picker` 排好版面：一行搜索框、显示匹配项的列表，以及可选的 `Footer` 行。列表在 `PickerConfig.List` 中配置，用户选中的条目交给它的 `Act`。每次搜索后页脚都会重绘，可以用它显示匹配数，或者说明仍在查找。应用自己的按键（例如离开）用 `base.NewShortcuts` 包在选择器外面。

`NewCompletion` 在 `Content` 之上用弹层显示 `base.Completion` 的候选。无论编辑器在内容中的什么位置，弹层都在它下方打开；上方空间更大时改在上方。弹层只覆盖内容，不会移动内容，可用空间也仅限于 `Content`，所以应传入整个页面。弹层打开时，它的按键先于编辑器处理，`Hints` 指定在候选下方列出哪些按键。

要在某个元素旁边放置自己的弹层，为弹层所在的组设置 `Layout`，读取 `space.Area(element)`，它给出该元素在正在绘制的这一帧中显示的位置。元素绘制之后才能查到，所以在覆盖组中要把弹层排在它所属的内容之后。

`DiffCode` 渲染包含新旧行号和可选注释行的 `DiffRow`。复制与搜索使用同一组渲染行。

## 命令面板

命令面板就是在命令登记表上搜索的选择器。给它的列表设置 `Text: base.Candidate.DisplayLabel` 和 `Row: base.PaintCandidate`，让 `PickerConfig.Source` 交付 `base.Matches[base.Candidate]{Items: rows}`，其中 `rows := commands.Candidates(query, func(cmd base.Command) string { return cmd.Title })` 把标题也纳入搜索。各行保持登记表给出的顺序，并像补全列表那样标出名称和标题里匹配的部分。没有找到时，在 `Footer` 里说明。用 `rows[i] = rows[i].WithPrefix("/")` 装饰名称后，高亮位置保持不变。

## 主题所有权

每个动态皮肤只从一个 `Scope` 字段获取主题。主题包含每个角色的样式和部件的字形，两者始终一起变化。通过 `kit.NewThemeOwner(initial)` 创建应用的动态主题，将 `owner.Scope()` 传入组件 Config，并在 UI owner turn 调用 `owner.Set(next)`。所有者使已挂载消费者失效重绘，不重建元素或控制器。`scope.With(kit.ThemeOverride{...})` 创建不可变分支，可用于子树或单个组件，既能替换某个样式，也能替换字形。解析顺序为应用 → 祖先 scope → 当前 scope。固定主题使用 `theme.Scope()`，即一个他人无法修改的私有所有者的 scope；`Scope` 为 nil 时保持终端默认颜色，并使用所有终端都能显示的 `kit.ASCII()` 字形。

覆盖字段使用指针，显式零样式可恢复终端默认值；构造时复制指针指向的值。展示期间或存在未提交帧时，主题修改会被拒绝，与控制器修改共用纯度边界。

适配终端的中性色角色使用具名对比策略。选区、新增内容和删除内容即使当前比例相同，也各自拥有独立语义策略；上下文和分割线分别派生自弱化文字与边框角色。

## Transcript 示例

`kit.NewTranscript(TranscriptConfig{Behavior: base.TranscriptConfig{Publisher: publisher}})` 返回皮肤；`base.TranscriptConfig.Validate` 拒绝的配置会令其 panic，来自程序外部的设置应先校验。通过 `skin.Controller().AddDocument(document)` 添加源文档，再挂载 `skin.Element()`。控制器拥有阅读、选择、固定标题与保留策略；kit 根据同一份候选布局绘制选区、匹配标记与固定标题。需要装饰 Transcript 的绘制槽调用 `skin.Draw(frame)`，在其返回的窗口上继续绘制。

设置 `DialogConfig.Fit` 的对话框按放置宽度测量内容来决定面板高度，上限为 `Where.Height` 或可用空间，并随内容增减而伸缩，表单无需为可能出现的验证消息预留行。内容持有键盘焦点的面板用主题的 `Accent` 绘制边框，接收按键的区域因此一目了然。被动内容通过 `scene.NewElement(scene.Passive(content))` 放入场景；需要被自动化定位时，在配置上补充 `Key`。

需要让计数、耗时或状态保持完整的状态行与标题行使用 `kit.Split`：`Start` 按省略号截断，`End` 完整地贴在右边缘；一行放不下两者时，`End` 整体隐藏而不会被截断。

用 `kit.Stack`、`kit.Indent`、`kit.Gap`、`kit.Label`、`kit.Framed` 和 `kit.Disclosure` 组合被动条目。每个部件的文本投影都落在它绘制的行与列上，组合后的条目按显示内容复制、选择和搜索；不投影文本的部件保留空行。`kit.Entry` 可以给其中任意一种加标签：它的 `Body` 可以是段落、渲染后的文档或 diff。`kit.Framed` 把正文放进 `kit.Box`，作为一个整体块；`kit.Disclosure` 是一段摘要，标记说明是否有详情、详情是否展开；何时展开由其所有者决定。

具有固有宽度的 base 控件在横向测量时会报告它，所以包住 `base.Completion` 的面板测得的是最宽候选项加上自身边框。弹层尺寸用 `panel.Element().Measure(layout.Across, height)` 计算（height 是它可占用的高度），不要手工把边框加到 `Completion.Width` 上。

渲染器不会因为内容滚出屏幕就让其退休，主题也不会最终化流。参见带测试的[流式示例](https://github.com/Tangerg/oolong/tree/main/examples/streaming)和[流式指南](../guides/streaming.md)。
