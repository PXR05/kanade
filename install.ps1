$ErrorActionPreference = "Stop"

$Repo = "PXR05/kanade"
$InstallDir = if ($env:KANADE_INSTALL_DIR) { $env:KANADE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\kanade" }
$Version = if ($env:KANADE_VERSION) { $env:KANADE_VERSION } else { "latest" }

$Arch = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture) {
    "X64"   { "amd64" }
    "Arm64" { "arm64" }
    default { throw "Unsupported architecture: $_" }
}

$Asset = "kanade-windows-$Arch.exe"
if ($Version -eq "latest") {
    $BaseUrl = "https://github.com/$Repo/releases/latest/download"
} else {
    $Tag = if ($Version.StartsWith("v")) { $Version } else { "v$Version" }
    $BaseUrl = "https://github.com/$Repo/releases/download/$Tag"
}

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("kanade-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $TmpDir | Out-Null

try {
    $BinPath = Join-Path $TmpDir $Asset
    Write-Host "Downloading $Asset..."
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$Asset" -OutFile $BinPath

    $ChecksumsPath = Join-Path $TmpDir "checksums.txt"
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/checksums.txt" -OutFile $ChecksumsPath
        $Match = Select-String -Path $ChecksumsPath -Pattern "^\s*([0-9a-fA-F]{64})\s+$([regex]::Escape($Asset))\s*$" | Select-Object -First 1
        if ($Match) {
            $Expected = $Match.Matches[0].Groups[1].Value.ToLowerInvariant()
            $Actual = (Get-FileHash -Path $BinPath -Algorithm SHA256).Hash.ToLowerInvariant()
            if ($Actual -ne $Expected) {
                throw "Checksum mismatch for $Asset"
            }
        }
    } catch {
        if ($_.Exception.Message -like "Checksum mismatch*") { throw }
    }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $Dest = Join-Path $InstallDir "kanade.exe"
    Move-Item -Path $BinPath -Destination $Dest -Force

    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $PathParts = if ($UserPath) { $UserPath -split ";" | Where-Object { $_ -ne "" } } else { @() }
    if ($PathParts -notcontains $InstallDir) {
        $NewPath = ($PathParts + $InstallDir) -join ";"
        [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")
        $env:Path = "$InstallDir;$env:Path"
        Write-Host "Added $InstallDir to your user PATH."
    }

    Write-Host "Installed kanade to $Dest"
} finally {
    Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
