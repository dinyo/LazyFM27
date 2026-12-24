param([switch]$Fast, [string]$GamePath)
$ErrorActionPreference = 'Stop'
$source = Join-Path $PSScriptRoot 'src'
$tools = Join-Path $PSScriptRoot '.tools'
$output = if ($Fast) { 'dist\fast\LazyFM27' } else { 'dist\LazyFM27' }
$output = Join-Path $PSScriptRoot $output
$go = Join-Path $tools 'go\bin\go.exe'
if (!(Test-Path $go)) { $go = (Get-Command go -ErrorAction Stop).Source }
$env:GOPATH = Join-Path $tools 'gopath'
$env:GOCACHE = Join-Path $tools 'gocache'
$env:GOBIN = Join-Path $tools 'bin'
$rsrc = Join-Path $env:GOBIN 'go-winres.exe'
if (!(Test-Path $rsrc)) {
    & $go install github.com/tc-hib/go-winres@v0.3.1
    if ($LASTEXITCODE) { throw 'Icon tooling failed.' }
}
# Wails loads the window icon from RT_GROUP_ICON ID 3.
& $rsrc make --arch amd64 --in "$source\winres.json" --out "$source\icon"
if ($LASTEXITCODE) { throw 'Windows resource embedding failed.' }

Push-Location (Join-Path $source 'frontend')
try {
    if (!(Test-Path 'node_modules\.bin\vite.cmd')) {
        npm.cmd ci
        if ($LASTEXITCODE) { throw 'Frontend dependency installation failed.' }
    }
    npm.cmd run build:wails
    if ($LASTEXITCODE) { throw 'Frontend build failed.' }
} finally {
    Pop-Location
}

New-Item $output -ItemType Directory -Force | Out-Null
$exe = Join-Path $output 'LazyFM27.exe'
$flags = if ($Fast) { '-H windowsgui' } else { '-H windowsgui -s -w' }
if (!$GamePath) {
    $GamePath = (Get-Content "$env:LOCALAPPDATA\FM27HolidayCredit\last-game-folder.txt" -Raw).Trim()
}
$plugin = Join-Path $output 'LazyFM27.dll'
& "$source\plugin\build.ps1" -GamePath $GamePath -Output $plugin -Tools $tools
$flags += " -X main.pluginSHA256=$((Get-FileHash $plugin).Hash)"
if ($Fast) { $flags += ' -X main.allowUnverifiedPluginReplace=true' }
Push-Location $source
try {
    & $go build -tags production -ldflags $flags -o $exe .
    if ($LASTEXITCODE) { throw 'Wails build failed.' }
} finally {
    Pop-Location
}
Write-Host "Built $exe"
Compress-Archive -Path $exe,$plugin -DestinationPath (Join-Path (Split-Path $output) 'LazyFM27.zip') -Force
