# ecoday

生态环境监测与生态文明建设台账服务。

8 月 15 日是全国生态日，也是生态环境法典施行的日子。`ecoday` 是一个市级生态环境部门的日常台账，
把生态文明建设最具体的四件事串起来：

- **天蓝、水清、地绿三条线的监测** —— 空气、地表水、土壤各有自己的点位与评价口径。
  每条读数按指标的分级限值判优、良、轻度、中度、重度五档，优与良算达标。
- **达标判定与超标清单** —— 越过限值的小时照常入库，但会进超标清单，并落到当天的三张榜上。
- **排污许可与现场核查** —— 法典施行之后，许可的配额使用率与现场核查的问题条数要能对得上；
  一轮核查是批量作业，尊重调用方给的期限，随时可以停。
- **生态日群众活动** —— 报名、签到、结算三步，结算之后往台账上留一行，记下实际签到人数、
  志愿者人数与植树棵数。

服务只用 Go 标准库，没有任何第三方依赖，数据全部放在内存里并预载一份演示数据集：
10 个监测点位（在线 8、检修 1、退役 1）、8 项指标、223 条读数、5 家排污单位、6 项现场核查、
5 场生态日活动，演示日期固定为 2026-08-15。

## 快速开始

```
go test ./...
go run ./cmd/ecoday overview
go run ./cmd/ecoday serve -addr 127.0.0.1:8750
```

## 子命令

| 命令 | 作用 |
| --- | --- |
| `serve` | 启动 HTTP API，默认监听 `127.0.0.1:8750` |
| `overview` | 打印当天的总览，可用 `-date` 指定 |
| `stations` | 打印监测点位，可用 `-medium` / `-district` 收窄 |
| `indicators` | 打印指标与限值 |
| `board` | 打印三张榜，用 `-medium` 只看一张，`-date` 指定日期 |
| `notice` | 把某张榜排成公示牌，用 `-width` 指定牌面字数 |
| `exceed` | 打印超标小时，可用 `-station` / `-indicator` / `-date` 收窄 |
| `permits` | 打印排污许可及其核查情况，可用 `-district` 收窄 |
| `tasks` | 打印现场核查，可用 `-state` 收窄 |
| `activities` | 打印生态日活动 |
| `ledger` | 打印活动台账，可用 `-activity` 收窄 |
| `version` | 打印版本 |

退出码：`0` 成功，`2` 请求有问题，`3` 被取消或超时，`4` 服务繁忙，`1` 其他失败。

## HTTP 接口

| 方法与路径 | 作用 |
| --- | --- |
| `GET /healthz` | 存活探针 |
| `GET /api/stations` | 点位列表，支持 `medium` / `state` / `district` |
| `GET /api/stations/{id}` | 单个点位 |
| `GET /api/stations/{id}/daily` | 某点位某指标的日均值，参数 `indicator` / `date` |
| `GET /api/indicators` | 指标列表 |
| `GET /api/limits` | 每项指标的分级限值 |
| `GET /api/readings` | 读数列表，支持 `station_id` / `indicator` / `date` |
| `POST /api/readings` | 录一条读数 |
| `POST /api/readings/batch` | 批量录入，部分失败返回 `207` |
| `DELETE /api/readings/{id}` | 撤一条读数 |
| `GET /api/readings/{id}/verdict` | 单条读数的评价 |
| `GET /api/readings/{id}/check` | 单条读数是否达标，超标返回 `422` |
| `GET /api/exceedances` | 超标小时，支持 `station_id` / `indicator` / `date` |
| `GET /api/boards` | 当天三张榜 |
| `GET /api/boards/{medium}` | 某一张榜，`medium` 为 `air` / `water` / `soil` |
| `GET /api/boards/{medium}/notice` | 把某张榜排成公示牌，参数 `width` |
| `GET /api/permits` | 排污许可，支持 `district` |
| `GET /api/tasks` | 现场核查，支持 `permit_id` / `state` / `date` |
| `POST /api/tasks/walk` | 走一轮现场核查，参数 `permit_id` / `date` / `timeout_ms` |
| `GET /api/activities` | 生态日活动看板 |
| `GET /api/activities/{id}` | 单场活动 |
| `POST /api/activities/{id}/signup` | 报名，body `{"people":30}` |
| `POST /api/activities/{id}/checkin` | 签到，body `{"people":30}` |
| `POST /api/activities/{id}/settle` | 结算并写台账 |
| `POST /api/activities/{id}/cancel` | 取消活动 |
| `GET /api/ledger` | 活动台账，支持 `activity_id` |
| `GET /api/report/overview` | 当天总览 |
| `GET /api/report/media` | 按天蓝、水清、地绿拆分 |
| `GET /api/report/districts` | 按行政区拆分 |
| `GET /api/report/permits` | 按排污单位拆分 |
| `GET /api/report/campaign` | 活动汇总 |

失败一律返回 `{"code": "...", "detail": "..."}`。状态码由 `internal/errs` 的失败种类映射而来：
不存在是 `404`，同一小时重复上报是 `409`，规则不允许是 `422`，超时是 `504`，请求本身有问题是 `400`。

## 目录结构

```
cmd/ecoday            命令行入口与各子命令
internal/errs         带错误码的失败类型，配 errors.Is 分类
internal/model        领域类型：点位、指标、读数、排污许可、核查任务、活动、台账
internal/store        内存持久层，读出的都是副本
internal/standard     分级限值与达标判定
internal/monitor      读数录入、日均值、超标清单
internal/board        天蓝、水清、地绿三张榜
internal/notice       公示牌：按字符数量算宽度、按字符边界截断
internal/patrol       批量现场核查，尊重调用方的期限与撤销
internal/campaign     生态日活动的报名、签到、结算与台账
internal/report       部门看的几张报表
internal/api          HTTP 层
internal/seed         演示数据集
```

## 容器

```
docker build -t ecoday .
docker run --rm ecoday overview
docker run --rm -p 8750:8750 ecoday
```

镜像是两段式构建：`golang:1.22` 编译，`scratch` 承载单个静态二进制，以非 root 用户
`65532:65532` 运行。`verify` 段在同一个构建镜像里跑 `go vet` 和 `go test`：

```
docker build --target verify -t ecoday-verify .
```
