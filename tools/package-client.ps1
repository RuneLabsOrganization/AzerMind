# Build a Windows x64 candidate for testing. Publishing and signing are separate.
[CmdletBinding()]
param([Parameter(Mandatory)][string]$OutputDirectory, [switch]$IncludeAddonQA)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$output = [IO.Path]::GetFullPath($OutputDirectory)
[void][IO.Directory]::CreateDirectory($output)
$stage = [IO.Directory]::CreateDirectory((Join-Path $output ("stage-" + [guid]::NewGuid().ToString('N')))).FullName
$previousOS = $env:GOOS
$previousArch = $env:GOARCH
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    Push-Location (Join-Path $repo 'client-go')
    try {
        & go build -trimpath -o (Join-Path $stage 'AzerMind.exe') ./cmd/azermind
        if ($LASTEXITCODE) { throw 'Client build failed' }
        & go build -trimpath -ldflags '-H=windowsgui' -o (Join-Path $stage 'AzerMindTray.exe') ./cmd/azermind-tray
        if ($LASTEXITCODE) { throw 'Tray build failed' }
    } finally { Pop-Location }
    foreach ($asset in @('bridge/capture.ps1','bridge/config.example.json','docs/WOW-ADDON-PRIMER.md','LICENSE')) {
        Copy-Item -LiteralPath (Join-Path $repo $asset) -Destination $stage
    }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $candidate = Join-Path $output ("client-" + [guid]::NewGuid().ToString('N') + '.zip')
    [IO.Compression.ZipFile]::CreateFromDirectory($stage, $candidate)
    $digest = (Get-FileHash -LiteralPath $candidate -Algorithm SHA256).Hash.ToLowerInvariant()
    $archive = Join-Path $output ("AzerMind-Client-windows-amd64-" + $digest.Substring(0,12) + '.zip')
    if (Test-Path -LiteralPath $archive) {
        if ((Get-FileHash -LiteralPath $archive).Hash -ne $digest) { throw 'Archive name collision' }
        Remove-Item -LiteralPath $candidate
    } else { Move-Item -LiteralPath $candidate -Destination $archive }
    Copy-Item -LiteralPath (Join-Path $repo 'packaging/windows/Client.ps1') -Destination $output -Force
    $manager = Join-Path $output 'Client.ps1'
    $result = [ordered]@{Archive=$archive; SHA256=$digest; Manager=$manager; ManagerSHA256=(Get-FileHash -LiteralPath $manager).Hash}
    if ($IncludeAddonQA) {
        $temporaryZip = Join-Path $stage 'addon.zip'
        [IO.Compression.ZipFile]::CreateFromDirectory((Join-Path $repo 'addon'), $temporaryZip)
        $addonDigest = (Get-FileHash -LiteralPath $temporaryZip).Hash.ToLowerInvariant()
        $addonArchive = Join-Path $output ("AzerMind-Addon-QA-" + $addonDigest.Substring(0,12) + '.zip')
        if ([IO.File]::Exists($addonArchive)) {
            if ((Get-FileHash -LiteralPath $addonArchive).Hash -ne $addonDigest) { throw 'Addon archive name collision' }
        } else { [IO.File]::Move($temporaryZip,$addonArchive) }
        Copy-Item -LiteralPath (Join-Path $repo 'packaging/windows/Apply-Candidate.ps1') -Destination $output -Force
        $localManifest = [ordered]@{
            client=(Split-Path -Leaf $archive); clientSHA256=$digest; managerSHA256=$result.ManagerSHA256
            addon=(Split-Path -Leaf $addonArchive); addonSHA256=$addonDigest
        }
        $pending = Join-Path $output ([Guid]::NewGuid().ToString('N') + '.json')
        $manifestPath = Join-Path $output 'candidate.json'
        try {
            [IO.File]::WriteAllText($pending,($localManifest | ConvertTo-Json),[Text.UTF8Encoding]::new($false))
            if ([IO.File]::Exists($manifestPath)) {
                [IO.File]::Replace($pending,$manifestPath,$pending + '.old')
                [IO.File]::Delete($pending + '.old')
            } else { [IO.File]::Move($pending,$manifestPath) }
        } finally { [IO.File]::Delete($pending) }
        $result.Add('AddonArchive',$addonArchive)
        $result.Add('AddonSHA256',$addonDigest)
        $result.Add('Installer',(Join-Path $output 'Apply-Candidate.ps1'))
    }
    [pscustomobject]$result
} finally {
    $env:GOOS = $previousOS
    $env:GOARCH = $previousArch
    if ((Split-Path -Parent ([IO.Path]::GetFullPath($stage))) -ne $output) { throw 'Unexpected build staging path' }
    Remove-Item -LiteralPath $stage -Recurse -Force
}
