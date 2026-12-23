# 部署 Cube AI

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
for name,value in {"receiver.json":json.dumps(r),"oidc":d["client_secret"],"slo":r["clients"][kind],"site":r["site"],"host":d["CUBE_INTERNAL_HOST"]}.items():
    (p/name).write_text(value)
PY
export SITE=$(cat "$APP/site") HOST=$(cat "$APP/host")
bash edge/install-receiver "$APP/receiver.json" tls.crt tls.key
systemctl is-active "cube-edge-$SITE"
sed "s/9444/$PORT/g" edge/module.nginx >"/etc/nginx/$APP-module.inc"
```

## 2. 构建并启动

```bash
cd /root/lab
git clone https://github.com/adm-cube-infra/AI.git src/AI
docker build --platform linux/amd64 -t "cube-ai:$(git -C src/AI rev-parse --short HEAD)" src/AI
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
docker compose up -d --pull never
bash ../app-proxy "$APP" 3000
```

## 3. 初始化和验收

先把入口限制在管理员可访问的网络。打开 `https://应用内网域名/setup`，设置独立恢复管理员和强密码，完成向导。确认站点地址、Cube ID 设置和关闭公开注册。已有数据库内的设置优先于 YAML 初始值。回门户启用实例，授权普通用户，等待策略生效。访问 `/sign-in?via=cube` 应进入仪表盘，验证无权限用户被拒绝。

在后台添加实际模型渠道、可用模型、额度和用户 API Key，使用该 Key 调用 `/v1/models` 并发起一次低成本模型请求。示例按用户对模型调用限流，管理页面不计入。不要把测试密钥留在终端历史。登录异常先检查 `docker compose logs --tail=80 ai`、`systemctl status cube-edge-$SITE`、OIDC 回调地址和证书。更新时在源目录构建新标签，修改 `.env` 中的 TAG，使用 `docker compose up -d --pull never` 重新创建。回滚前确认数据库迁移兼容。
