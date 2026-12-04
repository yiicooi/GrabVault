param([string]$OutputDirectory = "resources/windows-amd64/ocr")
$ErrorActionPreference = "Stop"
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    # Build tools are needed by developers/CI only. End users receive the
    # native worker, models, runtime and VC runtime DLLs in the OCR directory.
    $vswhere = Join-Path ${env:ProgramFiles(x86)} "Microsoft Visual Studio/Installer/vswhere.exe"
    if (-not (Test-Path -LiteralPath $vswhere)) { throw "Install Visual Studio Build Tools with Desktop development with C++." }
    $vsRoot = & $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath
    if (-not $vsRoot) { throw "Visual Studio C++ x64 build tools are required for the OCR worker." }
    $cmake = Get-Command cmake -ErrorAction SilentlyContinue
    if ($cmake) { $cmakePath = $cmake.Source } else {
        $cmakePath = Join-Path $vsRoot "Common7/IDE/CommonExtensions/Microsoft/CMake/CMake/bin/cmake.exe"
        if (-not (Test-Path -LiteralPath $cmakePath)) { throw "Install CMake 3.24+ or the Visual Studio C++ CMake tools." }
    }
    go run ./cmd/ocr-assets -out $OutputDirectory
    if ($LASTEXITCODE -ne 0) { throw "Could not prepare OCR dependencies" }
    $ocrCache = (Resolve-Path "build/ocr-deps").Path
    $ocrOutput = (Resolve-Path $OutputDirectory).Path
    # Keep -D values as strings: PowerShell can split an unquoted dotted value
    # such as -DCMAKE_POLICY_VERSION_MINIMUM=3.5 into separate native arguments.
    $configureArguments = @(
        "-S", "native/ocr", "-B", "build/ocr-native-windows", "-A", "x64",
        "-DONNXRUNTIME_ROOT=$ocrCache/ort",
        "-DOPENCV_SOURCE=$ocrCache/opencv/opencv-4.12.0",
        "-DCLIPPER_SOURCE=$ocrCache/clipper/Clipper2-Clipper2_1.5.4",
        "-DCMAKE_INSTALL_PREFIX=$ocrOutput",
        "-DCMAKE_POLICY_VERSION_MINIMUM:STRING=3.5"
    )
    & $cmakePath @configureArguments
    if ($LASTEXITCODE -ne 0) { throw "OCR CMake configuration failed" }
    & $cmakePath --build build/ocr-native-windows --config Release --target GrabVaultOCR --parallel 4
    if ($LASTEXITCODE -ne 0) { throw "OCR worker build failed" }
    & $cmakePath --install build/ocr-native-windows --config Release --component Unspecified
    if ($LASTEXITCODE -ne 0) { throw "OCR worker installation failed" }
    $crtRoot = Get-ChildItem -LiteralPath (Join-Path $vsRoot "VC/Redist/MSVC") -Directory |
        Sort-Object { [version]$_.Name } -Descending | Select-Object -First 1
    if (-not $crtRoot) { throw "Visual Studio VC runtime redistribution files are missing" }
    $crt = Get-ChildItem -LiteralPath (Join-Path $crtRoot.FullName "x64") -Directory -Filter 'Microsoft.VC*.CRT' |
        Select-Object -First 1
    if (-not $crt) { throw "The x64 VC runtime redistribution directory is missing" }
    Get-ChildItem -LiteralPath $crt.FullName -Filter '*.dll' | Copy-Item -Destination $ocrOutput -Force
    foreach ($name in @("msvcp140.dll", "vcruntime140.dll", "vcruntime140_1.dll")) {
        if (-not (Test-Path -LiteralPath (Join-Path $ocrOutput $name))) { throw "Missing OCR runtime: $name" }
    }
    go run ./cmd/ocr-assets -out $ocrOutput -finalize
    if ($LASTEXITCODE -ne 0) { throw "OCR bundle validation failed" }
} finally { Pop-Location }
