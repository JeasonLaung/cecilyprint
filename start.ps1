param(
    [ValidateSet('start', 'stop', 'status')]
    [string]$Action = 'start'
)

$ErrorActionPreference = 'Stop'
$rootDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$logDir = Join-Path $rootDir 'logs'
$runDir = Join-Path $rootDir '.run'
$servicesStarted = $false
New-Item -ItemType Directory -Force -Path $logDir, $runDir | Out-Null

function Get-PidFile([string]$Name) { Join-Path $runDir "$Name.pid" }

function Get-ServiceProcess([string]$Name) {
    $file = Get-PidFile $Name
    if (-not (Test-Path -LiteralPath $file)) { return $null }
    $savedPid = 0
    if (-not [int]::TryParse((Get-Content -LiteralPath $file -Raw).Trim(), [ref]$savedPid)) { return $null }
    Get-Process -Id $savedPid -ErrorAction SilentlyContinue
}

function Stop-Service([string]$Name) {
    $process = Get-ServiceProcess $Name
    if ($process) {
        Stop-Process -Id $process.Id -Force
        Write-Host "Stopped $Name (PID $($process.Id))"
    }
    Remove-Item -LiteralPath (Get-PidFile $Name) -Force -ErrorAction SilentlyContinue
}

function Stop-All {
    foreach ($name in @('frontend', 'admin', 'backend')) { Stop-Service $name }
}

function Write-Action([string]$Message) {
    $line = "[$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')] $Message"
    Add-Content -LiteralPath (Join-Path $logDir 'start.log') -Value $line
    Write-Host $line
}

function Clear-Port([int]$Port) {
    $listeners = @(Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -ExpandProperty OwningProcess -Unique)
    if ($listeners.Count -eq 0) { return }
    Write-Action "Stopping listeners on port ${Port}: $($listeners -join ', ')"
    foreach ($listenerPid in $listeners) {
        Stop-Process -Id $listenerPid -Force -ErrorAction SilentlyContinue
    }
    for ($attempt = 0; $attempt -lt 20; $attempt++) {
        if (-not (Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue)) { return }
        Start-Sleep -Milliseconds 250
    }
    throw "Port $Port could not be released."
}

function Install-IfNeeded([string]$Name, [string]$Directory, [string]$EntryPoint, [string]$Log) {
    if (Test-Path -LiteralPath (Join-Path $Directory $EntryPoint)) { return }
    Write-Host "Installing dependencies in $Directory..."
    Add-Content -LiteralPath $Log -Value "`n[$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')] npm ci"
    Push-Location $Directory
    try {
        & npm.cmd ci --cache (Join-Path $runDir 'npm-cache') *>> $Log
        if ($LASTEXITCODE -ne 0) { throw "$Name dependency installation failed. See $Log" }
    } finally { Pop-Location }
}

function Start-Service([string]$Name, [string]$Directory, [string]$Executable, [string[]]$Arguments, [int]$Port = 0) {
    $outputLog = Join-Path $logDir "$Name.log"
    $errorLog = Join-Path $logDir "$Name.error.log"
    Add-Content -LiteralPath (Join-Path $logDir 'start.log') -Value "[$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')] starting $Name"
    $startOptions = @{
        FilePath = $Executable
        WorkingDirectory = $Directory
        RedirectStandardOutput = $outputLog
        RedirectStandardError = $errorLog
        PassThru = $true
        WindowStyle = 'Hidden'
    }
    if ($Arguments.Count -gt 0) { $startOptions.ArgumentList = $Arguments }
    $process = Start-Process @startOptions
    Set-Content -LiteralPath (Get-PidFile $Name) -Value $process.Id
    if ($Port -gt 0) {
        for ($attempt = 0; $attempt -lt 40; $attempt++) {
            $listenerPid = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue |
                Select-Object -ExpandProperty OwningProcess -First 1
            if ($listenerPid) {
                Set-Content -LiteralPath (Get-PidFile $Name) -Value $listenerPid
                return
            }
            Start-Sleep -Milliseconds 250
        }
        throw "$Name failed to listen on port $Port. See $outputLog and $errorLog"
    }
    Start-Sleep -Seconds 2
    if (-not (Get-ServiceProcess $Name)) {
        throw "$Name failed to start. See $outputLog and $errorLog"
    }
}

