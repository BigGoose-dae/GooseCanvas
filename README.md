# Goose Canvas

[简体中文](README.md) | [English](README.en.md)

Goose Canvas 是一个开源、本地优先的多媒体创作画布。你可以在无限画布中组织文本、图片、音频和视频节点，将素材与提示词连接成工作流，并通过火山引擎、阿里云百炼或 PoYo 生成文本、图片、视频和音乐。

## 核心功能

- 创建和管理多个创作项目。
- 在无限画布中添加、拖动、缩放、重命名、复制和删除节点。
- 使用文本、图片、音频和视频节点组织提示词与素材；文本节点正文支持 Markdown 自动渲染。
- 使用 Doubao Seed 2.1 Pro 生成、改写或扩展文本，并支持文生图、图生图、文生视频和图生视频。
- 上传本地图片、音频和视频。上传音频后会创建可播放、复制和下载的音频节点；配置 PoYo 后可新建空白音频节点生成 Suno 音乐。
- 自动保存节点内容、位置和参数，保存失败时保留浏览器草稿并支持重试。
- 在后端并发执行多个生成任务，任务之间相互独立。
- 通过 SSE 实时同步排队、提交、生成、归档、完成和失败状态。
- 查看任务队列、分页生成历史、结果预览及下载入口。
- 在 Web 页面配置模型连接、任务并发数和查询超时。
- 测试方舟连接并同步当前凭证与项目对应的 Seedance 可信素材组和素材；可用素材加入画布时会下载到本地用于预览和归档，并保留 `asset://` 引用参与视频生成。
- 管理模型注册表，添加、编辑、启停或删除自定义模型。
- 支持中文和英文界面、深色和浅色主题。

Goose Canvas 不提供任务取消功能。生成任务提交到模型服务后，本地取消无法保证第三方任务同步终止。

## 技术栈

- Go、Gin
- React、Vite、XYFlow
- SQLite
- Server-Sent Events（SSE）
- 火山引擎 API、阿里云百炼 DashScope API

SQLite 保存项目、节点、连线、素材元数据、模型定义和生成任务。上传素材与生成结果保存在本地文件夹中。

## 运行要求

- Go 1.23+
- Node.js 18+
- 火山引擎方舟、阿里云百炼或 PoYo API Key

## 快速开始

开发模式需要分别启动 Go API 和 Web 开发服务器。

终端一：

```bash
make dev-api
```

终端二：

```bash
cd web
npm install
npm run dev
```

打开 `http://localhost:5173`。Vite 会将 `/api` 请求代理到 `http://localhost:8080`。

首次打开「设置 → 模型访问」，填写方舟、百炼或 PoYo 中任意一个 API Key，点击「保存 API Key」。密钥加密保存到 SQLite，重启时使用相同的数据目录即可自动加载。新节点优先选择已配置渠道的模型，已指定模型的节点保留原选择。

使用 Seedance 可信素材库时，还需填写火山引擎 IAM Access Key、Secret Key 和方舟项目名。推理 API Key 与 IAM AK/SK 用途不同；设置页会分别测试两项连接，素材数量直接从火山方舟同步。

## 构建运行

```bash
make build
./bin/goose-canvas
```

打开 `http://localhost:8080`。Go 服务会同时提供 API 和已构建的 Web 页面。

## 使用方法

1. 在首页创建一个项目。
2. 进入画布，添加文本、图片或视频节点，也可以直接上传图片、音频和视频素材；上传音频会自动创建音频节点。
3. 文本节点正文与生成提示词分别保存：在节点中编辑正文，在右侧参数面板填写提示词；也可以从上游文本节点连线补充上下文。素材或文本节点可以连接到图片和视频节点。
4. 选中可生成节点，设置模型、提示词或文本指令，以及画面比例、清晰度和时长等参数。上传的音频节点仅提供文件播放、复制、历史和下载能力。
5. 点击「开始生成」。任务会进入后端队列，并通过 SSE 实时更新状态。
6. 生成完成后，可以在节点或生成历史中查看文本结果，并预览或下载图片和视频结果；上传的音频可直接在节点中播放或下载。

