# Ruyi GUI Provision

将 [provision-flow-go](../provision-flow-go) 的 provision 流程整合到 [ruyi-gui](../ruyi-gui) 风格的 Fyne GUI 中，提供完整的设备烧录向导。

## 功能

- **步骤 1 - 设备选择**：从 ruyi 仓库的 entities 加载设备、变体和系统配置（image-combo）
- **步骤 2 - 存储设备选择**：选择目标块设备路径（如 `/dev/sdb`），支持 lsblk 检测
- **步骤 3 - 预览和确认**：确认配置后执行 provision 流程（下载、解压、可选烧录）

## 依赖

- Go 1.21+
- Fyne v2
- ruyi 仓库（需在设置中指定路径）

## 构建

```bash
cd ruyi-gui-provision
go build -o ruyi-gui-provision .
```

## 运行

```bash
./ruyi-gui-provision
```

首次运行前，点击右上角 ⚙ 打开**设置**，配置 ruyi 仓库目录。默认会尝试使用 `../provision-flow-go/cache`（若存在）。

## 设置说明

- **仓库目录**：ruyi 仓库路径，需包含 `config.toml`、`entities/`、`manifests/` 等
- **仓库 URL**：可选，用于首次克隆（若目录不存在）
- **分支**：克隆时使用的分支，默认 `main`
- **跳过实际烧录**：勾选时仅下载和解压镜像，不执行 dd/fastboot（适合测试）

## 仓库结构

```
ruyi-gui-provision/
├── main.go           # 入口
├── go.mod
├── provision/        # provision 逻辑（来自 provision-flow-go）
│   ├── config.go
│   ├── entities.go
│   ├── flow.go
│   ├── manifests.go
│   ├── distfile.go
│   ├── install.go
│   ├── strategy.go
│   └── git.go
└── ui/               # GUI（参考 ruyi-gui）
    ├── app.go
    ├── wizard.go
    ├── steps.go
    ├── window.go
    ├── settings.go
    ├── state.go
    └── theme.go
```

## 说明

- 本模块为独立整合项目，未直接修改 `ruyi-gui` 或 `provision-flow-go` 源码
- 支持 `disk` 单分区镜像，以及 `boot`/`root` 等多分区镜像（自动推导 /dev/sdb1、/dev/sdb2 等）
- 烧录需要 root 或 sudo 权限（如 `dd`、`fastboot`）
