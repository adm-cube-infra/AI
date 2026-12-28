# Cube AI 部署配置

本页介绍 AI 进程读取的配置。门户下载的同名文件用于 [Cube Toolkit 业务机指南](https://github.com/adm-cube-infra/Toolkit/blob/main/docs/ai.md) 中的部署流程，放在 Toolkit 根目录。请勿将接入令牌作为 AI 进程参数。

首次部署将 [config.example.yaml](../config.example.yaml) 复制为进程工作目录中的 `config.yaml`。配置在启动阶段读取，修改后重启进程。未提供该文件时沿用上游启动流程。也可通过环境变量 `CUBE_CONFIG` 指定文件路径，显式指定的文件缺失或解析失败会终止启动。

容器部署可在已有 API 服务的 Compose 配置中加入以下片段。镜像须包含本分支编译的程序。请同时保留原来的数据库卷和服务挂载。

```yaml
environment:
  CUBE_CONFIG: /etc/cube-ai/config.yaml
volumes:
  - ./config.yaml:/etc/cube-ai/config.yaml:ro
  - ./secrets:/run/secrets:ro
```

- `environment` 采用上游变量名，进程环境优先，其次是工作目录中的 `.env`，最后读取 YAML。首次启动前需提供的进程级设置（如容器端口映射、程序启动前已读取的系统变量）仍由运行环境负责。
- `secret_files` 将单行密钥文件读入同名变量。路径按进程或容器内的位置填写。同一个变量只在一个配置段中声明。已有部署需保持原会话密钥、加密密钥和数据库路径。
- `defaults` 设置系统名称、服务地址、密码注册、每用户每分钟请求数和 OIDC 初始值。管理员已在数据库保存的对应设置优先。启动不会将 YAML 覆盖写入数据库。模型、渠道、计价与用户由后台维护。
- 接入 Cube ID 时，填写内外域名、主机后缀、SLO 令牌、完整的 OIDC 配置及受信任 CA。将本地策略副本的状态与退出套接字挂入容器。OIDC 的 `base_url` 填认证端的 HTTPS 路径前缀，例如 `https://id.example.org/application/o`。保留 OIDC 首次登录所需的注册总开关，密码注册可以单独关闭。
- 不要提交部署机的 `config.yaml` 或密钥目录。升级前可在隔离目录用 `CUBE_CONFIG=/absolute/path/config.yaml ./new-api --version` 检查配置读取。此操作不会验证外部服务连通性。

启用 Cube ID 时，`environment.CUBE_INSTANCE_UUID` 使用门户接入配置的完整 `instance`，`secret_files.CUBE_INSTANCE_KEY` 指向独立的 64 位十六进制随机密钥文件。错挂其他站点的数据库时启动失败。新装、旧库接管与恢复见[实例归属与旧版升级](../Deploy.md#实例归属与旧版升级)。
