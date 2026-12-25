# 更新日志

## 0.2.2

- **其他**
  - 更新依赖版本并提升macOS最低系统要求

## 0.2.1

- **新功能**
  - 新增多数据库支持及导出、结构对比等功能

## 0.2.0

OneDB 从 Electron 迁移到 Go + MyGo，运行时改为单个 Go 可执行程序。

- 桌面框架由 Electron 33 换成 MyGo（系统 WebView 渲染），不再依赖 Node 主进程与 preload。
- 数据库连接、SSH 隧道、SQL / 结构 / 数据操作、MongoDB / Redis 操作、配置持久化、自动更新全部用 Go 重写。
- SQLite 驱动改为直接读写数据库文件（纯 Go，无 cgo），不再整库导出再写回。
- 自动更新切换为 MyGo 签名更新，安装包与更新清单由 `mygo build -upload` 生成。
- 前端仍为 React + Vite，通过 `mygo generate` 生成的类型化客户端调用 Go，`window.onedb` 形状保持不变。
- 首次启动会从旧版本目录（`%APPDATA%\onedb\onedb-store`）自动复制连接配置与设置，不删除旧数据。
- 移除便携版（单文件 exe），Windows 只提供 NSIS 安装包。

> 由于更新机制整体更换，v0.1.x 的 Electron 客户端无法自动升级到本版本，请手动下载一次 0.2.0 安装包；此后可正常接收自动更新。

## 0.1.9

- 支持便携版更新提示，便携版下禁用自动更新并提示前往 GitHub Releases 下载安装包。
