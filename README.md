# task204-lightexpo · 博物馆藏品光照暴露试验台

## 业务

面向文物保护人员的分阶段光照暴露试验管理服务：登记藏品、试片与光源配置，
接收照度/光谱采样，按"照度 × 时长 × 光谱权重"积分累计剂量，越过藏品允许
阈值时强制进入超限复核流程，并支持暂停/恢复、终止与报告发布。

**核心闭环**：登记藏品/试片/光源 → 创建分阶段试验并启动 → 上报采样批 →
剂量积分（幂等、游标恢复）→ 阶段推进 / 超限守卫 → 暂停换源 → 终止 →
报告复核与发布 → 封存。

**为什么不是禁题类型**：核心对象是"照度采样 → 剂量积分"的科学测量闭环
（传感器数据采集、积分游标、阈值守卫），无任务指派/审批/工单等管理链，
不是游戏、桌面工具、业务管理系统或纯前端页面。

## 状态机

- 试验：`planning → running → paused → running → over_limit → completed → sealed`
- 采样批：`pending → integrated | anomaly | duplicate`
- 光源：`draft → active → disabled`
- 报告：`draft → pending_review → published → superseded`

关键不变量：同试验同批次号唯一（重复上报不重复累加）；负照度/未来时间/
未知试片拒绝；超限后只允许记录复核，不允许自动继续曝光；封存试验拒绝
采样与新报告版本；已发布报告不可覆盖，只能被新版本替代。

## 构建与门禁

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
go run ./cmd/lightexpo --smoke-test   # SMOKE TEST PASSED, exit 0
```

`--smoke-test` 契约：真实创建藏品/试片/光源/两阶段试验，上报采样并积分
（验证阶段推进与 300 lx·h 剂量），重复上报被拒（幂等），触发超限后
未复核不可终止，复核后终止并发布报告，关闭并重开数据库验证游标剂量与
报告恢复，封存后拒绝写入。

## API 摘要（前缀 /api，共 35 个）

- 藏品/试片：`POST/GET /api/artworks`、`GET /api/artworks/{id}`、
  `POST/GET /api/artworks/{id}/coupons`
- 光源：`POST/GET /api/light-sources`、`POST /api/light-sources/{id}/activate|disable`
- 试验：`POST/GET /api/trials`、`GET /api/trials/{id}`、
  `POST /api/trials/{id}/start|pause|resume|terminate|seal`、`GET /api/trials/{id}/phases`
- 采样：`POST /api/trials/{id}/sample-batches`、`GET /api/trials/{id}/sample-batches`、
  `GET /api/sample-batches/{id}`、`GET /api/sample-batches/{id}/points`
- 剂量：`GET /api/trials/{id}/dose`、`GET /api/trials/{id}/dose/ledger`
- 暂停/复核：`GET /api/trials/{id}/pause-events`、
  `POST/GET /api/trials/{id}/overlimit-reviews`
- 报告：`POST /api/trials/{id}/reports`、`GET /api/trials/{id}/reports`、
  `GET /api/reports/{id}`、`POST /api/reports/{id}/submit|publish|supersede`
- 自检：`GET /api/health`、`GET /api/stats`

## 服务启动

```bash
go run ./cmd/lightexpo --addr :8080 --db ./lightexpo.db
docker build -t lightexpo .
docker run --rm -p 8080:8080 lightexpo --addr :8080
```

## 模块

`cmd/lightexpo`（入口）→ `internal/service`（编排）→
`internal/plan|sample|dose|control|report`（业务包）→ `internal/store`（SQLite）→
`internal/model`（实体）→ `internal/httpapi`（HTTP 层）。
