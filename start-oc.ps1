[CmdletBinding()]
param(
    [ValidateSet('Start','Configure','Simulate','Status')]
    [string]$Action = 'Start',
    [ValidateRange(1,65535)][int]$PgPort = 15432,
    [ValidateRange(1,65535)][int]$ApiPort = 8080,
    [string]$Schema = 'loadtest_poc',
    [guid]$RunId,
    [switch]$NoBrowser,
    [switch]$UseExistingForward
)

$ErrorActionPreference = 'Stop'
$env:PSModulePath = "$PSHOME\Modules;$env:PSModulePath"
Set-Location -LiteralPath $PSScriptRoot
$local = Join-Path $PSScriptRoot '.local'
$configFile = Join-Path $local 'oc.json'
$apiExe = Join-Path $local 'api-oc.exe'
$workerExe = Join-Path $local 'worker.exe'
$env:PGSERVICE = $null
$env:PGPASSWORD = $null
$env:PGHOSTADDR = $null
$env:PG_DSN = $null
$env:NO_PROXY = '127.0.0.1,localhost'
$null = New-Item -ItemType Directory -Path $local -Force

function Test-Settings($cfg) {
    if ([string]::IsNullOrWhiteSpace($cfg.database) -or [string]::IsNullOrWhiteSpace($cfg.username)) {
        throw 'Database and username are required.'
    }
    if ($cfg.sslMode -notin @('require','prefer','verify-ca','verify-full','disable')) {
        throw 'Enter the SSL mode used in pgAdmin.'
    }
    if ($cfg.schema -cnotmatch '^[a-z_][a-z0-9_]{0,62}$' -or
        $cfg.schema -in @('public','information_schema') -or $cfg.schema -like 'pg_*') {
        throw 'Choose a dedicated lowercase schema, not public or a system schema.'
    }
    foreach ($port in @($cfg.pgPort, $cfg.apiPort)) {
        if ("$port" -notmatch '^[0-9]{1,5}$' -or [int]$port -lt 1 -or [int]$port -gt 65535) {
            throw 'Invalid port. Run configure-oc.cmd.'
        }
    }
    if ($cfg.pgPort -eq $cfg.apiPort) { throw 'API and database ports must differ.' }
    if ($cfg.service) {
        foreach ($name in @($cfg.service, $cfg.namespace)) {
            if (!$name -or $name -cnotmatch '^[a-z0-9][a-z0-9-]{0,62}$') {
                throw 'Enter the service name and namespace without a prefix or spaces.'
            }
        }
        if (!$cfg.context) { throw 'Missing OpenShift context. Run configure-oc.cmd.' }
    }
}

function Get-OcContext {
    $contextName = & oc.exe config current-context
    if ($LASTEXITCODE -ne 0 -or !$contextName) { throw 'Log in with oc first.' }
    return $contextName.Trim()
}

function Read-Settings {
    Write-Host "Existing database, dedicated schema '$Schema', local DB port $PgPort, API port $ApiPort."
    Write-Host 'For different values use configure-oc.cmd -Schema name -PgPort 15432 -ApiPort 8080.'
    $cfg = [pscustomobject]@{
        database = (Read-Host 'Database name in pgAdmin').Trim()
        username = (Read-Host 'PostgreSQL username').Trim()
        sslMode = (Read-Host 'SSL mode from pgAdmin (prefer, require, verify-ca, verify-full, disable)').Trim().ToLowerInvariant()
        schema = $Schema
        pgPort = $PgPort
        apiPort = $ApiPort
        service = ''
        namespace = ''
        context = ''
        passwordDpapi = ''
    }
    $cfg.service = (Read-Host 'Existing port-forward: press Enter. Auto-forward: enter service name only, without service/').Trim()
    if ($cfg.service) {
        $cfg.namespace = (Read-Host 'OpenShift project (namespace)').Trim()
        $cfg.context = Get-OcContext
        Write-Host "Auto-forward in context $($cfg.context), project $($cfg.namespace), service/$($cfg.service):5432"
    }
    Test-Settings $cfg
    if ((Read-Host 'Remember DB password for this Windows user on this PC? [y/N]') -eq 'y') {
        $secret = Read-Host 'PostgreSQL password' -AsSecureString
        try { $cfg.passwordDpapi = ConvertFrom-SecureString $secret }
        finally { $secret.Dispose() }
    }
    [IO.File]::WriteAllText($configFile, ($cfg | ConvertTo-Json))
    Write-Host "Settings saved in $configFile. Do not share this file."
    return $cfg
}

