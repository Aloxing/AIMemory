# AIMemory 设计系统

v1.0.0 的界面以用户提供的参考仪表盘为视觉基线，重构为 **深色工作台**：近黑画布、石墨面板、翠绿强调、完整文字侧栏，以及由指标卡、面积图和数据表组成的总览。设计目标是让项目记忆像一个可操作的数据产品，而不是通用后台或营销页面。

设计倾向：

- **深色默认 + 翠绿 Primary**：`#0a0a0a` 主画布、`#171717` 侧栏/面板、`#262626` 细边框，翠绿 `#00bc7d` 用于主操作、选中、增长指标和图表；保留浅色主题，使用中性白灰与深绿 Primary。
- **完整文字侧栏**：左侧是 252px 可折叠文字导航，顶部为 Logo 与 AIMemory 品牌，下方是绿色 Quick Create、收件箱按钮、分组导航；底部是设置、帮助、搜索与本机工作区。Ctrl+B 或顶栏按钮折叠成 64px 图标轨。
- **主区独立顶栏**：品牌移入侧栏后，顶栏只覆盖主工作区，包含侧栏折叠、全局搜索、主题切换、Inspector 与窗口控制，减少顶部噪音。服务状态继续只出现在底部 28px 状态栏。
- **参考图式总览**：总览顶部为 4 个指标卡（趋势徽章 + 数值 + 说明），中部为可切换 7/14/30 天的绿色面积图，底部为带标签过滤的最近记忆表。数据来自真实 API 与 SQLite，不做假数据。
- **记忆收件箱作为独立视图**：`/inbox` 保留记忆列表、衬线阅读面与出处面板，从侧栏顶部的收件箱按钮进入；它不再是首页，因此总览可以专注于可扫描的数据仪表盘。
- **分析页保留**：`/insights` 保留原 KPI、Token、调用趋势、模型分布图表与最近项目/对话/Run 列表，归在侧栏「工作区 · 分析」。
- **细边框、低阴影、圆角卡片**：面板圆角 14px，控件圆角 6–9px；默认卡片只用 1px 边框，浮层使用投影。ECharts 使用独立图表 token。
- **自研组件**：没有使用 Element Plus / Ant Design Vue / Naive UI，也没有以 Tailwind 为主要 UI 构建方式。基础控件和业务组件均在 `desktop/src/components` 内实现。

## 1. 设计 Token

Token 定义在：

- `desktop/src/styles/variables.scss`：编译期 SCSS 变量（字体、圆角、基础间距）。
- `desktop/src/styles/theme.scss`：运行期 CSS Custom Properties（主题、语义色、图表色、滚动条、代码背景）。
- `desktop/src/styles/global.scss`：通用工具类（`.page`、`.panel`、`.chip`、`.form-*`、`.data-table`、`.callout`、`.segmented`、`.code-block`、`.markdown-body` 等）。

### 1.1 核心颜色

| Token | 深色 | 浅色 | 用途 |
|---|---|---|---|
| `--bg-app` / `--bg-main` | `#0a0a0a` | `#f6f6f7` | 应用/页面底色 |
| `--bg-sidebar` / `--bg-topbar` | `#171717` / `#0d0d0d` | `#fafafa` / `#ffffff` | 侧栏/顶栏外壳 |
| `--surface-1` | `#171717` | `#ffffff` | 面板、卡片 |
| `--surface-2` | `#1c1c1c` | `#f4f4f5` | 控件、次级面板、空状态 |
| `--surface-3` / `--surface-4` | `#242424` / `#2f2f2f` | `#ececef` / `#e4e4e7` | 悬浮、激活、强分隔 |
| `--border` / `--border-strong` | `#262626` / `#3a3a3a` | `#e4e4e7` / `#d4d4d8` | 边框 |
| `--text-1` … `--text-4` | `#fafafa` … `#71717a` | `#09090b` … `#a1a1aa` | 四级文本 |
| `--accent` / `--accent-strong` | `#00bc7d` / `#22d394` | `#047857` / `#065f46` | Primary、选中、增长 |
| `--accent-contrast` | `#04160f` | `#ffffff` | Primary 上的文字 |
| `--accent-soft` / `--accent-border` | 翠绿 12% / 28% | 绿 9% / 24% | 选中、焦点、轻强调 |
| `--success` / `--warning` / `--danger` / `--info` / `--purple` | 薄荷绿/琥珀/珊瑚/天蓝/浅紫 | 深绿/深金/砖红/蓝/紫 | 语义状态 |
| `--chart-1` … `--chart-6` | 翠绿/天蓝/琥珀/紫/珊瑚/绿 | 深绿/蓝/琥珀/紫/红/绿 | ECharts 数据系列 |

