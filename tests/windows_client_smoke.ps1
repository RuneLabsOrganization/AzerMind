# End-to-end release candidate check against an isolated WoW folder.
[CmdletBinding()]
param([pscustomobject]$Candidate, [string]$AddonArchive)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$tmpRoot = [IO.Directory]::CreateDirectory((Join-Path $PSScriptRoot 'tmp')).FullName
$sandbox = [IO.Directory]::CreateDirectory((Join-Path $tmpRoot ("azermind-client-test-" + [guid]::NewGuid().ToString('N')))).FullName
function Check($condition, $message) { if (-not $condition) { throw $message } }
function Must-Fail([scriptblock]$operation) {
    $failed = $false
    try { & $operation } catch { $failed = $true }
    Check $failed 'Expected the manager to reject this operation'
}
try {
    $build = $Candidate
    if (-not $build) {
        $build = & (Join-Path $repo 'tools/package-client.ps1') -OutputDirectory (Join-Path $sandbox 'package')
    }
    $tool = $build.Manager
    $prefix = Join-Path $sandbox 'Client With Spaces'
    $wow = Join-Path $sandbox 'World of Warcraft\_forever_'
    $addon = Join-Path $wow 'Interface\AddOns\AzerMind'
    [void][IO.Directory]::CreateDirectory($addon)
    $saved = [IO.Directory]::CreateDirectory((Join-Path $wow 'WTF\Account\TestAccount\SavedVariables')).FullName
    # The fixture has only what a separately installed addon supplies to this client.
    [IO.File]::Copy((Join-Path $repo 'addon/AzerMind/AzerMind.toc'), (Join-Path $addon 'AzerMind.toc'))
    [IO.File]::WriteAllText((Join-Path $wow 'Wow.exe'),'fixture')
    [IO.File]::WriteAllText((Join-Path $addon 'Inbox.lua'),'original inbox')
    [IO.File]::WriteAllText((Join-Path $saved 'AzerMind.lua'),'original saved data')
    # Doctor only resolves paths. An available executable suffices; no provider login or invocation.
    $mockAgent = (Get-Process -Id $PID).Path
    $setup = @{Prefix=$prefix;Archive=$build.Archive;SHA256=$build.SHA256;Wow=$wow;Account='TestAccount';Agent='codex';ProviderPath=$mockAgent}
    # Interactive cd changes PowerShell's location independently of the process directory.
    Push-Location -LiteralPath (Split-Path -Parent $build.Archive)
    try {
        $relativeSetup = $setup.Clone()
        $relativeSetup.Archive = '.\' + (Split-Path -Leaf $build.Archive)
        & $tool Install @relativeSetup
    } finally { Pop-Location }
    $cfg = Join-Path $prefix 'bridge/config.json'
    $hash = (Get-FileHash -LiteralPath $cfg).Hash
    $activeFile = Join-Path $prefix 'active.json'
    $active = [IO.File]::ReadAllText($activeFile) | ConvertFrom-Json
    Check ($active.current -eq $build.SHA256) 'Wrong first active version'
    & $tool Install @setup
    & $tool Doctor -Prefix $prefix
    $version = Join-Path (Join-Path $prefix 'versions') $active.current
    $packagedCapture = Join-Path $version 'capture.ps1'
    Check ((Get-FileHash -LiteralPath $packagedCapture).Hash -eq (Get-FileHash -LiteralPath (Join-Path $repo 'bridge/capture.ps1')).Hash) 'Capture helper differs from source'
    Check (-not (Test-Path -LiteralPath (Join-Path $prefix 'bridge/capture.ps1'))) 'Mutable config directory contains executable capture code'
    Add-Type -AssemblyName System.Drawing
    $image = Join-Path $sandbox 'Synthetic input with spaces.png'
    $bmp = New-Object Drawing.Bitmap 8,8
    try { $bmp.Save($image, [Drawing.Imaging.ImageFormat]::Png) } finally { $bmp.Dispose() }
    $decoded = & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $packagedCapture -TestImage $image | ConvertFrom-Json
    Check ($decoded.error -eq 'no valid strip in image') 'Packaged Windows capture helper accepted a tiny image without a signature'
    $poll = Start-Process -FilePath (Join-Path $version 'AzerMind.exe') -ArgumentList ('--once --config "' + $cfg + '"') -Wait -PassThru -WindowStyle Hidden
    Check ($poll.ExitCode -eq 0) 'Installed Go client did not complete SavedVariables poll'
    if ($AddonArchive) {
        $fullAddon = (Get-Item -LiteralPath $AddonArchive -ErrorAction Stop).FullName
    } else {
        $fullAddon = Join-Path $sandbox 'addon-release.zip'
        [IO.Compression.ZipFile]::CreateFromDirectory((Join-Path $repo 'addon'), $fullAddon)
    }
    $zip = [IO.Compression.ZipFile]::OpenRead($fullAddon)
    try {
        $entries = @{}
        foreach ($entry in $zip.Entries) { $entries[$entry.FullName.Replace('\','/')] = $entry }
        $modules = @(Get-Content -LiteralPath (Join-Path $repo 'addon/AzerMind/AzerMind.toc') | Where-Object { $_ -match '\.lua$' })
        foreach ($file in @('AzerMind.toc', 'Bindings.xml') + $modules) {
            $entry = $entries["AzerMind/$file"]
            Check ($null -ne $entry) "Missing from local addon archive: $file"
            $stream = $entry.Open()
            try {
                Check ((Get-FileHash -InputStream $stream).Hash -eq (Get-FileHash -LiteralPath (Join-Path $repo "addon/AzerMind/$file")).Hash) "Archived addon file differs: $file"
            } finally { $stream.Dispose() }
        }
        Write-Output "PASS addon archive: TOC, bindings and $($modules.Count) Lua modules match source."
    } finally { $zip.Dispose() }
    if ($AddonArchive) {
        $unpackedAddon = Join-Path $sandbox 'Unpacked AddOns'
        [IO.Compression.ZipFile]::ExtractToDirectory($fullAddon, $unpackedAddon)
        & node (Join-Path $repo 'tools/verify-installed.js') $unpackedAddon
        Check ($LASTEXITCODE -eq 0) 'Unpacked addon files differ from source'
        & node (Join-Path $repo 'tests/context_candidate_smoke.js') (Join-Path $version 'AzerMind.exe') $unpackedAddon (Join-Path $sandbox 'context-smoke')
        Check ($LASTEXITCODE -eq 0) 'Packaged addon and client did not complete context synchronization'
    }
    [IO.File]::Copy((Join-Path $repo 'addon/AzerMind/InstancesData.json'), (Join-Path $addon 'InstancesData.json'))
    & $tool CatalogUpdate -Archive $fullAddon -SHA256 (Get-FileHash -LiteralPath $fullAddon).Hash -Prefix $prefix
    $index = Join-Path (Split-Path -Parent $addon) 'AzerMind_Data/Knowledge.json.gz'
    Check ((Get-FileHash -LiteralPath $index).Hash -eq (Get-FileHash -LiteralPath (Join-Path $repo 'addon/AzerMind_Data/Knowledge.json.gz')).Hash) 'Packaged Go index mismatch'
    & $tool CatalogRollback -Prefix $prefix
    Check (-not [IO.File]::Exists($index)) 'Catalog rollback did not restore prior absent data pack'
    & $tool CatalogRecover -Prefix $prefix
    Must-Fail { & $tool Rollback -Prefix $prefix }
    $src = Join-Path $sandbox 'verified-assets'
    [IO.Compression.ZipFile]::ExtractToDirectory($build.Archive,$src)
    $primer = Join-Path $src 'WOW-ADDON-PRIMER.md'
    [IO.File]::AppendAllText($primer, "`nSmoke fixture for version 2.`n")
    $newZip = Join-Path $sandbox 'candidate2.zip'
    [IO.Compression.ZipFile]::CreateFromDirectory($src,$newZip)
    $newHash = (Get-FileHash -LiteralPath $newZip).Hash
    Must-Fail { & $tool Update -Archive $newZip -SHA256 $build.SHA256 -Prefix $prefix }
    [IO.File]::WriteAllText((Join-Path $src 'unexpected.file'),'fixture')
    $badZip = Join-Path $sandbox 'bad-shape.zip'
    [IO.Compression.ZipFile]::CreateFromDirectory($src,$badZip)
    Must-Fail { & $tool Update -Archive $badZip -SHA256 (Get-FileHash -LiteralPath $badZip).Hash -Prefix $prefix }
    Check (([IO.File]::ReadAllText($activeFile) | ConvertFrom-Json).current -eq $active.current) 'Rejected updates changed active version'
    & $tool Update -Archive $newZip -SHA256 $newHash -Prefix $prefix
    $updated = [IO.File]::ReadAllText($activeFile) | ConvertFrom-Json
    Check (($updated.current -eq $newHash) -and ($updated.previous -eq $active.current)) 'Wrong update or rollback target'
    $oldPrimer = Join-Path $version 'WOW-ADDON-PRIMER.md'
    $original = [IO.File]::ReadAllBytes($oldPrimer)
    [IO.File]::AppendAllText($oldPrimer, 'file corruption')
    Must-Fail { & $tool Rollback -Prefix $prefix }
    Check (([IO.File]::ReadAllText($activeFile)|ConvertFrom-Json).current -eq $newHash) 'Failed rollback changed active version'
    [IO.File]::WriteAllBytes($oldPrimer,$original)
    & $tool Rollback -Prefix $prefix
    Check (([IO.File]::ReadAllText($activeFile)|ConvertFrom-Json).current -eq $active.current) 'Rollback did not restore first version'
    Check ((Get-FileHash -LiteralPath $cfg).Hash -eq $hash) 'Manager changed existing config'
    Check ([IO.File]::ReadAllText((Join-Path $addon 'Inbox.lua')) -eq 'original inbox') 'Inbox replaced'
    Check ([IO.File]::ReadAllText((Join-Path $saved 'AzerMind.lua')) -eq 'original saved data') 'SavedVariables replaced'
    & $tool Doctor -Prefix $prefix
    if ($AddonArchive -and $build.Installer) {
        # The normal local QA entry point must upgrade a previous client and all
        # changed addon files while preserving the live inbox and player data.
        & $tool Rollback -Prefix $prefix
        $core = Join-Path $addon 'AzerMind.lua'
        [IO.File]::WriteAllText($core,'-- previous addon')
        Must-Fail { & $build.Installer -Prefix $prefix -WowRoot $sandbox -NoStart }
        & $build.Installer -Prefix $prefix -WowRoot $wow -NoStart
        & $build.Installer -Prefix $prefix -NoStart
        Check ((Get-Content -Raw -LiteralPath $activeFile | ConvertFrom-Json).current -eq $build.SHA256) 'QA installer did not switch to the candidate'
        Check ([IO.File]::ReadAllText((Join-Path $addon 'Inbox.lua')) -eq 'original inbox') 'QA installer replaced the live inbox'
        Check ([IO.File]::ReadAllText((Join-Path $saved 'AzerMind.lua')) -eq 'original saved data') 'QA installer replaced saved data'
        Check ((Get-FileHash -LiteralPath $cfg).Hash -eq $hash) 'QA installer changed existing client configuration'
        & node (Join-Path $repo 'tools/verify-installed.js') (Split-Path -Parent $addon)
        Check ($LASTEXITCODE -eq 0) 'QA installer left outdated addon files'
        Write-Output 'PASS one-command QA update, repeated update, character data preservation and installed addon verification.'
    }
    Write-Output 'PASS install, re-install, doctor, one poll, catalog update/rollback/recover, rejected client update, verified update, rejected rollback, rollback, data preservation'
} finally {
    if ((Split-Path -Parent ([IO.Path]::GetFullPath($sandbox))).TrimEnd('\') -ne $tmpRoot.TrimEnd('\')) { throw 'Unexpected smoke directory' }
    Remove-Item -LiteralPath $sandbox -Recurse -Force
}
