# S7 AI Studio

## v1.6.7

Windows 打包流程新增升级回归检查，详见[发布说明](docs/releases/v1.6.7.md)。

## v1.6.6

Windows 标准包和兼容包均附完整 MIT 许可证，新版更新器支持独立许可证文件，详见[发布说明](docs/releases/v1.6.6.md)。

## v1.6.4

优化低分辨率窗口布局，长地址和数组写入预览可滚动查看，确认和取消按钮保持可见。详见[发布说明](docs/releases/v1.6.4.md)。

## v1.6.3

S7-200 兼容性与连接体验优化：兼容 S7-200/网关 Setup 响应非零保留字节、新增 Telegraf 1.33.0 方式读取（按类型 `wordLen`）及高级连接系列默认值。详见 [发布说明](docs/releases/v1.6.3.md)。

## v1.6.2

CI 工具链维护版本：GitHub Actions Node.js 24 依赖升级，无新增功能。详见 [发布说明](docs/releases/v1.6.2.md)。

为西门子 PLC 提供经典 S7 TCP 通讯、诊断和报文记录工具。当前产品版本为 `v1.6.0`，采用 SQLite 统一数据库规范 `v1.6.0`。

当前入口为 `s7-ai`、`s7-cli` 和 `s7-sim`。Web、AI 工具集、OPC UA、PPI、S5 和其他平台安装包属于后续阶段；选择型号档案不代表实机认证。

## v1.6.0

- 双击有效点位行打开控制弹窗，执行写入前须确认，写入后执行回读验证。
- 新增十套柔色主题，支持明暗变体并保存选择。

详见 [v1.6.0 发布说明](docs/releases/v1.6.0.md)。

## v1.5.0

本版本按《工业调试工具系列 SQLite 统一数据库设计报告 v1.6》实施 S7 记录库改造。**数据库规范版本为 v1.6.0，桌面应用产品版本为 v1.5.0**。

- **统一驱动与连接池：** 使用 `modernc.org/sqlite v1.60.1`，单写连接、有界只读池，启用 WAL、外键和 busy_timeout。
- **可靠写入：** `Enqueue` 明确区分接收、队满和关闭；提供 accepted / committed / rejected / uncommitted 计数，支持有限 SQLITE_BUSY / SQLITE_LOCKED 重试，并准确核算容量不足时拆批后的已提交数量。
- **数据模型迁移：** FTS5 使用 external-content 索引并重建历史索引；原始报文与热记录分离；`rtt_us` 使用 NULL 表示未测量、0 表示实测零微秒，旧库零值按原统计语义迁移为 NULL。
- **安全归档：** 检查 WAL 的 busy / log / checkpointed 结果；检查点受阻时保留原库和 WAL；GZIP 归档执行 SHA-256 一致性校验，快照经完整性检查后发布。
- **AI 诊断包：** 生成有大小上限的本地 `.ai.json`；默认隐藏设备地址和原始载荷，显式选择后才包含敏感证据。
- **跨平台验收：** CI 覆盖 Windows、macOS、Linux；另有 Windows 7 兼容工具链构建检查。Windows 7 真机 GUI、SQLite 和通讯验证仍需现场验收。

