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
    go tool mygo vet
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
    # The updater runs a copy before opening SQLite or initializing the UI.
    # It must start without DLLs or OCR resources next to that copy.
    $helperProbeRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("GrabVault-helper-check-" + [guid]::NewGuid().ToString("N"))
    try {
        [void](New-Item -ItemType Directory -Path $helperProbeRoot)
        $helperProbeExe = Join-Path $helperProbeRoot "GrabVault-update-helper.exe"
        Copy-Item -LiteralPath "dist/windows-amd64/GrabVault.exe" -Destination $helperProbeExe
        $helperProbeInfo = [System.Diagnostics.ProcessStartInfo]::new($helperProbeExe)
        $helperProbeInfo.Arguments = "--grabvault-apply-update"
        $helperProbeInfo.UseShellExecute = $false
        $helperProbeInfo.CreateNoWindow = $true
        $helperProbe = [System.Diagnostics.Process]::Start($helperProbeInfo)
        if (-not $helperProbe.WaitForExit(10000)) {
            $helperProbe.Kill()
            $helperProbe.WaitForExit()
            throw "Update helper did not exit for an incomplete command"
        }
        if ($helperProbe.ExitCode -ne 1) { throw "Update helper could not start independently of application resources" }
        $helperProbe.Dispose()
        Write-Host "Update helper entry-point smoke test passed"
    } finally {
        if (Test-Path -LiteralPath $helperProbeRoot) { Remove-Item -LiteralPath $helperProbeRoot -Recurse -Force }
    }
    $packageArgs = @("run", "./cmd/package")
    if ($PrepareRelease) { $packageArgs += @("-release-dir", "dist/windows-release") }
    & go @packageArgs
    if ($LASTEXITCODE -ne 0) { throw "Portable package failed" }
} finally {
    $env:GOFLAGS = $previousGoFlags
    Pop-Location
}
