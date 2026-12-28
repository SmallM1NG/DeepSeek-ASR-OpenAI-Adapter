# SPDX-License-Identifier: GPL-3.0-only
[CmdletBinding(PositionalBinding=$false)]
param(
    [ValidateNotNullOrEmpty()][string]$Output,
    [ValidateNotNullOrEmpty()][string]$FFmpegLiteDir,
    [switch]$LinuxOnly,
    [switch]$DockerOnly,
    [switch]$WindowsArm64Only
)

$ErrorActionPreference = 'Stop'
if (($LinuxOnly -and $DockerOnly) -or ($WindowsArm64Only -and ($LinuxOnly -or $DockerOnly))) {
    throw 'Select at most one of -LinuxOnly, -DockerOnly and -WindowsArm64Only.'
}
$fullBuild = !($LinuxOnly -or $DockerOnly -or $WindowsArm64Only)
if ($FFmpegLiteDir -and !$fullBuild) { throw '-FFmpegLiteDir requires Windows AMD64.' }
if (!$fullBuild -and $Output) {
    throw '-Output only applies to Windows AMD64 in a full build.'
}
$appName = 'deepseek-asr-openai-adapter'
$releases = $PSScriptRoot
$projectRoot = Split-Path -Parent $releases
if (!$Output) { $Output = Join-Path $projectRoot "$appName.exe" }

function Copy-Artifact([string]$From, [string]$To) {
    if ($From -ne $To) { [System.IO.File]::Copy($From, $To, $true) }
}

function Copy-PackageFiles([string]$Directory) {
    $config = Join-Path $Directory 'config.yaml'
    if (!(Test-Path -LiteralPath $config)) { [System.IO.File]::Copy($example, $config) }
    foreach ($file in $legalFiles) {
        Copy-Artifact (Join-Path $projectRoot $file) (Join-Path $Directory $file)
    }
}

function Assert-WindowsMachine([string]$Path, [int]$Machine) {
    # Verify the PE header without executing an ARM64 binary on an x64 host.
    $reader = [IO.BinaryReader]::new([IO.File]::OpenRead($Path))
    try {
        if ($reader.ReadUInt16() -ne 0x5A4D) { throw "Not an executable: $Path" }
        $reader.BaseStream.Position = 0x3C
        $reader.BaseStream.Position = $reader.ReadUInt32()
        if ($reader.ReadUInt32() -ne 0x4550 -or $reader.ReadUInt16() -ne $Machine) {
            throw ('Expected Windows PE machine 0x{0:X4}: {1}' -f $Machine, $Path)
        }
    } finally { $reader.Dispose() }
}

function Assert-LiteFile([string]$Path, [string]$Hash) {
    if (!(Test-Path -LiteralPath $Path -PathType Leaf) -or (Get-FileHash -LiteralPath $Path).Hash -ne $Hash) {
        throw "Missing or mismatched FFmpeg Lite file: $Path"
    }
}

# Match the exact bytes from the Actions artifact even when rebuilding from
# an installed Lite package, which has no separate licenses directory.
function Assert-LiteNotice([string]$Text, [string]$Name, [string]$Hash) {
    $label = [regex]::Escape($Name)
    $section = [regex]::Match($Text, "(?ms)^----- BEGIN $label -----`n(.*?)^----- END $label -----$")
    if (!$section.Success) { throw "Missing $Name in $thirdParty" }
    $stream = [IO.MemoryStream]::new([Text.Encoding]::UTF8.GetBytes($section.Groups[1].Value))
    try {
        if ((Get-FileHash -InputStream $stream -Algorithm SHA256).Hash -ne $Hash) {
            throw "Mismatched $Name in $thirdParty"
        }
    } finally { $stream.Dispose() }
}

