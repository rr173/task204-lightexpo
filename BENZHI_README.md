# BENZHI_README · task204-lightexpo 评测说明

## 项目身份

- 项目：博物馆藏品光照暴露试验台（`task204-lightexpo`）
- 需求：`REQ-20260823-067`
- 模块：`task204-lightexpo`，Go 1.26.3 + SQLite（`modernc.org/sqlite` v1.52.0）
- 代码基线：`env/`（源码仓库根目录）

## 构建与门禁

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
```

`--smoke-test` 契约：不启动长驻服务，真实创建藏品/试片/光源/试验，
上报采样并积分、验证幂等去重、触发超限复核守卫、发布报告，关闭并重开
同一数据库验证游标剂量与报告恢复，封存后拒绝写入，最后以退出码 0 结束。
它是 Docker `CMD` 与双架构验证的唯一判据。

```bash
go run ./cmd/lightexpo --smoke-test   # 输出 SMOKE TEST PASSED 且 exit 0
```

## API 摘要（前缀 /api，共 35 个）

- 藏品/试片：`POST/GET /api/artworks`、`GET /api/artworks/{id}`、`POST/GET /api/artworks/{id}/coupons`
- 光源：`POST/GET /api/light-sources`、`POST /api/light-sources/{id}/activate|disable`
- 试验：`POST/GET /api/trials`、`POST /api/trials/{id}/start|pause|resume|terminate|seal`
- 采样：`POST /api/trials/{id}/sample-batches`（上报+积分，返回 delta 与 over_limit）
- 剂量：`GET /api/trials/{id}/dose`、`GET /api/trials/{id}/dose/ledger`
- 暂停/复核：`GET /api/trials/{id}/pause-events`、`POST/GET /api/trials/{id}/overlimit-reviews`
- 报告：`POST /api/trials/{id}/reports`、`POST /api/reports/{id}/submit|publish|supersede`
- 自检：`GET /api/health`、`GET /api/stats`

## Docker 双架构

```bash
# amd64
bash build_benzhi_docker.sh task204-lightexpo linux/amd64
docker run --rm task204-lightexpo:latest --smoke-test

# arm64
bash build_benzhi_docker.sh task204-lightexpo linux/arm64
docker run --rm task204-lightexpo:latest --smoke-test
```

仅传 `--smoke-test` 标志，不追加 `/app/lightexpo` 路径参数（Dockerfile 已设
ENTRYPOINT+CMD；追加路径参数会被 flag 解析当作位置参数，导致 `--smoke-test`
不生效、服务进入长驻并最终被 kill 137）。

## 服务启动

```bash
docker run --rm -p 8080:8080 task204-lightexpo:latest --addr :8080
```

## 关键业务规则（评测关注）

- 同试验同批次号唯一；重复上报 → `duplicate`，不重复累加剂量。
- 剂量 = Σ(照度 lux × 时长 h × 光谱权重)；积分游标持久化，重启后继续。
- 累计剂量 ≥ 藏品允许阈值 → 试验转 `over_limit`；未复核不可终止；
  复核动作仅 `hold` / `terminate`。
- 封存（sealed）后拒绝采样写入与新报告版本；已发布报告只能被新版本替代。
