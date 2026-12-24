---
title: 行为组件
description: 组合场景原子能力，并让每个值只有一个控制器所有者。
contentType: Conceptual
---

# 行为组件

语言：[English](../../base/index.md) | 简体中文

## Base 的职责

Base 提供更换外观后仍可复用的行为：编辑、选择、列表、表单、对话框、标签、滚动、Transcript 和虚拟窗口。它导入 core 合同，不导入 kit 或应用运行时。Base 组件暴露稳定的 `Element()` 与具体类型化操作，皮肤绘制同一个行为部件。

## 值与部件

控件拥有自己的答案。表单提交的内容、自动化读到的内容和绘制出来的内容都取自控件。`Select` 和 `Slider` 把答案放在 `base.Value[T]` 里：把同一个 `Value` 作为 `Owner` 交给多个控件，它们显示并修改的就是同一个值，没有需要同步的副本。`EditSession` 拥有文本与修订映射；编辑器组合文档并拥有视图交互。

`Value.Set` 让一个值生效，供决定这个值的代码使用。`Value.Request` 请求一个值，按键、点击和自动化请求都是这样做的，由 `ValueConfig.Change` 决定。它返回 `scene.Applied` 表示接受，返回 `scene.Started` 表示稍后再调用 `Set`，返回 `scene.Unchanged` 表示谢绝。在稍后那次调用之前，原来的值仍然有效；再次请求原来的值会撤回仍在等待的请求。所有显示这个值的控件都跟上之后，观察者才会收到变更通知。

`base.NewField` 在控件上方放标签，在下方留一行显示答案的问题。只要有 `Element()` 和 `Revision()`，任何控件都能放进字段：任意高度的编辑器、滑块、列表、树，或你自己的控件。焦点离开控件时和表单提交时会运行 `Check`，它发现的问题在答案改变后失效。如果检查还读取了其他内容，那些内容改变时请调用 `InvalidateValidation`。

检查发现的问题出现在控件的语义节点上：`StateInvalid` 加上 `Description`。控件自身的失败也在那里报告，例如请求被拒绝或复制失败，并占用控件自己的一行只读反馈。`Field.Error` 只保存检查发现的问题。即使一行放不下，语义观察仍保留完整文本。Editor 的 `MaxRows` 只限制文本行，反馈另占一行。

控件实现 `base.Spoken` 时，`Field.Ask` 和 `Field.Reply` 用文字提问和回答。回答用标签指明选项，不区分大小写。没有其他标签以同样的文字开头时，只说开头即可；完整标签优先于更长的标签。控件无法接受的回答不会改变任何内容；没有通过检查的回答会保留下来，供读者修正。`ErrReplyUnavailable` 和 `ErrValidationSuperseded` 表示换一种说法也无济于事，提问方应当停止。返回错误不代表什么都没有发生：值的所有者可以在应用或启动变更的同时报告错误，字段不会撤销它。

初始设置放入组件的 `Config`。后续通过 `SetLabel`、`SetMaxRows`、`SetLook` 等命令修改控制器，并通过对应的 `Label()`、`MaxRows()`、`Look()` 读取。命令检查场景的变更阶段，并使对应元素失效，因此标签、几何与代理观察不会绕过模型修订而改变。呈现期间或帧候选尚未结算时，修改会在设置改变前被拒绝。字段不转发其中控件的设置，请直接在控件上修改。

使同一界面上叠加的多个浮层（例如相互打开的对话框）放进 `base.Layers`：`Show` 把浮层放到最上层或将其提升，最上层的模态浮层持有键盘焦点，直到它被关闭。

每个控制器都用构造函数创建，例如 `NewList(ListConfig[T])`。构造函数会建立场景看到的唯一元素，因此零值控制器无法显示，nil 控制器属于编程错误。构造函数遇到拒绝的配置时 panic；来自程序外部的设置应先用 `TranscriptConfig.Validate` 与 `VirtualConfig.Validate` 校验。`Do(action)` 报告控制器是否消费了该动作，而不是工作是否成功。`Completion.CurrentToken()` 在只读借用中查询配置的 token 来源，返回 token 及其是否可用；`SetCurrentToken` 替换该来源。