深色是默认主题。品牌 Logo 继续使用原始紫/金，但界面主色来自参考图的翠绿；徽章、聚焦边框、选中态与图表都统一映射到同一套绿色语义。浅色主题使用中性白灰面板和深绿 Primary，保持相同结构，不切换成紫色或暖色纸面。

### 1.2 圆角

| Token | 值 | 使用 |
|---|---|---|
| `--radius-xs` | 3px | 小标记 |
| `--radius-sm` | 6px | 小标签、行内按钮 |
| `--radius-md` | 9px | 输入、按钮、Quick Create |
| `--radius-lg` | 14px | 面板、卡片、弹窗内部区块 |
| `--radius-xl` | 18px | Dialog / 特殊容器 |

面板和总览卡片统一使用 `--radius-lg`（14px）；浮层阴影与内部控件继续使用同一套 token。组件里存在个别为图片/代码块保留的圆角值，但新组件应优先使用 token。

### 1.3 字体与节奏

- 基础字体：Inter Variable，界面正文通常 11.5–13px；页面标题 22px / 字重 650 / 无衬线，不再使用衬线。总览数字使用 31px 大号、紧凑负字距。
- 等宽：JetBrains Mono Variable，用于 ID、路径、JSON、代码、端点、Token、计时。
- 衬线：只保留给 `/inbox` 的记忆阅读面（`Noto Serif SC` 系统回退栈）；当前没有额外打包 CJK 衬线文件。其它页面不使用衬线。
- 行高：正文 1.5–1.6，标题 1.25–1.35，代码 1.6。
- 图标：自研 `Icon.vue` SVG 图谱。新增 `bar-chart`、`trend-up`、`trend-down`、`chevrons-up-down` 供总览与侧栏使用。图标与文字并排时按字体光学中线校正；主题切换使用太阳/月亮/显示器图标，设置使用独立齿轮图标。
- 间距：4px 基准；常用 4/6/8/10/12/14/16/20/24。总览与面板内边距 14–20px。

### 1.4 阴影与焦点

- `--shadow-sm`：仅用于极小层级；默认卡片不使用投影。
- `--shadow-md`：浮层、Quick Create 菜单、Inspector 等。
- `--shadow-lg`：Dialog。
- 可点击控件 `:focus-visible` 使用 2px `--focus-ring` outline；输入框聚焦使用边框/阴影环。
- 过渡时长 110–160ms，作用于背景、边框、颜色与透明度。

## 2. 主题机制

- 主题模式：`dark`（默认）、`light`、`system`，由 `useTheme`/settings store 管理，持久化在 `localStorage` 的 `aimemory.theme.v2`。新的 v2 key 让本次深色重设计不被旧浅色偏好覆盖，用户仍可在设置中切换。
- 页面根节点设置 `data-theme`；`index.html` 在应用加载前内联执行初始化脚本，避免主题闪烁。
- 系统主题通过 `matchMedia('(prefers-color-scheme: light)')` 监听；`cycleTheme` 循环为 dark → light → system。
- 主题切换后，ECharts 组件读取 CSS 变量重新配色（`useChartTheme`）。
- 主题切换不重启服务，不影响数据。
- Tauri 窗口使用无边框自定义标题栏：顶部 48px 行承担拖动与窗口控制。品牌已移入侧栏；主区顶栏只保留侧栏折叠、全局搜索、主题切换、右侧详情面板开关与窗口控制。设置入口位于侧栏底部。顶栏不再显示服务状态，状态统一在底部 28px 状态栏。
- `/inbox` 的右侧“出处”面板由 Ctrl+J 或顶栏详情按钮开关；其他页面使用全局 Inspector。默认 Inspector 隐藏，以保持参考图的总览宽度。