实施明细及 S7 专项差异见 [SQLite v1.6.0 实施记录](docs/sqlite-unified-v1.6.0-implementation.md)。正式安装包、发布说明与 SHA-256 校验值以 [GitHub Release](https://github.com/xiaolengWangWang/s7-ai-studio/releases) 页面为准。

## v1.4.0

- 安全控制验证：控制前预读、单次逻辑写入、分阶段读回确认；未知结果不自动重试、不自动恢复原值。
- 多设备工作区：独立连接、点表、控制授权、轮询和记录目录；支持只读轮询断线恢复。
- 连接配置 JSON 导入导出、按 PLC 目标和系列持久化的点位收藏。
- 实时趋势支持同类型、同单位最多 6 点叠加；历史趋势直接读取本地归档。
- TCP/COTP/PDU 分阶段诊断、S7 报文解析和带证据的离线规则诊断。

v1.5.0 验收流程分别构建 Windows 10/11 x64 标准绿色包和 Windows 7 SP1 x64 兼容绿色包；Windows 7 真机兼容性仍需人工验证。Windows 7 兼容包使用专用补丁 Go SDK 构建，要求 Windows 7 SP1 及 Microsoft Universal CRT（KB2999226 或包含该运行库的更新），并建议安装系统安全更新。旧系统仍需现场实机验证。完整说明见 [v1.4.0 发布记录](docs/releases/v1.4.0.md)。

## v1.3.4

重新组织工业调试工作区，提供柔色浅色、柔色深色及跟随系统主题，点位质量汇总与独立写入状态；点表打开窗口自适应尺寸、默认列表显示并记忆上次成功导入目录。

## v1.3.3

修复完整 S7 响应中单点长度不匹配导致整批失败的问题；在会话锁内计算 PDU 分批；改进取消回调、发布前置校验、CI 产物管理和更新清理日志。保留双 SQLite 驱动并测试相同契约。

## v1.3.2

修复 Windows 更新 ZIP 文件校验、PLC 写入读回不一致的返回语义、V 区地址校验及 S7 AI 模块提示词。AI 模块尚不代表 GUI 已集成；实机兼容性仍待验证。

## Windows GUI

连接、地址格式、viSCADA 点表导入与各系列前提见“帮助 → 使用手册”，也可阅读[帮助手册](internal/ui/help.txt)。

从 [Gitee Releases](https://gitee.com/xiaolengwangwang/s7_ai_studio/releases) 或 [GitHub Releases](https://github.com/xiaolengWangWang/s7-ai-studio/releases) 下载 Windows x64 ZIP，解压后双击 `S7AIStudio.exe`，无需安装 Go 或 MinGW。需要支持 OpenGL 的图形驱动。

点击“工具 → 启动本机演示”读取 `DB1.DBD0` 的 DINT 42。勾选“允许写入”，输入 123 并确认目标、地址、类型和值，查看写入状态与独立读回结果。现场连接需要明确的 `host:port` 和正确的高级参数。默认只读，UNKNOWN 不自动重试写入，通讯失败后需要手动重新连接。

记录保存到 `%AppData%\S7AIStudio\records`，按天 / 50 MB 轮转；保存错误显示在窗口底部。报文页可查看真实 TX/RX 字节，正常关闭会排空记录并释放本机演示端口。本版只经过合成对端验证，没有真实 PLC 认证。

0.3.0 优化了界面：顶部用颜色显示连接状态（绿色已连接、橙色连接中、红色失败），后台操作时显示进度；连接或读取成功后记住目标、系列、高级参数和点位，下次启动自动填入，写入值和“允许写入”不保存。目标框回车即连接，地址框回车即读取，写入值框回车只打开写入确认框。报文页可复制所选报文详情，日志可选中复制，窗口底部可直接打开记录目录。

0.6.0 为正式版，新增软件内“帮助 → 软件更新”窗口：检查 Gitee / GitHub 正式版、查看说明、下载并校验 SHA-256，确认后安装并保存记录、重启。安装前需断开 PLC 并停止本机演示；下载可取消。源码运行或安装目录不可写时可使用手动下载。

0.5.1 增加导入点表后的逐点验证读取：每完成一个地址即显示结果和进度；单点被拒绝时继续，通信中断时保留已完成结果并停止。修复已停止轮询的排队任务覆盖验证结果，以及无期望值的点读取失败时未显示失败结论的问题。详细操作见[在线手册](http://mrdoc.iheatingos.com/project-36/doc-16517/)和[本地手册](docs/manuals/s7-ai-studio-user-manual.md)。

0.5.0 扩展 Telegraf S7 地址类型，加入 PE0/PA0/MK0 区域别名和应用内帮助手册；其他提供经典 S7 TCP 的型号可通过 `generic-s7-tcp` 与现场 Remote TSAP 配置接入。支持范围和前提见[帮助手册](internal/ui/help.txt)。

0.4.0 新增 viSCADA 物模型点表核对：地址可直接填 viSCADA 的 S7 属性标识（如 `DB1.R0`、`DB1.X52.0`），类型由标识决定，REAL 与 BOOL 可在同一次读取中混用；“导入点表…”读取 viSCADA 物模型导出的 xlsx 或 CSV，结果表显示名称、单位和核对结论，上方汇总一致 / 不一致数量，“复制结果”可直接粘贴到 Excel。REAL 按 32 位精度显示（0.6 而不是 0.6000000238418579）。详见下文“viSCADA 物模型点表核对”。

本机构建（需要 Go 和 Windows x64 MinGW）：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File build/windows.ps1 -Version 1.6.0 -CompilerRoot D:\tools\winlibs-gcc16\mingw64
```

产物位于 `dist/windows-gui/`，包括绿色 ZIP、SHA-256 校验和与构建清单。

## viSCADA 物模型点表核对

地址可直接填 viSCADA 物模型采用的 Telegraf S7 标识，类型由标识决定，不受“类型”下拉框和 `-type` 默认值影响：`DB1.R0`（REAL）、`DB1.X52.0`（BOOL）、`DB1.I4`（INT）、`DB1.W6`（WORD）、`DB1.DW8`（DWORD）、`DB1.DI12`（DINT）、`DB1.B0`（BYTE），以及 `C`（CHAR）、`LI`（LINT）、`LR`（LREAL）、`S偏移.最大长度`（STRING）。`PE0`、`PA0`、`MK0` 分别对应输入 I、输出 Q、标志 M。偏移与原生写法相同，如 `DB1.R0` 即 `DB1.DBD0` 按 REAL 读取。完整示例与不支持的标识见[帮助手册](internal/ui/help.txt)。

点表可以是 viSCADA 物模型导出的 `.xlsx`（优先读取“设备类属性信息”工作表），也可以是 UTF-8 或 GBK 编码的 `.csv`。程序按表头识别列：“属性标识/地址”为必需列；“属性名称”“标准化名称”“单位”可选；“模拟值/期望值”用于核对；原生地址需要“类型”列填写 S7 类型（如 REAL），位地址默认按 BOOL。viSCADA 的“数据类型”编码（1/3/6）不作为 S7 类型使用。无法解析、地址重复或期望值无效的行会被跳过并列出行号。每张表最多 1024 点。

GUI 中点击“导入点表…”，地址框会换成表中全部点位；点击“读取一次”按地址顺序逐点读取并更新进度，结果表逐项显示名称、单位和核对结论（一致 / 不一致 / 读取失败），表格上方汇总数量。“复制结果”按制表符分隔，可直接粘贴到 Excel。REAL 按 32 位精度显示和比较，例如期望值 `0.60` 与 PLC 中的 32 位浮点 0.6 判为一致（viSCADA 按 double 显示为 `0.6000000238418579`，是同一个值）。

示例 `assets/examples/viscada-heat-station-s7.csv` 是热力站 S7 点表（DB1，39 个 REAL、8 个 BOOL，共 47 点）。不连接 PLC 时，可用模拟器按点表预置数据，再执行核对：

```powershell
.\bin\s7-sim.exe -listen 127.0.0.1:1102 -points assets\examples\viscada-heat-station-s7.csv
.\bin\s7-cli.exe -target 127.0.0.1:1102 -points assets\examples\viscada-heat-station-s7.csv verify
.\bin\s7-cli.exe -target 127.0.0.1:1102 -points assets\examples\viscada-heat-station-s7.csv -json verify
```

`verify` 全部读到且没有不一致时退出码为 `0`，否则为 `1`。没有期望值的点只读取，不核对。模拟器只回放点表里的值，用来检查点表和工具链路，不能替代实机核对；对实机核对时，PLC 侧 DB 仍须为非优化访问并允许 PUT/GET。

本机若有透明加密软件，被加密的 `.csv`/`.xlsx` 对本程序显示为密文，导入时会提示“已被 E-SafeNet 透明加密”；请改用浏览器从 viSCADA 直接下载的原始文件。
## 构建与运行

使用 `go.mod` 指定的 Go 工具链；运行构建后的程序不需要安装 Go。Windows PowerShell：

```powershell
go build -o bin/s7-cli.exe ./cmd/s7-cli
go build -o bin/s7-sim.exe ./cmd/s7-sim
```

在第一个终端启动合成对端，默认 DB1.DBD0 为 DINT 42：

```powershell
.\bin\s7-sim.exe -listen 127.0.0.1:1102
```

在第二个终端读写：

```powershell
.\bin\s7-cli.exe -target 127.0.0.1:1102 -type DINT read DB1.DBD0
.\bin\s7-cli.exe -target 127.0.0.1:1102 -type DINT -json read DB1.DBD0
.\bin\s7-cli.exe -target 127.0.0.1:1102 -type DINT -allow-write write DB1.DBD0 123
.\bin\s7-cli.exe -target 127.0.0.1:1102 -type BOOL -allow-write write M0.7 true
.\bin\s7-cli.exe -target 127.0.0.1:1102 -type INT -allow-write write MW10 1,2,3
.\bin\s7-cli.exe -target 127.0.0.1:1102 -type INT read MW10 3
.\bin\s7-cli.exe -target 127.0.0.1:1102 -type DINT -record '.\通信 历史' read DB1.DBD0,DB9.DBD0
```

所有参数放在 `read` / `write` / `verify` 前。目标必须明确指定为 `host:port`；工具不扫描网络。默认只读，写入必须带 `-allow-write`。`-help` 列出全部参数。Linux/macOS 构建时去掉 `.exe`，运行时使用 `./bin/s7-cli` 和 `./bin/s7-sim`。

退出码：`0` 全部成功；`1` 通讯错误、部分失败或记录失败；`2` 参数错误或未实现路线。多个读取地址用逗号分隔；同一命令使用相同类型和数量。JSON 的整数值使用十进制字符串，保留完整的 64 位精度。

## 当前能力与系列范围

经典 S7 TCP 已实现 TPKT/COTP、Setup Communication、PDU 协商、DB/M/I/Q 绝对地址、多项读取、PDU 分批及原生 BOOL 位写入。支持 BOOL、8/16/32/64 位整数、REAL、LREAL、`STRING[n]` 与 RAW。`STRING[n]` 的长度包含 PLC 字符串容量，不包含两个头字节；扩展字符按 Windows-1252 编解码。RAW 写入按每字节十六进制逗号分隔，如 `AA,BB,CC`。

连接档案覆盖设计中的 S7-200/CN、SMART/G2、300、400、1200/G2、1500、ET 200 CPU、软件控制器、开放式控制器、Drive Controller、WinAC、SIPLUS、LOGO! 和 S5 路线。**档案是配置建议，不代表全部型号、固件或实机已经验证。**本阶段只经过合成对端和固定报文测试，没有实机认证。

| 系列/路线 | 阶段 A 行为 |
| --- | --- |
| S7-300 | 默认 rack 0 / slot 2，可覆盖 |
| S7-1200/G2、S7-1500、ET 200SP/200pro、软件/开放式/Drive Controller | 默认 rack 0 / slot 1，可覆盖；仅执行经典 S7 TCP |
| S7-200/CN、SMART/G2、S7-400、ET 200S/X、WinAC、SIPLUS、LOGO! | 需要显式 `-remote-tsap`；实际连接前提由 CPU/通讯模块/网关配置决定 |
| 其他提供经典 S7 TCP 的设备 | 可选 `generic-s7-tcp` 并填写现场 Remote TSAP；不代表实机认证 |
| PPI、OPC UA、S5 专用协议 | 明确返回“未实现”，不会自动切换协议 |
| S5、旧 LOGO! 的直接 S7 TCP | 档案不提供此路线，拒绝连接 |

示例：`-family s7-1500 -rack 0 -slot 1` 或 `-family s7-200-smart -remote-tsap 0x0200`。后者 TSAP 只是示例，必须按现场配置填写。V/VM 地址需明确提供 `-v-db` 和可选 `-v-offset`；不能假设所有设备都映射到 DB1。

实机通常还需：正确 IP/端口和 TSAP、允许对应连接、CPU 访问权限、可绝对寻址的 DB，以及合适的通讯模块或网关。S7-1200/1500 的优化 DB 和访问保护会影响经典绝对地址访问。以具体 CPU 的工程配置和官方手册为准。

## 故障演示与记录

模拟器的内存区域包括 DB1、DB2、M、I、Q；其他 DB 可用于测试单项失败。它是合成协议对端，不模拟真实 CPU 身份和程序执行。

```powershell
# 小 PDU，验证分批
.\bin\s7-sim.exe -listen 127.0.0.1:1103 -pdu 128
# 区域拒绝
.\bin\s7-sim.exe -listen 127.0.0.1:1104 -reject-area DB
# 写入已生效，但回应丢失
.\bin\s7-sim.exe -listen 127.0.0.1:1105 -drop-write-ack
.\bin\s7-cli.exe -target 127.0.0.1:1105 -timeout 200ms -type DINT -allow-write -json write DB1.DBD0 99
```

其他故障参数：`-delay 500ms`、`-truncate`、`-wrong-reference`。按 Ctrl+C 退出模拟器。

写入 `CONFIRMED` 表示收到该操作的确认回应，未进行读回校验；`REJECTED` 表示未提交或被拒绝；`UNKNOWN` 表示不能确定最终状态。分段写入不具备事务原子性，结果中的 `segments` 保留已尝试各段的状态。写入不会自动重发；传输超时后会关闭会话，调用者需要重新连接。

`-record` 使用本地 SQLite，按日和大小分文件，退出前排空队列。记录包含握手、原始 TX/RX、请求引用、地址、类型和每项结果；旧 Modbus 历史库可只读查询并保留原协议及字段，新记录不依赖 Modbus 通讯模块。

更多结构、测试和阶段说明见 [开发说明](docs/development.md)、[总体设计](docs/superpowers/specs/2026-10-11-siemens-plc-design.md) 和 [阶段 A 计划](docs/superpowers/plans/2026-10-11-s7-core.md)。

调试工作台进一步压缩：IP 默认补 102，结果表优先显示地址、类型、值及质量，按需打开详情；新增独立选点控制，保留原采集地址，BOOL 快捷填值不下发，目标切换和连接变化清除写入意图，仍使用原二次确认和读回机制。

## 开源协议与署名说明

本项目采用 [MIT License](LICENSE) 开源，版权归 **xiaolengWangWang** 所有。

你可以自由使用、修改或分发本项目，但请务必：

1. 保留 `LICENSE` 文件及原版权声明（`Copyright (c) 2026 xiaolengWangWang`）；
2. 在衍生项目、二次开发或改名发布时，请在 README 或软件“关于”页面注明原项目出处：
   `基于 [s7-ai-studio](https://github.com/xiaolengWangWang/s7-ai-studio) 修改`