每个响应按键的控制器都有一个 `Bindings()`。`SetMap` 替换按键映射，`Map` 返回当前设置的映射，使用默认映射时返回 nil。`Keys(action)` 给出执行某个动作的按键序列（包括默认绑定），帮助行据此显示。场景把按键交给拥有焦点的控件。组合把焦点留在一个控件上时，在包住两个控件的元素上设置另一个控件的 `Bindings().Answer`，就能把按键交给它：设为该元素的 `Shortcut`，它先于焦点控件收到按键；设为 `Handle`，则在焦点控件之后收到。决策旁边的 viewport 就这样用决策不需要的翻页键滚动。`Bindings().Handle(key)` 只转交一个按键，返回控件是否用了它。按键序列属于输入它时的焦点和当时光标下的条目，两者任何一个改变，仍在等待下一个按键的序列就会结束。刷新之后光标仍在同一条目上，序列就继续。

`base.NewShortcuts` 在任意元素外面包上你自己的按键映射和 `Do`，并且可以嵌套。按键先由外到内交给设置了 `First` 的快捷键，再交给内容，最后由内到外交给其余快捷键。序列中间的按键会先交给开始这个序列的元素，再轮到它里面的部件，因此里面的编辑器不会把它当作文字输入。参见 [组合行为与外观](../guides/components.md)。

`Group` 和 `Overlay` 始终是 scene 机制。对话框焦点策略、标签激活和列表选择复用这些机制，不另建挂载或路由树。更换外观保留行为部件的元素身份与动作绑定。

