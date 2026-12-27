# Goose Canvas

[简体中文](README.md) | [English](README.en.md)

Goose Canvas is an open-source, local-first multimedia creation canvas. It lets you organize text, image, audio, and video nodes on an infinite canvas, connect assets and prompts into workflows, and generate text, images, and videos with Volcengine, Alibaba Cloud or PoYo models.

## Features

- Create and manage multiple creative projects.
- Add, move, resize, rename, copy, and delete nodes on an infinite canvas.
- Organize prompts and assets with text, image, audio, and video nodes; text-node content renders Markdown automatically.
- Generate, rewrite, or expand text with Doubao Seed 2.1 Pro, generate images from text or images, and generate videos from text or images.
- Upload local images, audio, and videos. Uploading audio creates an audio node that can be played, copied, and downloaded; configure PoYo to create music in a new blank audio node.
- Autosave node content, positions, and parameters, with browser draft recovery and retry after a failed save.
- Run multiple generation tasks concurrently in the backend, with each task isolated from the others.
- Stream queued, submitting, generating, archiving, completed, and failed states through SSE.
- Browse the task queue and paginated generation history, preview results, and download files.
- Configure model connections, task concurrency, and polling timeouts in the Web interface.
- Test the Ark connection and sync Seedance trusted asset groups and assets for the current credentials and project. Adding an active asset downloads a local preview and archive while retaining its `asset://` reference for video generation.
- Manage the model registry and add, edit, enable, disable, or delete custom models.
- Switch between Chinese and English interfaces and between dark and light themes.

Goose Canvas does not provide task cancellation. After a task has been submitted to a model provider, cancelling it locally cannot guarantee that the provider task will stop.

## Technology

- Go and Gin
- React, Vite, and XYFlow
- SQLite
- Server-Sent Events (SSE)
- Volcengine and Alibaba Cloud DashScope APIs

SQLite stores projects, nodes, edges, asset metadata, model definitions, and generation tasks. Uploaded assets and generated results are stored in local directories.

## Requirements

- Go 1.23+
- Node.js 18+
- A Volcengine Ark, Alibaba Cloud DashScope or PoYo API key

## Quick start

Development mode runs the Go API and Web development server separately.

Terminal one:

```bash
make dev-api
```

Terminal two:

```bash
cd web
npm install
npm run dev
```

Open `http://localhost:5173`. Vite proxies `/api` requests to `http://localhost:8080`.

In **Settings → Model access**, enter any one Ark, DashScope or PoYo key and click **Save API keys**. Encrypted keys reload from SQLite when restarting with the same data directory. New nodes prefer configured providers. Existing model selections are preserved.

To use the Seedance trusted asset library, also enter a Volcengine IAM Access Key, Secret Key, and Ark project name. The inference API Key and IAM AK/SK serve different purposes. The settings page tests both connections separately, and asset counts are synchronized directly from Ark.

## Build and run

```bash
make build
./bin/goose-canvas
```

Open `http://localhost:8080`. The Go service serves both the API and the built Web application.

## Usage

1. Create a project on the home page.
2. Open the canvas and add text, image, or video nodes, or upload image, audio, and video assets directly. Uploading audio automatically creates an audio node.
3. Text-node content and generation prompts are stored separately: edit content in the node and enter the prompt in the inspector. You can also connect upstream text nodes as additional context. Asset and text nodes can feed image and video nodes.
4. Select a generation-capable node and configure its model, prompt or text instruction, aspect ratio, resolution, duration, and other parameters. Uploaded audio nodes provide file playback, copying, history, and downloads only.
5. Select **Start generation**. The task enters the backend queue and its status updates through SSE.
6. When generation completes, view text results in the node or generation history, and preview or download image and video results. Uploaded audio can be played or downloaded directly from its node.

The canvas supports these common controls:

- Right-click empty space to add a node or upload an asset.
- Right-drag to pan the canvas.
- Left-drag to select nodes.
- Hold Space and left-drag to pan.
- Drag from a node's right handle to empty space to create a downstream node.
- Right-click a node to rename, copy, view history, edit parameters, or delete it.

Copying a node keeps its content and current asset, but does not copy edges or submit a generation task automatically.

## Model management

Goose Canvas includes these model definitions:

| Type | Display name | Model key | Protocol | Defaults |
| --- | --- | --- | --- | --- |
| Text | Doubao Seed 2.1 Pro | `doubao-seed-2-1-pro-260628` | `ark-chat-v3` | `temperature=0.7`, 4096 tokens, thinking disabled |
| Image | Seedream 5.0 Lite | `doubao-seedream-5-0-lite-260128` | `ark-image-v3` | `1:1`, `2K` |
| Video | Seedance 2.0 | `doubao-seedance-2-0-260128` | `ark-video-v3` | `16:9`, `720p`, 5 seconds |
| Image | Seedream 5.5 | `doubao-seedream-5-5-261028` | `ark-image-v3` | 1:1 · 2K |
| Video | Seedance 2.6 | `doubao-seedance-2-6-261215` | `ark-video-v3` | adaptive · 720p · 5s |
| Image | Qwen-Image-3.0 | `qwen-image-3.0` | `dashscope-image` | auto |
| Video | HappyWan | `happywan` | `dashscope-video` | adaptive · 720P · 5s |

