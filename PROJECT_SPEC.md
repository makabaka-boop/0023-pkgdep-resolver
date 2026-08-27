# 软件包依赖解析与版本兼容服务 项目文档

## 一、业务目标与真实使用者
本系统是面向研发团队与 CI 系统的软件包依赖解析服务，并配套一个计入前端配额、可操作且真实调用 Go API 的前端页面（前端 HTML/CSS/JS 不计入 Go 规模）。核心目标：在构建前接收包含包名、版本约束、冲突规则与依赖边的清单，先按语义化版本（SemVer 2.0.0）规则完成版本筛选与兼容性校验，再执行确定性依赖解析算法，产出无环、无冲突的依赖图；出现版本冲突时返回具体冲突链路而非笼统失败。真实使用者有两类：研发工程师在页面提交依赖清单、查看解析结果与冲突链路；CI 系统通过 API 在构建前批量提交清单并依据确定性结果决策。前端页面让非命令行用户也能完成包/版本录入、清单提交、结果查看与冲突排查。

## 二、核心业务闭环
1. 研发工程师通过页面或 API 录入包（name 唯一）与版本（SemVer），并登记该版本的依赖边（依赖哪个包 + 版本约束表达式）与冲突规则（哪两个包互斥）。
2. 提交解析请求：清单包含根依赖集合（包名 + 约束），服务先校验包名、版本号与约束表达式合法性。
3. 服务计算清单的规范化哈希（sha256），查重：同哈希已存在则直接返回既有解析请求，保证相同清单得到同一确定性方案。
4. 对每个依赖包按 SemVer 比较规则筛选满足约束的候选版本，执行解析算法（回溯/拓扑）挑选互不冲突且无环的版本组合。
5. 解析成功：生成依赖图（选定版本 + 依赖边），持久化节点与边；解析失败：记录具体冲突链路（涉及包、版本、约束、冲突规则）。
6. 每次创建请求、录入包/版本/依赖/冲突规则、解析完成均写 change_logs 变更记录。
7. 前端在解析详情页可视化依赖图与冲突链路；CI 系统通过 API 查询结果与历史并据此决定构建。

## 三、实体字段和关系
Package(id, name 唯一, created_at, updated_at)。
PackageVersion(id, package_id FK, version, created_at)；version 为 SemVer 2.0.0 字符串，package_id+version 唯一。
DependencyEdge(id, from_version_id FK, to_package_id FK, constraint, optional, created_at)；constraint 为约束表达式。
ConflictRule(id, package_a_id FK, package_b_id FK, reason, created_at)；package_a_id != package_b_id。
ResolutionRequest(id, request_hash 唯一, manifest_json, status, created_at, resolved_at)。
ResolutionNode(id, request_id FK, package_version_id FK, depth, created_at)；记录解析选中的版本。
ResolutionEdge(id, request_id FK, from_node_id FK, to_node_id FK, created_at)；记录解析图的边。
ConflictRecord(id, request_id FK, chain_json, message, created_at)；chain_json 为冲突链路数组。
ChangeLog(id, entity_type, entity_id, action, detail, created_at)。
关系：Package 1:N PackageVersion；PackageVersion 1:N DependencyEdge(from)；DependencyEdge N:1 Package(to)；ConflictRule N:1 Package(a)、N:1 Package(b)；ResolutionRequest 1:N ResolutionNode/ResolutionEdge/ConflictRecord；ChangeLog 多态指向任意实体。

## 四、状态流转与约束
ResolutionRequest：pending→resolving→resolved|conflicted|failed；resolved 表示产出无环无冲突依赖图；conflicted 表示存在冲突链路；failed 表示内部错误或候选为空等数据不足。终态不可变，幂等重放直接返回终态。
Package/Version/DependencyEdge/ConflictRule：创建后不可变（仅录入/检索，不提供更新），避免破坏历史解析的确定性。
约束：包名匹配 ^[a-z0-9][a-z0-9._/-]{0,127}$；版本号必须符合 SemVer 2.0.0；约束表达式支持精确 =、比较 > < >= <=、范围 >=1.2.3 <2.0.0、脱字符 ^、波浪号 ~、并集 ||、连字符范围 a - b，先验证后入库；依赖边禁止自依赖与重复（from_version_id+to_package_id 唯一）；冲突规则禁止自冲突与重复；解析必须确定性：同 manifest_json 规范化后哈希相同，返回同一方案；并发提交依赖 request_hash 唯一索引 + 事务，同一哈希只产生一条请求。