## 3. 布局系统

`AppShell.vue` 使用 CSS Grid，侧栏从窗口顶部一直延伸到状态栏上方，主区顶栏只跨主工作区：

```text
┌──────────────┬───────────────────────────────┬──────────────────┐
│ 品牌 + Quick │ 主区顶栏 48px：折叠/搜索/主题  │（默认无 Inspector）│
│ Create/收件箱├───────────────────────────────┼──────────────────┤
│ 文字导航     │ workspace tabs（多标签时）     │ Inspector 可拖拽   │
│ 252px        │ ┌───────────────────────────┐ │ (Ctrl+J)          │
│ 可折叠 64px  │ │ routed view               │ │                   │
│              │ │ 总览：指标卡/面积图/表格   │ │                   │
│ 设置/帮助    │ └───────────────────────────┘ │                   │
│ 搜索/工作区  │                               │                   │
├──────────────┴───────────────────────────────┴──────────────────┤
│ status bar 28px：Core · 本机端口 · 自动刷新 · SQLite · 存储 · MCP · Key · 运行 │
└─────────────────────────────────────────────────────────────────┘
```

- Sidebar：默认 252px 展开；顶部品牌、Quick Create（新建知识/项目/导入对话菜单）与收件箱按钮；工作区/模型与协议/平台三组导航；底部设置、帮助、搜索、本机工作区。Ctrl+B 或顶栏折叠按钮切换为 64px 图标轨。布局偏好存于 `localStorage` 的 `aimemory.layout.v3`（默认 `sidebarCollapsed=false`, `inspectorVisible=false`, `sidebarWidth=252`, `inspectorWidth=330`）。
- 主区顶栏：侧栏折叠、全局搜索触发器、主题切换、Inspector 开关、窗口控制；不含品牌、设置和服务状态。
- 工作区标签：路由切换时打开标签，可关闭；只有一个标签时不显示标签条，进入多标签后才出现；详情页路由不重复创建标签。标签条使用独立横向滚动容器，溢出时显示左右滚动按钮，切换激活标签会自动滚入视口；标签上限为 30，与路由视图 KeepAlive 上限一致。
- 总览 `/`：`OverviewDashboardView`。4 个 KPI 卡（项目、知识、对话、模型运行）带真实计数与近 7 天增长/状态徽章；中部 `MemoryActivityChart` 展示近 7/14/30 天新增知识与对话；底部最近记忆表格按更新时间和类型过滤，可直接进入知识/对话，或跳转到收件箱。指标卡与操作均可键盘聚焦。
- 收件箱 `/inbox`：保留 `MemoryInboxView` 内的项目/记忆列表、阅读面与 `MemoryProvenancePanel`。全局 Inspector 在该路由不渲染，右侧由该面板充当；它不再占用 `/`。
- 分析 `/insights`：保留原 KPI、Token、调用趋势、模型分布图表与最近项目/对话/Run 列表，侧栏名称为「分析」。
- Inspector：约 330px 宽，可拖拽调整；展示选中项目/对话/模型/知识等的属性与原始 JSON；按页面清空。默认隐藏。
- 状态栏：固定底部 28px，汇总 Core 在线、本机端口、自动刷新、SQLite、存储、MCP 工具数、有效 API Key、模型运行、工具调用与版本。
- 总览的无数据/空状态、图表空状态与表格空筛选状态分开显示；无数据时指标卡仍显示真实 0 值和明确说明。
- 页面最小宽度 1100px（Tauri 窗口 minWidth 1100）；小于该宽度时优先收缩，必要时出现滚动。

## 4. 组件清单

### 4.1 基础控件 `components/base`

