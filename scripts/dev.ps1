[CmdletBinding()]
param(
    [ValidateSet('Start', 'Stop')]
    [string]$Action = 'Start',
    [switch]$NoBrowser,
    [ValidateRange(1,65535)]
    [int]$ApiPort = 8080,
    [ValidateRange(1,65535)]
    [int]$PgPort = 15439,
    [guid]$RunId
)

$ErrorActionPreference = 'Stop'
# A .cmd launched from pwsh can pass its PowerShell 7 modules to Windows PowerShell 5.
$env:PSModulePath = "$PSHOME\Modules;$env:PSModulePath"
$project = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $project
$localDir = Join-Path $project '.local'
$dataDir = Join-Path $localDir 'pgdata'
$apiExe = Join-Path $localDir 'bin\api.exe'
$pidFile = Join-Path $localDir 'api.pid'
$url = "http://127.0.0.1:$ApiPort"
$env:PGSERVICE = $null
$env:PGHOSTADDR = $null
$env:PGHOST = '127.0.0.1'
$env:PGPORT = "$PgPort"
$env:PGSSLMODE = 'disable'
$env:PGCONNECT_TIMEOUT = '5'
$env:NO_PROXY = '127.0.0.1,localhost'

# Prefer tools on PATH. These fallback paths only apply to this launcher.
foreach ($dir in @("$env:ProgramFiles\Go\bin", "$env:ProgramFiles\PostgreSQL\15\bin",
                   'G:\software\Go\bin', 'G:\software\PostgreSQL\15.20\bin', 'G:\software\PostgreSQL\15.18\bin')) {
    if (Test-Path -LiteralPath $dir -ErrorAction SilentlyContinue) { $env:Path += ";$dir" }
}

function Build-ProjectBinaries {
    foreach ($file in @('vendor\modules.txt', 'web\dist\index.html')) {
        if (!(Test-Path -LiteralPath (Join-Path $project $file))) {
            throw "Missing $file. Extract the complete offline ZIP before starting."
        }
    }
    foreach ($tool in @('go.exe', 'postgres.exe', 'initdb.exe', 'pg_ctl.exe', 'psql.exe', 'createdb.exe')) {
        if (!(Get-Command $tool -CommandType Application -ErrorAction SilentlyContinue)) {
            throw "Missing $tool. Add the Go and PostgreSQL server bin folders to PATH."
        }
    }
    $env:GOTOOLCHAIN = 'local'
    $env:GOWORK = 'off'
    $env:GOPROXY = 'off'
    $version = & go.exe env GOVERSION
    if ($LASTEXITCODE -ne 0) { throw 'Unable to determine the Go version.' }
    Write-Host "Building LoadTest offline with $version and vendor..."
    & go.exe build -mod=vendor -buildvcs=false -o .local/bin/ ./cmd/api ./cmd/worker
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed. Check the Go version (tested with 1.23.4).' }
}

function Get-ProjectApi {
    if (Test-Path -LiteralPath $pidFile) {
        $proc = Get-Process -Id ([int](Get-Content -LiteralPath $pidFile -Raw)) -ErrorAction SilentlyContinue
        if ($proc -and $proc.Path -eq $apiExe) { return $proc }
    }
}

function Test-ProjectDatabase {
    if (!(Test-Path -LiteralPath "$dataDir\PG_VERSION")) { return $false }
    & pg_ctl.exe -D $dataDir status | Out-Null
    if ($LASTEXITCODE -notin 0, 3) { throw 'Could not check the local PostgreSQL cluster.' }
    return $LASTEXITCODE -eq 0
}

function Stop-ProjectDatabase {
    & pg_ctl.exe -D $dataDir -m fast -w stop
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL did not shut down cleanly.' }
}

function Get-LocalPassword([string]$role) {
    # Windows DPAPI ties the encrypted value to the current Windows account.
    $file = Join-Path $localDir "$role.dpapi"
    if (!(Test-Path -LiteralPath $file)) {
        if (Test-Path -LiteralPath "$dataDir\PG_VERSION") {
            throw "Missing credentials for the existing database: $file"
        }
        $bytes = New-Object byte[] 32
        $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
        try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
        $secret = ConvertTo-SecureString ([Convert]::ToBase64String($bytes)) -AsPlainText -Force
        ConvertFrom-SecureString $secret | Set-Content -LiteralPath $file -Encoding Ascii
    }
    $secure = ConvertTo-SecureString (Get-Content -LiteralPath $file)
    return [System.Net.NetworkCredential]::new($role, $secure).Password
}

