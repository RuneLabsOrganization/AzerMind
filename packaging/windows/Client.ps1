<#
.SYNOPSIS
Installs or manages a local AzerMind Windows client. Install the AzerMind addon
in WoW first. Obtain the expected archive SHA-256 from a trusted release source.
Setup never executes a provider, opens WoW or modifies SavedVariables.
#>
[CmdletBinding()]
param(
    [Parameter(Position=0,Mandatory)][ValidateSet('Install','Update','Rollback','Start','Doctor','EnableStartup','DisableStartup','CatalogUpdate','CatalogRollback','CatalogRecover')][string]$Action,
    [string]$Prefix = (Join-Path $env:LOCALAPPDATA 'AzerMindClient'),
    [string]$Archive, [string]$SHA256, [string]$Wow, [string]$Account,
    [string]$Project, [ValidateSet('claude','codex','grok','agy','hermes')][string]$Agent,
    [string]$ProviderPath
)
$ErrorActionPreference = 'Stop'
# Resolve user paths against the caller's PowerShell location before using .NET I/O.
$paths = $ExecutionContext.SessionState.Path
$Prefix = $paths.GetUnresolvedProviderPathFromPSPath($Prefix)
if ($Archive) { $Archive = $paths.GetUnresolvedProviderPathFromPSPath($Archive) }
if ($Wow) { $Wow = $paths.GetUnresolvedProviderPathFromPSPath($Wow) }
if ($Project) { $Project = $paths.GetUnresolvedProviderPathFromPSPath($Project) }
if ($ProviderPath) { $ProviderPath = $paths.GetUnresolvedProviderPathFromPSPath($ProviderPath) }
$versions = Join-Path $Prefix 'versions'
$data = Join-Path $Prefix 'bridge'
$config = Join-Path $data 'config.json'
$pointer = Join-Path $Prefix 'active.json'
$manager = Join-Path $Prefix 'Client.ps1'
$assets = @('AzerMind.exe','AzerMindTray.exe','capture.ps1','config.example.json','WOW-ADDON-PRIMER.md','LICENSE')
$encoding = New-Object Text.UTF8Encoding($false)
Add-Type -AssemblyName System.IO.Compression.FileSystem
Add-Type -AssemblyName System.IO.Compression

