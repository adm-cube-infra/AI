# 部署 Cube AI

## 使用 GHCR 预构建镜像

Linux AMD64 和 ARM64 共用一个索引。Docker 在拉取时自动选择本机架构。本文使用镜像版本 `v0.1.0-rc.11`，对应 [源码提交](https://github.com/adm-cube-infra/AI/commit/f6694d4c5e01a305ee30e8b579a30473793b4a5b)。

保留第 1 节的业务配置和 bindings。第 2 节完成源码检出后运行下方命令，跳过两种源码构建方式。在“回到 M 启动实例”处继续，保留镜像标签校验。将 Compose 中 ai 服务的 image 改成表内的完整摘要引用。使用摘要时修改 TAG 不会切换镜像。

| Compose 服务 | 固定镜像 |
|---|---|
| ai | `ghcr.io/adm-cube-infra/cube-ai@sha256:dba89f3c09b25db0dc07192c28854555ffc656a1cd5f7809f201ed6c44a500a4` |

在目标 Docker 主机执行。

```sh
set -eu
unset DOCKER_DEFAULT_PLATFORM
cd /root/lab
revision=f6694d4c5e01a305ee30e8b579a30473793b4a5b
tag=ghcr-${revision}
image=ghcr.io/adm-cube-infra/cube-ai@sha256:dba89f3c09b25db0dc07192c28854555ffc656a1cd5f7809f201ed6c44a500a4
docker pull "$image"
test "$(docker image inspect "$image" --format '{{.Os}}/{{.Architecture}}')" = "$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')"
test "$(docker image inspect "$image" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')" = f6694d4c5e01a305ee30e8b579a30473793b4a5b
docker tag "$image" "cube-ai:$tag"
```

已有站点先备份数据库、数据目录和 Compose 文件，保留旧镜像。检查数据库兼容后再切换，失败时恢复旧 image 引用并用 --no-build --pull never 重建对应服务。参考部署可以使用[切换与回滚工具](https://github.com/adm-cube-infra/Docs/blob/main/deployment/ghcr.md)。

发布者在 [Cube images](https://github.com/adm-cube-infra/AI/actions/workflows/cube-images.yml) 中手动选择 `main`，填写新的版本号。构建成功后从发布摘要取得索引和提交号，验证匿名拉取，再更新本文和 Docs 的 images.lock。普通推送不触发构建。

构建环境需要代理时，分别检查 Docker 守护进程和运行构建命令的客户端。若 `docker pull` 正常但 BuildKit 获取匿名令牌超时，请核对实际执行 `docker build` 或 `docker compose build` 的终端是否配置了 `HTTPS_PROXY`。通过 SSH 构建时也要检查远端环境。

独立 Web 主机先按 Portal 部署指南准备 W。构建章节的 M_SSH 指实际 Docker 主机，异机填写 W。下文目标机上的命令均在 W 执行，M 仍是管理机地址。示例目录 ai 对应 Compose 容器 ai-ai-1，自定义项目名时同步修改 install-web-trust 的容器名。

## 1. 选择安装方式

这里使用当前 fork 的 Dockerfile、单机 SQLite 和独立域名，适合新站点。根目录的 `docker-compose.yml` 默认引用上游镜像，不能直接拿它验证 Cube 集成。构建机需要 Docker BuildKit、Compose v2 和访问基础镜像、Go 模块及 Bun 包源的网络。已有站点应保留现有数据库、加密密钥与会话密钥，先备份。独立站点可按下方相同的构建命令构建镜像，只挂载数据和 [配置](docs/cube-config.md)，省略 Cube 凭据及 OIDC。

在门户 **应用管理** 登记独立内网 HTTPS 地址，需要外网时同时填写公网地址。保存后打开 **接入配置**，将整份 JSON 通过受保护渠道保存到 `/root/lab/ai/access.json`，权限 0600。目录用 `install -d -m700 /root/lab/ai` 创建。以下命令在已完成 [Portal 安装](https://github.com/adm-cube-infra/Portal/blob/main/Deploy.md) 的 M 上运行。每个实例使用独立目录、域名、端口、凭据和数据卷。不要把密钥写进仓库。

```bash
APP=ai

set -euo pipefail
cd /root/lab
source ./site
umask 077
# APP 为本次实例目录名，接收端自动创建实例专用的 Unix Socket
mkdir -p "$APP"
export APP
python3 - <<'PY'
from pathlib import Path
import json,os,re,secrets,uuid
p=Path(os.environ["APP"])
d=json.loads((p/"access.json").read_text())
r=d["receiver"]
kind,=r["clients"]
assert r["site"]==d["client_id"] and re.fullmatch(kind+"[a-f0-9]{20}",r["site"])
assert re.fullmatch("[a-z0-9.-]+",d["CUBE_INTERNAL_HOST"])
assert re.fullmatch("[a-f0-9]{64}",d["binding_token"])
uid=uuid.UUID(d["instance"])
if uid.int in (0,2**128-1) or str(uid)!=d["instance"]:
    raise ValueError("无效的实例 UUID")
identity=p/"instance_uuid"
secret=p/"instance_key"
if identity.exists() or secret.exists():
    if identity.read_text().strip()!=str(uid) or not re.fullmatch("[a-f0-9]{64}",secret.read_text().strip()):
        raise ValueError("请核对实例目录和原始凭据")
else:
    if (p/"site").exists():
        raise ValueError("已有站点先执行旧版升级，勿重新生成实例密钥")
    with identity.open("x") as f: f.write(str(uid))
    with secret.open("x") as f: f.write(secrets.token_hex(32))
(p/"binding").write_text(d["client_id"]+" "+d["binding_token"])
for name,value in {"receiver.json":json.dumps(r),"oidc":d["client_secret"],"slo":r["clients"][kind],"site":r["site"],"host":d["CUBE_INTERNAL_HOST"]}.items():
    (p/name).write_text(value)
PY
export SITE=$(cat "$APP/site") HOST=$(cat "$APP/host")
if [[ -n ${WEB_IP:-} && $WEB_IP != "$M" ]]; then
    bash edge/install-receiver "$APP/receiver.json"
    bash edge/install-web-trust "$SITE" ai-ai-1 ca.crt web.pub "$ID"
else
    bash edge/install-receiver "$APP/receiver.json"
fi
systemctl is-active "cube-edge-$SITE"
test -S "/run/cube-edge-$SITE/snapshot.sock"
sed "s/@SITE@/$SITE/g;s/@MGMT@/$M/g" edge/module.nginx >"/etc/nginx/$APP-module.inc"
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

支持 Linux AMD64 和 ARM64。下面的命令默认使用目标 Docker 守护进程的平台。需要明确指定时，先在构建终端执行 `export CUBE_PLATFORM=linux/arm64` 或 `export CUBE_PLATFORM=linux/amd64`。每次生成单架构镜像，相同标签再次构建会覆盖本地标签。切换前先保存上一版，并清除与目标不符的 `DOCKER_DEFAULT_PLATFORM`。

### 方式一，在 M 构建完整镜像

前端和 Go 工具链在构建机原生平台运行，Go 按目标平台编译。最终 Debian 层需要执行目标架构的命令，异构构建须预先配置支持该架构的 Buildx 节点或模拟器。缺少这类环境时可以使用方式二。

```bash
set -euo pipefail
platform=${CUBE_PLATFORM:-$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')}
case "$platform" in linux/amd64|linux/arm64) ;; *) echo "不支持的平台 $platform" >&2; exit 1;; esac
docker build --platform "$platform" --label "org.opencontainers.image.revision=$revision" -t "cube-ai:$tag" src/AI
test "$(docker image inspect "cube-ai:$tag" --format '{{.Os}}/{{.Architecture}}')" = "$platform"
```

### 方式二，用独立构建机为 M 交叉编译

适合 M 上缺少编译资源、构建机已有包下载缓存的情况。构建机安装 Git、Bash、Bun 1.4.4 和 Go 1.26.12，下面的命令在构建机执行。`M_SSH` 填能通过 SSH 操作 M 上 Docker 和部署目录的维护账号，先配好主机密钥校验。这里使用纯 Go 程序和 Debian 13 运行环境。依赖包缓存可以复用，前端、后端和镜像按当前提交重新构建。

```bash
set -euo pipefail
M_SSH=root@management.example.org
native=$(ssh "$M_SSH" "docker version --format '{{.Server.Os}}/{{.Server.Arch}}'")
platform=${CUBE_PLATFORM:-$native}
case "$platform" in linux/amd64|linux/arm64) ;; *) echo "不支持的平台 $platform" >&2; exit 1;; esac
test "$platform" = "$native" || { echo "M 为 $native，与目标 $platform 不符" >&2; exit 1; }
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
export GO111MODULE=on CGO_ENABLED=0 GOWORK=off GOOS=linux GOARCH="${platform#linux/}" GOEXPERIMENT=greenteagc
go mod download
go mod verify
go build -buildvcs=false -p 5 -pgo="$(go list -m -f '{{.Dir}}' github.com/MoeForge/moejs)/default.pgo" \
  -ldflags "-s -w -X 'github.com/QuantumNous/new-api/common.Version=$(cat VERSION)'" -o new-api
printf '%s\n' "$platform" >target-platform
sha256sum new-api target-platform >new-api.sha256
cat >Dockerfile.runtime <<'DOCKER'
FROM debian:13-slim
COPY new-api /new-api
COPY LICENSE NOTICE THIRD-PARTY-LICENSES.md /licenses/
WORKDIR /data
ENTRYPOINT ["/new-api"]
DOCKER
tar cf - new-api target-platform new-api.sha256 Dockerfile.runtime LICENSE NOTICE THIRD-PARTY-LICENSES.md |
 ssh "$M_SSH" 'set -e; d=$(mktemp -d); cd "$d"; tar xf -; sha256sum -c new-api.sha256
 rev=$(git -C /root/lab/src/AI rev-parse HEAD)
 tag=$(git -C /root/lab/src/AI rev-parse --short HEAD)
 docker build --platform "$(cat target-platform)" --pull --no-cache --label "org.opencontainers.image.revision=$rev" -f Dockerfile.runtime -t "cube-ai:$tag" .'
```

### 回到 M 启动实例

在第一节的原终端继续。若重新连接，先进入 `/root/lab`，执行 `source ./site`、`APP=ai`、`export SITE=$(cat "$APP/site")`，源码构建时从 src/AI 重新读取 revision 和短提交号 tag。使用预构建镜像时，重新执行本文开头的镜像拉取与校验命令，以恢复对应的 revision 和 ghcr 标签。

```bash
cd /root/lab
umask 077
test "$(docker image inspect "cube-ai:$tag" --format '{{.Os}}/{{.Architecture}}')" = "$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')"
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
env.update(CUBE_INSTANCE_UUID=d["instance"],CUBE_INTERNAL_DOMAIN=os.environ["IN"],CUBE_EXTERNAL_DOMAIN=os.environ["OUT"],
           CUBE_HOST_SUFFIX=os.environ["SUFFIX"],CUBE_INTERNAL_HOST=d["CUBE_INTERNAL_HOST"],
           CUBE_EXTERNAL_HOST=d.get("CUBE_EXTERNAL_HOST",""),SQLITE_PATH="/data/one-api.db",
           SSL_CERT_FILE="/cube.crt",CUBE_STATUS_SOCKET="/cube/status.sock",CUBE_SLO_SOCKET="/cube/slo.sock")
cfg["defaults"]["oidc"]=dict(client_id=d["client_id"],display_name="Cube ID",
    client_secret_file="/run/secrets/oidc",base_url="https://"+os.environ["ID"]+"/application/o")
cfg["secret_files"]=dict(CUBE_INSTANCE_KEY="/run/secrets/instance_key",
                         CUBE_SLO_TOKEN="/run/secrets/slo",SESSION_SECRET="/run/secrets/session",
                         CRYPTO_SECRET="/run/secrets/crypto")
Path("config.yaml").write_text(yaml.safe_dump(cfg,allow_unicode=True))
PY
trust=/etc/ssl/certs/ca-certificates.crt
if [[ -n ${WEB_IP:-} && $WEB_IP != "$M" ]]; then trust=/etc/cube-edge/$SITE/trust.pem;fi
printf 'TAG=%s\nSITE=%s\nID=%s\nM=%s\n' "$tag" "$SITE" "$ID" "$M" >.env
printf 'AI_TRUST=%s\n' "$trust" >>.env
cat >compose.yaml <<'YAML'
services:
  bindings:
    image: cube-bindings:local
    restart: unless-stopped
    ports: ["127.0.0.1:19444:8080"]
    read_only: true
    volumes:
      - ./binding:/run/binding:ro
      - ./instance_uuid:/run/instance_uuid:ro
      - ./instance_key:/run/instance_key:ro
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
      - ${AI_TRUST:?}:/cube.crt:ro
      - /var/lib/cube-edge-${SITE}/local:/cube:ro
      - ./oidc:/run/secrets/oidc:ro
      - ./slo:/run/secrets/slo:ro
      - ./session:/run/secrets/session:ro
      - ./crypto:/run/secrets/crypto:ro
      - ./instance_key:/run/secrets/instance_key:ro
YAML
docker compose config --quiet
# 首次启动先等主服务完成数据库迁移，关联服务随后读取表结构。
docker compose up -d --pull never ai
curl -fsS --retry 30 --retry-all-errors --retry-delay 2 --max-time 5 \
  http://127.0.0.1:3000/api/status -o /dev/null || exit 1
docker compose up -d --pull never bindings
bash ../app-proxy "$APP" 3000
```

### 运行日志清理

本部署将运行日志写入容器的 `/data/logs`，对应宿主机 `./data/logs`。每个实例应独占一个真实日志目录。升级后首次启动即执行清理，如需长期留存，请提前归档至其他目录。

在 `config.yaml` 的 `environment` 中设置以下变量，重启 AI 后生效。两个限制均可单独设为 `0` 关闭。

- `RUNTIME_LOG_MAX_DAYS` 默认 `14`，按最后修改时间清理超过指定天数的文件。启用时每天跨日轮转。
- `RUNTIME_LOG_MAX_MIB` 默认 `512`，所有运行日志合计超限时，从最早修改的文件开始删除。活跃文件达到上限时先轮转。

服务在启动、日志轮转及每分钟检查时执行清理。检查间隔内可能短时超限。只处理日志目录顶层符合 `oneapi-YYYYMMDDhhmmss.log` 格式的普通文件，跳过当前写入的文件和符号链接。数据库中的计费、审计记录以及 Docker 收集的标准输出另行管理。可用 `du -sh ./data/logs` 检查目录占用。

## 3. 初始化和验收

先把入口限制在管理员可访问的网络。打开 `https://应用内网域名/setup`，设置独立恢复管理员和强密码，完成向导。确认站点地址、Cube ID 设置和关闭公开注册。已有数据库内的设置优先于 YAML 初始值。回门户启用实例，授权普通用户，等待策略生效。访问 `/sign-in?via=cube` 应进入仪表盘，验证无权限用户被拒绝。

在后台添加实际模型渠道、可用模型、额度和用户 API Key，使用该 Key 调用 `/v1/models` 并发起一次低成本模型请求。示例按用户对模型调用限流，管理页面不计入。不要把测试密钥留在终端历史。登录异常先检查 `docker compose logs --tail=80 ai`、`systemctl status cube-edge-$SITE`、OIDC 回调地址和证书。更新时在源目录构建新标签，修改 `.env` 中的 TAG，使用 `docker compose up -d --pull never` 重新创建。回滚前确认数据库迁移兼容。

## 实例归属与旧版升级

在 IAM 登记时可以指定完整 UUID 或由管理端分配。新站点使用接入 JSON 的 `instance` 和独立生成的 32 字节随机密钥。首次启动只会自动登记空库。主业务数据库的 `cube_instance` 表保存 UUID 和密钥证明。服务和身份关联端校验数据库归属，UUID、密钥或关联请求的实例不匹配时拒绝访问。接入凭据轮换不更换实例密钥。

恢复原站点时，需同时恢复数据库、原配置、`instance_uuid` 和 `instance_key`，将密钥和数据库备份分开保管。不要重新生成密钥或修改数据库归属记录。删除后重新登记的站点须使用新目录和空库。

**仅限已核实归属且没有实例标记的旧库**。先在 IAM 进入维护，备份数据库、站点数据、配置、原镜像和密钥。根据原 IAM 接入记录、站点标识、数据库备份及实际卷核对归属，来源不明时停止。部署同版 Portal 和身份关联镜像，按本文 Compose 示例补齐 `instance_uuid`、`instance_key` 的只读挂载并选择新镜像。以下命令仅适合本文目录与未改动的旧配置格式。请勿将一次性接管变量长期写入配置。仅在确认旧站点的原始接入文件、密钥和配置都在手时执行，严禁将接管流程用于已移除的实例。

```bash
set -euo pipefail
cd /root/lab/ai
umask 077
docker compose stop bindings ai
python3 - <<'PYINSTANCE'
from pathlib import Path
import json,secrets,uuid
d=json.loads(Path("access.json").read_text())
uid=uuid.UUID(d["instance"])
assert uid.int not in (0,2**128-1) and str(uid)==d["instance"]
assert d["client_id"]==Path("site").read_text().strip()
assert Path("binding").read_text().split()==[d["client_id"],d["binding_token"]]
key=secrets.token_hex(32)
assert not Path("instance_uuid").exists() and not Path("instance_key").exists()
with Path("instance_uuid").open("x") as f: f.write(str(uid))
with Path("instance_key").open("x") as f: f.write(key)
cfg=Path("config.yaml")
import yaml
c=yaml.safe_load(cfg.read_text())
assert c["defaults"]["oidc"]["client_id"]==d["client_id"]
c["environment"]["CUBE_INSTANCE_UUID"]=str(uid)
c["secret_files"]["CUBE_INSTANCE_KEY"]="/run/secrets/instance_key"
cfg.write_text(yaml.safe_dump(c,allow_unicode=True))
PYINSTANCE
chmod 600 instance_key instance_uuid
printf 'services:\n  ai:\n    environment:\n      CUBE_ADOPT_INSTANCE_UUID: "%s"\n' "$(cat instance_uuid)" >adopt.yaml
docker compose -f compose.yaml -f adopt.yaml up -d --no-deps --pull never ai
curl -fsS --retry 60 --retry-all-errors --retry-delay 3 --max-time 5 http://127.0.0.1:3000/api/status -o /dev/null
docker compose up -d --force-recreate --no-deps --pull never ai
curl -fsS --retry 60 --retry-all-errors --retry-delay 3 --max-time 5 http://127.0.0.1:3000/api/status -o /dev/null
docker compose up -d --force-recreate --no-deps --pull never bindings
```

重新启用前确认健康检查、IAM 接入配置与应用数据一致，并保存新生成的凭据。失败时保留维护状态，核对日志和数据卷，必要时用旧镜像与配套备份整体回滚。

## 存量身份关联

使用同版 Portal 的 `edge/binding-site`，在业务站点构建一个独立关联服务。将本站 `binding`、`instance_uuid`、`instance_key` 按上文只读挂入容器，文件权限 0600。每个站点分配不同回环端口，并同时调整 Compose 与内网 nginx。异机时 `allow` 填写管理端实际源地址。外网虚拟主机不得包含 `-module.inc`。在应用就绪后启用，门户先核对接收端与关联端的实例和凭据。升级时重新导出接入配置，先备份数据再重建容器。本示例限定 SQLite 单机、无 Redis 身份缓存。先让 AI 完成建表，关联容器在库未就绪时会重试。有关联的第三方身份、Passkey 或本地管理员请先人工核对，不参与自动迁移。

使用隔离账号验证关联、冻结和恢复。核对原数据仍在、旧密码和旧令牌失效。收到超时提示时先查门户审计。若恢复密码回包丢失，按独立账号重置流程重新设置，审计不会保存明文。

### 手工使用 MySQL

AI 和身份关联服务必须连接同一个主库。可选用 MySQL 9.7 LTS，单独创建 UTF-8（utf8mb4）数据库和专用账号，确保该账号可以在本库中执行建表和升级，并从空库或经核验的同实例数据启动。保持 Redis 身份缓存关闭，确保身份关联后原凭据立即失效。

1. 在 AI 配置的 `secret_files` 下增加 `SQL_DSN: /run/secrets/mysql-dsn`，将主机上的密钥文件只读挂到该位置。文件内容为 Go MySQL DSN，例如 `cube_ai:HEX_PASSWORD@tcp(db:3306)/cube_ai?charset=utf8mb4&parseTime=true&loc=UTC`。移除示例中的 `SQLITE_PATH`。
2. 在关联服务容器设置 `CUBE_AI_SQL_URL_FILE=/run/secrets/mysql-binding`，挂入单独的只读文件，使用同一主库的 SQLAlchemy URL，例如 `mysql+pymysql://cube_ai:HEX_PASSWORD@db:3306/cube_ai?charset=utf8mb4`。使用新版 Portal 中的 `edge/binding-site` 构建关联镜像。无需为关联容器挂载 SQLite 文件。
3. 替换两处数据库地址、库名、用户名和密码。上述示例使用随机十六进制密码。将两个文件放在受保护的目录，不将密码写入命令行或代码仓库。远程数据库还应按网络环境设置传输保护。先确认 MySQL 就绪，再启动 AI，最后启动身份关联服务。
4. 首次启动前核对 `SQL_DSN` 没有被宿主环境中的同名变量覆盖。已有 SQLite 站点仅改变连接串不会搬迁数据。切换数据库类型前须停写、备份、离线迁移并核对实例标识和账号数据。不要在空库上重新初始化来代替迁移。

## 上线后的地址与密钥变更

接收端使用与 Portal 同版的完整 `edge/` 目录。安装器会在 `/etc/cube-edge/<实例 ID>/app-path` 保存接入目录的绝对路径，并安装 `site_keys.py`。保留接入目录的 `access.json`、`site`、`receiver.json` 和凭据文件，目录仅限 root 写入。每个实例单独建目录和 Compose 项目。已有实例升级时，重新执行本文的 install-receiver 步骤并更新 Nginx 的 module 配置后重载，异机还需重新安装 [Portal 的受限 SSH 接收程序](https://github.com/adm-cube-infra/Portal/blob/main/Deploy.md)。

1. 先让应用进入维护并等待策略生效。轮换会重建业务 Web 容器，提前通知使用者。
2. 在应用管理中点击“轮换接入密钥”。管理端根据实例 ID 分发 OIDC、推送、统一退出和身份关联密钥，台账另有摘要密钥。若显示同步中，检查 `cube-policy`、`cube-cert@*` 和接收端日志。请勿用旧接入配置覆盖更新后的文件。
3. 核对业务域名、反向代理、OIDC 回调及接收端，异机使用稳定的内网域名。仅更新域名解析时无需轮换。
4. 启用并等待生效，用新浏览器会话从门户访问服务，检查已有业务数据及统一退出。

AI 和 bindings 使用同一个 Compose 项目。保留原有加密密钥、会话密钥与数据库。模型调用 Key 不随接入密钥轮换。