| 组件 | 说明 |
|---|---|
| `Icon` | 内联 SVG 图标表；无外部图标字体 |
| `BaseButton` | primary / default / ghost / subtle / danger；sm / md；icon、loading、disabled |
| `BaseInput` | 文本/数字/密码等；prefix 图标、错误、禁用；数字输入隐藏浏览器原生步进按钮 |
| `BaseTextarea` | 多行输入；mono 模式 |
| `BaseSelect` | 自研主题化 combobox / listbox；Teleport 浮层、键盘导航、typeahead、ARIA 与禁用选项 |
| `BaseDatePicker` | 自绘日历浮层；支持日期与日期时间（小时/分钟选择）、月份/年份切换、键盘方向键、今天/清除/确认 |
| `BaseSwitch`、`BaseCheckbox` | 方/圆形选中控件，使用翠绿 Primary |
| `BaseBadge` | 状态徽章；tone 对应语义色 |
| `BaseCard`、`BaseTabs`、`BaseDialog`、`BasePagination`、`BaseTable` | 容器、标签页、模态框、分页、表格 |

表单不使用原生 `<select>` 或 `input[type="date"]` / `input[type="datetime-local"]`：下拉使用 `BaseSelect`，日期时间使用 `BaseDatePicker`。文件选择使用隐藏原生 input 配合 `BaseButton`。浮层通过 Teleport 挂到 body（`z-index: 1500`），在对话框内打开时按 Escape 先关闭浮层，再允许对话框处理 Escape。

- `BasePagination` 使用主题化数字分页（首尾页、当前页前后页、省略号、上一页/下一页），窄侧栏可切换 compact 模式；表格型列表配合 `.page--fit` / `.fit-list` 固定分页条、表头与行高，列表容器随窗口高度伸缩，长列表只在列表内部滚动，不触发窗口滚动。

### 4.2 数据展示 `components/data-view`

- `JsonViewer` / `JsonNode`：可折叠 JSON 树，支持深度、搜索样式、max-height。
- `KeyValueViewer`：Inspector 与详情页的属性列表，支持 mono、语义 tone。
- `DiffViewer`：行级 LCS 差异（快照对比、原始 vs 标准化）。
- `EmptyState`：空状态图标、标题、描述、操作。

### 4.3 通用 `components/common`

- `PageHeader`（标题 / 描述 / actions）；页面标题使用 Inter 22px，不再使用大写英文 eyebrow。
- `MarkdownView`（安全的轻量渲染：不执行 HTML，转义原始 HTML，使用受控标签）；
- `TimeOrderToggle`（时间正序/倒序切换；偏好跨页面保存，配套 `useTimeOrder` 统一排序）；
- `CopyButton`、`ConfirmDialog`、`ErrorBanner`、`ToastHost`、`GlobalSearchDialog`。

### 4.4 布局 `components/layout`

`AppShell`、`Topbar`、`Sidebar`、`WorkspaceTabs`、`Inspector`、`Statusbar`。总览使用 `views/dashboard/OverviewDashboardView.vue` 与 `components/charts/MemoryActivityChart.vue`；收件箱由 `views/inbox/MemoryInboxView.vue` 与 `components/inbox/MemoryProvenancePanel.vue` 组成；`AppShell` 只在 `/inbox` 隐藏全局 Inspector。

### 4.5 图表 `components/charts`

- `BaseChart`：统一 ECharts 生命周期、ResizeObserver、主题重建。
- `MemoryActivityChart`：近 7/14/30 天新增知识与对话的绿色面积图（主图）。
- `TokenUsageChart`：输入/输出/推理/缓存命中的近 14 天趋势。
- `RequestTrendChart`：调用/完成/失败趋势。
- `ModelUsageChart`：按 Model Run 次数的模型分布。

颜色来自 CSS chart token；Tooltip 使用 surface 与文本 token；坐标轴与网格使用弱化边框色。图表不负责计算业务口径；总览的记忆活动按前端读取的真实记录时间戳分桶。

### 4.6 对话与运行组件 `components/conversation`

- `MessageTimeline`：虚拟列表、滚动定位、搜索；
- `MessageItem`：Role/Channel 徽章、阶段、推理折叠摘要、复制（默认不含推理）、Inspector 定位；
- `ContentPart`：text/refusal/json/reasoning/tool_call/tool_result/attachment/citation...
- `ReasoningBlock`：区分 Provider 内容、摘要、不透明状态；默认折叠；
- `ToolCallBlock`：工具名、参数、状态、结果、生命周期日志、并行/链式关系；
- `AttachmentPreview`：图片 lightbox、音频/视频播放、文件信息；blob URL 安全释放。

### 4.7 模型组件

