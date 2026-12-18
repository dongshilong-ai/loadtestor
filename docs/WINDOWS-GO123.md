# Windows 内网 PoC 操作指南

> 本文适用于本机安装 PostgreSQL 服务端的情况。通过 oc port-forward 使用远程库时，请改看 [OpenShift 启动指南](WINDOWS-OPENSHIFT-ZH.md)。

## 第一次启动

1. 把整个 ZIP 解压到本机可写的短目录，如 `D:\dev`。不要在压缩包预览里直接双击。进入 `loadtestor-intranet`，确认能同时看到 `start-dev.cmd`、`go.mod`、`vendor` 和 `web\dist`。
2. 确认这台 Windows x64 电脑已安装 Go 1.23.4 和 PostgreSQL 15.20 服务端。两者的安装程序不在包内。装在默认目录或已加入 PATH 时可以直接继续。无需 Node.js、Git、Docker、Kubernetes，也不用另外下载 Go 依赖。
3. 用普通 Windows 账号双击 **start-dev.cmd**，首次请等待编译完成。脚本会自动创建独立数据库、建表、启动接口并打开 [管理页面](http://127.0.0.1:8080/)。新库里的模板和计划列表为空是正常的。
4. 如果页面没有自动弹出，在浏览器打开 [健康检查](http://127.0.0.1:8080/healthz)。显示 `ok` 后就可以手动打开管理页面。
5. 用完双击 **stop-dev.cmd**。关闭浏览器不会停止服务。下次仍双击启动脚本即可。改过 Go 源码后先停止再启动，脚本才会重新编译。

脚本只在本机运行，在 `.local\pgdata` 建立独立 PostgreSQL 实例，默认端口为 15439。无需提供现有数据库的管理员密码，也无需停止系统里的数据库服务。数据、日志和当前 Windows 用户加密保存的密码都在 `.local`，请保留该目录并用同一个账号重启。给其他人分发时使用原始 ZIP，不要把使用过的 `.local` 一起发出去。

## 启动失败怎么办

在项目目录的资源管理器地址栏输入 `powershell` 并回车，在打开的窗口中执行下面的命令。

- **提示找不到 go.exe、initdb.exe 或 pg_ctl.exe**。先确认装的是 PostgreSQL 服务端。若安装在自定义位置，将下方两个目录改成你的实际路径，整段在同一窗口执行。这里的 PATH 只对当前窗口生效。

```powershell
$env:Path = "D:\Go\bin;D:\PostgreSQL\15\bin;$env:Path"
go version
postgres --version
pg_ctl --version
.\start-dev.cmd -NoBrowser
```

- **端口已占用**。如果这个目录之前已启动，先运行 `.\stop-dev.cmd`。再执行 `.\start-dev.cmd -ApiPort 18089 -PgPort 15440`，浏览器打开 [备用地址](http://127.0.0.1:18089/)。后续模拟任务沿用相同端口。
- **提示缺文件或路径过长**。重新把完整 ZIP 解压到短目录，确认 `vendor\modules.txt` 和 `web\dist\index.html` 都在。
- **数据库或接口没起来**。查看窗口中第一条错误，以及 `.local\postgres.log` 和 `.local\api.log`。如果内网禁止运行脚本或启动本地数据库，请联系管理员确认允许的运行方式。

## 试跑一个模拟任务

1. 打开 **Templates → New template**，名称填 `Demo FIX`，协议选 FIX，Body 填 `35=D`，点击 **Create**。
2. 打开 **Plans → New plan**，名称填 `Demo plan`，选中刚建的模板，Weight 填 1，点击 **Save**。
3. 选中计划并点击 **Launch run**。名称填 `Demo run`，Target messages 填 12，Workers 填 3，Rate per worker 填 4，Endpoints 改为 `127.0.0.1:19100`，再点击 **Launch run**。
4. 进入 **Runs**，点开刚建的任务。复制任务名称下方的完整 UUID。

页面创建任务后只会排队。在项目目录的 PowerShell 里执行以下命令，按提示粘贴任务 UUID。

```powershell
$id = Read-Host 'Run UUID'
.\start-dev.cmd -RunId $id
Invoke-RestMethod "http://127.0.0.1:8080/api/v1/runs/$id/slices/status"
```

本地 Worker 使用模拟模式，不向端点发送交易报文。看到 `done` 为 3 且 `failed` 为 0 后，回到 Runs 页面点击 **Stop** 手动停止任务。切片完成时任务状态可能仍是 RUNNING。

## 使用已有 PostgreSQL 服务

OpenShift 端口转发场景可直接用 [start-oc.cmd](../start-oc.cmd)。其他已有数据库连接可按以下方式手动启动 API。
使用专用空库，并确保账号可在目标 schema 建表、建索引及更新表结构。
通过内网批准的凭据管理方式设置 `PG_DSN`，遵循公司的 TLS 配置。
下面的命令适用于已解压的离线包。

```powershell
if (!$env:PG_DSN) { throw 'PG_DSN is required' }
$env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'off'
$env:LISTEN_HOST = '127.0.0.1'
$env:PORT = '8080'
$env:ORCHESTRATOR = 'noop'
go run -mod=vendor ./cmd/api
```

## 离线测试

此分支的 `go.mod` 和 `go.sum` 已匹配 Go 1.23.4，依赖源码在 `vendor`。在项目目录打开 PowerShell 即可测试。

```powershell
$env:GOTOOLCHAIN = 'local'
$env:GOWORK = 'off'
$env:GOPROXY = 'off'
go test -mod=vendor -count=1 ./...
```

需要运行数据库集成测试时，将 `TEST_PG_DSN` 指向单独的空白测试库。不要使用业务库。

这套旧版依赖用于验证 PoC。pgx v5.7.6 涉及
[Go 漏洞库记录 GO-2026-4772](https://pkg.go.dev/vuln/GO-2026-4772) 中的
pgproto3 后端解码接口。项目使用 pgx 客户端连接 PostgreSQL。版本兼容测试未覆盖
生产环境安全评估，正式上线前请按内网流程审查编译器与依赖。