画布支持以下常用操作：

- 在空白处右键添加节点或上传素材。
- 右键拖动画布进行平移。
- 左键拖动进行框选。
- 按住空格并使用左键平移画布。
- 从节点右侧连接点拖到空白处，快速创建下游节点。
- 右键点击节点进行重命名、复制、查看历史、编辑参数或删除。

复制节点会保留节点内容和当前素材，但不会复制连线或自动提交生成任务。

## 模型管理

Goose Canvas 内置以下模型定义：

| 类型 | 显示名称 | 模型 Key | 协议 | 默认参数 |
| --- | --- | --- | --- | --- |
| 文本 | Doubao Seed 2.1 Pro | `doubao-seed-2-1-pro-260628` | `ark-chat-v3` | `temperature=0.7`、4096 Token、关闭思考 |
| 图片 | Seedream 5.0 Lite | `doubao-seedream-5-0-lite-260128` | `ark-image-v3` | `1:1`、`2K` |
| 视频 | Seedance 2.0 | `doubao-seedance-2-0-260128` | `ark-video-v3` | `16:9`、`720p`、5 秒 |
| 图片 | Seedream 5.5 | `doubao-seedream-5-5-261028` | `ark-image-v3` | 1:1 · 2K |
| 视频 | Seedance 2.6 | `doubao-seedance-2-6-261215` | `ark-video-v3` | adaptive · 720p · 5s |
| 图片 | Qwen-Image-3.0 | `qwen-image-3.0` | `dashscope-image` | auto |
| 视频 | HappyWan | `happywan` | `dashscope-video` | adaptive · 720P · 5s |

火山引擎为默认渠道。阿里云使用北京地域的百炼 API Key，业务空间 ID 留空时沿用 Workshop 的默认 DashScope 地址。各渠道独立配置，模型权限由对应账号决定。切换模型会重置生成参数。

千问支持最多三张参考图。HappyWan 支持文本、图片和音频参考及首尾帧。视频参考需要远程地址，应用不会自动将本地视频上传到公共存储。方舟 `asset://` 引用不会发送到百炼。

### PoYo

在「设置 → 模型访问」填写 PoYo API Key。模型列表的 `poyo:` 前缀区分同名渠道。支持 GPT、Claude、Gemini 文本，Nano Banana、GPT Image、Grok、Seedream、Muse 图片，以及 Kling、Sora、Veo、Wan、Hailuo、Grok、Runway、Seedance、MAGI 和 Muse 视频。新建空白音频节点可使用 Suno V5。每个任务归档首个可用结果。模型清单和参数见 [poyo_models.go](internal/provider/poyo_models.go)。

