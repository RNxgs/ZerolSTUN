# 源码目录（按平台分开）

自 2026-12-26 起，ZerolSTUN 的 GUI 源码按平台分成两套独立文件夹，互不共享文件、没有 junction/软链；每套都是完整副本，修改公共逻辑时需要两边分别修改并分别测试。

```text
源码\
  Windows\
    gui\         Windows GUI 源码（Go 模块 zerolstun_gui + React 前端 + build\windows 资源）
    installer\   NSIS 安装包脚本
    build.ps1    Windows GUI 构建入口
    README.md
  Linux\
    gui\         Linux GUI 源码（Go 模块 zerolstun_gui + React 前端；只含 Linux 平台实现）
    build-linux.sh
    README.md
```

- 公开仓库只包含 **GUI 源码**（GPL-3.0-or-later）；内核为独立闭源组件，源码不在本仓库。发行包内的 `core\zerolstun.exe`（Windows）与 `core/zerolstun`（Linux）是内核二进制。
- 构建 GUI 需要从 Releases 发行包取对应平台的内核二进制：Windows 放到仓库根 `core\zerolstun.exe`；Linux 放到仓库根 `core/zerolstun` 或通过 `ZEROLSTUN_KERNEL_BIN` 指定。
- `开发/docs/interface.md` 是 GUI 与内核之间的 JSONL 接口契约（v1）。
- 近期更新见仓库根 [CHANGELOG.md](../CHANGELOG.md)。