## 五、API 输入输出和错误语义
统一错误响应：{"error":{"code":"...","message":"...","details":...}}。HTTP 状态：200/201 成功；400 请求体或字段非法；404 不存在；409 唯一冲突；422 语义校验失败/冲突链路；500 内部错误；503 未就绪。
POST /api/v1/resolutions：入参 {"manifest":{"requirements":[{"name","constraint"}]}}；出参 {"request_id","status","idempotent":bool}；同清单重复提交返回既有 request_id 且 idempotent=true（首次 201，重放 200）。
GET /api/v1/resolutions/{id}：出参 {"request_id","status","selected":[{"name","version"}],"graph":{"nodes":[...],"edges":[...]},"conflict_chain":[{"name","version","constraint","conflict_with","reason"}]}；conflicted 时返回具体链路。
GET /api/v1/resolutions?status=&package=&page=&page_size=：分页历史。
POST /api/v1/packages：入参 {"name"}；出参 201 {"id","name"}；重名 409。
GET /api/v1/packages：分页包列表。
POST /api/v1/packages/{name}/versions：入参 {"version","dependencies":[{"to","constraint","optional"}]}；出参 201 版本与依赖边；约束非法 422，依赖目标不存在 404。
GET /api/v1/packages/{name}/versions：版本列表。
POST /api/v1/conflicts：入参 {"package_a","package_b","reason"}；出参 201 规则；自冲突/重复 409。
GET /api/v1/conflicts：规则列表。
GET /healthz：{"status":"ok","db":"up"}；DB 不可用 503。
前端页面通过上述 API 完成包注册表、新建解析、解析详情、冲突规则四个可操作视图；所有前端交互真实调用 Go API。

## 六、持久化与变更留存
SQLite（单文件，默认 data/app.db）+ 迁移建表；开启 WAL 与 foreign_keys，忙等待与事务重试保证并发一致。request_hash、package.name、package_version(package_id,version)、dependency_edge(from_version_id,to_package_id)、conflict_rule(package_a_id,package_b_id) 建唯一索引；manifest_json 存原始清单，chain_json 存冲突链路。变更留存采用 append-only change_logs：录入包/版本/依赖/冲突规则、创建解析、解析完成/冲突均写一条不可变记录；业务写与 change_logs 在同一事务提交，保证可审计。

## 七、模块边界
cmd/server/main.go 装配依赖、迁移、启动 HTTP 监听 8080、注册静态前端、优雅退出。internal/config 环境配置（端口、DB 路径、日志级别）。internal/model 实体与值类型。internal/semver 版本解析/比较、约束表达式解析/匹配。internal/validate 包名/版本/约束/清单入参校验。internal/hash 清单规范化与 sha256。internal/resolver 解析算法：候选筛选、回溯选择、环检测、冲突检测、冲突链路构造。internal/service 编排包/版本/冲突录入、解析创建与幂等、结果查询。internal/store SQLite 仓储与迁移。internal/httpapi 路由、handler、中间件、DTO 与错误语义。internal/errcode 统一错误码。internal/web 内嵌前端静态资源。web/ 前端源码（不计入 Go 规模）。各层仅依赖领域接口，禁止跨层直接访问存储。

## 八、关键测试
semver：版本解析边界（含 pre-release、build metadata、0.x）、比较优先级、约束表达式匹配（^ ~ 范围 并集 连字符）。validate：非法包名/版本/约束/清单被拒。resolver：简单依赖解析、多候选版本确定性选择、循环依赖检测、冲突规则触发并返回链路、候选为空。service：同清单幂等返回同一 request_id 与方案、并发提交一致性。store：唯一索引、变更记录、事务回滚。httpapi：各端点状态码与错误语义。smoke：健康检查与端到端解析。

