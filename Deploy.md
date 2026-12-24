# 部署 Cube AI

构建环境需要代理时，分别检查 Docker 守护进程和运行构建命令的客户端。若 `docker pull` 正常但 BuildKit 获取匿名令牌超时，请核对实际执行 `docker build` 或 `docker compose build` 的终端是否配置了 `HTTPS_PROXY`。通过 SSH 构建时也要检查远端环境。

## 1. 选择安装方式

这里使用当前 fork 的 Dockerfile、单机 SQLite 和独立域名，适合新站点。根目录的 `docker-compose.yml` 默认引用上游镜像，不能直接拿它验证 Cube 集成。构建机需要 Docker BuildKit、Compose v2 和访问基础镜像、Go 模块及 Bun 包源的网络。已有站点应保留现有数据库、加密密钥与会话密钥，先备份。独立站点可按下方相同的构建命令构建镜像，只挂载数据和 [配置](docs/cube-config.md)，省略 Cube 凭据及 OIDC。

在门户 **应用管理** 登记独立内网 HTTPS 地址，需要外网时同时填写公网地址。保存后打开 **接入配置**，将整份 JSON 通过受保护渠道保存到 `/root/lab/ai/access.json`，权限 0600。目录用 `install -d -m700 /root/lab/ai` 创建。以下命令在已完成 [Portal 安装](https://github.com/adm-cube-infra/Portal/blob/main/Deploy.md) 的 M 上运行。每个实例使用独立目录、域名、端口、凭据和数据卷。不要把密钥写进仓库。

```bash
APP=ai PORT=9444

set -euo pipefail
cd /root/lab
source ./site
umask 077
# APP 为本次实例目录名，PORT 为本机接收端独占的回环端口
mkdir -p "$APP"
export APP PORT
python3 - <<'PY'
from pathlib import Path
import json,os,re
p=Path(os.environ["APP"])
d=json.loads((p/"access.json").read_text())
r=d["receiver"]
kind,=r["clients"]
assert r["site"]==d["client_id"] and re.fullmatch(kind+"[a-f0-9]{20}",r["site"])
assert re.fullmatch("[a-z0-9.-]+",d["CUBE_INTERNAL_HOST"])
r["port"]=int(os.environ["PORT"])
assert re.fullmatch("[a-f0-9]{64}",d["binding_token"])
(p/"binding").write_text(d["client_id"]+" "+d["binding_token"])
for name,value in {"receiver.json":json.dumps(r),"oidc":d["client_secret"],"slo":r["clients"][kind],"site":r["site"],"host":d["CUBE_INTERNAL_HOST"]}.items():
    (p/name).write_text(value)
PY
export SITE=$(cat "$APP/site") HOST=$(cat "$APP/host")
bash edge/install-receiver "$APP/receiver.json" tls.crt tls.key
systemctl is-active "cube-edge-$SITE"
sed "s/9444/$PORT/g" edge/module.nginx >"/etc/nginx/$APP-module.inc"
cat >>"/etc/nginx/$APP-module.inc" <<NGINX
location = /internal/cube-bindings {
    allow $M; deny all;
    client_max_body_size 64k;
    proxy_pass http://127.0.0.1:19444;
    proxy_set_header Authorization \$http_authorization;
    proxy_cache off;
    access_log off;
}
NGINX
docker build -t cube-bindings:local edge/binding-site
```

## 2. 构建并启动

两种构建方式任选其一。都要在 M 的 `/root/lab/src/AI` 留下对应的干净 Git 检出，后面的配置从中读取模板。构建前记录提交号，发布后从镜像标签反查。

```bash
cd /root/lab
git clone --depth 1 https://github.com/adm-cube-infra/AI.git src/AI
revision=$(git -C src/AI rev-parse HEAD)
tag=$(git -C src/AI rev-parse --short HEAD)
```

### 方式一，在 M 构建完整镜像

```bash
docker build --platform linux/amd64 --label "org.opencontainers.image.revision=$revision" -t "cube-ai:$tag" src/AI
```

### 方式二，用独立构建机为 amd64 交叉编译

适合 M 上缺少编译资源、构建机已有包下载缓存的情况。构建机安装 Git、Bash、Bun 1.4.4 和 Go 1.26.12，下面的命令在构建机执行。`M_SSH` 填能通过 SSH 操作 M 上 Docker 和部署目录的维护账号，先配好主机密钥校验。这里使用纯 Go 程序和 Debian 13 运行环境。依赖包缓存可以复用，前端、后端和镜像按当前提交重新构建。

```bash
set -euo pipefail
M_SSH=root@management.example.org
work=$(mktemp -d)
cd "$work"
git clone --depth 1 https://github.com/adm-cube-infra/AI.git repo
revision=$(git -C repo rev-parse HEAD)
test "$revision" = "$(ssh "$M_SSH" 'git -C /root/lab/src/AI rev-parse HEAD')"
mkdir src
git -C repo archive HEAD | tar xf - -C src
cd src
(cd web && bun install --frozen-lockfile && DISABLE_ESLINT_PLUGIN=true VITE_REACT_APP_VERSION="$(cat ../VERSION)" bun run build)
test -s web/dist/index.html
export GO111MODULE=on CGO_ENABLED=0 GOWORK=off GOOS=linux GOARCH=amd64 GOEXPERIMENT=greenteagc
go mod download
go mod verify
go build -buildvcs=false -p 5 -pgo="$(go list -m -f '{{.Dir}}' github.com/MoeForge/moejs)/default.pgo" \
  -ldflags "-s -w -X 'github.com/QuantumNous/new-api/common.Version=$(cat VERSION)'" -o new-api
sha256sum new-api >new-api.sha256
cat >Dockerfile.runtime <<'DOCKER'
FROM debian:13-slim
COPY new-api /new-api
COPY LICENSE NOTICE THIRD-PARTY-LICENSES.md /licenses/
WORKDIR /data
ENTRYPOINT ["/new-api"]
DOCKER
tar cf - new-api new-api.sha256 Dockerfile.runtime LICENSE NOTICE THIRD-PARTY-LICENSES.md |
 ssh "$M_SSH" 'set -e; d=$(mktemp -d); cd "$d"; tar xf -; sha256sum -c new-api.sha256
 rev=$(git -C /root/lab/src/AI rev-parse HEAD)
 tag=$(git -C /root/lab/src/AI rev-parse --short HEAD)
 docker build --pull --no-cache --label "org.opencontainers.image.revision=$rev" -f Dockerfile.runtime -t "cube-ai:$tag" .'
```

### 回到 M 启动实例

在第一节的原终端继续。若重新连接，先进入 `/root/lab`，执行 `source ./site`、`APP=ai`、`export SITE=$(cat "$APP/site")`，重新读出 revision 和 tag。

```bash
cd /root/lab
umask 077
test "$(docker image inspect "cube-ai:$tag" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')" = "$revision"
cd "$APP"
mkdir -p data
for k in session crypto;do test -s "$k" || openssl rand -hex 32 >"$k";done
python3 - <<'PY'
from pathlib import Path
import yaml,json,os
d=json.loads(Path("access.json").read_text())
cfg=yaml.safe_load(Path("../src/AI/config.example.yaml").read_text())
env=cfg["environment"]
env.update(CUBE_INTERNAL_DOMAIN=os.environ["IN"],CUBE_EXTERNAL_DOMAIN=os.environ["OUT"],
           CUBE_HOST_SUFFIX=os.environ["SUFFIX"],CUBE_INTERNAL_HOST=d["CUBE_INTERNAL_HOST"],
           CUBE_EXTERNAL_HOST=d.get("CUBE_EXTERNAL_HOST",""),SQLITE_PATH="/data/one-api.db",
           SSL_CERT_FILE="/cube.crt",CUBE_STATUS_SOCKET="/cube/status.sock",CUBE_SLO_SOCKET="/cube/slo.sock")
cfg["defaults"]["oidc"]=dict(client_id=d["client_id"],display_name="Cube ID",
    client_secret_file="/run/secrets/oidc",base_url="https://"+os.environ["ID"]+"/application/o")
cfg["secret_files"]=dict(CUBE_SLO_TOKEN="/run/secrets/slo",SESSION_SECRET="/run/secrets/session",
                         CRYPTO_SECRET="/run/secrets/crypto")
Path("config.yaml").write_text(yaml.safe_dump(cfg,allow_unicode=True))
PY
printf 'TAG=%s\nSITE=%s\nID=%s\nM=%s\n' "$(git -C ../src/AI rev-parse --short HEAD)" "$SITE" "$ID" "$M" >.env
cat >compose.yaml <<'YAML'
services:
  bindings:
    image: cube-bindings:local
    restart: unless-stopped
    ports: ["127.0.0.1:19444:8080"]
    read_only: true
    volumes:
      - ./binding:/run/binding:ro
      - ./data:/data
  ai:
    image: cube-ai:${TAG}
    restart: unless-stopped
    ports: ["127.0.0.1:3000:3000"]
    extra_hosts: ["${ID}:${M}"]
    environment:
      CUBE_CONFIG: /etc/cube-ai.yaml
    volumes:
      - ./data:/data
      - ./config.yaml:/etc/cube-ai.yaml:ro
      - /etc/ssl/certs/ca-certificates.crt:/cube.crt:ro
      - /var/lib/cube-edge-${SITE}/local:/cube:ro
      - ./oidc:/run/secrets/oidc:ro
      - ./slo:/run/secrets/slo:ro
      - ./session:/run/secrets/session:ro
      - ./crypto:/run/secrets/crypto:ro
YAML
docker compose config --quiet
# 首次启动先等主服务完成数据库迁移，关联服务随后读取表结构。
docker compose up -d --pull never ai
curl -fsS --retry 30 --retry-all-errors --retry-delay 2 --max-time 5 \
  http://127.0.0.1:3000/api/status -o /dev/null || exit 1
docker compose up -d --pull never bindings
bash ../app-proxy "$APP" 3000
```

## 3. 初始化和验收

先把入口限制在管理员可访问的网络。打开 `https://应用内网域名/setup`，设置独立恢复管理员和强密码，完成向导。确认站点地址、Cube ID 设置和关闭公开注册。已有数据库内的设置优先于 YAML 初始值。回门户启用实例，授权普通用户，等待策略生效。访问 `/sign-in?via=cube` 应进入仪表盘，验证无权限用户被拒绝。

在后台添加实际模型渠道、可用模型、额度和用户 API Key，使用该 Key 调用 `/v1/models` 并发起一次低成本模型请求。示例按用户对模型调用限流，管理页面不计入。不要把测试密钥留在终端历史。登录异常先检查 `docker compose logs --tail=80 ai`、`systemctl status cube-edge-$SITE`、OIDC 回调地址和证书。更新时在源目录构建新标签，修改 `.env` 中的 TAG，使用 `docker compose up -d --pull never` 重新创建。回滚前确认数据库迁移兼容。


## 存量身份关联

使用同版 Portal 的 `edge/binding-site`，在业务站点构建一个独立关联服务。只将本站 `binding` 挂入容器，权限 0600。每个站点分配不同回环端口，并同时调整 Compose 与内网 nginx。异机时 `allow` 填写管理端实际源地址。外网虚拟主机不得包含 `-module.inc`。在应用就绪后启用，门户先核对接收端与关联端的实例和凭据。升级时重新导出接入配置，先备份数据再重建容器。本示例限定 SQLite 单机、无 Redis 身份缓存。先让 AI 完成建表，关联容器在库未就绪时会重试。有关联的第三方身份、Passkey 或本地管理员请先人工核对，不参与自动迁移。

使用隔离账号验证关联、冻结和恢复。核对原数据仍在、旧密码和旧令牌失效。收到超时提示时先查门户审计。若恢复密码回包丢失，按独立账号重置流程重新设置，审计不会保存明文。

## 上线后的地址与密钥变更

接收端使用与 Portal 同版的完整 `edge/` 目录。安装器会在 `/etc/cube-edge/<实例 ID>/app-path` 保存接入目录的绝对路径，并安装 `site_keys.py`。保留接入目录的 `access.json`、`site`、`receiver.json` 和凭据文件，目录仅限 root 写入。每个实例单独建目录和 Compose 项目。已有实例升级时，用原监听端口执行本文的 install-receiver 步骤，异机还需重新安装 [Portal 的受限 SSH 接收程序](https://github.com/adm-cube-infra/Portal/blob/main/Deploy.md)。

1. 先让应用进入维护并等待策略生效。轮换会重建业务 Web 容器，提前通知使用者。
2. 在应用管理中点击“轮换接入密钥”。管理端根据实例 ID 分发 OIDC、推送、统一退出和身份关联密钥，台账另有摘要密钥。若显示同步中，检查 `cube-policy`、`cube-cert@*` 和接收端日志。请勿用旧接入配置覆盖更新后的文件。
3. 换网址时，先更新 DNS、证书、业务站点的 URL 配置和反代，再点“变更地址”。接收端默认使用新内网入口的 `/cube-module/snapshot`。重新核对接入配置，更新站点保存的回调和主机名。仅改变同一域名的解析时无需轮换。
4. 启用并等待生效，用新浏览器会话从门户访问服务，检查已有业务数据及统一退出。

AI 和 bindings 使用同一个 Compose 项目。保留原有加密密钥、会话密钥与数据库。模型调用 Key 不随接入密钥轮换。