function Get-LiteExecutable([string]$Source) {
    $repo = Join-Path $projectRoot 'ci/ffmpeg'
    $manifest = Join-Path $repo 'windows-amd64.sha256'
    # FFmpeg 9.1 + Opus 1.6.1, run 52216508076.
    $digest = 'E61B7E166A70A8A5F942EB13EE1C25378AC2926AC54D05B4FCA7F254AB02EA8B'
    Assert-LiteFile $manifest $digest
    if ($Source) {
        $Source = (Resolve-Path -LiteralPath $Source).Path
        Assert-LiteFile (Join-Path $Source 'SHA256SUMS') $digest
    }
    $notices = [IO.File]::ReadAllText((Join-Path $projectRoot $thirdParty))
    $binary = $null
    foreach ($line in [IO.File]::ReadAllLines($manifest)) {
        $hash, $name = $line -split '  ', 2
        if ($Source) {
            Assert-LiteFile (Join-Path $Source $name) $hash
        }
        # These must ship in the same tag's source archive, not the runtime ZIP.
        if ($name -like 'source/*') {
            Assert-LiteFile (Join-Path $repo $name.Substring('source/'.Length)) $hash
        } elseif ($name -eq 'licenses/COPYING.GPLv3') {
            Assert-LiteFile (Join-Path $projectRoot 'LICENSE') $hash
        } elseif ($name -like 'licenses/*') {
            Assert-LiteNotice $notices ([IO.Path]::GetFileName($name)) $hash
        } elseif ($name -eq 'bin/ffmpeg.exe') {
            if ($Source) {
                $binary = Join-Path $Source $name
            } else {
                $binary = Join-Path $lite 'ffmpeg-lite.exe'
                Assert-LiteFile $binary $hash
            }
        }
    }
    if (!$binary) { throw 'Missing FFmpeg executable in the pinned manifest.' }
    Assert-WindowsMachine $binary 0x8664
    return $binary
}

function New-WindowsArm64Package {
    [void][System.IO.Directory]::CreateDirectory($armWithout)
    $binary = Join-Path $armWithout "$appName.exe"
    $oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
    Push-Location -LiteralPath $projectRoot
    try {
        $env:GOOS = 'windows'
        $env:GOARCH = 'arm64'
        $env:CGO_ENABLED = '0'
        go build -mod=readonly -trimpath -ldflags='-s -w' -o $binary .
        if ($LASTEXITCODE -ne 0) { throw 'Go build for windows/arm64 failed.' }
    } finally {
        $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
        Pop-Location
    }
    Assert-WindowsMachine $binary 0xAA64
    Copy-PackageFiles $armWithout
    Write-Host "Created $armWithout"
}