## 九、启动冒烟和验收场景
scripts/smoke_test.sh：go build 后启动服务（监听 8080，临时 SQLite 数据目录），轮询 /healthz 200；录入包与版本；提交解析清单；查询结果确认 resolved；制造冲突清单确认 conflicted 且返回链路；用 trap 清理进程与临时数据。
验收场景：1 前端打开并录入包/版本成功；2 新建解析页提交清单后详情页显示依赖图；3 提交互相冲突清单时详情页高亮具体冲突链路；4 提交循环依赖清单返回 conflicted 或明确 cycle 链路；5 同清单重复提交返回同一 request_id 与相同方案；6 并发提交同一清单仅产生一条请求且结果一致；7 /healthz 正常；8 Dockerfile 支持 linux/arm64 与 linux/amd64、EXPOSE 8080，容器映射宿主机任意端口可访问页面与 API。

## 十、两阶段计划
最终规模约束：本项目计划产出 1 条 Bug 数据，非测试 Go 源码严格大于 2000 且小于 5000 行，非测试 .go 文件严格大于 20 且小于 50 个；测试代码、前端 HTML/JS/CSS、vendor、空行与纯注释均不计入。
初始核心版本（目标约 2100 行非测试 Go 有效代码、约 23 个生产 .go 文件）：覆盖 config、model、semver（版本与约束）、validate、hash、resolver（候选筛选/回溯/环检测/冲突检测）、service、store（package/version/edge/conflict/resolution/changelog 与迁移）、httpapi、errcode、web、main，完整可运行、可 Docker 部署、可冒烟，并提供包注册表、新建解析、解析详情三个基础可操作页；不凑代码。
第一次业务扩写（目标约 3500 行非测试 Go 有效代码、约 37 个生产 .go 文件）：在初始版本上新增真实业务能力：冲突规则管理页与冲突链路结构化查询 API、解析历史多维过滤/分页/排序、解析图 SVG 可视化与节点展开、可选依赖(optional)与并集约束解析、后台解析超时与失败重试队列、包版本统计与最近解析摘要、请求级并发锁与 SQLite 连接池监控、前端四页完整交互。即使初始已超过最终最低门槛，仍通过上述真实业务能力完成第一次扩写。代码质量与规模约束：不得复制粘贴、空实现、无调用模块、无意义包装或其他死代码；所有生产代码都必须被 API、业务服务、后台任务或启动流程真实调用，且不能以一句话需求加行数指标直接凑代码。

代码质量与规模约束：不得用重复代码、死代码、空实现、无调用模块或无意义包装凑行数；每个生产文件、类型和函数都必须服务于文档中的真实业务路径，并由 API、业务服务、后台任务或启动流程实际使用。

本阶段最终提醒：只实现初始核心版本并按上面的初始规模分多轮、小批量写文件；不要尝试在单次响应中输出整个项目，最终交付规模留到第一次业务扩写。

## 十一、实现状态
初始核心版本已完成并通过全部测试与冒烟；第一次业务扩写已完成，新增并全部接入真实业务路径的能力如下：

- 冲突规则管理页与冲突链路结构化查询 API：`GET /api/v1/conflicts/{id}`（单条）与 `GET /api/v1/conflicts?package=&page=`（列表，可选 package 过滤）。
- 解析历史多维过滤 / 分页 / 排序：`GET /api/v1/resolutions?status=&package=&sort=&page=&page_size=`，返回 total 计数；排序键白名单（id/created 及其倒序）。
- 解析图 SVG 可视化与节点展开：前端详情页以 SVG 渲染依赖图，节点可点击展开该包的版本列表（前端不计入 Go 规模）。
- 可选依赖(optional)与并集约束解析：resolver 支持 optional 依赖在不可满足时跳过，并集约束 `||` 延续支持并新增测试覆盖。
- 后台解析超时与失败重试队列：持久化 `resolution_tasks` 表 + `internal/service/worker.go` 后台轮询，超时/瞬时失败入队、有上限重试、终态清理。
- 包版本统计与最近解析摘要：`GET /api/v1/stats` 返回版本计数、状态分布、最近解析摘要、活动重试任务数。
- 请求级并发锁与 SQLite 连接池监控：`internal/service/lock.go` 按 request_hash 键控锁替代全局锁；`Store.Stats()` 暴露连接池指标，经 stats 端点输出。
- 前端四页完整交互：包注册表 / 新建解析 / 解析详情 / 冲突规则，另加历史统计页；全部交互真实调用 Go API。
- 变更留痕审计查询：`GET /api/v1/changelogs` 分页查询 append-only change_logs。

交付规模：37 个生产 .go 文件，约 3500 行非测试有效 Go 代码，满足 2600~3800 行 / 28~40 文件的目标区间。
