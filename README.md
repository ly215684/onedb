# OneDB

> 多数据库统一管理工具 —— 一个客户端连接并操作 MySQL / PostgreSQL / MongoDB / SQLite / Redis。

基于 **Go + MyGo + React + TypeScript** 构建的桌面应用，提供连接管理、可视化数据网格、SQL 编辑器、表结构编辑、ER 图、MongoDB 文档浏览、Redis 键浏览器等能力，内置中英文界面与深浅色主题。

数据库访问、SSH 隧道、配置持久化与自动更新全部由 Go 实现，界面由 MyGo 的系统 WebView 承载，运行时是单个原生可执行程序。

## ✨ 功能特性

- **多数据库连接**：MySQL、PostgreSQL、MongoDB（含 SRV）、SQLite、Redis，支持连接颜色标记与快速连接。
- **SSH 隧道**：支持密码 / 私钥认证的 SSH 隧道，安全连接远程数据库。
- **对象树浏览**：按 数据库 → Schema → 表 / 集合 / 索引 / 键 层级浏览。
- **数据网格**：分页展示、单元格编辑与真实回写（增 / 删 / 改），支持待提交变更管理。
- **SQL 编辑器**：CodeMirror 语法高亮、格式化、执行与结果集展示。
- **结构编辑器**：可视化编辑列、索引、外键，生成并应用 DDL 变更。
- **ER 图**：基于表关系自动绘制实体关系图。
- **MongoDB**：集合文档表格化展示、过滤、分页与增删改。
- **Redis**：键扫描、类型 / TTL 查看、值编辑与统计。
- **个性化设置**：主题（浅色 / 深色 / 跟随系统）、强调色、界面密度、中英文切换、默认查询行数等。

## 🧰 技术栈

| 层 | 技术 |
| --- | --- |
| 桌面框架 | MyGo（系统 WebView：WebView2 / WKWebView / WebKitGTK） |
| 后端 | Go 1.27+ |
| 构建 | `mygo build` + Vite |
| 前端 | React 18 + TypeScript |
| 样式 | Tailwind CSS |
| 编辑器 | CodeMirror (`@uiw/react-codemirror`) |
| ER 图 | `@xyflow/react` |
| 状态管理 | Zustand |
| 数据库驱动 | `go-sql-driver/mysql`、`pgx/v5`、`mongo-driver/v2`、`go-redis/v9`、`modernc.org/sqlite`、`x/crypto/ssh` |
| 包管理 | pnpm |

## 🚀 快速开始

### 环境要求

- Go ≥ 1.27.3
- Node.js ≥ 22
- pnpm ≥ 11（`packageManager` 锁定 `pnpm@11`）
- Windows 10 需要预先安装 [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)（Windows 11 自带）

### 安装与开发

```bash
# 安装前端依赖
pnpm install

# 启动开发模式（MyGo 打开窗口，前端走 Vite 热更新）
pnpm dev
```

修改 Go 绑定方法后需要重新生成前端客户端：

```bash
pnpm generate        # 写入 src/renderer/src/lib/mygo.ts
```

## 📜 可用脚本

```bash
pnpm dev            # 开发模式（mygo dev）
pnpm build          # 打包当前平台产物到 release/
pnpm dev:web        # 只启动 Vite（在浏览器里调样式）
pnpm build:web      # 只构建前端到 dist/
pnpm generate       # 重新生成 TypeScript 绑定
pnpm typecheck      # 前端类型检查

# 版本号管理
pnpm bump patch                 # 0.2.0 -> 0.2.1（仅改版本号）
pnpm bump minor --tag           # 0.2.0 -> 0.3.0，写 CHANGELOG 并 commit + 打 tag
pnpm bump 1.0.0 --tag --push    # 指定版本，打标签并推送
pnpm release                    # 快捷：patch +1、写 CHANGELOG、打标签并推送

# 图标
pnpm gen:icon       # 重新生成 resources/icon.png
```

## 📦 打包与发布

应用图标位于 `resources/icon.png`，`mygo build` 会据此生成各平台图标。

```bash
pnpm build                                          # 当前平台
pnpm exec mygo build -platform windows/amd64        # 指定平台
```

Windows 产物在 `release/windows-amd64/`：`OneDB.exe` 与 NSIS 安装包；macOS 为 `.app` 与 `.dmg`；Linux 为可执行文件、`.deb` / `.rpm`。

更新签名密钥只需生成一次：

```bash
pnpm exec mygo keygen
```

- 公钥写入 [`mygo.config.ts`](mygo.config.ts) 的 `updates.publicKey`（已提交）。
- 私钥默认落在 `%APPDATA%\mygo\update-keys\mygo-update.key`，请勿提交；把它写入仓库 Secret `MYGO_UPDATER_PRIVATE_KEY` 供 CI 使用。
- 本地打更新包时设置同名环境变量即可。

工作流 [`.github/workflows/build.yml`](.github/workflows/build.yml)：

- 推送 `v*` 标签（或手动触发）后，在 Windows / macOS / Linux runner 上串行执行 `mygo build -upload`；
- 各平台产物与更新清单上传到同一个 draft release；
- 全部完成后自动把 draft 转正为 latest release，客户端即可自动更新。

一键发版：

```bash
pnpm release
# 等价于 pnpm bump patch --tag --push
```

> macOS 默认使用 ad-hoc 签名（未签名产物首次打开需右键「打开」）。如需正式签名 / 公证，请在 `mygo.config.ts` 的 `macos` 段配置 `signingIdentity` 与 `notarize`。

## 🔄 从 0.1.x 升级

0.1.x 是基于 Electron 的旧版本，更新机制完全不同，无法自动升级：

1. 手动下载一次 0.2.0 安装包并安装；
2. 首次启动会自动把 `%APPDATA%\onedb\onedb-store` 下的连接与设置复制到新目录，旧数据保留；
3. 此后版本可正常接收自动更新。

便携版（单文件 exe）已移除，Windows 只提供 NSIS 安装包。

## 🗂 项目结构

```
.
├── main.go                # 入口：绑定服务、创建窗口、启动自动更新检查
├── internal/
│   ├── model/             # DTO 与枚举（json tag 即前端契约）
│   ├── store/             # JSON 持久化 + 旧 Electron 数据迁移
│   ├── tunnel/            # SSH 本地端口转发
│   ├── drivers/           # mysql / postgres / sqlite / mongo / redis
│   ├── db/                # 连接管理与分派
│   └── api/               # MyGo 绑定服务（Conn/Tree/Db/Sql/Mongo/Redis/Settings/App/Updater）
├── resources/             # 应用图标等打包资源
├── scripts/               # gen-icon / release
├── src/renderer/          # React 前端
│   └── src/
│       ├── components/    # 通用组件（数据网格、树、标签栏等）
│       ├── screens/       # 各功能页面
│       ├── store/         # Zustand 状态
│       └── lib/
│           ├── mygo.ts    # mygo generate 生成的类型化客户端（勿手改）
│           └── api.ts     # 包装成 window.onedb 的 facade
├── mygo.config.ts
└── vite.config.ts
```

## 📄 License

本项目暂未声明开源许可证。