function New-DockerPackage {
    # Replace only the Go builder stage. Keep the runtime, health check and
    # entrypoint identical to a build from source, including executable mode.
    $templates = Join-Path $projectRoot 'deploy/docker'
    $source = [System.IO.File]::ReadAllText((Join-Path $templates 'Dockerfile'))
    $compose = [System.IO.File]::ReadAllText((Join-Path $templates 'compose.yaml')).Replace("`r`n", "`n")
    # The standalone package has its own build context and configuration.
    $build = "    build:`n      context: ../..`n      dockerfile: deploy/docker/Dockerfile"
    if (!$compose.Contains($build) -or !$compose.Contains('source: ../../config.yaml')) {
        throw 'Review the source Compose paths before packaging.'
    }
    $compose = $compose.Replace($build, '    build: .').Replace('source: ../../config.yaml', 'source: ./config.yaml')
    $runtime = [regex]::Match($source, '(?m)^FROM \S+ AS runtime\r?$')
    if (!$runtime.Success) { throw 'Dockerfile must contain a named runtime stage.' }
    $prebuilt = @"
# syntax=docker/dockerfile:1
FROM scratch AS build
ARG TARGETARCH
COPY bin/$appName-linux-`${TARGETARCH} /out/$appName
"@
    $recipe = $prebuilt + "`n`n" + $source.Substring($runtime.Index)
    [System.IO.File]::WriteAllText((Join-Path $docker 'Dockerfile'), $recipe)
    [System.IO.File]::WriteAllLines((Join-Path $docker '.dockerignore'), [string[]]@(
        '**', '!LICENSE', "!$thirdParty", '!bin/', 'bin/*', "!bin/$appName-linux-amd64", "!bin/$appName-linux-arm64"
    ))
    [System.IO.File]::WriteAllText((Join-Path $docker 'compose.yaml'), $compose)
    Copy-PackageFiles $docker
    Write-Host "Created $docker"
}

function New-LinuxPackages {
    # Build once per architecture without staging in an unselected package.
    $bin = Join-Path $docker 'bin'
    if (!$LinuxOnly) { [void][System.IO.Directory]::CreateDirectory($bin) }
    $oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
    Push-Location -LiteralPath $projectRoot
    try {
        $env:CGO_ENABLED = '0'
        $env:GOOS = 'linux'
        foreach ($arch in $linuxDirs.Keys) {
            $env:GOARCH = $arch
            $dir = $linuxDirs[$arch]
            $dockerBinary = Join-Path $bin "$appName-linux-$arch"
            $binary = $dockerBinary
            if (!$DockerOnly) {
                [void][System.IO.Directory]::CreateDirectory($dir)
                $binary = Join-Path $dir $appName
            }
            go build -mod=readonly -trimpath -ldflags='-s -w' -o $binary .
            if ($LASTEXITCODE -ne 0) { throw "Go build for linux/$arch failed." }
            Write-Host "Built $binary"
            if (!$DockerOnly) {
                Copy-PackageFiles $dir
                Copy-Artifact $service (Join-Path $dir "$appName.service")
                Write-Host "Created $dir"
            }
            if (!$LinuxOnly) { Copy-Artifact $binary $dockerBinary }
        }
    } finally {
        $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
        Pop-Location
    }
    if (!$LinuxOnly) { New-DockerPackage }
}

function Write-PackageZips {
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    foreach ($dir in $packages) {
        $name = Split-Path -Leaf $dir
        $files = $legalFiles + @('config.yaml')
        if ($dir -eq $docker) {
            $files += @('.dockerignore', 'Dockerfile', 'compose.yaml', "bin/$appName-linux-amd64", "bin/$appName-linux-arm64")
        } elseif ($name -like 'linux-*') {
            $files += @($appName, "$appName.service")
        } else {
            $files += "$appName.exe"
            if ($dir -eq $lite) { $files += 'ffmpeg-lite.exe' }
        }
        $dest = Join-Path $releases "$name.zip"
        $tmp = "$dest.$([guid]::NewGuid().ToString('N')).tmp"
        $zip = [IO.Compression.ZipFile]::Open($tmp, 'Create')
        try {
            foreach ($file in $files) {
                $path = Join-Path $dir $file
                if ($file -eq 'config.yaml') { $path = $example }
                [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $path, "$name/$file", 'Optimal')
            }
        } finally { $zip.Dispose() }
        if ((Resolve-Path -LiteralPath $tmp).Path -ne $tmp -or (Split-Path -Parent $dest) -ne $releases) { throw 'Unexpected archive path' }
        Move-Item -LiteralPath $tmp -Destination $dest -Force
        Write-Host "Created $dest"
    }
}

$example = Join-Path $projectRoot 'config.example.yaml'
$lite = Join-Path $releases 'windows-amd64-with-ffmpeg-lite'
$winAmd64 = Join-Path $releases 'windows-amd64'
$armWithout = Join-Path $releases 'windows-arm64'
$linuxDirs = [ordered]@{
    amd64 = Join-Path $releases 'linux-amd64'
    arm64 = Join-Path $releases 'linux-arm64'
}
$service = Join-Path $projectRoot "deploy/linux/$appName.service"
$docker = Join-Path $releases 'docker'
$thirdParty = 'THIRD-PARTY-LICENSES.txt'
$legalFiles = @('LICENSE', $thirdParty)

# Check all selected directories before writing anything. Never replace an existing config.
$lines = Get-Content -LiteralPath $example -Encoding UTF8
foreach ($key in 'adapter_key', 'deepseek_api_key') {
    $entries = @($lines -match "^\s*${key}\s*:")
    if ($entries.Count -ne 1 -or $entries[0] -notmatch '^\s*\w+\s*:\s*""\s*(#.*)?$') {
        throw "Expected an empty $key in config.example.yaml. Refusing to distribute credentials."
    }
}
$exampleHash = (Get-FileHash -LiteralPath $example).Hash
$packages = @()
if ($fullBuild -or $LinuxOnly) {
    if (!(Test-Path -LiteralPath $service -PathType Leaf)) { throw "Missing service unit: $service" }
    $packages += $linuxDirs.Values
}
if ($fullBuild -or $DockerOnly) { $packages += $docker }
if ($fullBuild -or $WindowsArm64Only) { $packages += $armWithout }
if ($fullBuild) {
    $packages += $winAmd64
    $cachedLite = Join-Path $projectRoot 'bin/ffmpeg-lite-windows-amd64'
    if (!$FFmpegLiteDir -and (Test-Path -LiteralPath $cachedLite)) { $FFmpegLiteDir = $cachedLite }
    if (Test-Path -LiteralPath (Join-Path $lite 'FFmpeg-Lite')) {
        throw 'Legacy Lite package found. Move the old package aside before rebuilding from the verified Actions artifact.'
    }
    if (!$FFmpegLiteDir -and !(Test-Path -LiteralPath $lite)) { throw 'Provide the verified Lite artifact with -FFmpegLiteDir.' }
    $liteExecutable = Get-LiteExecutable $FFmpegLiteDir
    $packages += $lite
    if (Test-Path -LiteralPath $lite) {
        $allowed = $legalFiles + @('config.yaml', "$appName.exe", 'ffmpeg-lite.exe')
        foreach ($item in Get-ChildItem -LiteralPath $lite -Force) {
            if ($item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -or $item.Name -notin $allowed) {
                throw "Unexpected item in Lite package: $($item.Name). Move it outside the package before rebuilding."
            }
        }
    }
}
foreach ($file in $legalFiles) {
    if (!(Test-Path -LiteralPath (Join-Path $projectRoot $file) -PathType Leaf)) {
        throw "Missing package material: $file"
    }
}
foreach ($dir in $packages) {
    $config = Join-Path $dir 'config.yaml'
    if ((Test-Path -LiteralPath $config) -and (Get-FileHash -LiteralPath $config).Hash -ne $exampleHash) {
        throw "$config differs from config.example.yaml and may contain keys. Move it outside $releases before rebuilding."
    }
    # Only the verified Lite variant may include a decoder.
    $locations = @($dir)
    if ($dir -eq $docker) { $locations += Join-Path $dir 'bin' }
    foreach ($location in $locations) {
        foreach ($name in 'ffmpeg', 'ffmpeg.exe', 'ffmpeg-lite.exe', 'ffprobe.exe', 'ffplay.exe', 'FFmpeg-LICENSE.txt') {
            if ($dir -eq $lite -and $name -eq 'ffmpeg-lite.exe') { continue }
            if (Test-Path -LiteralPath (Join-Path $location $name)) {
                throw "Unexpected $name in $location. Move it outside $releases before rebuilding."
            }
        }
    }
}
if ($WindowsArm64Only) {
    New-WindowsArm64Package
    Write-PackageZips
    return
}
if ($LinuxOnly -or $DockerOnly) {
    New-LinuxPackages
    Write-PackageZips
    return
}

$target = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if ($target -eq $PSCommandPath -or (Test-Path -LiteralPath $target -PathType Container) -or
    $target.StartsWith($lite + '\', [StringComparison]::OrdinalIgnoreCase) -or
    (Split-Path -Parent $target) -in $packages -or (Split-Path -Parent $target) -eq (Join-Path $docker 'bin') -or
    (Split-Path -Leaf $target) -in $legalFiles -or
    (Split-Path -Leaf $target) -in @('config.yaml', 'config.example.yaml', 'ffmpeg', 'ffmpeg.exe', 'ffmpeg-lite.exe', 'FFmpeg-LICENSE.txt', 'Dockerfile', 'compose.yaml', '.dockerignore', "$appName.service")) {
    throw "Unsafe main executable output path: $target"
}

Push-Location -LiteralPath $projectRoot
try {
    $platform = go env GOOS GOARCH
    if ($LASTEXITCODE -ne 0 -or ($platform -join '/') -ne 'windows/amd64') {
        throw 'The build requires a Windows amd64 Go toolchain.'
    }
    go build -mod=readonly -trimpath -ldflags='-s -w' -o $target .
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed.' }
    Write-Host "Built $target"
} finally {
    Pop-Location
}

[void][IO.Directory]::CreateDirectory($winAmd64)
Copy-Artifact $target (Join-Path $winAmd64 "$appName.exe")
Copy-PackageFiles $winAmd64
Write-Host "Created $winAmd64"
[void][IO.Directory]::CreateDirectory($lite)
Copy-Artifact $liteExecutable (Join-Path $lite 'ffmpeg-lite.exe')
Copy-Artifact $target (Join-Path $lite "$appName.exe")
Copy-PackageFiles $lite
Write-Host "Created $lite"
New-WindowsArm64Package
New-LinuxPackages
Write-PackageZips