Volcengine remains the default. Configure a separate Beijing DashScope key for Alibaba Cloud. Leave the workspace ID blank to use the default DashScope host. Switching models resets generation parameters.

Qwen accepts up to three reference images. HappyWan supports text, image and audio references, and first/last frames. Local videos are not uploaded to public storage for video references. Ark `asset://` references are never sent to DashScope.

### PoYo

Save a separate API key in Settings → Model access. Select a `poyo:` model for text, images or videos, or create a blank audio node for Suno V5. See the [model catalog](internal/provider/poyo_models.go) for options. The first usable result is archived locally.

Reference uploads are off by default. Enabling them lets PoYo generation upload connected local media to [temporary storage with publicly accessible URLs](https://docs.poyo.ai/api-manual/file-series/upload-base64). Do not connect sensitive files. Ark trusted assets are excluded. Prompts are sent with generation requests. Availability and billing depend on your account.

## Settings

Use the `/settings` page to configure:

- Application name
- Ark API Key
- Ark service URL
- Seedance trusted asset library IAM Access Key, Secret Key, project name, and control-plane URL
- Maximum concurrent requests (1–32)
- Task polling timeout (1–1440 minutes)

Settings are stored in SQLite, with credentials encrypted using AES-256-GCM. The encryption key is stored at `DATA_DIR/.settings.key`, and the API never returns the original credential value to the page. Leaving the password field blank preserves the saved credential.

Environment variables can provide non-sensitive initial configuration. Configure model and asset-library credentials in the Web settings:

| Variable | Default | Description |
| --- | --- | --- |
| `APP_NAME` | `Goose Canvas` | Application name |
| `APP_LOGO_URL` | Empty | Custom logo URL; uses the built-in theme logo when empty |
| `APP_REPOSITORY_URL` | Project GitHub URL | Repository link displayed on the home page |
| `APP_ADDR` | `127.0.0.1:8080` | Go service listen address |
| `DATA_DIR` | `./data` | Directory for SQLite, the settings key, and local assets |
| `VOLCENGINE_BASE_URL` | Ark Beijing endpoint | Ark API base URL |
| `VOLCENGINE_ASSETS_PROJECT_NAME` | `default` | Ark project that owns the trusted library |
| `VOLCENGINE_ASSETS_BASE_URL` | Ark Beijing control-plane endpoint | Trusted asset library API root URL |
| `WORKER_POLL_INTERVAL` | `3s` | Status polling interval for asynchronous video tasks |
| `WORKER_TASK_TIMEOUT` | `30m` | Polling timeout for asynchronous tasks |

After Web settings have been saved, database configuration takes precedence, so sensitive values such as model keys do not need to be stored in `.env`. `APP_ADDR` and `DATA_DIR` always come from the startup environment. Restart the service after changing environment variables.

## Files and task processing

The Go service validates uploaded file types and stores them under `DATA_DIR/assets`. Before calling a model, the backend reads input assets and creates `data:*;base64,...` values. Generation task records do not store Base64 file bodies.

Text results are written back to the node and retained in generation history. When an image API returns Base64 content, the service decodes and saves it locally. When an image or video API returns a temporary file URL, the service downloads and archives it immediately, so generated results do not depend on provider URLs remaining available. Uploaded audio files are also stored in the local asset directory.

The task queue runs up to four requests concurrently by default. Video tasks do not occupy an execution slot while waiting for their next status poll. After a service restart, tasks that can still be queried or archived resume from SQLite.

A timed-out task can continue querying the original provider task, and a failed archive can retry archiving. Neither action submits a new generation request. Submitting again after an ordinary failure creates a new task and may incur another charge.

## Architecture

```text
React Canvas ── HTTP (save / submit / history / download) ── Go API ── SQLite
      ▲                                                       │
      └──────── SSE (status / result snapshots) ───────────────┤
                                                              ├─ Concurrent tasks ── Volcengine / Alibaba Cloud (Base64 input)
                                                              └─ Local archive ── DATA_DIR/assets
```

## Security and limitations

- Goose Canvas is designed for local, single-user use and does not include login, team permissions, or quotas.
- The default listener is `127.0.0.1:8080`. Configure HTTPS, authentication, and access control before listening on an external interface.
- Each uploaded file is limited to 50 MB, and input assets for one generation are limited to 50 MB in total.
- Each generated result is limited to 2 GB.
- Never commit or publicly share the database, settings key, environment files, or asset directory.
- The SQLite task queue is intended for a single-machine deployment. Multiple instances require additional database claiming and a distributed queue.

See [SECURITY.md](SECURITY.md) for more security guidance.

## Development verification

```bash
make test
go test -race ./...
go vet ./...
```

With [Gitleaks](https://github.com/gitleaks/gitleaks) installed, scan the repository for exposed credentials:

```bash
make secrets
```

GitHub Actions runs Go tests, Web tests, the Web production build, and a complete Git history secret scan.

## License

[MIT](LICENSE)