- `CapabilityMatrix`：按协议显示能力状态，未知与不支持都明确区分。
- Models 页面遵循三主标签：模型目录 / 供应商 / Model Profiles；模型详情按概览、能力、参数、推理、工具、多模态、协议、Profile、连接测试（在线最小请求 + 离线检查）分页。

## 5. 页面模式

总览遵循参考图的仪表盘顺序；其它列表/详情页保留其已有的任务型布局，但已统一使用深色 token、圆角与翠绿强调：

1. `PageHeader`（标题、一到两行说明、右侧操作）。页面标题使用 Inter、22px；主要页面不含大写英文 eyebrow。
2. 可选的错误横幅（`ErrorBanner`，失败时带重试）。
3. 指标卡 / 图表 / 过滤器 / 列表 / 详情区。
4. 空状态用 `EmptyState`，说明为什么为空以及下一步操作。
5. 危险操作先弹确认框；成功/失败通过 toast 反馈。

数据状态约定：

- **加载中**：首次加载显示 spinner/骨架行；已有数据刷新时 loading 按钮显示 loading，不清空旧数据。
- **失败**：错误消息来自服务端 JSON 的 `error.message`（由 http 层归一化）；局部错误保留重试入口。
- **空**：区分“还没创建”和“没有匹配当前过滤条件”的文案。
- **未实现**：明确的说明文字或“未实现”徽标，不用不可点击的假按钮。

### 5.1 关键页面

| 页面 | 重点 |
|---|---|
| 总览 `/` | 4 个真实指标卡、近 7/14/30 天新增记忆面积图、最近记忆表格与类型筛选、收件箱/分析入口；无数据时保留明确空状态 |
| 记忆收件箱 `/inbox` | 项目与最近记忆列表、知识正文/对话预览、出处面板、筛选/搜索、用于上下文与编辑深链；视觉上无页面级大标题 |
| 分析 `/insights` | KPI、Token/调用/模型图表、最近项目/对话/Run；全局 Inspector |
| 项目 | 卡片列表、按状态筛选、创建/编辑/删除、详情页 8 个 tab（概览/对话/知识/文档/决策/任务/上下文/设置） |
| 模型中心 | 模型目录（能力矩阵）、供应商、Profiles；Provider 密钥只读提示（凭据在 OS 存储） |
| 模型详情 | 配置、能力明细 JSON 编辑、协议、Profile 匹配、在线 API 连接测试（最小真实请求）与离线检查 |
| 协议浏览器 | 全高工作台；顶部注册表统计卡（Roles/Channels/Content Parts/Item Types/Parameters/Adapters）可直达对应分类；分类侧栏固定在底部提示，内容区独立滚动 |
| 对话 | 单列全宽卡片列表；点击对话卡片后以模态框打开消息时间线、工具调用与运行记录；新建/导入；搜索；推理折叠；导出；删除 |
| 模型运行 | 运行列表与详情 tab（请求/响应/Items/消息/推理/工具/事件/Usage/错误） |
| 推理 | 单列运行卡片；点击卡片打开推理详情模态框查看配置、提供方内容、摘要、不透明状态，并明确“配置 ≠ 返回” |
| 工具 | 工具定义 + Tool Calls；按 Run 分组；并行与生命周期可视化 |
| 知识 | 过滤、单列全宽卡片（一张卡片占一行）、详情、版本、关系、来源对话、编辑 |
| 上下文 | 项目/任务/Include/Token 预算控制、预览、来源、手动编辑、保存快照、版本对比、导出 |
| API 与 MCP | API Keys（单列全宽、紧凑横向信息卡片：点击整张卡片进入对应 Key 用量仪表盘；创建/撤销/删除已撤销/一次性明文、模型代理 Token 用量、缓存命中率）、每 Key 用量仪表盘（KPI、调用/Token 趋势、缓存命中率及各明细表、调用类型占比、模型与区间明细）、MCP 配置与工具、OpenAPI 操作检索、访问日志（按日期清理早于所选日期的记录、清空全部） |
| 设置 | 全高工作台；顶部 Core Service/Database/Storage/Security 概览卡；通用页含快捷入口；其余包含外观、数据库、存储、安全、供应商、API（含局域网访问开关与 CORS 说明）、MCP、备份（创建、另存为、从列表/文件恢复）、导入导出、数据维护（缓存/垃圾/业务数据）、日志、关于与已知边界 |