参考素材上传默认关闭。开启后，仅在运行 PoYo 节点时，连接的普通本地媒体才会上传至 [PoYo 临时存储](https://docs.poyo.ai/api-manual/file-series/upload-base64)，产生公开可访问的链接。请勿连接敏感文件。方舟可信素材禁止跨渠道上传。文本提示词会随请求发送。服务权限、可用模型及计费以对应账户为准。

## 设置

推荐在 `/settings` 页面完成配置。页面支持修改：

- 应用名称
- 方舟、百炼和 PoYo API Key
- 方舟服务地址
- Seedance 可信素材库 IAM Access Key、Secret Key、项目名和管理面地址
- 最大并发请求数（1–32）
- 任务查询超时（1–1440 分钟）

设置保存在 SQLite 中，凭证使用 AES-256-GCM 加密。加密密钥位于 `DATA_DIR/.settings.key`，API 不会向页面回传凭证原值。密码框留空时会保留已经保存的凭证。

也可以通过环境变量提供非敏感的首次启动配置。模型与素材库凭证请在 Web 设置页中配置：

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `APP_NAME` | `Goose Canvas` | 应用名称 |
| `APP_LOGO_URL` | 空 | 自定义 Logo URL；为空时使用内置主题 Logo |
| `APP_REPOSITORY_URL` | 项目 GitHub 地址 | 首页显示的仓库链接 |
| `APP_ADDR` | `127.0.0.1:8080` | Go 服务监听地址 |
| `DATA_DIR` | `./data` | SQLite、配置密钥和本地素材目录 |
| `VOLCENGINE_BASE_URL` | 方舟北京地址 | 方舟 API 根地址 |
| `VOLCENGINE_ASSETS_PROJECT_NAME` | `default` | 可信素材库所属方舟项目 |
| `VOLCENGINE_ASSETS_BASE_URL` | 方舟北京管理面地址 | 可信素材库 API 根地址 |
| `WORKER_POLL_INTERVAL` | `3s` | 异步视频任务状态查询间隔 |
| `WORKER_TASK_TIMEOUT` | `30m` | 异步任务查询超时 |

Web 设置保存后，以数据库配置为准；模型 Key 等敏感字段无需写入 `.env`。`APP_ADDR` 和 `DATA_DIR` 始终由启动环境决定，环境变量变更需要重启服务。

## 文件与任务处理

上传文件由 Go 服务校验类型后保存到 `DATA_DIR/assets`。调用模型时，后端读取输入素材并生成 `data:*;base64,...` 数据，生成任务表中不会保存 Base64 文件正文。

文本结果会写回节点并保存到生成历史。图片 API 返回 Base64 内容时，服务会解码并保存到本地。图片或视频 API 返回临时文件链接时，服务会立即下载并归档到本地目录，因此生成结果不依赖第三方临时链接长期有效。上传的音频文件同样保存在本地素材目录中。

任务队列默认最多并发执行 4 个请求。视频任务等待下一次状态查询时不会占用执行名额。服务重启后，可继续查询或归档的任务会从 SQLite 中恢复。

查询超时可以继续查询原任务，归档失败可以重新归档；这两个操作都不会重新提交生成请求。普通失败后重新提交会创建新的生成任务，并可能产生新的费用。

## 架构

```text
React Canvas ── HTTP（保存 / 提交 / 历史 / 下载）── Go API ── SQLite
      ▲                                            │
      └──────── SSE（状态 / 结果快照）───────────────┤
                                                   ├─ 并发任务执行 ── 火山引擎 / 阿里云（Base64 输入）
                                                   └─ 本地素材归档 ── DATA_DIR/assets
```

## 安全与使用边界

- Goose Canvas 面向本地单用户使用，没有内置登录、团队权限和配额系统。
- 默认只监听 `127.0.0.1:8080`。监听外部网卡时，请自行配置 HTTPS、认证和访问控制。
- 单个上传文件最大 50MB，一次生成的输入素材合计最大 50MB。
- 单个生成结果最大 2GB。
- 数据库、配置密钥、环境文件和素材目录都不应提交到 Git 或公开分享。
- SQLite 任务队列适合单机部署；多实例部署需要额外的数据库抢占机制和分布式队列。

更多安全说明见 [SECURITY.md](SECURITY.md)。

## 开发验证

```bash
make test
go test -race ./...
go vet ./...
```

安装 [Gitleaks](https://github.com/gitleaks/gitleaks) 后，可以运行以下命令检查仓库中的凭证泄漏：

```bash
make secrets
```

GitHub Actions 会执行 Go 测试、前端测试、前端构建和提交历史密钥扫描。

## 交流与支持

如果你在使用过程中有任何问题、建议或想法，欢迎通过以下方式联系我：

### 微信公众号

关注我的公众号「大鹅AI日记」，获取：
- Goose Canvas 最新功能更新和使用教程
- AI 创作工具和工作流分享
- 本地优先软件的开发心得

![公众号二维码](docs/images/wechat-qrcode.jpg)

### 个人微信

也可以直接加我微信交流：**dae_ai**（备注「Goose Canvas」），我会拉你进用户交流群。

群内可以：
- 第一时间获取项目更新
- 部署和使用问题快速解答
- 分享你的 AI 创作工作流
- 参与新功能讨论和内测

### 反馈与贡献

- 遇到 Bug 或有功能建议，欢迎提 [Issue](../../issues)
- 欢迎提交 [Pull Request](../../pulls) 参与开发
- 觉得项目有用，点个 Star ⭐ 就是最大的支持

## License

[MIT](LICENSE)
