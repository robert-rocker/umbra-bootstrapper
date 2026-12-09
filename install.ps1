# install.ps1: thin checksum-verified bootstrapper for Umbra on Windows PowerShell (ADR 0050).
# ASCII only, with no BOM: `irm | iex` runs it as one string, where a BOM makes line 1 code.
# Never modifies ExecutionPolicy. Downloads the verified static `umbra.exe` and forwards arguments.
$ErrorActionPreference = "Stop"

$Repo = if ($env:UMBRA_REPO) { $env:UMBRA_REPO } else { "robert-rocker/umbra-bootstrapper" }
$Version = if ($env:UMBRA_VERSION) { $env:UMBRA_VERSION } else { "latest" }
$BinDir = if ($env:UMBRA_BIN_DIR) { $env:UMBRA_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "umbra\bin" }

$Arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    "AMD64" { "amd64" }
    "ARM64" { "arm64" }
    default { throw "umbra: unsupported Windows architecture '$env:PROCESSOR_ARCHITECTURE'" }
}

$Archive = "umbra_windows_${Arch}.zip"
$BaseUrl = if ($Version -eq "latest") {
    "https://github.com/$Repo/releases/latest/download"
} else {
    "https://github.com/$Repo/releases/download/$Version"
}

$Tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("umbra-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $Tmp -Force | Out-Null

try {
    $ArchivePath = Join-Path $Tmp $Archive
    $ChecksumsPath = Join-Path $Tmp "checksums.txt"

    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$Archive" -OutFile $ArchivePath
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/checksums.txt" -OutFile $ChecksumsPath

    $Expected = $null
    foreach ($line in Get-Content $ChecksumsPath) {
        if ($line -match '^\s*([0-9a-fA-F]{64})\s+\*?(.+?)\s*$') {
            if ($Matches[2] -eq $Archive) {
                $Expected = $Matches[1].ToLowerInvariant()
                break
            }
        }
    }
    if (-not $Expected) {
        throw "umbra: checksum entry missing for $Archive"
    }

    $Actual = (Get-FileHash -Algorithm SHA256 -Path $ArchivePath).Hash.ToLowerInvariant()
    if ($Actual -ne $Expected) {
        throw "umbra: sha256 mismatch for $Archive"
    }

    New-Item -ItemType Directory -Path $BinDir -Force | Out-Null
    Expand-Archive -Path $ArchivePath -DestinationPath $Tmp -Force
    $ExeDest = Join-Path $BinDir "umbra.exe"
    Copy-Item -Path (Join-Path $Tmp "umbra.exe") -Destination $ExeDest -Force

    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not ($UserPath -split ';' | Where-Object { $_ -eq $BinDir })) {
        $NewPath = if ($UserPath) { "$UserPath;$BinDir" } else { $BinDir }
        [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")
        $env:Path = "$env:Path;$BinDir"
    }

    if ($args.Count -eq 0) {
        & $ExeDest plan
    } else {
        & $ExeDest @args
    }
    exit $LASTEXITCODE
} finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $Tmp
}
