# S7 SQLite v1.6.0 实施记录

**范围：** 本文记录 `s7-ai-studio` 仓库对《SQLite统一数据库设计报告 v1.6》的实施情况。它不是四个仓库全部完成的声明，也不代表产品已发布为 1.6.0。

## 1. 驱动与连接

- 统一使用 `modernc.org/sqlite v1.60.1`，不再依赖 CGO SQLite 驱动分叉。
- 写连接池限制为单连接；读连接池只读并设置连接上限。
- 写连接启用 WAL、外键、busy_timeout；读连接启用 `mode=ro` 与 `query_only=ON`。
- 快照通过同目录临时文件执行 `VACUUM INTO`，完成 SQLite 完整性检查后再发布。

## 2. Schema 与迁移

- 保留跨分卷的 `session_uid`，分卷内整数 ID 继续用于高效关联。
- FTS5 改为 external-content 索引，增加 INSERT / UPDATE / DELETE 触发器；旧 contentless 索引升级时从历史 events 重建。
- `rtt_us` 改为可空字段：`NULL` 表示未测量，`0` 表示实测为 0 µs。
- 旧库 `rtt_us=0` 按旧统计视图的 `NULLIF(rtt_us,0)` 语义迁移为 NULL；非零值保留。新采集通过 `RTTValid` 明确标记实测零值。
- 原始报文继续与热记录分离，列表查询不读取 BLOB。

## 3. 写入与关闭

- 新增 `Enqueue`：成功接收返回 nil；缓冲区满返回 `ErrQueueFull`；关闭或写入故障分别返回 `ErrClosed` / `ErrWriteFailed`。
- 原 `Record` 接口保留为非阻塞兼容封装。
- `WriteStats` 提供 accepted、committed、rejected、uncommitted 和队列水位。
- 保留批量事务；仅在 SQLite 报告容量不足时拆分批次，并返回准确的已提交前缀数量，避免失败后重复重放已提交记录。
- 对 SQLITE_BUSY / SQLITE_LOCKED 进行有界退避重试。
- 持久写入失败后停止接收新记录，将已确认未提交批次保留在内存并计数；正常关闭时排空队列、提交末批并返回错误。

## 4. 分卷、WAL 与归档

- 保留 50 MB 分卷策略及唯一编号文件。
- WAL 检查点显式读取 `busy`、`log`、`checkpointed`；检查点未完成时不压缩、不删除源库及 WAL 文件组。
- 使用 `.archiving` 标记，已打开的写入者在下一次写入前切换到后继卷。
- GZIP 归档验证 SQLite 文件头、完整解压和源库/归档 SHA-256 一致性；源库变化时会刷新旧归档。
- 归档默认保留 10 份，解压缓存上限仍按现有实现管理。
- 归档、检查点错误通过 Recorder Health 暴露，不静默吞掉。

## 5. AI 诊断包

- `.ai.json` 保留版本、会话统计、异常分组和故障窗口，并限制最终 UTF-8 JSON 大小。
- 默认不包含设备目标地址和原始报文。
- 只有调用 `AIDiagnosticJSONWithOptions` 并显式选择后，才会加入目标地址或原始载荷。
- 生成诊断包仅写本地文件，不会自动上传。

## 6. 需要明确的 S7 专项差异

- **已确认采用方案 A：** S7 的 `packets.time` 保留 Unix 微秒，以保留协议报文的采集时间精度，不做毫秒转换；`events.time` 与会话时间使用 Unix 毫秒。该差异是 S7 专项兼容约定，已由项目方确认保留。
- 旧库 RTT 的零值无法从历史数据中区分“未测量”和“实测零值”。迁移按旧统计行为将旧零值转为 NULL；新数据可准确表达实测零值。
- 本实施仅覆盖 S7 仓库。Modbus、OPC UA 和 CommBox 仍需分别迁移、测试和验收。

## 7. 版本与发布边界

- 分支：`feature/sqlite-unified-v1.6.0`
- 数据库规范版本：`v1.6.0`
- 当前应用产品版本提升为 `1.5.0`；数据库设计规范版本为 `v1.6.0`。CI 生成的 Windows 包属于产品 `v1.5.0` 的候选测试包，不是正式 Release。
- 本分支尚未合并到 main，也未创建正式 `v1.5.0` Release。
