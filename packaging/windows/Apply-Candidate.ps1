# Apply both archives from a local QA candidate to an existing Windows client.
[CmdletBinding()]
param(
    [string]$Prefix = (Join-Path $env:LOCALAPPDATA 'AzerMindClient'),
    [string]$WowRoot,
    [switch]$NoStart
)
$ErrorActionPreference = 'Stop'
$Prefix = (Get-Item -LiteralPath $Prefix -ErrorAction Stop).FullName
$cfg = Get-Content -LiteralPath (Join-Path $Prefix 'bridge/config.json') -Raw -Encoding UTF8 | ConvertFrom-Json
$addons = (Get-Item -LiteralPath $cfg.addonDir).FullName
if ($WowRoot -and (Get-Item -LiteralPath (Join-Path $WowRoot 'Interface/AddOns')).FullName -ne $addons) {
    throw 'The selected WoW directory differs from the client configuration. Specify its matching -Prefix.'
}
$game = Split-Path -Parent (Split-Path -Parent $addons)
if (!(Test-Path -LiteralPath (Join-Path $addons 'AzerMind/AzerMind.toc')) -or !(Get-ChildItem -LiteralPath $game -File -Filter 'Wow*.exe')) {
    throw 'An existing WoW installation with AzerMind is required.'
}
$blocking = @(Get-Process -Name 'Wow*','AzerMind','AzerMindTray' -ErrorAction SilentlyContinue | Where-Object {
    $_.Path -and ($_.Path.StartsWith($game + '\', [StringComparison]::OrdinalIgnoreCase) -or $_.Path.StartsWith($Prefix + '\', [StringComparison]::OrdinalIgnoreCase))
})
if ($blocking.Count) {
    $details = foreach ($p in $blocking) {
        $action = if ($p.Path.StartsWith($game + '\', [StringComparison]::OrdinalIgnoreCase)) { 'Exit the game normally.' } else { 'Choose Exit from the AzerMind tray menu, or press Ctrl+C in its console if started manually.' }
        '{0}.exe (PID {1}): {2}' -f $p.ProcessName,$p.Id,$action
    }
    throw ("Update paused before changing files. Close the listed processes and retry.`n" + ($details -join "`n"))
}
$manifest = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'candidate.json') -Raw -Encoding UTF8 | ConvertFrom-Json
function VerifiedAsset($filename, $expected) {
    if (!$filename -or $filename -ne [IO.Path]::GetFileName($filename) -or $expected -notmatch '^[a-f0-9]{64}$') { throw 'Invalid local candidate manifest' }
    $file = Join-Path $PSScriptRoot $filename
    if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $expected) { throw "SHA-256 mismatch for $filename" }
    return $file
}
$manager = VerifiedAsset 'Client.ps1' $manifest.managerSHA256
$clientZip = VerifiedAsset $manifest.client $manifest.clientSHA256
$addonZip = VerifiedAsset $manifest.addon $manifest.addonSHA256
$stage = [IO.Directory]::CreateDirectory((Join-Path $env:TEMP ('azermind-qa-' + [Guid]::NewGuid().ToString('N')))).FullName
$backup = Join-Path $Prefix ('qa-backups/' + [Guid]::NewGuid().ToString('N'))
$changed = New-Object 'Collections.Generic.List[object]'
$catalogApplied = $false
$activeBefore = (Get-Content -LiteralPath (Join-Path $Prefix 'active.json') -Raw | ConvertFrom-Json).current
$updatedClient = $false
$lock = $null
try {
    $lock = [IO.File]::Open((Join-Path $Prefix 'qa-update.lock'), 'OpenOrCreate', 'ReadWrite', 'None')
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::ExtractToDirectory($addonZip,$stage)
    $catalogChanged = $false
    foreach ($source in (Get-ChildItem -LiteralPath $stage -File -Recurse)) {
        $relative = $source.FullName.Substring($stage.Length + 1)
        if ($relative -eq 'AzerMind\Inbox.lua') { continue }
        if ($relative -notmatch '^AzerMind(_Data(?:_(ItemDetails|QuestDetails|World))?)?\\') { throw "Unexpected addon path: $relative" }
        $target = Join-Path $addons $relative
        # Reject directory junctions or linked files below the configured AddOns root.
        $probe = $target
        while ($probe -ne $addons) {
            if ([IO.File]::Exists($probe) -or [IO.Directory]::Exists($probe)) {
                if (([IO.File]::GetAttributes($probe) -band [IO.FileAttributes]::ReparsePoint) -ne 0) { throw "Linked addon path: $relative" }
            }
            $probe = Split-Path -Parent $probe
        }
        if ([IO.File]::Exists($target) -and (Get-FileHash -LiteralPath $target).Hash -eq (Get-FileHash -LiteralPath $source.FullName).Hash) { continue }
        if ($relative.StartsWith('AzerMind_Data', [StringComparison]::OrdinalIgnoreCase)) { $catalogChanged = $true; continue }
        $prior = Join-Path $backup $relative
        if ([IO.File]::Exists($target)) {
            [void][IO.Directory]::CreateDirectory((Split-Path -Parent $prior))
            [IO.File]::Copy($target,$prior)
        }
        $changed.Add([pscustomobject]@{Target=$target;Backup=$prior;Source=$source.FullName;Applied=$false})
    }
    foreach ($change in $changed) {
        [void][IO.Directory]::CreateDirectory((Split-Path -Parent $change.Target))
        $temp = $change.Target + '.' + [Guid]::NewGuid().ToString('N') + '.tmp'
        try {
            [IO.File]::Copy($change.Source,$temp)
            if ([IO.File]::Exists($change.Target)) {
                [IO.File]::Replace($temp,$change.Target,$temp + '.previous')
                [IO.File]::Delete($temp + '.previous')
            }
            else { [IO.File]::Move($temp,$change.Target) }
            $change.Applied = $true
        } finally { [IO.File]::Delete($temp) }
    }
    & $manager Update -Prefix $Prefix -Archive $clientZip -SHA256 $manifest.clientSHA256
    $updatedClient = $activeBefore -ne $manifest.clientSHA256
    if ($catalogChanged) {
        & $manager CatalogUpdate -Prefix $Prefix -Archive $addonZip -SHA256 $manifest.addonSHA256
        $catalogApplied = $true
    }
    & $manager Doctor -Prefix $Prefix
} catch {
    if ($catalogApplied) { & $manager CatalogRollback -Prefix $Prefix }
    if ($updatedClient) { & $manager Rollback -Prefix $Prefix }
    foreach ($change in $changed) {
        if (!$change.Applied) { continue }
        if ([IO.File]::Exists($change.Backup)) { [IO.File]::Copy($change.Backup,$change.Target,$true) }
        else { [IO.File]::Delete($change.Target) }
    }
    throw
} finally {
    if ($lock) { $lock.Dispose() }
    if ((Split-Path -Parent ([IO.Path]::GetFullPath($stage))) -ne ([IO.Path]::GetFullPath($env:TEMP)).TrimEnd('\')) { throw 'Unexpected QA staging path' }
    Remove-Item -LiteralPath $stage -Recurse -Force
}
Write-Output "Applied the client and verified the addon at $addons."
if ([IO.Directory]::Exists($backup)) { Write-Output "Previous addon files: $backup" }
if (!$NoStart) { & $manager Start -Prefix $Prefix }