try {
    switch ($Action) {
        'stop' { Stop-All; exit 0 }
        'status' {
            foreach ($name in @('backend', 'admin', 'frontend')) {
                $process = Get-ServiceProcess $name
                if ($process) { Write-Host "$name running (PID $($process.Id))" }
                else { Write-Host "$name stopped" }
            }
            exit 0
        }
    }

    $envFile = Join-Path $rootDir 'backend\.env'
    if (-not (Test-Path -LiteralPath $envFile) -and -not $env:MYSQL_DSN) {
        throw 'Missing backend/.env (or MYSQL_DSN in the environment). Configure it from backend/.env.example first.'
    }
    foreach ($command in @('go.exe', 'npm.cmd', 'node.exe', 'Get-NetTCPConnection')) {
        if (-not (Get-Command $command -ErrorAction SilentlyContinue)) { throw "Missing command: $command" }
    }

    $backendPort = if ($env:APP_PORT) { $env:APP_PORT } else { $null }
    if (-not $backendPort -and (Test-Path -LiteralPath $envFile)) {
        $portLine = Get-Content -LiteralPath $envFile | Where-Object { $_ -match '^APP_PORT=' } | Select-Object -First 1
        if ($portLine) { $backendPort = ($portLine -split '=', 2)[1].Trim() }
    }
    if (-not $backendPort) { $backendPort = '8070' }
    $portNumber = 0
    if (-not [int]::TryParse($backendPort, [ref]$portNumber) -or $portNumber -lt 1 -or $portNumber -gt 65535) {
        throw "Invalid APP_PORT: $backendPort"
    }

    $adminDir = Join-Path $rootDir 'backend\web'
    $frontendDir = Join-Path $rootDir 'frontend'
    $backendDir = Join-Path $rootDir 'backend'
    Install-IfNeeded 'admin' $adminDir 'node_modules\vite\bin\vite.js' (Join-Path $logDir 'admin-install.log')
    Install-IfNeeded 'frontend' $frontendDir 'node_modules\astro\bin\astro.mjs' (Join-Path $logDir 'frontend-install.log')

    $buildLog = Join-Path $logDir 'backend-build.log'
    Add-Content -LiteralPath $buildLog -Value "`n[$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')] go build"
    $env:GOCACHE = Join-Path $runDir 'go-cache'
    New-Item -ItemType Directory -Force -Path $env:GOCACHE | Out-Null
    Push-Location $backendDir
    try {
        & go.exe build -o (Join-Path $runDir 'backend-server.next.exe') ./cmd/server *>> $buildLog
        if ($LASTEXITCODE -ne 0) { throw "Backend build failed. See $buildLog" }
    } finally { Pop-Location }

    Stop-All
    foreach ($port in @($portNumber, 5900, 4900) | Select-Object -Unique) { Clear-Port $port }
    $backendExe = Join-Path $runDir 'backend-server.exe'
    Move-Item -LiteralPath (Join-Path $runDir 'backend-server.next.exe') -Destination $backendExe -Force

    $nodeExe = (Get-Command node.exe).Source
    $env:PUBLIC_API_BASE = "http://127.0.0.1:$portNumber"
    $servicesStarted = $true
    Start-Service 'backend' $backendDir $backendExe @()
    Start-Service 'admin' $adminDir $nodeExe @('.\node_modules\vite\bin\vite.js', '--host', '127.0.0.1', '--port', '5900', '--strictPort')
    Start-Service 'frontend' $frontendDir $nodeExe @('.\node_modules\astro\bin\astro.mjs', 'dev', '--host', '127.0.0.1', '--port', '4900', '--strictPort') 4900

    Write-Host "Started: backend http://127.0.0.1:$portNumber, admin http://127.0.0.1:5900, frontend http://127.0.0.1:4900"
    Write-Host "Logs: $logDir"
    Write-Host 'Use start.bat status or start.bat stop to manage these processes.'
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    if ($servicesStarted) { Stop-All }
    exit 1
}
