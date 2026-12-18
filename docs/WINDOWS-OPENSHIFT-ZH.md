# Windows 通过 OpenShift 运行 LoadTest

## 已经有上一版工程

1. 暂停旧 API。在运行 `api-oc.exe` 的窗口按 Ctrl+C。已有的 `oc port-forward` 窗口可以保留。
2. 将 `start-oc.cmd`、`start-oc.ps1`、`configure-oc.cmd`、`simulate-oc.cmd`、`status-oc.cmd` 放在原工程的 `go.mod` 旁。若已有旧启动脚本，先备份自己的修改再替换这五个文件。也可以单独解压新版完整 ZIP。原有业务数据保存在远程数据库中。
3. 使用 Go 1.23.4 和 Windows PowerShell 5.1。已有 `vendor` 和 `web/dist` 时无需联网下载依赖，也无需安装 PostgreSQL 服务端、psql 或 Node.js。使用自动转发时要能从新窗口运行 `oc.exe`，并已登录正确的集群和项目。
4. 本场景双击 **start-oc.cmd**。原来的 `start-dev.cmd` 用于本机安装了 PostgreSQL 服务端的场景。

## 首次配置

先确认使用的是获准的开发库和本项目专用的 Schema。API 每次启动都会创建或更新程序表。沿用上次已启动成功的库和 Schema 即可，不需要重新建库、建 Schema 或执行 SQL。

双击 **start-oc.cmd** 后依次填写下列内容。

| 提示 | 怎么填 |
|---|---|
| Database name | pgAdmin 内实际连接的数据库名，别填服务器别名 |
| PostgreSQL username | 能在专用 Schema 中建表和更新表结构的账号 |
| SSL mode | 与已连通的 pgAdmin 设置一致。需要证书时按内网要求配置 pgx 所需的证书和主机名 |
| Existing port-forward | 自己保留转发窗口时直接回车。想让启动脚本代开转发时填写服务短名，不含 `service/` |
| OpenShift project | 仅自动转发时填写数据库所在项目的命名空间 |
| Remember DB password | 内网允许保存在本机时输入 `y` 并输入密码。直接回车则每次启动只询问密码 |

默认连接本机 `127.0.0.1:15432`，自动转发的远端端口为 5432，专用 Schema 为 `loadtest_poc`。脚本只在当前启动进程中设置环境变量，使用 `-mod=vendor` 编译。看到 `LoadTest ready` 后会打开 [管理页面](http://127.0.0.1:8080/)。网页没有自动打开时可先查看 [健康检查](http://127.0.0.1:8080/healthz)。

配置保存在工程目录的 `.local\oc.json`。数据库名、账号和转发参数以明文保存。选择记住密码时，密码通过 Windows DPAPI 加密保存，仅供当前机器的当前 Windows 用户使用。不保存 OpenShift 登录令牌。不要上传、提交、发邮件或共享 `.local` 目录。请使用 GitHub 分支 ZIP 分发工程。

## 停止和再启动

- **停止**。在启动窗口按 Ctrl+C。如果命令行询问是否终止批处理，输入 Y。关闭浏览器不会停止服务。脚本只管理自己启动的 API 和转发进程。手动开的转发照常运行，数据库不会被停止。
- **自动转发模式**。确认 `oc` 登录仍有效、上下文未切换，再双击 **start-oc.cmd**。脚本按保存的命名空间和服务执行 `oc port-forward`。登录失效后按公司的方式重新登录，无需重复设置数据库参数。
- **已有转发模式**。保证转发窗口仍在运行。若已关闭，请打开 PowerShell，按原来的方式登录并执行转发命令，再双击 **start-oc.cmd**。例如将下面命令中的两个占位符替换成实际名称。
- **改密码、账号或转发方式**。停止 API 后双击 **configure-oc.cmd** 重填并覆盖配置，然后再双击 **start-oc.cmd**。不再想记住密码时本次选择 N 即可。重新配置时自定义端口与 Schema 需要重新指定。

```powershell
oc port-forward -n <项目名> service/<服务名> 15432:5432
```

## 模拟任务

1. **Templates → New template**，Name 填 `Demo FIX`，协议选 `fix`，Body 填 `35=D`。点 Create 后可用 Validate 看样例。
2. **Plans → New plan**，Name 填 `Demo plan`，选择上面的模板，Weight 填 1。点 Save 后用 Lifecycle preview 预览。
3. **Launch run**，名称填 `Demo run`，Target messages 填 3000，Workers 填 3，Rate per worker 填 100，Endpoints 填 `127.0.0.1:19100`，Seed 填 42，点击 Launch run。
4. 在 **Runs** 中复制任务名下方的完整 UUID，保持 API 窗口运行。双击 **simulate-oc.cmd**，粘贴 UUID 后回车。脚本自动编译 Worker、生成临时配置并执行模拟任务。Worker 只访问本机 API，无需数据库密码。
5. 看到 `done = 3`、`failed = 0`、`percent = 100` 表示切片已经完成。双击 **status-oc.cmd** 粘贴 UUID 可单独查询。回到 Runs 页面点击 **Stop** 结束该任务。此按钮不停止 API。

一个本机 Worker 依次领取切片。模拟器只记录切片和短暂等待，不会向端点发送交易报文。页面的目标速率、消息数与预计时长是计划值。模拟模式不测实际 TPS 或成交延迟。页面上的 Shards 可能仍是 PENDING，Run 可能仍是 RUNNING，切片结果以状态脚本为准。

## 常见问题

- **提示数据库端口已占用**。自动模式下若确认是自己已经打开的正确转发，可在工程目录执行 `.\start-oc.cmd -UseExistingForward`。脚本不会关闭外部转发。不要连接来源未知的端口。
- **提示 API 端口被占用**。检查旧窗口或访问健康检查。若需换端口，停止后用下面的配置命令保存新值。模拟和状态查询都会读取保存的端口。
- **提示 no schema has been selected**。确认数据库名正确，Schema 拼写为 `loadtest_poc`，并具备 USAGE、CREATE 和更新应用表的权限。不要改用共享的 public。首次全新部署如缺专用 Schema，请先让数据库管理员分配。
- **不能执行脚本**。遵守公司的 PowerShell 执行和签名策略，联系管理员确认允许的方式。不要将密码写到 CMD、PowerShell 脚本或 Git 中。

## 可选命令

以下为不同场景的单独命令，日常双击即可。命令行的启动参数只覆盖这一次，建议通过配置命令永久修改端口和 Schema。

```powershell
.\configure-oc.cmd -ApiPort 8080 -PgPort 15432 -Schema loadtest_poc
.\start-oc.cmd -NoBrowser
```

另开窗口执行模拟和查询。

```powershell
$id = Read-Host 'Run UUID'
.\simulate-oc.cmd -RunId $id
.\status-oc.cmd -RunId $id
```