`base.NewLookup` 提出一个可能要等一会儿才有答案的问题，只转交最新那个问题的答案。`Ask` 会结束上一个问题。`Source` 收到一个随问题结束的上下文，以及一个 `deliver` 函数，在界面线程上当场调用或稍后调用都可以。迟到的答案和第二次交付都不产生作用，前后两个问题完全相同也是如此。需要在后台查找时，用跟随该上下文的作用域启动任务，即 `runtime.NewScope(program.ScopeConfig{Context: ctx})`，再从任务的 `Apply` 里调用 `deliver`。[files 示例](https://github.com/Tangerg/oolong/tree/main/examples/files) 就这样读取选中的文件。

`Completion` 为光标处的词元查找候选。`CompletionConfig.CurrentToken` 读取这个词元，`Source` 按上述约定查找候选。在 `Editor` 中指定保存文本的编辑器，文本、光标或选区的变化改变了词元时就会重新查找。只有持有键盘的编辑器才有补全：焦点离开后候选随即关闭。使用自己的输入控件时，在光标移动后调用 `Refresh`。候选到达之前 `Pending` 为真。用户关闭弹层或接受候选后，在词元改变或光标离开它之前，不会再次查找。`Offer` 直接打开已有的候选。有 `CurrentToken` 时，只要它找到的是给出候选时的那个词元，候选就有效。没有时，`Editor` 的文本、光标或选区一有改变，这次提供就彻底结束，光标再回到原处也不会恢复。`Row` 和 `Width` 替换默认的行绘制函数 `base.PaintCandidate` 以及它要求的宽度。设置 `ClickAccept` 后，点击候选即可接受。

`base.NewPicker` 把查询框和显示匹配项的列表合在一起。查询框保持键盘焦点，列表先于查询框处理绑定给它的按键：默认是上下方向键、翻页键和 Enter，所以 Home 和 End 仍归文本使用。没有 `Source` 时，查询直接筛选列表已有的条目，从查询框里已有的文本开始，用 `List.SetItems` 替换这些条目。有 `Source` 时，每次查询得到一份 `base.Matches`：条目、需要列表排序时使用的模式，以及显示在各行下方的错误。列表在 `Source` 运行之前清空，匹配项到达之前一直为空，因此不会选中上一次查询的匹配项。只有 `Source` 能填充这个列表，对它调用 `List.SetItems` 会 panic。数据变化后调用 `Refresh`，`Source` 会再次被询问。第一次编辑，或者调用 `Reset` 或 `Refresh`，才会开始第一次搜索，在此之前列表显示配置里给出的条目。`Reset` 开始一次新的搜索，撤销不会回到上一次。列表的模式跟随查询，对它调用 `List.SetPattern` 会 panic。选择器离开屏幕时，正在进行的查找随之结束。离开期间编辑查询会清空列表。它回到屏幕时，如果查询已经改变，或者那次查找还没有结果，就会重新搜索。

每次调用 `Dialog.Show` 都开始一次新展示。重复调用会保留已挂载的内容并返回 false。发起延迟工作前保存 `dialog.Presentation()`，回调时检查其 `Valid()`。场景会等新展示的帧确认写出后再路由普通按键和粘贴。对话框自己的按键用 `base.Shortcuts` 包在内容外面。

本地搜索栏如果要立即接收快捷键之后的文字，可以在当前 `base.Layers` 中显示非模态编辑器。先用 `opener := layers.Content().RememberFocus()` 保存焦点，再调用 `layers.Show(field.Element())` 并检查 `field.Element().RequestFocus()` 返回的错误。同一批输入里的按键和粘贴都会交给该编辑器。关闭时移除编辑器并调用 `opener.Restore()`。确认操作仍使用对话框，避免尚未显示的请求收到答复。

## 列表与树

`List` 和 `Tree` 每行显示一个条目。两者都按给定的顺序保存条目，从不重排。列表显示模式匹配到的条目，匹配最好的在前，排序则按某一列排列这些条目。树显示没有被收起的分支遮住的条目。因此清除模式或排序后，之前的内容原样回来。`Items` 和 `Len` 针对条目，`Shown`、`At`、`RowAt`、`Selected`、`Current` 和 `Hit` 针对行。

两者都接收 `RowsConfig`。如果用户阅读期间会替换条目，就设置 `Key`：`SetItems` 之后，光标和树中展开的分支仍在原来的条目上，无论它们移到了哪里。光标所在条目消失时，光标留在原来的行。没有键的条目按位置识别。两个条目的键相同时，在任何改变发生之前 panic。点击、按键序列和 Enter 也这样跟随各自的条目。没有键时，每次替换都会让它们结束，因此不断刷新的列表需要设置键。

`Text` 给出条目读作什么。默认行绘制它，模式与它匹配，自动化读取它。`List.SetPattern` 把光标放在最佳匹配上。`List.Reset` 同时替换条目和模式，观察者只会看到新结果的首个匹配项。`Subscribe` 报告行或光标的每次变化，预览据此更新。

`ListConfig.SortColumns` 给出按每一列比较条目的方法。`SortBy` 按某一列排序，对当前列则反转方向；`SetSort` 指定确切的顺序；`ClearSort` 结束排序。列表之后收到的条目按同样的方式筛选和排序。

树的条目是一个扁平列表，顺序与完全展开的树一致，`TreeConfig.Depth` 说明每个条目有多深。只有两个深度的比较有意义，因此缩进、路径分隔符的个数或标题级别都可以直接使用。

`Act` 对一个条目执行动作：点击或绑定的按键执行 `base.Activate`，按键映射绑定的其他动作只要控件自己不用，也会交给它。设置列表就这样绑定 `base.Increase` 和 `base.Decrease`。`Act` 返回实际产生的效果，并另外返回错误，错误显示在各行下方，直到下一次动作。没有产生效果并返回 `scene.ErrUnavailable` 表示谢绝该动作，按键留给外层控件。按键只对上一帧已写出、位于光标下的条目触发 `Act`。程序自己调用时用 `Request(ctx, row, action)`：它直接返回结果和错误，不移动光标，也不改变屏幕上的错误。

`Row` 代替默认画法绘制一行。它收到 `RowView`，其中有单元格、本帧的外观和指针；还收到 `Row`，其中有条目、读作什么、匹配了哪些部分、深度，以及是否选中、展开或属于答案。`view.Band(row.Selected)` 填充选中的行并返回书写用的样式。`view.Target(area, action)` 给行内一块区域指定自己的动作，并说明指针是否在其上或正按住它。区域重叠时，最先声明的一个接收指针。在另一个条目或另一块区域上松开的按压，或者条目已经消失的按压，不执行任何动作。只有询问过指针的行会随指针移动重绘。`FollowSelection` 在调整大小后保持光标可见，并让滚轮移动光标。

`Select` 和 `MultiSelect` 把选项显示为同一种行，默认上下排列，设置 `Axis: layout.Across` 则左右排列。选项由它的值识别：`Choose(value)` 和 `SetTaken(values)` 按值指定选项，替换选项时答案跟随它的选项，两个选项的值相同会 panic。`base.YesNo("是", "否")` 为 `Select[bool]` 提供两个答案。点击或 `base.Toggle` 会选取 `MultiSelect` 的一个选项，或将其取消。

## 类型化集合与控制器动作

List、Tree、Select、MultiSelect 和 Completion 在已有元素上提供 `base.ActionReadItems`。传入 `CollectionQuery{ContentRevision: observed.Content.Revision, Start: start, Limit: limit}`，得到所显示各行的 `CollectionPage[T]`，以及当前选择与总条数。每一行就是绘制函数收到的 `Row[T]`。零 limit 使用 `DefaultCollectionPageSize`，超过 `MaxCollectionPageSize` 的请求不可用。条目内部引用沿用控制器普通快照 API 的所有权合同。Completion 的行保存 `Candidate`，选项控件的行保存 `Option[T]`。

`CollectionIndex{ContentRevision: observed.Content.Revision, Index: index}` 仅指向该修订顺序中的一行。替换条目、筛选、排序或展开分支都会使旧位置地址失效。无效或过期地址返回 `scene.ErrUnavailable`，不会钳制到另一条目。重试前先观察当前内容修订，再读取新页。

| 控制器 | 动作 | 参数 | 结果 |
| --- | --- | --- | --- |
| List、Tree、MultiSelect、Completion | `scene.ActionSelect` | `CollectionIndex` | `CollectionSelection[T]`，包含光标所在的行 |
| Select | `scene.ActionSetValue` | 某个选项的值 `T` | 当前生效的值 |
| Slider | `scene.ActionSetValue` | 范围内的 `int` | 当前生效的值 |
| Completion | `scene.ActionActivate` | `CollectionIndex` | 已接受的 `Candidate` |
| List、Tree | `scene.ActionActivate` 以及 `RowsConfig.Actions` 中的每个 ID | `CollectionIndex` | `struct{}`；仅在配置了 `Act` 回调时提供，光标先移到该条目再执行回调 |
| List | `scene.ActionFill` | 模式 `string` | 当前模式；仅在配置了 `Text` 时提供 |
| MultiSelect | `scene.ActionSetValue` | 选项的值 `[]T` | 按选项顺序返回的已选值 |
| Tree | `scene.ActionExpand`、`scene.ActionCollapse` | `CollectionIndex` | 当前分支展开状态 |
| List | `base.ActionSort` | `SortOrder` | 脱离所有者存储的当前 `*SortOrder`；仅在 `SortColumns` 中有列可以比较时提供 |
| List | `base.ActionClearSort` | `struct{}` | `struct{}`；仅在 `SortColumns` 中有列可以比较时提供 |
| Viewport、Transcript | `base.ActionScroll` | `ScrollRequest` | 当前行偏移 |
| Form | `base.ActionReadSubmission` | `struct{}` | 当前 `Submission`，包含其不透明 ID |
| Form | `base.ActionCancel` | 提交返回的 `SubmissionID` | 当前 `Submission` |

动作组合键盘和指针使用的同一所有者操作。设置已经生效的排序顺序报告没有变化，`SortBy` 则反转它。设置答案时，不在选项中的值、超出范围的数字和超过上限的选择，都会在任何改变发生之前被拒绝。表单取消请求在应用结算前报告 `Started`；旧 attempt ID 不能取消后续提交。

Completion 激活动作在一次操作中接受地址指定的候选，不依赖当前选择。后续 offer 会使旧地址失效，因此自动化不需要可能跨越候选版本的“先选择、再接受”流程。物理 Enter 仍接受当前候选。候选已关闭或编辑位置已过期时，所有集合动作均不可用。

展开或收起树的其他分支时，光标仍在它的条目上，仍在等待的按键序列也会继续。收起光标外层的分支时，光标移到该分支，此时先结束按键序列，再通知订阅者。

所有者返回错误时，请求已被接受的 `Applied` 或 `Started` 效果仍然保留。按键或点击发起的请求把错误留在控件上，直到下一次请求。`Button.Press`、`Value.Request`、`Slider.Request` 与语义动作把错误返回给调用方，控件上关于上一次按键或点击的反馈保持不变。

UI 反馈属于最近一次 UI 请求。回调同步发起新请求后，较早请求的返回不能覆盖新反馈。Form 在既有提交身份内按相同规则记录取消反馈，成功重试会清除之前的取消错误。类型化的程序请求与语义请求仍直接返回自己的结果和错误。

领域回调必须返回合法的 `scene.ActionState`。类型化动作、`ValueConfig.Change`、`RowsConfig.Act` 和 Form 共用 `ActionState.Validate`；未知结果会在成为控制器接纳的结果前被拒绝，返回 `scene.ErrInvalid` 并保留领域原始错误。拒绝非法报告不会回滚外部所有者已经执行的效果。

Form 即使同时收到错误，也保留回调报告的 `Applied` 或 `Started` 结果及提交 ID。`Started` 继续等待结算，其伴随错误可通过 `Submission` 和 `Error` 查询。显式取代旧提交时返回 `ErrSubmissionStale`，但不抹掉旧回调已经接受的效果。

没有字段的表单（例如只询问是否继续的提示）自己获得键盘焦点，让提交与取消键能到达它。`Form.Set` 在改变字段关系前校验完整替换。替换成功会撤销表单旧的延迟快捷键和未完成键序列，即使当前焦点字段仍然挂载。被拒绝的替换保留原有关系与键序列。发起提交会先发布新的空闲尝试和已清除的反馈，再进入外部验证。即使验证异常退出，观察者仍能看到旧尝试已经结束；随后返回的验证错误另行发布自己的反馈。待处理 ID 一旦被撤销，即使发布或 resolver 清理发生 panic 或调用 `Goexit`，已配置的 `Cancel` 回调仍会被调用。取消回调看到替换后的状态，也不能再结算旧 ID。取消回调自身的 panic 正常向外传播。

按键序列通过 `Matcher.Handle` 的生命周期谓词捕获 `scene.KeyboardLease`。键盘路由内的接收者在焦点移动于其后代之间时保留凭证；显式转交给路由外接收者的输入（例如补全弹层）借用当前输入起点的生命周期。没有焦点时，活动模态层或 root 内容提供这个起点。离开作用域、卸载或关闭 root 会永久撤销旧凭证，包括已排队的 resolver；焦点回来不会恢复旧输入。未挂载控件可以接收新的本地输入，直到下次挂载。独立 matcher 可传 nil，由直接调用方管理生命周期。

## 编辑器的插入位置

`text.Position` 保存逻辑行、字节偏移和换行方向。`base.Point` 表示终端行列。可以把 `editor.At(x, y, width)` 的命中结果、`editor.Cursor()` 或 `snapshot.Cursor` 直接传给 `editor.SetCursor`。切换焦点、在共享视图中编辑其他行、撤销和重做都会保留光标所在的换行侧。点击按当时屏幕上的文字放置光标。如果文字此后已经改变，编辑器只获得焦点，光标留在原处。

在发起编辑的视图中撤销替换，会恢复原文、选区和选择方向。再次输入会替换这段文字。共享同一会话的其他视图按文档变化映射自己的选区。

当行尾只剩一格，宽字符会折到下一行。上一行的行尾和下一行的行首共用同一个字节偏移。`text.Backward` 在上一行还有空位时优先停在行尾，默认的 `text.Forward` 停在下一行行首。用 `a.Compare(b)` 比较逻辑顺序。只改变换行方向不会选中文字，也不会取消同一位置等待中的粘贴。编辑、移动光标或重置文档都会取消等待中的粘贴，即使文本和光标随后又变回原样。

上下移动经过短行或窗口缩放时会保留目标列。在变窄的行上，光标最多到达最后一格。遇到原子元素时，光标沿移动方向吸附到元素边界。

用 `editor.ReplaceElement(line, start, end, base.ElementSpec{Kind: kind, Text: body, Value: value})` 一次将指定行内的字节范围替换为原子元素。补全时可以直接替换词元，无需先移动光标创建选区，一次撤销即可恢复。

用 `session.Capture(start, end)` 保存草稿，两个参数都是整个文档中的字节偏移。返回的快照保存文本和完整原子元素的 ID，值可以通过 ID 读取。在同一会话调用 `editor.SetContent(draft)` 会一次恢复文本和元素身份。订阅者能直接读到完整草稿，用户撤销一次即可返回召回前的文档。

用 `draft.Project` 把捕获范围投影为字符串。回调收到完整元素的身份、类型和文本。返回原文会保留元素，返回替换文本会转换元素，返回空字符串则按 `RemoveElement` 的间隔规则省略元素。投影不改变编辑历史。用 `id.Value()` 读取调用方提供的值。快照、撤销和重做共享该值，应将其视为不可变数据。`editor.Snapshot()` 同时保存内容和光标。`editor.Restore(snapshot)` 一次发布两者并清除旧撤销历史。`TokenAtCursor` 排除与原子元素相交的词元。

补全会检查触发符前的完整字素。在 `café@example.com` 中，即使重音符由独立码点表示，@ 仍紧跟字母。在 `@dir/café@example.com` 中，只有第一个 @ 会触发补全。光标位于词中时，只用光标前的内容搜索，接受候选会替换触发符后的整个词。

多行编辑器启用 `text.LayoutConfig.ReserveCaret`。逻辑行恰好填满末行时，投影添加空续行容纳末尾插入位置。高度、滚动、垂直移动、命中和选区共用这份投影，行号槽和缩放同样遵守此映射。每个视图只重新排版会话替换的行。撤销和重做对被替换的行执行同样的操作。普通文本布局仅在明确请求这项编辑策略时才改变被动行数。

用 `ElementSpec.SpaceAfter` 请求可移除的尾空格。标签会与相邻字素合并时，编辑器也会插入分隔空格。移除元素或在投影中省略它会一并去掉归它所有的空格。用户重新输入的空格归正文所有。`EditContent.Split` 返回正文和按字节定位的元素，`Editor.ResetContent` 一次重建文档并赋予新身份，偏移相同时保留原顺序。内部剪回保留元素值，外部剪贴板只传递文本。`EditSession.Reset` 和 `Editor.ResetContent` 会清空撤销与剪回历史，并使原有的 `Editor.Target` 失效。

`Editor.RemoveElements` 将同类元素的删除合并为一次撤销操作，各个视图都按实际删除的区间映射光标。用 `change.Position(offset)` 跟踪区间之间未改动的文本。`change.Bounds()` 返回包含所有改动的字节范围，起点共用，前后两个终点都不包含在内。插入和恢复元素时才会调用准入回调。粘贴的内容经过滤变为空时会保留选区。

提交词元所在文本的按键交给 `Completion.Submit` 处理。挂载后，键盘只能接受已经呈现的选中行。`Map.SetPressOnly` 可以阻止终端明确报告的按键重复。`Commands.Find` 优先返回精确名称或别名。

接受候选时，它的文本会替换 `Editor` 中的词元，除非 `CompletionConfig.Accept` 另有安排；替换后的文本不会再查找一次。候选移出屏幕时随即关闭，进行中的查找也会结束。不在屏幕上的补全不查找，回到屏幕时再为当时的词元查找。补全始终属于它的编辑器；用 `SetCurrentToken(nil)` 可以将它关掉。

在 composer 示例中输入 `see @arch`，再加一个 `z`，向左移动一格，等候选出现后按 Tab。查询内容是 `arch`，替换范围包含末尾的 `z`。弹层由 [`kit.NewCompletion`](../kit/index.md) 绘制。

用 `PresentedCurrent` 让快捷键作用于列表或树中光标下的条目。只有上一个写出的帧在光标处显示了该条目，它才给出答案。要执行动作时，用 `commands.Find(query)`。每个 `CommandMatch[T]` 在本次搜索中一并取得命令和注册值。之后重新注册命令不会改写这份结果。和 `Lookup` 一样，值里的指针仍指向原对象。

为补全弹层或命令面板交付 `commands.Candidates(query, func(cmd base.Command) string { return cmd.Title })`。回调为 nil 时只查名称和别名。`Candidate.LabelMatches` 的字节偏移从 `candidate.DisplayLabel()` 开头算起，`Label` 为空时显示 `Text`。`DetailMatches` 从 `Detail` 开头算起。`WithPrefix` 只移动标签的匹配位置，保留原来的插入文本。

名称和别名指向同一条命令。替换命令时，注册顺序和使用记录保持不变，新注册中省略的别名会被释放。精确命中别名可以让命令排在首位。隐藏别名的匹配位置不会用来高亮可见文字。

自定义搜索顺序时，每次查询用 `fuzzy.NewMatcher(pattern)` 创建一个匹配器，在同一个 goroutine 中对各个标签调用 `Score`。下次调用后，先前结果的字节偏移仍然有效。只需知道隐藏别名的最高分时，用 `BestScore`。

`EditSessionConfig.AcceptElements` 在插入结构化元素前检查完整的候选内容，包括粘回和恢复。回调不能修改该会话。拒绝插入会保留视图和编辑历史。

`BrowseHistory` 借用只读记录并保留不同类型的起始草稿。替换阅读内容前用 `TranscriptSearch.Capture` 保存 `ReadingState`。将它和新旧块映射传给 `TranscriptSearch.Restore`，恢复搜索并获知阅读位置是否保留。用 `TranscriptView.VisibleBlock` 在本帧的可见正文内绘制装饰。

若恢复后的首帧尚未提交就再次更换内容，可以再调用一次 `Capture`。待恢复的锚点已经指向替换后的内容块。手动滚动会取代这次恢复请求。

## 对话框

设置 `DialogConfig.Layers` 后，对话框在显示时自动挂载。`CloseRequest` 统一处理输入和语义动作发起的关闭请求。调用 `Dismiss` 直接关闭，或调用 `Pause` 以便下次 `Show` 时恢复原字段的焦点。

## 富内容行为

当最终文本可能修正先前片段时，调用 `StreamDocument.Finish(source)` 撤销过期准备并关闭输入。省略发布器并设置 `KeepCompleted` 即可在本地回收内容。`AddPending` 保护未完成的被动内容，直到调用 `Complete`。可在 `Retired` 中释放关联资源。显式设置 `MaxItems` 可限制未完成的引用数量。

使用 `transcript.Item(id)` 或 `transcript.ItemAt(index)` 获取仍保留的条目。找不到时两者均返回 nil。条目的 `Body()` 返回当前正文，首次准备前可能为空。`transcript.Layout().Block(id)` 读取上次提交的布局投影。保留条目引用，移出后仍可读取发布回执。

`TranscriptConfig.Gesture` 区分单击、拖选、选词和选行，其他块的变化不影响它们。所点的块在此期间改变时，单击仍会报告，并设置 `Changed`，因为 `Row` 处可能已经是别的内容。只有块不变时才能选取其中的文字：拖选的起点所在块改变时，拖选结束；如果只是拖到的块改变，选区退回起点，继续移动时重新选取。`Visible` 返回含首尾的可见范围。重建时将旧阅读锚点映射到保留的块，在首帧前调用 `RestoreReading`。

`Transcript.AddDocument` 只连接一次 `StreamDocument`。此后的变更、EOF 准备、部分结果策略、发布准入、退休和订阅清理，由所属对象推进。调用方无需重复 Feed/Changed/Finish/Commit 协议。

显示条件变化时，调用 `document.Refresh()`，再次安排文档准备。流式接收期间和 EOF 后均可使用。刷新会撤销先前的准备结果，新内容被接受之前仍然显示原有内容。`DocumentChange.BodyRevision` 标识显示版本，`PreparedRevision` 标识对应的源版本。

`preparation.Queue` 在后台渲染文档、排版 Transcript 保留的内容，并合并重复的工作。[流式内容](../guides/streaming.md)说明三者如何连接。`transcript.Bodies()` 给出所有需要排版的正文。

`Transcript.ClearCurrent` 可以清除当前条目，同时保持视口位置和文本选区。

被动内容通过 Transcript 修改，而不是绕过它。`Transcript.Replace` 在同一身份下替换条目内容：展开的详情或到达的结果保持原位，阅读位置也保持不变，只有触及该条目的选区会结束。由所有者而非发布者决定保留哪些内容时，`Transcript.DiscardBefore` 释放已经稳定的内容；`Transcript.RevealBlock` 把条目滚入视野，下一帧之前的缩放或其他变化移动了它也不受影响。离开末尾阅读时，上方任何内容变化都不会移动正在阅读的文字。为显示变化而重建 Transcript 会一次性丢掉这些保证。

Transcript 还维护一个当前条目，即复制等命令所作用的条目。在它的按键映射中绑定 `SelectPrev`、`SelectNext`、`SelectFirst` 与 `SelectLast` 即可逐条移动，并把落点滚入视野；没有当前条目时，移动落在读者看得到的位置：`SelectPrev` 落在视野中最后一个条目，`SelectNext` 落在第一个。按下某个条目会让它成为当前条目，`Current` 与 `SetCurrent` 直接读取和移动它。保留策略不会让它指向已退休的条目：当前条目退休时，最旧的保留条目成为当前条目。绘制槽用 `TranscriptLayout.Extent` 给出的行范围标记它，`TranscriptLayout.BlockText` 按选中整条时的复制规则读取它的文本。

`Transcript.Close` 释放自己持有的已提交几何、呈现快照、内容条目与订阅，即使后续不再绘制也完成释放。调用方此前保留的布局继续保持不可变，并按自己的生命周期保留内容。

`Selection` 存储相对内容的逻辑端点；`Scroll` 拥有阅读意图；`Sticky` 拥有可固定内容身份。Transcript 的帧候选组合它们的投影，绘制不推进这些状态。`Scan` 是有界同步搜索，可由调用方作为作用域工作调度，并仅接受匹配内容修订的结果。

`ScrollLayout.Reveal`、`Resize` 与 `Anchor` 只细化候选几何，不改变末尾跟随意图。该转换属于显式的 `Scroll` 命令，取消候选帧也不能改变它。晚到的发布拒绝在保存错误后使 Transcript 场景元素失效，同时保留原有内容修订与选区。

公开控制器命令在整个变更完成后，通过同一个元素发布失效通知。复合操作在内部组合原子能力，由外层完整操作统一发布；调用方无需维护第二条通知路径。没有改变值的命令不会推进模型修订。

Transcript 滚动的是完整视口。固定标题覆盖顶部行，不缩小滚动范围或翻页步长。自定义皮肤从 `TranscriptView.BodyFrom` 开始绘制 `TranscriptView.Body`；这个正文起点包含被覆盖的行，因此与 `Scroll.Offset` 不同。指针映射和阅读锚点消费同一投影。从缩小后的正文起点重新选择标题，会在章节边界形成循环布局决策。

## 大数据集

`VirtualWindow.Resolve` 在绘制前的所有者阶段显式运行。`VirtualSource` 提供数据集修订、稳定 key 与纯高度测量。窗口仅保留已实例化元素和有界测量；key 留在窗口内时复用同一元素。离开窗口会卸载 target；之后重新出现拥有新的挂载生命周期。

所有相关高度已知前，总高度明确标为估计。元数据索引与保留的测量记录受 `MaxItems` 限制，键存储受 `MaxKeyBytes` 限制，每次解析的新测量工作受 `MaxMeasurementsPerResolve` 限制。同一源修订和宽度下，滚动保留已知高度，前缀位置不会退回估计值。挂载元素仅保留可见与预取窗口。[历史与虚拟化](../guides/history.md) 说明归档内容的独立所有权。

未配置 Build 时，虚拟窗口可以只测量范围，不挂载行，scene 布局也只描述真实子项。高度估算被修正时，原始滚动请求保持不变；最终 offset 从计算出的范围读取。

## Transcript 搜索

在工作协程中运行 `TranscriptSearch.Watch`，提供调度器、场景变化订阅和当前文本记录。在界面所有者上调用 `Find` 和 `Step`。重排时尽量保留当前命中项。更换查询或投影后，旧匹配和错误均不会送达。

`Watch` 搜索的内容与 `TranscriptLayout.Text()` 一致。下次调用 `Find` 前，只要文本字节完全相同，就能把已有命中区间投影到当前屏幕行。裁剪改变文本时会重新匹配。没有文本投影的内容块只占屏幕行，不额外插入换行。跨过这些行的匹配在对应位置保留零宽片段。明确投影出的空行仍会产生换行。重排按块内的命中顺序恢复选中项，即使多个结果落在同一格也能区分。原块消失时，按结果集中的总序号定位。

`base.Scan` 取消后返回取消原因，不返回部分匹配。普通文本搜索会在扫描中检查取消，包括没有命中的长行。正则搜索需要等 Go 正则引擎返回后才能报告取消。即使忽略大小写的匹配改变了字节长度，命中列仍按原始显示文本计算。

显示零命中前先检查 `search.Pending(layout)`。扫描期间，`Step` 会记下当前查询的相对移动量，等下一份有效结果到达再合并执行一次。步数为零时会将当前命中项滚入视野。重新调用 `Find`、结果为空或扫描失败，都会清除待执行的移动。

视口变矮、相同文本在新宽度下重新折行或其他条目变化时，`RevealMatch` 都会让命中项保持可见。手动滚动优先。只想更换选中项并保留阅读位置时，使用 `SelectMatch`。

先保留实际搜索的布局：`source := transcript.Layout()`。从 `source.Rows(...)` 计算匹配，再调用 `transcript.SetMatches(source, matches)` 并处理返回错误。宽度变化、正文替换或切换 transcript 都可能让物理行列失效。收到 `base.ErrStaleMatches` 时，取当前布局重新计算。自定义绘制器遍历 `MatchesIn(source, from, to)`，取得每个相交行的绝对单元格矩形和原始结果序号。将序号与 `CurrentMatch(source)` 比较即可绘制当前匹配。两处使用本次正在绘制的布局。
