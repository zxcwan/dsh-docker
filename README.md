# dsh-docker

[简体中文](README.md) | [English](README.en.md)

把 [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness)（dsh）的 Web 界面
打包成**带登录认证的 Docker 镜像**：dsh 本体直接用官方 npm 包 `@deepseek-ai/dsh`，
本仓库负责「dsh + 认证网关」的组装，并对网关做了若干稳定性与可用性修复。

- 镜像：`ghcr.io/zxcwan/dsh-docker:latest`（`linux/amd64` + `linux/arm64`）
- 认证网关源码：本仓库 `gateway/`，Fork 自 [dsh-gateway](https://github.com/myflv/dsh-gateway)
- 本 fork 相对上游的改动：[见下](#本-fork-相对上游的改动)

> 一句话：**一个 `docker compose up -d`，把只能跑在 loopback 的 dsh Web 变成能安全远程访问的服务。**

## 快速跳转

| 去处 | 链接 |
|---|---|
| 镜像包（所有标签、架构、digest） | [GHCR · dsh-docker](https://github.com/zxcwan/dsh-docker/pkgs/container/dsh-docker) |
| **改动记录 / 更新日志** | [Releases](https://github.com/zxcwan/dsh-docker/releases) —— 每个 dsh 版本一条，里面按次列出每次构建带进去的 commit |
| CI 构建日志 | [Actions](https://github.com/zxcwan/dsh-docker/actions) |
| 网关源码 | [`gateway/`](gateway/)（[相对上游的改动](#本-fork-相对上游的改动)） |

**当前可用版本标签**

| 版本标签 | 拉取 | 说明 |
|---|---|---|
| `0.2.2-rc.5` | `docker pull ghcr.io/zxcwan/dsh-docker:0.2.2-rc.5` | 最新稳定线，`:latest` 指向它 · [Release](https://github.com/zxcwan/dsh-docker/releases/tag/0.2.2-rc.5) |
| `0.2.3-alpha.3` | `docker pull ghcr.io/zxcwan/dsh-docker:0.2.3-alpha.3` | 预发布（不参与 `:latest`） · [Release](https://github.com/zxcwan/dsh-docker/releases/tag/0.2.3-alpha.3) |
| `0.2.3-alpha.2` | `docker pull ghcr.io/zxcwan/dsh-docker:0.2.3-alpha.2` | 更早的预发布，仅镜像、无 Release 条目 |

> 每个版本另有 `-amd64` / `-arm64` 两个单架构标签（多架构索引的下层），一般不用手动拉。

## 快速开始

```yaml
# docker-compose.yml
services:
  server:
    image: ghcr.io/zxcwan/dsh-docker:latest
    restart: unless-stopped
    environment:
      AUTH_USER: admin                 # 登录用户名（必填）
      AUTH_PASSWORD: change-me-please  # 登录密码（必填，不填启动直接报错）
      # TZ: Asia/Shanghai              # 可选，默认容器时区
    ports:
      - 8080:8080    # HTTP：登录入口 + dsh Web
      - 8443:8443    # HTTPS：镜像内自签证书，仅供本机/内网调试
    volumes:
      - ./workspace:/root              # 工作区、~/.dsh 配置、~/.ssh 都在这
```

```sh
docker compose up -d
```

打开 `http://<宿主机IP>:8080/plugins/dsh-gateway-auth/login`，用 `AUTH_USER` / `AUTH_PASSWORD`
登录。登录成功后网关会自动带上 dsh 的启动令牌，直接进入 Web UI，不再需要手动粘贴带 token 的地址。

## 配置项

| 环境变量 | 必填 | 说明 |
|---|---|---|
| `AUTH_USER` | ✅ | 登录用户名 |
| `AUTH_PASSWORD` | ✅ | 登录密码（进程内 bcrypt 哈希，不落盘） |
| `TZ` | — | 容器时区，例如 `Asia/Shanghai` |
| `AUTH_TRUSTED_PROXIES` | — | 反代信任列表，见[反代与 HTTPS](#反代与-https) |

| 项目 | 值 |
|---|---|
| 端口 | `8080`（HTTP，登录与 dsh Web）、`8443`（自签 HTTPS） |
| 挂载点 | `/root` —— 工作区、`~/.dsh`（dsh 配置）、`~/.ssh` |
| 启动方式 | 网关作 PID 1，同时监管 dsh 子进程并转发信号 |

## 镜像标签

| 标签 | 含义 |
|---|---|
| `latest` | 始终指向**最新非 alpha** 的 dsh 版本（即 compose 里用的那个） |
| `<dsh版本>`，如 `0.2.2-rc.5` | 该 dsh 版本对应的镜像 |
| `<dsh版本>-amd64` / `-arm64` | 各平台 manifest（多架构索引的下层） |

alpha 版本**只打版本号**，不会动 `latest`。同一个 dsh 版本内的重建会覆盖同名标签，
旧 digest 仍可按 digest 拉取（见「升级与回滚」）。

## 升级与回滚

```sh
docker compose pull && docker compose up -d
```

查看当前跑的到底是哪个构建：

```sh
docker compose ps                                # 镜像标签
docker inspect -f '{{.Config.Image}}' <容器名>    # 完整引用（含 digest）
```

### 回滚

镜像按 **dsh 版本**打标签，回滚就是换回上一个版本的标签：

```yaml
services:
  server:
    # 平时：image: ghcr.io/zxcwan/dsh-docker:latest
    image: ghcr.io/zxcwan/dsh-docker:0.2.2-rc.5     # 出问题就退到上一个版本标签
```

```sh
docker compose pull && docker compose up -d
```

- 可用标签见上面[版本一览](#快速跳转)，也可以用 `docker pull ghcr.io/zxcwan/dsh-docker:<版本>`
- 钉住版本标签后 `pull` 不会被带到 `:latest`，确认稳定了再换回来
- 只有「同一个 dsh 版本内的更早构建」没有单独标签（同名标签会被覆盖），那种情况才需要按
  digest 取——每个 Release 的「构建历史」里都记着
- **digest 回滚只在 30 天内有效**：每月自动清理会删掉不再被任何标签引用的旧 digest；
  需要长期保留的版本请按版本标签（如 `0.2.2-rc.5`）回滚

## 查看配置文件：`/config`

dsh 设置里的「打开配置文件」是在**服务器本机**调系统编辑器（Linux 走 `xdg-open`），
容器里没有桌面也没有编辑器，远程访问时必然失败。网关补了一个只读页面：

- 路径 `/config`，与会话同一套认证
- 白名单只放两个文件：`profiles/web/cordis.patch.yml`（手写层）与 `cordis.yml`（生成物）
- **密钥自动打码**：`sk-…` 只留前 4 位，`apiKey` / `token` / `secret` / `password` 一类键值同样打码
- 只读，改配置仍走设置界面或直接编辑文件
- 镜像构建时会把设置里那个按钮改为直接打开这一页（见[构建期补丁](#本-fork-相对上游的改动)）

## 登录 DeepSeek 账号，还是用 API Key？

**推荐直接用 API Key**：在设置里加一个 provider（`https://api.deepseek.com` 或任意中转），
`apiKeyEnv` 填环境变量名，或直接在界面里填 key；`DEEPSEEK_API_KEY` 也认。
**模型调用不依赖账号登录**，登录只影响「余额 / 订阅 / 通知」这类官方账号信息。

确实要登录账号时，注意平台限制：DeepSeek 开放平台的 `auth_init` **只接受 loopback 回跳地址**
（把网关侧 dsh 的校验放宽后，平台仍返回 `{"code":50005,"msg":"PAYLOAD_SCHEMA_MISMATCH"}`）。
所以远程访问时只有两条路：

- **SSH 隧道**：`ssh -L 18010:127.0.0.1:8080 用户@NAS`，然后浏览器开 `http://127.0.0.1:18010`
  点登录；登录完成后隧道可以关掉，凭证已经存在服务端。
- **用容器内的浏览器**（如 dsh 的侧栏 Playwright 面板）打开 `http://127.0.0.1:3080/?token=…`
  完成登录；之后你在自己电脑上访问，同样是已登录状态。

> 桥接网络、host 网络都改变不了这件事：回调必须落在**浏览器那台机器**的 `127.0.0.1`。

## 反代与 HTTPS

- **8443** 用的是镜像内自签证书（SAN 只有 `localhost` / `127.0.0.1`），适合本机或内网调试；
  公网请在前面放 nginx / Caddy / Lucky 等反代到 `8080` 并配正式证书——cookie 的 `Secure`
  标志会按请求协议自动适配。
- **登录失败限速**按客户端 IP 计数。默认只在直连方属于内网/本机
  （`127.0.0.0/8`、`::1/128`、`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`fc00::/7`）
  时才采信 `X-Forwarded-For`，且取**最右侧不可信的一跳**：攻击者自己填 IP 绕不过锁定，
  也没法把别人锁死。
  - 反代在同机/内网：默认即可，不用配。
  - 反代在别处或要收紧/放宽：用 `AUTH_TRUSTED_PROXIES` 覆盖（逗号分隔 CIDR / IP），
    设成 `off` 表示谁都不信，只按 TCP 层 `RemoteAddr` 计数。

> **镜像包可见性**：本仓库的包**已经是 public**——`docker pull` 不需要登录、
> 也不需要任何 token。访问异常先查镜像名拼写与网络（见「常见问题」）。

## 工作原理

```
浏览器 ──► dsh-gateway（Go，本仓库 gateway/）──► dsh web（npm @deepseek-ai/dsh）
             │  登录 / 会话 cookie / CSRF / 限速
             │  反代 + 启动令牌透传 + __DSH_BOOT__ 注入
             └─ /root 挂卷：工作区、~/.dsh 配置、~/.ssh
```

- **登录认证**：bcrypt 校验、HttpOnly + SameSite=Strict 会话 cookie、CSRF token、失败锁定
- **启动令牌**：dsh 不再信任 loopback Host，没有进程令牌的首页会 401；网关从 dsh 子进程
  stdout 捕获带 token 的地址，登录跳转与首页 401 时自动补上
- **启动清单注入**：把信任插件条目注入 `__DSH_BOOT__`，让 dsh 前端认识网关
- **终端**：镜像内置 nvm（`/opt/nvm`），登录 shell 自动注入；`nvm install <ver> && nvm use <ver>`
  可临时切换 Node（重建容器后需重装）

## 本 fork 相对上游的改动

上游 `dsh-gateway` 在重写 `__DSH_BOOT__` 启动清单时丢掉了 `release` 字段，导致 dsh 客户端把
自己认成 `unknown`，随后收到带 `release` 的 Host graph 时误判「版本变化」并暂停热更新。
本 fork 在此基线上累积了这些改动：

| 文件 | 改动 |
|---|---|
| `gateway/trust_plugin.go`（+ 测试） | 保留 `release` 字段（`json.RawMessage` + `omitempty`，旧版图形态不漂移） |
| `gateway/auth.go` | 失败计数加互斥（并发下不再漏计）；`AUTH_TRUSTED_PROXIES` + 取最右不可信 `X-Forwarded-For`；放行 `/manifest.webmanifest` |
| `gateway/tls.go` | 自签证书补 `KeyUsageDigitalSignature` |
| `gateway/proxy.go` | `Referer` 与 `Origin` 一起改写到后端（只改 `Origin` 会让反代后的插件同源判定失败，表现为面板轮询 403） |
| `gateway/config_page.go`（+ 测试） | 新增只读 `/config` 页：白名单 + 密钥打码 |
| `scripts/patch-settings-document.mjs` + `Dockerfile` | 构建期把「打开配置文件」按钮改为打开 `/config`；目标串不匹配则**构建失败**，不静默带病 |
| `scripts/check-node-engine.py` + `Dockerfile` | CI 校验 dsh 的 `engines.node` 与镜像 Node 版本；node/npm/npx 软链到 `/usr/local/bin`，**PATH 被覆盖也能启动** |

## 构建与发布

GitHub Actions（[build.yml](.github/workflows/build.yml)）自动构建并推送 GHCR：

| 触发 | 说明 |
|---|---|
| push `main` | 立即构建（fork 仓库需先在 Actions 页面点一次 "I understand my workflows"） |
| `workflow_dispatch` | 手动触发，可指定 dsh 版本 |
| 定时 · 北京时间 00:17（UTC 16:17） | 每天检查一次 dsh 新版本，**有新版本才构建**。分钟刻意避开整点；注意 GitHub 定时任务实测会晚 7~9.5 小时才启动，实际约在北京 07:00~09:30 落地 |

- **版本探测**：`scripts/dsh-versions.py` 取「GitHub release ∩ npm 已发布」的最新版本，
  按真实 semver 排序（`0.2.2` > `0.2.2-rc.10` > `0.2.2-rc.5`），输出「最新（可含 alpha）」
  与「最新非 alpha」两条线，后者驱动 `latest`。
- **自动 Release**：**每个 dsh 版本只保留一条**（tag 就是版本号，`rc` / `alpha` 标 prerelease）。
  同版本重建不新建条目，只更新这条 Release：刷新镜像 digest，把本次构建追加到「构建历史」表，
  并把**本次构建的 commit 清单**折叠保留在「每次构建的改动」里——条目不会变多，改动一条都不丢。
  digest 没变（纯重跑）则什么都不做。alpha 版本同样发 Release。
- **构建自检**：网关阶段跑 `go test ./...`；Node 版本不满足 dsh 的 engines 要求直接失败；
  `node` 是否可执行会用最小系统 PATH 再验一次。

本地构建（不用 GitHub）：

```sh
git clone https://github.com/zxcwan/dsh-docker && cd dsh-docker
docker build -t dsh-docker:local --build-arg DSH_VERSION=0.2.2-rc.5 .
```

## 目录结构

```
gateway/            Go 认证网关（主进程 + 反代 + 注入 + /config）
  static/           登录页
  trust-plugin/     注入的信任插件（client.js）
scripts/            版本探测、Node engines 校验、构建期补丁
Dockerfile          多阶段：Node 基座 → dsh 安装 → Go 编译 → 运行时
docker-compose.yml  示例编排（admin/admin 只是示例，请自行改掉）
.github/workflows/  CI：构建、打标签、建 Release
```

## 常见问题

- **拉镜像 401 / unauthorized**：包本身是 public，不需要 token。按顺序查：
  ① 镜像名拼写（`ghcr.io/zxcwan/dsh-docker`，别写成 `docker.io/...` 或漏掉 `ghcr.io`）；
  ② 网络/代理能不能到 `ghcr.io`（`curl -I https://ghcr.io/v2/`）；
  ③ GHCR 自己的状态（[githubstatus](https://www.githubstatus.com/)）。
- **Actions 不跑 / push 不触发构建**：fork 仓库需要在 Actions 页面点一次
  "I understand my workflows, go ahead and enable them"。
- **dsh 提示有新版本，但镜像还是旧的**：定时任务每天只跑一次（北京 00:17 排期），
  而且 GitHub 的 schedule 实测会晚 7~9.5 小时；想立刻更新就手动 dispatch，或在仓库里 push 一次。
- **8443 证书警告**：自签证书只用于调试，公网请用反代 + 正式证书。
- **容器重建后 nvm 装的 Node 丢了**：nvm 版本在容器层，重装即可（或写进自己的 Dockerfile）。
- **改了 PATH 之后容器起不来 / 找不到 node**：镜像已把 `node`/`npm`/`npx` 软链到
  `/usr/local/bin`，正常不会发生；若你自定义了 `PATH` 且去掉了 `/usr/local/bin`，请加回去。
- **面板状态一直转圈 / 控制台有 403**：确认用的是最新镜像（`Referer` 改写修复）；插件侧的
  同源判定也有对应修正。

## 上游致谢与授权提醒

- [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness)——dsh 本体，通过官方 npm 包引入
- [dsh-gateway](https://github.com/myflv/dsh-gateway)——认证网关的原始实现，本 fork 的上游

> **授权提醒**：上游仓库**没有附许可证文件**。按著作权默认规则，无许可证＝保留所有权利，
> 本仓库的 `gateway/` 及其构建产物在法律上属于「未获明示授权的衍生分发」，本仓库也因此
> **不附许可证**（避免给下游虚假授权）。自用没有实际影响；若要公开再分发或商用，
> 请先联系上游作者取得授权，或把网关部分独立重写后再发布。
