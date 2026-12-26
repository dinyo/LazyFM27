param([string]$GamePath, [string]$Output, [string]$Tools, [switch]$Probe, [switch]$ProbeTransferValue)
$ErrorActionPreference = 'Stop'
$bep = Join-Path $GamePath 'BepInEx'
$module = Join-Path $GamePath 'fm_Data\Plugins\x86_64\game_plugin.dll'
if (!(Test-Path $module)) { throw 'Build requires the FM 27.2.1 game_plugin.dll.' }
$gameVersion = (Get-Item $module).VersionInfo.FileVersion
$gameHash = (Get-FileHash $module -Algorithm SHA256).Hash
if ($gameVersion -ne '27.2.1' -or $gameHash -ne '56F41570FC37EF339E31FA95646B5247C1C3D7FE2AEA69F701A43D17783EB0E5') {
    throw 'Build requires verified FM 27.2.1 game binaries and matching BepInEx interop assemblies.'
}
if (!(Test-Path "$bep\interop\FM.UI.dll")) { throw 'Build requires FM 27.2.1 BepInEx interop assemblies.' }
$csc = "$Tools\roslyn-4.12\tasks\net472\csc.exe"
if (!(Test-Path $csc)) {
    $zip = "$Tools\roslyn-4.12.zip"
    Invoke-WebRequest -UseBasicParsing 'https://api.nuget.org/v3-flatcontainer/microsoft.net.compilers.toolset/4.12.0/microsoft.net.compilers.toolset.4.12.0.nupkg' -OutFile $zip
    if ((Get-FileHash $zip).Hash -ne 'FE24EF31A6FFCB7C49383D2FD362763DEE291AD9B9D98CC0C19EF80203B99EBC') { throw 'Compiler checksum mismatch.' }
    Expand-Archive $zip "$Tools\roslyn-4.12"
}
$refs = @(
    "/r:$bep\core\MonoMod.RuntimeDetour.dll"
    "/r:$GamePath\dotnet\System.Collections.NonGeneric.dll"
    foreach ($n in 'System.Diagnostics.Process','System.Runtime.InteropServices','System.Security.Cryptography.Algorithms','System.Security.Cryptography.Primitives','System.ComponentModel.Primitives') { "/r:$GamePath\dotnet\$n.dll" }
    "/r:$GamePath\dotnet\System.Diagnostics.FileVersionInfo.dll"
    foreach ($n in 'System.Private.CoreLib','System.Runtime','netstandard','System.Collections','System.IO.FileSystem','System.Reflection') { "/r:$GamePath\dotnet\$n.dll" }
    foreach ($n in 'BepInEx.Core','BepInEx.Unity.IL2CPP','0Harmony','Il2CppInterop.Runtime') { "/r:$bep\core\$n.dll" }
    foreach ($n in 'FM.UI','SI.Core','SI.Interop','SI.Bindable','SI.Bindable.Reference.Core','Il2Cppmscorlib','UnityEngine.CoreModule') { "/r:$bep\interop\$n.dll" }
)
if ($Probe) {
    & $csc /nologo /noconfig /nostdlib /deterministic /optimize /target:library "/out:$Output" @refs "$PSScriptRoot\ScoutProbe.cs"
} elseif ($ProbeTransferValue) {
    $extra = "/r:$GamePath\dotnet\System.Threading.dll"
    $refs += "/r:$bep\interop\FM.GamePlugin.dll"
    $refs += "/r:$bep\interop\UnityEngine.CoreModule.dll"
    & $csc /nologo /noconfig /nostdlib /deterministic /optimize /target:library "/out:$Output" @refs $extra "$PSScriptRoot\DebugTransferValueProbe.cs" "$PSScriptRoot\DebugTransferValueProbePlugin.cs"
} else {
    $reader = (Get-ChildItem "$PSScriptRoot\Reader\*.cs").FullName
    $reader += "$PSScriptRoot\LineupProbe.cs"
    $reader += "$PSScriptRoot\GameShortlist.cs"
    $reader += "$PSScriptRoot\PlayerScreen.cs"
    $reader += "$PSScriptRoot\Training.cs"
    $reader += "$PSScriptRoot\BestXI.cs"
    $refs += "/r:$bep\interop\UnityEngine.UIElementsModule.dll"
    $reader += "$PSScriptRoot\GameTactic.cs"
    $reader += "$PSScriptRoot\Availability.cs"
    $reader += "$PSScriptRoot\Interest.cs"
    $refs += "/r:$bep\interop\FM.GamePlugin.dll"
    $refs += "/r:$GamePath\dotnet\Microsoft.Win32.Primitives.dll"
    $extra = foreach ($n in 'System.IO.Pipes','System.Linq','System.Threading','System.Threading.Tasks.Parallel','System.Collections.Concurrent','System.Memory','System.Text.RegularExpressions','System.Text.Encoding.Extensions','System.Runtime.Extensions') { "/r:$GamePath\dotnet\$n.dll" }
    & $csc /nologo /noconfig /nostdlib /deterministic /optimize /unsafe /target:library "/out:$Output" @refs @extra @reader "$PSScriptRoot\Scout.cs" "$PSScriptRoot\Plugin.cs" "$PSScriptRoot\HolidayCredit.cs" "$PSScriptRoot\PressConferenceCredit.cs" "$PSScriptRoot\SelectionProbe.cs" "$PSScriptRoot\PlayingTimeHappiness.cs" "$PSScriptRoot\DebugTransferValueProbe.cs"
}
if ($LASTEXITCODE) { throw 'LazyFM27 plugin compilation failed.' }
