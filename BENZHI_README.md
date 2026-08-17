# 本质评测环境说明

## 项目

- 项目编号：`hwj-macgo-0004`
- 项目名称：铁路信号继电器检修流转服务
- 项目说明：管理继电器送检、检修、试验、复核放行及备件占用的标准库 HTTP 服务

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-macgo-0004:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-macgo-0004:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-macgo-0004:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 铁路信号继电器检修流转服务

本服务管理铁路信号继电器的送检、检修、试验、复核与放行流程，采用标准库 HTTP JSON API 与线程安全内存存储，无需外部依赖。

## 领域模型

- **继电器（Relay）**：被检修设备，具有唯一序列号、型号、线路等级。
- **送检批次（Batch）**：一次送检的容器，包含标准版本（锁定试验参数）与锁定状态。
- **检修工单（WorkOrder）**：单台继电器的检修流转记录，包含状态、轮次、失败次数、承诺日期、占用备件。
- **备件（SparePart）**：可更换部件，具有唯一序列号和状态（库存、已占用、已消耗）。
- **试验读数（TestReading）**：某工单某轮次的参数测量值，记录标准版本。
- **放行记录（ReleaseRecord）**：放行操作审计。

## 核心状态链

```
Created（已接收） → Disassembled（已拆检） → PartsReplaced（已更换部件） → Tested（已试验） → Reviewed（已复核） → Released（已放行）
                              ↑                                      ↓ 失败
                              └──────────── 复验创建新轮次 ←──────────┘
```

## 关键业务规则

1. **批次锁定**：继电器进入工单时，对应批次被锁定，不得再接收新继电器。
2. **备件一致性**：同一备件序列号不能分配给两台未放行设备；撤销部件更换必须原子恢复库存与设备记录。
3. **试验版本与完整性**：试验读数必须来自工单锁定的标准版本；必测项目必须完整提交，否则状态不变。
4. **复验轮次**：复核失败创建新轮次，保留旧轮次读数，失败次数递增。
5. **待办摘要**：查询仍占用备件或等待复验的工单，按线路等级、失败轮次降序、承诺日期升序稳定排序。

## 目录结构

```
.
├── cmd/server/main.go          # 服务入口
├── internal/domain/            # 领域模型、状态枚举、错误定义
├── internal/store/             # 内存存储实现
├── internal/service/           # 业务编排与规则
└── internal/httpapi/           # HTTP JSON API
```

## 运行与测试

```bash
go run ./cmd/server

# 测试
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

默认监听 `:8080`。

## API 示例

- `POST /batches`：创建批次，body `{"code":"B001","standard_version":"v1"}`
- `POST /relays`：接收继电器，body `{"serial":"R001","model":"M1","line_grade":"A","batch_code":"B001"}`
- `POST /workorders/{id}/disassemble`：拆检
- `POST /workorders/{id}/replace-part`：更换部件，body `{"spare_serial":"S001"}`
- `POST /workorders/{id}/revert-replace`：撤销更换
- `POST /workorders/{id}/tests`：提交试验读数，body `{"readings":[{"parameter":"Voltage","value":12.5}]}`
- `POST /workorders/{id}/review`：复核，body `{"pass":true}`
- `POST /workorders/{id}/release`：放行
- `GET /workorders/pending`：查询待办摘要

详见 `internal/httpapi` 包内路由。