function Test-Port([int]$Port) {
    return [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port -contains $Port
}

function Build-Offline([string]$Target) {
    if (!(Test-Path 'vendor\modules.txt') -or !(Test-Path 'web\dist\index.html')) {
        throw 'Extract the complete offline project, including vendor and web/dist.'
    }
    if (Test-Path -LiteralPath "$env:ProgramFiles\Go\bin") { $env:Path += ";$env:ProgramFiles\Go\bin" }
    $env:GOTOOLCHAIN = 'local'
    $env:GOPROXY = 'off'
    $env:GOWORK = 'off'
    $output = if ($Target -eq 'api') { $apiExe } else { $workerExe }
    Write-Host "Building $Target offline..."
    & go.exe build -mod=vendor -buildvcs=false -o $output "./cmd/$Target"
    if ($LASTEXITCODE) { throw "Build failed for $Target. Check Go 1.23.4 and vendor." }
}

function Get-ApiJson([string]$route) {
    $client = New-Object System.Net.WebClient
    $client.Proxy = $null
    try { return ($client.DownloadString("$url/api/v1/$route") | ConvertFrom-Json) }
    finally { $client.Dispose() }
}

function Invoke-SliceAction {
    if (!$RunId) { $RunId = [guid]((Read-Host 'Paste the full Run UUID from Runs').Trim()) }
    if (!$RunId -or $RunId -eq [guid]::Empty) { throw 'A Run UUID is required.' }
    $route = "runs/$RunId/slices/status"
    $progress = Get-ApiJson $route
    if ($Action -eq 'Simulate') {
        $run = Get-ApiJson "runs/$RunId"
        if ($run.run.state -ne 'RUNNING') { throw "Run is $($run.run.state). Choose a RUNNING task." }
        if ($progress.pending -gt 0) {
            Build-Offline 'worker'
            $env:WORKER_CONFIG = Join-Path $local "worker-$RunId-$PID.json"
            $workerConfig = @{
                apiBaseUrl = $url
                workerId = "local-worker-$PID"
                runId = $RunId.ToString()
                mode = 'simulate'
                simulateMaxMessages = 1000
            }
            try {
                [IO.File]::WriteAllText($env:WORKER_CONFIG, ($workerConfig | ConvertTo-Json))
                & $workerExe
                if ($LASTEXITCODE) { throw 'Worker failed. Run status-oc.cmd to check progress.' }
            } finally {
                Remove-Item -LiteralPath $env:WORKER_CONFIG -ErrorAction SilentlyContinue
            }
            $progress = Get-ApiJson $route
        }
    }
    $progress | Format-List run_id,total,pending,claimed,done,failed,processed,percent
    if ($progress.total -gt 0 -and $progress.done -eq $progress.total -and $progress.failed -eq 0) {
        Write-Host 'All slices completed. If still RUNNING, click Stop in Runs.'
    } elseif ($progress.failed -gt 0) { throw 'Some slices failed.' }
}

if ($Action -eq 'Configure' -or !(Test-Path -LiteralPath $configFile)) {
    if ($Action -in @('Simulate','Status')) { throw 'Run start-oc.cmd first.' }
    $settings = Read-Settings
    if ($Action -eq 'Configure') { exit 0 }
} else {
    $settings = [IO.File]::ReadAllText($configFile) | ConvertFrom-Json
    foreach ($key in @('PgPort','ApiPort','Schema')) {
        if ($PSBoundParameters.ContainsKey($key)) { $settings.$key = $PSBoundParameters[$key] }
    }
    Test-Settings $settings
}
$url = "http://127.0.0.1:$($settings.apiPort)"
if ($Action -in @('Simulate','Status')) { Invoke-SliceAction; exit 0 }

if (Test-Port $settings.apiPort) { throw "API port already in use. Check $url/healthz or stop the old API." }
$forward = $null
$api = $null
try {
    if ($settings.service -and !$UseExistingForward) {
        if (Test-Port $settings.pgPort) {
            throw 'DB port is busy. If your own port-forward is already active, run start-oc.cmd -UseExistingForward.'
        }
        if ((Get-OcContext) -ne $settings.context) { throw 'OpenShift context changed. Select the saved project or reconfigure.' }
        $argsOc = @('port-forward','--address=127.0.0.1','-n',$settings.namespace,
                    "service/$($settings.service)","$($settings.pgPort):5432")
        $forward = Start-Process -FilePath 'oc.exe' -ArgumentList $argsOc -NoNewWindow -PassThru
        $deadline = [DateTime]::UtcNow.AddSeconds(25)
        while (!$forward.HasExited -and !(Test-Port $settings.pgPort) -and [DateTime]::UtcNow -lt $deadline) {
            Start-Sleep -Milliseconds 250
        }
        if ($forward.HasExited) { throw 'OpenShift port-forward failed. Check oc login and service.' }
    }
    if (!(Test-Port $settings.pgPort)) { throw "Start oc port-forward on 127.0.0.1:$($settings.pgPort) first." }
    Build-Offline 'api'
    $env:PGDATABASE = $settings.database
    $env:PGUSER = $settings.username
    $env:PGSSLMODE = $settings.sslMode
    $env:PG_DSN = "host=127.0.0.1 port=$($settings.pgPort) search_path=$($settings.schema) connect_timeout=10"
    $env:ORCHESTRATOR = 'noop'
    $env:LISTEN_HOST = '127.0.0.1'
    $env:PORT = "$($settings.apiPort)"
    Write-Host "Database $($settings.database), schema $($settings.schema). Startup creates or updates the application tables."
    if ($settings.passwordDpapi) {
        $secret = ConvertTo-SecureString $settings.passwordDpapi
    } else {
        $secret = Read-Host 'PostgreSQL password' -AsSecureString
    }
    try {
        $env:PGPASSWORD = [Net.NetworkCredential]::new('', $secret).Password
        $api = Start-Process -FilePath $apiExe -NoNewWindow -PassThru
    } finally {
        $env:PGPASSWORD = $null
        $secret.Dispose()
    }
    $deadline = [DateTime]::UtcNow.AddSeconds(45)
    while (!$api.HasExited -and [DateTime]::UtcNow -lt $deadline) {
        if (Test-Port $settings.apiPort) {
            $null = Get-ApiJson 'templates'
            break
        }
        Start-Sleep -Milliseconds 300
    }
    if ($api.HasExited -or !(Test-Port $settings.apiPort)) {
        throw 'API startup failed. Check the error above, oc login, schema, and configure-oc.cmd.'
    }
    Write-Host "LoadTest ready at $url/ - keep this window open. Press Ctrl+C to stop."
    if (!$NoBrowser) {
        try { Start-Process "$url/" } catch { Write-Warning "Open $url/ in your browser." }
    }
    while (!$api.HasExited) {
        if ($forward -and $forward.HasExited) { throw 'Port-forward ended. Check oc login and restart.' }
        Start-Sleep -Milliseconds 500
    }
    if ($api.ExitCode) { throw 'API exited. See the message above.' }
} finally {
    foreach ($child in @($api, $forward)) {
        if ($child -and !$child.HasExited) { Stop-Process -InputObject $child -ErrorAction SilentlyContinue }
    }
}
