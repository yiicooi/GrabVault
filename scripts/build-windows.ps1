param([switch]$SkipInstaller, [switch]$PrepareRelease)
$ErrorActionPreference = "Stop"
if ($SkipInstaller -and $PrepareRelease) {
    throw "Release preparation requires both the installer and the portable package"
}
$previousGoFlags = $env:GOFLAGS
$previousOCRBundle = $env:GRABVAULT_OCR_BUNDLE
$previousTestRuntime = $env:GRABVAULT_OCR_TEST_RUNTIME
$env:GOFLAGS = ("$previousGoFlags -buildvcs=false").Trim()
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    go test ./...
    if ($LASTEXITCODE -ne 0) { throw "Tests failed" }
    go test github.com/egoist/mygo/internal/windows -run '^TestTrayRefused$' -count=1
    if ($LASTEXITCODE -ne 0) { throw "Windows tray backend regression failed" }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw "Static checks failed" }
    & ./scripts/test-windows-runtime.ps1
    & ./scripts/build-ocr.ps1
    $env:GRABVAULT_OCR_BUNDLE = (Resolve-Path "resources/windows-amd64/ocr").Path
    $env:GRABVAULT_OCR_TEST_RUNTIME = (Resolve-Path "build/ocr-native-windows/runtime-fixture/onnxruntime.dll").Path
    try {
        go test ./internal/ocr -run '^TestNative' -count=1 -timeout 120s
        if ($LASTEXITCODE -ne 0) { throw "Native OCR smoke tests failed" }
    } finally {
        $env:GRABVAULT_OCR_BUNDLE = $previousOCRBundle
        $env:GRABVAULT_OCR_TEST_RUNTIME = $previousTestRuntime
    }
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
