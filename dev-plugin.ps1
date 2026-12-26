param([Parameter(Mandatory = $true)][string]$ProjectRoot)
$ErrorActionPreference = 'Stop'

$gamePathFile = Join-Path $env:LOCALAPPDATA 'FM27HolidayCredit\last-game-folder.txt'
if (!(Test-Path $gamePathFile)) {
    throw 'Game folder is not configured. Open the release app and select FM 27 first.'
}

$source = Join-Path $ProjectRoot 'src'
$tools = Join-Path $ProjectRoot '.tools'
$outputDir = Join-Path $source 'build\bin'
$plugin = Join-Path $outputDir 'LazyFM27.dll'
New-Item $outputDir -ItemType Directory -Force | Out-Null
$gamePath = (Get-Content -LiteralPath $gamePathFile -Raw).Trim()
& (Join-Path $source 'plugin\build.ps1') -GamePath $gamePath -Output $plugin -Tools $tools
if ($LASTEXITCODE) {
    throw 'Development plugin build failed.'
}
if (!(Test-Path $plugin)) {
    throw "Development plugin was not created at $plugin"
}
(Get-FileHash -LiteralPath $plugin -Algorithm SHA256).Hash
