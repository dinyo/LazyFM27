param([Parameter(Mandatory = $true)][string]$ProjectRoot)
$ErrorActionPreference = 'Stop'

$source = Join-Path $ProjectRoot 'src'
$tools = Join-Path $ProjectRoot '.tools'
$outputDir = Join-Path $source 'build\bin'
$plugin = Join-Path $outputDir 'LazyFM27.dll'
New-Item $outputDir -ItemType Directory -Force | Out-Null
# Prefer the folder saved by the app; fall back to Steam auto-detection.
$gamePathFile = Join-Path $env:LOCALAPPDATA 'LazyFM27\last-game-folder.txt'
$gamePath = ''
if (Test-Path $gamePathFile) { $gamePath = (Get-Content -LiteralPath $gamePathFile -Raw).Trim() }
if (!$gamePath -or !(Test-Path (Join-Path $gamePath 'fm_Data\Plugins\x86_64\game_plugin.dll'))) {
    $gamePath = ''
    foreach ($key in 'HKCU:\Software\Valve\Steam', 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam') {
        try {
            $p = (Get-ItemProperty -Path $key -ErrorAction Stop).SteamPath
            $candidate = if ($p) { Join-Path $p 'steamapps\common\Football Manager 27' }
            if ($candidate -and (Test-Path (Join-Path $candidate 'fm_Data\Plugins\x86_64\game_plugin.dll'))) { $gamePath = $candidate; break }
        } catch {}
    }
}
if (!$gamePath) { throw 'FM 27 folder not found. Open the app and select FM 27 first.' }
& (Join-Path $source 'plugin\build.ps1') -GamePath $gamePath -Output $plugin -Tools $tools
if ($LASTEXITCODE) {
    throw 'Development plugin build failed.'
}
if (!(Test-Path $plugin)) {
    throw "Development plugin was not created at $plugin"
}
(Get-FileHash -LiteralPath $plugin -Algorithm SHA256).Hash