## 6. 交互与快捷键

- `Ctrl+K`：打开全局搜索（项目、知识、消息）。
- `Ctrl+B`：折叠/展开左侧文字导航（252px ↔ 64px 图标轨）；顶栏折叠按钮效果相同。
- `Ctrl+J`：打开/关闭右侧详情面板；在收件箱中控制出处面板，其他页面控制全局 Inspector。
- Quick Create：侧栏绿色按钮弹出新建知识、新建项目、导入对话三个入口；`/knowledge?new=1`、`/projects?new=1`、`/conversations?import=1` 均可直接深链。绿色 Quick Create 右侧的收件箱按钮进入 `/inbox`。
- 总览的 KPI 卡、宽表行、收件箱按钮与分析入口均链接到真实页面；指标卡不可用假按钮。
- 全局搜索支持结果跳转到项目详情、知识详情、对话消息；`?open=`、`?snapshot=`、`tab=` 等 query 支持深链。
- 对话消息支持“查看 JSON”进入 Inspector；复制内容默认排除推理。
- 收件箱列表行、筛选项与搜索框均可键盘聚焦；当前阅读项以 `aria-current` 标识。
- 导入、创建 API Key、快照对比等使用模态对话框；API Key 明文对话框禁止点击遮罩关闭。
- 同一时间只显示一个模态框：从知识详情点击“编辑知识”时先关闭详情再打开编辑器；取消或保存后返回原来的详情页签，不叠加第二个对话框。
- 项目、对话、上下文快照与附件保存统一使用系统“另存为”对话框（File System Access API），用户取消时不提示成功。
- 主数据视图订阅 Core 数据版本并通过 `useLiveRefresh` 自动重载；只有数据版本变化才会把视图标记为需要刷新，loading 状态或对话框开关本身不会触发循环刷新。

## 7. 可达性

- 原生语义元素：按钮用 `<button>`、链接用 `<a>`/router-link；导航与标签通过按钮实现路由跳转。
- 图标按钮必须有 `title`/`aria-label`；装饰性 SVG 使用 `aria-hidden`。
- 侧栏导航在展开时直接显示文字，在折叠时仍为每个导航项提供 `aria-label` 与 `title`；顶栏折叠按钮有明确 aria-label。
- 表单使用 label/字段标题；错误消息用文本与警示图标双重编码，不仅依赖颜色。
- 焦点可见：`:focus-visible` 轮廓；Dialog 有初始聚焦与 Esc 关闭（当前未实现完整焦点陷阱/焦点返回）。
- 收件箱的页面级标题在视觉上被移除，但保留仅供读屏使用的 `<h1>收件箱</h1>`。
- 总览的 KPI 卡用 `router-link` 实现真实跳转，表格行标题用按钮，筛选标签有 `role=tab`/`aria-selected`；焦点顺序与视觉顺序一致。
- 色觉差异：语义状态有文字标签和颜色；图表系列同时使用图例与不同色相；能力状态用图标 + 文案。
- 控制台无 Vue 警告与页面错误是 QA 验收项之一。

## 8. 与需求的约定

- **不使用完整 UI 组件库**：`package.json` 只有 Vue、Pinia、Router、Axios、ECharts、字体与 Tauri/开发工具。
- **不使用 Tailwind**：所有样式均为组件 scoped SCSS 或全局 SCSS token。
- **不做假数据**：总览的指标、图表和表格均来自真实 API；QA 截图使用的测试数据来自临时数据目录，不随产品分发。
- **透明标注**：能力状态、未知/不支持、未实现接口、推理摘要的边界都显示文字标签。
- **深色回归**：主题默认改为 dark；主题 key 为 `aimemory.theme.v2`，布局 key 为 `aimemory.layout.v3`，旧 v1/v2 键不会覆盖本次默认布局。用户仍可在设置页切换浅色或跟随系统。
- **功能保留**：多标签、全局搜索、Inspector、收件箱阅读、知识编辑深链、API Key 一次性明文、主题切换与底部服务状态均保留；原 KPI/图表保留在 `/insights`。
