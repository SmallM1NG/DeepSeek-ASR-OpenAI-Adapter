#Requires -Version 7.4
# SPDX-License-Identifier: GPL-3.0-only
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Candidate)

$ErrorActionPreference = 'Stop'
$candidateDir = (Resolve-Path -LiteralPath $Candidate).Path
$bin = Join-Path $candidateDir 'package/bin'
$exe = Join-Path $bin 'ffmpeg.exe'
$hasAudioTests = Test-Path -LiteralPath 'internal/audio/cloud_test.go'
if ($hasAudioTests) {
    $tests = Join-Path $candidateDir 'audio.test.exe'
    go test -mod=readonly -c -o $tests ./internal/audio
    if ($LASTEXITCODE) { throw 'Could not compile the adapter audio tests.' }
}

# PowerShell 7.4+ keeps native pipes and redirection byte-oriented.
function Test-Decode([string]$Name, [int]$Rate = 16000, [int]$Track = 0) {
    $sample = Join-Path $env:ASR_AUDIO_SAMPLES $Name
    $pcm = Join-Path $candidateDir 'mono.pcm'
    Copy-Item -LiteralPath $sample -Destination $upload -Force
    & $exe -nostdin -v error -xerror -threads 1 -protocol_whitelist file `
        -format_whitelist 'wav,mp3,mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,ogg,flac,aac,amr' `
        -i "file:$upload" -map "0:a:$Track" -ac 1 -ar $Rate -c:a pcm_s16le -f s16le pipe:1 > $pcm
    if ($LASTEXITCODE) { throw "Decode failed: $Name, track $Track" }
    $bytes = [IO.File]::ReadAllBytes($pcm)
    if ([Math]::Abs($bytes.Length - 2*$Rate) -gt $Rate/5 -or !($bytes -ne 0)) {
        throw "Expected 1s of non-silent $Rate Hz PCM: $Name ($($bytes.Length) bytes)"
    }
    Write-Host "OK: $Name, track $Track, $Rate Hz ($($bytes.Length) bytes)"
}

# Neither the test runner nor the child processes may fall back to a runner
# installation of FFmpeg or a MinGW DLL from the development environment.
$oldPath, $oldSamples = $env:PATH, $env:ASR_AUDIO_SAMPLES
Push-Location -LiteralPath $candidateDir
try {
    $env:ASR_AUDIO_SAMPLES = Join-Path $candidateDir 'samples'
    $env:PATH = "$bin;$env:SystemRoot\System32;$env:SystemRoot"
    $version = & $exe -version
    if ($LASTEXITCODE -or $version[0] -notmatch '^ffmpeg version [0-9]') { throw 'Invalid FFmpeg version.' }
    $license = (& $exe -hide_banner -L 2>&1 | Out-String) -replace '\s+', ' '
    if ($LASTEXITCODE -or $license -notmatch 'Lesser General Public License' -or $license -notmatch 'version 2\.1') {
        throw "Unexpected FFmpeg license: $license"
    }
    $protocols = & $exe -hide_banner -protocols
    if ($LASTEXITCODE -or (($protocols -match '^\s+\S' | ForEach-Object { $_.Trim() } | Sort-Object -Unique) -join ',') -ne 'file,pipe') {
        throw "Expected only file and pipe protocols: $protocols"
    }
    $decoders = & $exe -hide_banner -decoders
    if ($LASTEXITCODE) { throw 'Cannot list decoders.' }
    foreach ($codec in 'amrnb', 'amrwb', 'eac3', 'pcm_s16le') {
        if (!($decoders -match "^\s*A\S+\s+$codec\b")) { throw "Missing decoder: $codec" }
    }
    $upload = Join-Path $candidateDir 'upload'
    foreach ($name in 'input.mp3','input.aac','lossless.m4a','input.flac','vorbis.ogg','opus.ogg',
                      'video.mp4','video.webm','ac3.mkv','eac3.mkv','eac3.mp4') {
        Test-Decode $name
    }
    Test-Decode 'tracks.mkv' 16000 1
    foreach ($rate in 8000,16000,22050,24000,32000,44100,48000) {
        Test-Decode 'stereo.wav' $rate
    }
    foreach ($mode in 'on','off') {
        & $exe -nostdin -v error -xerror -i "file:$upload" -ac 1 -ar 16000 -f s16le pipe:1 |
            & $exe -nostdin -v error -xerror -f s16le -ar 16000 -ac 1 -i pipe:0 -map_metadata -1 `
                -c:a libopus -application voip -b:a 32k -vbr $mode -threads 1 -f ogg pipe:1 > encoded.ogg
        if ($LASTEXITCODE) { throw "libopus encode failed (VBR $mode)" }
        & $exe -nostdin -v error -xerror -i encoded.ogg -ar 16000 -ac 1 -f s16le pipe:1 > decoded.pcm
        if ($LASTEXITCODE -or (Get-Item decoded.pcm).Length -ne 32000) { throw "Opus round trip failed (VBR $mode)" }
        Write-Host "OK: libopus round trip, VBR $mode"
    }
    if ($hasAudioTests) {
        $cases = 'CloudAudioBuild|WAVRateConversion|OpusRateControl|OggOpusRoundTrip|OpusSamplesFFmpeg|OpusDirectAndFallback'
        $output = & $tests '-test.v' '-test.timeout=3m' '-test.run' "^Test($cases)$"
        $exit = $LASTEXITCODE
        $output | Write-Host
        if ($exit -or ($output -match '--- SKIP:') -or ($output -match '^--- PASS: Test').Count -ne $cases.Split('|').Count) {
            throw 'Audio compatibility checks failed or were skipped.'
        }
    }
    $hash = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash
    $summary = "{0} | {1:N2} MiB | SHA-256: {2}" -f $version[0], ((Get-Item $exe).Length / 1MB), $hash
    Write-Host $summary
    if ($env:GITHUB_STEP_SUMMARY) { Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY -Value $summary }
} finally {
    $env:PATH, $env:ASR_AUDIO_SAMPLES = $oldPath, $oldSamples
    Pop-Location
}