function Initialize-ProjectDatabase {
    $env:PGPASSWORD = $null
    $adminPassword = Get-LocalPassword 'loadtest_admin'
    $appPassword = Get-LocalPassword 'loadtest_dev'
    if (!(Test-Path -LiteralPath "$dataDir\PG_VERSION")) {
        Write-Host 'Initializing the private PostgreSQL cluster...'
        $pwFile = [IO.Path]::GetTempFileName()
        try {
            [IO.File]::WriteAllText($pwFile, $adminPassword)
            & initdb.exe -D $dataDir -U loadtest_admin -E UTF8 --locale=C -A scram-sha-256 --pwfile="$pwFile"
            if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL initialization failed.' }
        } finally { Remove-Item -LiteralPath $pwFile }
    }
    if (!(Test-ProjectDatabase)) {
        & pg_ctl.exe -D $dataDir -l "$localDir\postgres.log" -o "-h 127.0.0.1 -p $env:PGPORT" -w start
        if ($LASTEXITCODE -ne 0) { throw "Check $localDir\postgres.log and port $env:PGPORT." }
        $script:startedDatabase = $true
    }

    # Only the bootstrap connection uses the administrator role.
    $env:PGUSER = 'loadtest_admin'
    $env:PGPASSWORD = $adminPassword
    $exists = & psql.exe -X -w -d postgres -Atc "SELECT 1 FROM pg_roles WHERE rolname='loadtest_dev'"
    if ($LASTEXITCODE -ne 0) { throw 'Could not connect to the private database.' }
    if (!$exists) {
        "CREATE ROLE loadtest_dev LOGIN PASSWORD '$appPassword';" | & psql.exe -X -w -v ON_ERROR_STOP=1 -d postgres
        if ($LASTEXITCODE -ne 0) { throw 'Could not create the development role.' }
    }
    $exists = & psql.exe -X -w -d postgres -Atc "SELECT 1 FROM pg_database WHERE datname='loadtest_dev'"
    if ($LASTEXITCODE -ne 0) { throw 'Could not check the development database.' }
    if (!$exists) {
        & createdb.exe -w -O loadtest_dev loadtest_dev
        if ($LASTEXITCODE -ne 0) { throw 'Could not create loadtest_dev.' }
    }
    $env:PGUSER = 'loadtest_dev'
    $env:PGPASSWORD = $appPassword
    $env:PG_DSN = "postgres://loadtest_dev@127.0.0.1:$env:PGPORT/loadtest_dev?sslmode=disable"
}

function Wait-ProjectApi($proc) {
    Add-Type -AssemblyName System.Net.Http
    $handler = [Net.Http.HttpClientHandler]::new()
    $handler.UseProxy = $false
    $client = [Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromSeconds(2)
    try {
        $deadline = [DateTime]::UtcNow.AddSeconds(30)
        while ([DateTime]::UtcNow -lt $deadline -and !$proc.HasExited) {
            try {
                if ($client.GetStringAsync("$url/healthz").GetAwaiter().GetResult() -eq 'ok') {
                    $null = $client.GetStringAsync("$url/api/v1/templates").GetAwaiter().GetResult()
                    if (!$proc.HasExited) { return }
                }
            } catch { Start-Sleep -Milliseconds 300 }
        }
        throw "API unavailable. Check $localDir\api.log and port $ApiPort."
    } finally { $client.Dispose() }
}

function Invoke-LocalSimulation([guid]$id) {
    $env:WORKER_CONFIG = Join-Path $localDir 'worker.json'
    $cfg = @{ apiBaseUrl = $url; workerId = 'local-worker'; runId = $id.ToString(); mode = 'simulate' }
    [IO.File]::WriteAllText($env:WORKER_CONFIG, ($cfg | ConvertTo-Json))
    & "$localDir\bin\worker.exe"
    if ($LASTEXITCODE -ne 0) { throw 'Simulation failed.' }
}

$null = New-Item -ItemType Directory -Path $localDir -Force
$lock = [IO.File]::Open("$localDir\dev.lock", 'OpenOrCreate', 'ReadWrite', 'None')
try {
    $api = Get-ProjectApi
    if ($Action -eq 'Stop') {
        if ($api) {
            Stop-Process -InputObject $api
            if (!$api.WaitForExit(5000)) { throw 'The API did not stop.' }
        }
        if (Test-Path -LiteralPath $pidFile) { Remove-Item -LiteralPath $pidFile }
        if (Test-ProjectDatabase) { Stop-ProjectDatabase }
        Write-Host 'LoadTest stopped. Local data preserved.'
        exit 0
    }

    if (!$api) {
        if ([Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port -contains $ApiPort) {
            throw "Port $ApiPort is already occupied. Choose a different -ApiPort."
        }
        Build-ProjectBinaries
    }
    $startedDatabase = $false
    $startedApi = $false
    try {
        Initialize-ProjectDatabase
        if (!$api) {
            $env:ORCHESTRATOR = 'noop'
            $env:LISTEN_HOST = '127.0.0.1'
            $env:PORT = "$ApiPort"
            $api = Start-Process -FilePath $apiExe -WindowStyle Hidden -PassThru -RedirectStandardError "$localDir\api.log"
            $startedApi = $true
            Set-Content -LiteralPath $pidFile -Value $api.Id -Encoding Ascii
        }
        $env:PGPASSWORD = $null
        Wait-ProjectApi $api
    } catch {
        if ($startedApi -and !$api.HasExited) { Stop-Process -InputObject $api }
        if ($startedDatabase) { Stop-ProjectDatabase }
        throw
    }
    Write-Host "LoadTest ready at $url"
    if ($RunId) { Invoke-LocalSimulation $RunId }
    elseif (!$NoBrowser) { Start-Process $url }
} finally {
    $lock.Dispose()
}