function Write-Atomic($file, $content) {
    $temp = Join-Path (Split-Path -Parent $file) ([guid]::NewGuid().ToString('N') + '.tmp')
    try {
        [IO.File]::WriteAllText($temp, $content, $encoding)
        if ([IO.File]::Exists($file)) {
            # Same volume replaces the entire old file in one operation.
            [IO.File]::Replace($temp, $file, $temp + '.old')
            [IO.File]::Delete($temp + '.old')
        } else { [IO.File]::Move($temp, $file) }
    } finally { [IO.File]::Delete($temp) }
}
function Read-Active {
    if ([IO.File]::Exists($pointer)) {
        $saved = [IO.File]::ReadAllText($pointer) | ConvertFrom-Json
        if ($saved.schema -ne 1 -or $saved.current -notmatch '^[a-f0-9]{64}$' -or
            ($saved.previous -and $saved.previous -notmatch '^[a-f0-9]{64}$')) { throw 'Invalid active release record' }
        return $saved
    }
    return [pscustomobject]@{schema=1;current='';previous=''}
}
function Set-Active($current, $previous) {
    Write-Atomic $pointer (([ordered]@{ schema=1;current=$current;previous=$previous } | ConvertTo-Json) + "`n")
}
# The manager only runs the verified client with these fixed commands. Capture
# its output explicitly, including when invoked from a GUI PowerShell host.
function Invoke-Client($release, [string[]]$arguments) {
    $start = New-Object Diagnostics.ProcessStartInfo
    $start.FileName = Join-Path $release 'AzerMind.exe'
    $start.WorkingDirectory = $Prefix
    $start.Arguments = ($arguments | ForEach-Object { '"' + $_ + '"' }) -join ' '
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $child = [Diagnostics.Process]::Start($start)
    try {
        $stdout = $child.StandardOutput.ReadToEndAsync()
        $stderr = $child.StandardError.ReadToEndAsync()
        $child.WaitForExit()
        $lines = $stdout.GetAwaiter().GetResult().Trim()
        $reason = $stderr.GetAwaiter().GetResult().Trim()
        if ($lines) { Write-Output $lines }
        if ($child.ExitCode -ne 0) {
            if ($reason -match '^Catalog check: [^\r\n\\/]{1,240}$') { throw $reason }
            throw "Client check failed (exit $($child.ExitCode))."
        }
    } finally { $child.Dispose() }
}
function Test-ClientImage($release) {
    $report = Invoke-Client $release @('version')
    if ("$report" -notlike 'AzerMind Go client *windows/amd64') {
        throw 'Candidate client did not pass its startup check'
    }
}
function Read-Archive($zipFile, $expected, $dir, [bool]$extract) {
    $stream = [IO.File]::OpenRead($zipFile)
    try {
        if ($stream.Length -gt 160MB -or (Get-FileHash -InputStream $stream -Algorithm SHA256).Hash -ne $expected) {
            throw 'Client archive digest or size mismatch'
        }
        $stream.Position = 0
        $zip = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Read, $true)
        try {
            if ($zip.Entries.Count -ne $assets.Count) { throw 'Unexpected number of package files' }
            if (-not $extract) {
                $members = @(Get-ChildItem -LiteralPath $dir -Force)
                if ($members.Count -ne $assets.Count + 1) { throw 'Unexpected files in the installed client directory' }
                foreach ($member in $members) {
                    if ($member.PSIsContainer -or ($member.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
                        ($member.Name -cne 'release.zip' -and $assets -cnotcontains $member.Name)) {
                        throw 'Unexpected file in the installed client directory'
                    }
                }
            }
            $seen = @{}
            foreach ($entry in $zip.Entries) {
                if ($assets -cnotcontains $entry.FullName -or $seen.ContainsKey($entry.FullName) -or
                    $entry.Length -le 0 -or $entry.Length -gt 64MB) { throw 'Invalid package entry' }
                $seen[$entry.FullName] = $true
                $destination = Join-Path $dir $entry.FullName
                $source = $entry.Open()
                try {
                    if ($extract) {
                        $out = [IO.File]::Open($destination, [IO.FileMode]::CreateNew)
                        try { $source.CopyTo($out) } finally { $out.Dispose() }
                    } elseif ((Get-FileHash -InputStream $source).Hash -ne (Get-FileHash -LiteralPath $destination).Hash) {
                        throw 'Installed client differs from the verified archive'
                    }
                } finally { $source.Dispose() }
            }
        } finally { $zip.Dispose() }
    } finally { $stream.Dispose() }
}
function Stage-Release($sourceFile, $digest) {
    $dest = Join-Path $versions $digest
    if ([IO.Directory]::Exists($dest)) {
        if ((Get-FileHash -LiteralPath $sourceFile).Hash -ne $digest) { throw 'Client archive digest mismatch' }
        Read-Archive (Join-Path $dest 'release.zip') $digest $dest $false
        return $dest
    }
    $stage = Join-Path $versions ('.candidate-' + [guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($stage)
    try {
        $copy = Join-Path $stage 'release.zip'
        [IO.File]::Copy($sourceFile, $copy)
        Read-Archive $copy $digest $stage $true
        [IO.Directory]::Move($stage, $dest)
        return $dest
    } finally {
        if ([IO.Directory]::Exists($stage)) {
            if ((Split-Path -Parent ([IO.Path]::GetFullPath($stage))) -ne $versions) { throw 'Unexpected staging path' }
            Remove-Item -LiteralPath $stage -Recurse -Force
        }
    }
}
function Get-Wow {
    if ($Wow) { $candidates = @($Wow) }
    else {
        $candidates = foreach ($root in @(${env:ProgramFiles(x86)}, $env:ProgramFiles,'C:\Games','D:\Games','E:\Games')) {
            if ($root) { foreach ($name in @('World of Warcraft','Battle.net\World of Warcraft')) {
                [IO.Path]::Combine($root, $name, '_forever_')
            } }
        }
    }
    foreach ($path in $candidates) {
        if ([IO.Directory]::Exists([IO.Path]::Combine($path, 'Interface')) -and
            @(Get-ChildItem -LiteralPath $path -File -Filter 'Wow*.exe').Count) { return $path }
    }
    throw 'Could not find WoW Forever. Supply -Wow with the game client directory.'
}
function Prepare-Config($release) {
    if ([IO.File]::Exists($config)) {
        $existing = [IO.File]::ReadAllText($config) | ConvertFrom-Json
        $changed = ($Wow -and (Join-Path $Wow 'Interface\AddOns') -ne $existing.addonDir) -or
            ($Project -and $Project -ne $existing.defaultCwd) -or
            ($Agent -and $Agent -ne $existing.agent) -or
            ($ProviderPath -and $ProviderPath -ne $existing.agents.($existing.agent).path)
        if ($Account) {
            $clientDir = Split-Path -Parent (Split-Path -Parent $existing.addonDir)
            $changed = $changed -or (Join-Path $clientDir ("WTF\Account\$Account\SavedVariables\AzerMind.lua")) -ne $existing.savedVariablesFile
        }
        if ($changed) { throw 'Config already exists with different settings. Edit bridge/config.json to change them.' }
        if ($Action -eq 'Install') {
            Invoke-Client $release @('--config', $config, '--install-slots')
        }
        return
    }
    $client = Get-Wow
    $addonDir = Join-Path $client 'Interface\AddOns'
    if (-not [IO.File]::Exists((Join-Path $addonDir 'AzerMind\AzerMind.toc'))) {
        throw 'Install the AzerMind addon package in this WoW client before installing the companion.'
    }
    $accountsDir = Join-Path $client 'WTF\Account'
    $accounts = @()
    if ([IO.Directory]::Exists($accountsDir)) {
        $accounts = @(Get-ChildItem -LiteralPath $accountsDir -Directory | Where-Object Name -ne 'SavedVariables' | ForEach-Object Name)
    }
    if ($Account -and $accounts -notcontains $Account) { throw 'Selected account was not found in the game client.' }
    if (-not $Account -and $accounts.Count -gt 1) { throw 'Multiple WoW accounts found. Choose one with -Account.' }
    if (-not $Account -and $accounts.Count -eq 1) { $Account = $accounts[0] }
    $cfg = [IO.File]::ReadAllText((Join-Path $release 'config.example.json')) | ConvertFrom-Json
    $cfg.addonDir = $addonDir
    $cfg.inboxFile = Join-Path $addonDir 'AzerMind\Inbox.lua'
    $cfg.savedVariablesFile = ''
    if ($Account) { $cfg.savedVariablesFile = Join-Path $accountsDir ($Account + '\SavedVariables\AzerMind.lua') }
    $cfg.capture.processName = (Get-ChildItem -LiteralPath $client -File -Filter 'Wow*.exe' | Sort-Object @{Expression={$_.Name -ne 'Wow.exe'}},Name | Select-Object -First 1).BaseName
    if ($Project) {
        $cfg.defaultCwd = $Project
        if (-not [IO.Directory]::Exists($cfg.defaultCwd)) { throw 'Selected project directory does not exist' }
    } else { $cfg.defaultCwd = [IO.Directory]::CreateDirectory((Join-Path $Prefix 'workspace')).FullName }
    if ($Agent) { $cfg.agent = $Agent }
    if ($ProviderPath) {
        $p = (Get-Item -LiteralPath $ProviderPath).FullName
        if (-not [IO.File]::Exists($p)) { throw 'Provider executable not found' }
        $cfg.agents.($cfg.agent).path = $p
    }
    # Only publish config after slots have been installed with this candidate.
    $pending = Join-Path $data ([guid]::NewGuid().ToString('N') + '.json')
    try {
        [IO.File]::WriteAllText($pending, ($cfg | ConvertTo-Json -Depth 32), $encoding)
        Invoke-Client $release @('--config', $pending, '--install-slots')
        [IO.File]::Move($pending, $config)
    } finally { [IO.File]::Delete($pending) }
}

if ($Action -eq 'Install') { [void][IO.Directory]::CreateDirectory($Prefix) }
if (-not [IO.Directory]::Exists($Prefix)) { throw 'Install the client first' }
# FileShare.None covers simultaneous management operations; a stopped process
# releases the handle automatically, so an old lock file never blocks recovery.
$lock = [IO.File]::Open((Join-Path $Prefix 'manager.lock'), 'OpenOrCreate', 'ReadWrite', 'None')
try {
    $active = Read-Active
    if ($Action -in @('Install','Update')) {
        if ($Action -eq 'Update' -and -not $active.current) { throw 'Install the client before updating' }
        if (-not $Archive -or $SHA256 -notmatch '^[a-f0-9A-F]{64}$') { throw 'Supply -Archive and its trusted -SHA256' }
        [void][IO.Directory]::CreateDirectory($versions)
        [void][IO.Directory]::CreateDirectory($data)
        $digest = $SHA256.ToLowerInvariant()
        $release = Stage-Release $Archive $digest
        Test-ClientImage $release
        Prepare-Config $release
        if ([IO.Path]::GetFullPath($PSCommandPath) -ne $manager) {
            $copy = Join-Path $Prefix ([guid]::NewGuid().ToString('N') + '.ps1')
            [IO.File]::Copy($PSCommandPath, $copy)
            try {
                if ([IO.File]::Exists($manager)) {
                    [IO.File]::Replace($copy, $manager, $copy + '.old')
                    [IO.File]::Delete($copy + '.old')
                } else { [IO.File]::Move($copy, $manager) }
            } finally { [IO.File]::Delete($copy) }
        }
        if ($active.current -ne $digest) { Set-Active $digest $active.current }
        Write-Output 'Client ready. Use Start to launch or Doctor to check providers.'
        return
    }
    if (-not $active.current) { throw 'Install the client first' }
    if ($Action -eq 'Rollback') {
        if (-not $active.previous) { throw 'No previous version is available' }
        $previous = Join-Path $versions $active.previous
        Read-Archive (Join-Path $previous 'release.zip') $active.previous $previous $false
        Test-ClientImage $previous
        Set-Active $active.previous $active.current
        Write-Output 'Previous client selected. Restart the tray to use it.'
        return
    }
    $release = Join-Path $versions $active.current
    if ($Action -eq 'Doctor') {
        Read-Archive (Join-Path $release 'release.zip') $active.current $release $false
        Write-Output 'Client archive and installed files verified.'
        Invoke-Client $release @('doctor', '--config', $config)
    } elseif ($Action -eq 'Start') {
        Read-Archive (Join-Path $release 'release.zip') $active.current $release $false
        $argsList = '--config "' + $config + '"'
        Start-Process -FilePath (Join-Path $release 'AzerMindTray.exe') -ArgumentList $argsList -WindowStyle Hidden
    } elseif ($Action -like 'Catalog*') {
        Read-Archive (Join-Path $release 'release.zip') $active.current $release $false
        $installed = [IO.File]::ReadAllText($config) | ConvertFrom-Json
        $operation = $Action.Substring(7).ToLowerInvariant()
        $catalogArgs = @('catalog', $operation, '--addons', $installed.addonDir)
        if ($operation -eq 'update') {
            if (-not $Archive -or $SHA256 -notmatch '^[a-f0-9A-F]{64}$') { throw 'Supply the addon release -Archive and its trusted -SHA256' }
            $catalogArgs += @('--archive', $Archive, '--sha256', $SHA256)
        }
        Invoke-Client $release $catalogArgs
    } else {
        # Each user-selected prefix has its own shortcut. Leave other clients alone.
        $startup = [Environment]::GetFolderPath('Startup')
        $hasher = [Security.Cryptography.SHA256]::Create()
        try { $suffix = ([BitConverter]::ToString($hasher.ComputeHash($encoding.GetBytes($Prefix.ToLowerInvariant())))).Replace('-','').Substring(0,12) }
        finally { $hasher.Dispose() }
        $link = Join-Path $startup ("AzerMindClient-" + $suffix + '.lnk')
        if ($Action -eq 'EnableStartup') {
            $shellObject = New-Object -ComObject WScript.Shell
            $shortcut = $shellObject.CreateShortcut($link)
            $shortcut.TargetPath = (Get-Process -Id $PID).Path
            $shortcut.Arguments = '-NoProfile -File "' + $manager + '" Start -Prefix "' + $Prefix + '"'
            $shortcut.WindowStyle = 7
            $shortcut.Save()
        } else { [IO.File]::Delete($link) }
    }
} finally { $lock.Dispose() }
