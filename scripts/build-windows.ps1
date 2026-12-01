param([switch]$SkipInstaller, [switch]$PrepareRelease)
$ErrorActionPreference = "Stop"
if ($SkipInstaller -and $PrepareRelease) {
    throw "Release preparation requires both the installer and the portable package"
}
$previousGoFlags = $env:GOFLAGS
$env:GOFLAGS = ("$previousGoFlags -buildvcs=false").Trim()
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    go test ./...
    if ($LASTEXITCODE -ne 0) { throw "Tests failed" }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw "Static checks failed" }
    $buildArgs = @("tool", "mygo", "build", "-platform", "windows/amd64")
    if ($SkipInstaller) { $buildArgs += "-skip-installer" }
    & go @buildArgs
    if ($LASTEXITCODE -ne 0) { throw "MyGo build failed" }
    $packageArgs = @("run", "./cmd/package")
    if ($PrepareRelease) { $packageArgs += @("-release-dir", "dist/windows-release") }
    & go @packageArgs
    if ($LASTEXITCODE -ne 0) { throw "Portable package failed" }
} finally {
    $env:GOFLAGS = $previousGoFlags
    Pop-Location
}
