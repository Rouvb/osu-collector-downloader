$ErrorActionPreference = 'Stop'
Push-Location -LiteralPath $PSScriptRoot
try {
    New-Item -ItemType Directory -Force -Path bin | Out-Null
    go run github.com/tc-hib/go-winres@v0.3.3 make --arch (go env GOARCH) --in assets/winres.json --out cmd/osu-collector-gui/rsrc
    if ($LASTEXITCODE -ne 0) { throw 'Windows resource build failed' }
    go build -trimpath -tags 'desktop,production' -ldflags '-s -w -H=windowsgui' -o bin/osu-collector-downloader-gui.exe ./cmd/osu-collector-gui
    if ($LASTEXITCODE -ne 0) { throw 'GUI build failed' }
    go build -trimpath -ldflags '-s -w' -o bin/osu-collector-downloader.exe ./cmd/osu-collector-downloader
    if ($LASTEXITCODE -ne 0) { throw 'CLI build failed' }
    Get-Item bin/osu-collector-downloader-gui.exe,bin/osu-collector-downloader.exe | Select-Object FullName,Length
} finally {
    Pop-Location
}
