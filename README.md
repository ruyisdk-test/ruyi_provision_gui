# Ruyi GUI Provision

将 [provision-flow-go](../provision-flow-go) 的 provision 流程整合到 [ruyi-gui](../ruyi-gui) 风格的 Fyne GUI 中，提供完整的设备烧录向导。

## 许可证

本项目采用 [GPL-3.0 License](LICENSE) 开源许可证。

## 功能

- **步骤 1 - 设备选择**：从 ruyi 仓库的 entities 加载设备、变体和系统配置（image-combo）
- **步骤 2 - 存储设备选择**：选择目标块设备路径
  - Linux：支持 lsblk 检测（如 `/dev/sdb`）
  - Windows：支持直接选择 USB/SD 卡磁盘
- **步骤 3 - 预览和确认**：确认配置后执行 provision 流程（下载、解压、可选烧录）

## 特性

- **跨平台支持**：Linux 和 Windows
- **自动设备检测**：
  - Linux：集成 sd_detect 进行块设备检测
  - Windows：直接磁盘写入支持
- **自动克隆仓库**：首次运行时自动克隆 ruyi 仓库
- **灵活配置**：支持跳过实际烧录，仅下载和解压镜像（适合测试）

## 依赖

- Go 1.21+
- Fyne v2
- ruyi 仓库（运行时可自动克隆或手动指定）

## 构建

```bash
cd ruyi-gui-provision
go build -o ruyi-gui-provision .
```

### Windows 构建

```bash
set GOOS=windows
set GOARCH=amd64
go build -o ruyi-gui-provision.exe .
```

## 运行

### Linux

```bash
./ruyi-gui-provision
```

烧录功能需要 root 或 sudo 权限（如 `dd`、`fastboot`）。

### Windows

```bash
ruyi-gui-provision.exe
```

可能需要管理员权限才能写入磁盘。

## 设置说明

点击右上角 ⚙ 打开**设置**面板：

- **仓库目录**：ruyi 仓库路径，需包含 `config.toml`、`entities/`、`manifests/` 等
- **仓库 URL**：可选，用于首次克隆（若目录不存在）
- **分支**：克隆时使用的分支，默认 `main`
- **跳过实际烧录**：勾选时仅下载和解压镜像，不执行写入操作（适合测试）

默认会尝试使用 `../provision-flow-go/cache`（若存在）。

## 仓库结构

```
ruyi-gui-provision/
├── main.go           # 入口
├── go.mod
├── LICENSE           # GPL-3.0 许可证
├── provision/        # provision 逻辑（来自 provision-flow-go）
│   ├── config.go
│   ├── entities.go
│   ├── flow.go
│   ├── manifests.go
│   ├── distfile.go
│   ├── install.go
│   ├── strategy.go
│   └── git.go
├── ui/               # GUI（参考 ruyi-gui）
│   ├── app.go
│   ├── wizard.go
│   ├── steps.go
│   ├── window.go
│   ├── settings.go
│   ├── state.go
│   └── theme.go
└── device/           # 设备检测（集成 sd_detect）
    └── ...
```

## 镜像类型支持

- **disk**：单分区镜像
- **boot**/**root**：多分区镜像（自动推导分区设备，如 `/dev/sdb1`、`/dev/sdb2` 等）

## 系统要求

- **Linux**：需要 `dd`、`fastboot`、`lsblk` 等命令
- **Windows**：管理员权限推荐

## 说明

- 本模块为独立整合项目，未直接修改 `ruyi-gui` 或 `provision-flow-go` 源码
- 设备检测功能自 [sd_detect](https://github.com/losonczky/sd_detect) 项目迁移
- Windows 磁盘写入功能使用 WinAPI 直接实现

## 贡献

欢迎提交 Issue 和 Pull Request。

## 相关项目

- [ruyi-gui](../ruyi-gui) - Ruyi GUI 原始项目
- [provision-flow-go](../provision-flow-go) - Provision 流程实现
- [sd_detect](https://github.com/losonczky/sd_detect) - 设备检测
