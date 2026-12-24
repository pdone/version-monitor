# Version Monitor

[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io/pdone/version--monitor-2496ED?logo=github)](https://ghcr.io/pdone/version-monitor)
[![Docker Hub](https://img.shields.io/badge/Docker%20Hub-pdone/version--monitor-2496ED?logo=docker)](https://hub.docker.com/r/pdone/version-monitor)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

监控 GitHub 开源项目 Release 版本更新的 Web 应用。

> [English Document](https://github.com/pdone/version-monitor/blob/master/README.md)

## 功能特性

- 监控 GitHub 仓库的 Release 更新
- 全局 cron 调度 & 每个仓库可自定义 cron 轮询周期
- 支持浅色/深色/跟随系统主题切换
- 支持多语言（English、简体中文）
- 支持 Webhook、ntfy、VoceChat、Server酱 Max 通知
- 每个通知渠道独立开关（默认关闭）
- Webhook、ntfy、VoceChat 支持自定义 HTTP 方法和请求头
- 消息模板，支持变量替换
- 测试通知发送
- 全局 cron 仓库批量通知
- SQLite 本地存储
- 现代化 UI（shadcn/ui）
- 可选的 Web 界面密码保护
- 关于页面，展示 README 文档

## 界面截图

### 仪表盘
![](https://cdn.awaw.cc/raw/pdone/static/master/img/project/version-monitor/1_zh.png)

### 仓库管理
![](https://cdn.awaw.cc/raw/pdone/static/master/img/project/version-monitor/2_zh.png)

### 设置页面
![](https://cdn.awaw.cc/raw/pdone/static/master/img/project/version-monitor/3_zh.png)

> 本文档中的截图可能更新不及时，请以实际效果为准

## 技术栈

### 后端
- Go
- net/http
- modernc.org/sqlite（纯 Go SQLite 驱动）
- robfig/cron
- GitHub REST API

### 前端
- React 19 + TypeScript
- Vite
- Tailwind CSS + shadcn/ui
- Zustand
- React Router

## 快速开始

### Docker（推荐）

1. 创建 `docker-compose.yml`：

```yaml
services:
  version-monitor:
    image: ghcr.io/pdone/version-monitor:latest
    container_name: version-monitor
    ports:
      - "3000:3000"
    volumes:
      - ./data:/app/data
    environment:
      - PORT=3000
    restart: unless-stopped
```

2. 启动服务：

```bash
docker compose up -d
```

3. 浏览器打开 http://localhost:3000

环境变量：

| 变量 | 说明 | 默认值 |
|------|------|--------|
| `PORT` | 服务监听端口 | `3000` |
| `DATA_DIR` | SQLite 数据库存放目录 | `data`（容器内为 `/app/data`） |

### Docker 本地构建

```bash
git clone https://github.com/pdone/version-monitor.git
cd version-monitor
docker compose up -d --build
```

构建阶段支持通过 `GOPROXY`（默认 `https://proxy.golang.org,direct`）和 `NPM_REGISTRY`（默认 `https://registry.npmjs.org/`）指定镜像源。前端与 Go 均在当前构建平台执行，运行阶段使用目标架构镜像，因此可直接交叉构建 ARM 镜像：

```bash
docker buildx build --platform linux/arm64 -t version-monitor:arm64 .
```

### 手动安装

**前置要求：**
- Go 1.26+
- Node.js 22+
- npm

**步骤：**

1. 安装依赖：
```bash
npm install
```

2. 启动开发服务器：
```bash
# 在根目录执行
npm run dev
```

- 后端运行在 http://localhost:3000
- 前端运行在 http://localhost:5173

**生产构建：**

```bash
npm run build
npm start
```

打开 http://localhost:3000（Go 服务同时提供 API 和前端静态文件）

## 使用说明

1. 打开 http://localhost:3000（开发模式为 http://localhost:5173）
2. 进入「仓库」页面，点击「添加仓库」
3. 输入 GitHub 仓库的 owner 和 repo 名称
4. 配置 cron 表达式（默认使用全局调度）
5. 应用会自动检查新版本

## 配置说明

### GitHub Token（可选）

为避免 API 限流，可配置 GitHub Personal Access Token：

1. 进入设置页面
2. 输入 GitHub Token
3. 点击保存

### 身份验证（可选）

你可以为 Web 界面设置密码保护：

1. 进入设置页面
2. 输入访问密码
3. 点击保存

启用后，用户需要输入密码才能访问界面。认证状态由后端通过 HttpOnly Cookie 维护；勾选「记住密码」时 Cookie 保存 30 天，否则仅在当前会话有效。可通过 `POST /api/auth/logout` 退出登录。

### 通知渠道

在设置页面可配置以下通知，每个渠道都有独立的启用开关（新安装默认关闭，开启后才会发送或测试通知；从旧版本升级且已配置的渠道会自动保持启用）：

- **Webhook**：检测到新版本时向指定 URL 发送 HTTP 请求
- **ntfy**：通过 ntfy.sh 发送推送通知
- **VoceChat**：向 VoceChat 频道或用户发送通知
- **Server酱 Max**：使用 `scx-<uid>-...` 格式的 SendKey，自动解析专属域名并通过 Bearer 鉴权推送到 [Server酱 Max](https://doc.max.ft07.com/api/)

Webhook、ntfy、VoceChat 支持：
- 自定义 HTTP 方法（GET/POST）
- 自定义请求头
- 自定义消息体模板

Server酱 Max 支持自定义标题/消息模板和可选标签（多个标签用 `|` 分隔，最多 10 个）。

#### 模板变量

| 变量 | 说明 |
|------|------|
| `{owner}` | 仓库 owner |
| `{repo}` | 仓库名称 |
| `{repo_full}` | 完整名称（owner/repo） |
| `{latest_ver}` | 最新版本 |
| `{local_ver}` | 本地版本：优先取手动标记的版本，未标记时取上次检查到的版本，均无时显示 `N/A` |
| `{release_url}` | Release 链接 |
| `{timestamp}` | ISO 时间戳 |

### Cron 调度

- **全局 cron**：适用于所有使用全局调度的仓库（默认：`0 2 * * *`，每天凌晨 2 点）
- **仓库级 cron**：为单个仓库自定义调度（默认：`0 */6 * * *`，每 6 小时）

## Cron 表达式示例

| 表达式 | 说明 |
|--------|------|
| `0 */6 * * *` | 每 6 小时 |
| `0 */12 * * *` | 每 12 小时 |
| `0 0 * * *` | 每天午夜 |
| `0 2 * * *` | 每天 2:00（全局默认） |
| `0 9 * * 1` | 每周一 9:00 |
| `*/30 * * * *` | 每 30 分钟 |

使用 [crontab.guru](https://crontab.guru) 生成自定义表达式。

## API 接口

### 仓库管理

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /api/repos | 获取所有仓库 |
| GET | /api/repos/:id | 获取单个仓库 |
| POST | /api/repos | 添加仓库 |
| PUT | /api/repos/:id | 更新仓库配置 |
| DELETE | /api/repos/:id | 删除仓库 |
| POST | /api/repos/:id/mark-updated | 标记已更新 |
| POST | /api/repos/:id/check | 手动触发检查 |

### 设置

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /api/settings | 获取设置 |
| GET | /api/settings/defaults | 获取默认通知模板 |
| PUT | /api/settings | 更新设置 |
| POST | /api/settings/test-notification | 发送测试通知 |

### 身份验证

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /api/auth/check | 检查是否需要身份验证 |
| POST | /api/auth/verify | 验证密码 |
| POST | /api/auth/logout | 退出登录（清除认证 Cookie） |

### 关于

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /api/about | 获取 README 内容（支持 `?lang=zh` 获取中文版） |

### 状态

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /api/status | 服务状态 |
| GET | /api/latest-version | 获取项目最新 Release 版本 |

## CI/CD

推送 tag 时（如 `v1.0.0`），GitHub Actions 会自动构建并发布到 `ghcr.io`。

```bash
git tag v1.0.0
git push origin v1.0.0
```

## 核心逻辑

```
添加仓库 → 获取 latest release → 同时记录 local_version 与 latest_version
    ↓
定时轮询（全局 cron / 自定义 cron）→ 获取 latest release
    ↓
发现新版本（与 local_version、上次 latest_version 均不同）→ has_update = true + 发送一次通知
    ↓
同一版本后续检查不再重复通知；latest_version 更新为新版本
    ↓
用户点击「已更新」→ local_version = latest_version → has_update = false
```

通知中的 `{local_ver}` 优先取手动标记的 `local_version`，未标记时回退到上次检查到的 `latest_version`。

## 许可证

MIT
