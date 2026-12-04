$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "windows-runtime.ps1")

$testRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("GrabVault-runtime-test-" + [guid]::NewGuid().ToString("N"))
try {
    $alias = Join-Path $testRoot "v145/x64/Microsoft.VC145.CRT"
    [void](New-Item -ItemType Directory -Path $alias -Force)
    foreach ($name in @("msvcp140.dll", "vcruntime140.dll", "vcruntime140_1.dll")) {
        Copy-Item -LiteralPath (Join-Path ([Environment]::SystemDirectory) $name) -Destination $alias
    }
    # A higher-looking numeric name must not hide the complete alias directory.
    [void](New-Item -ItemType Directory -Path (Join-Path $testRoot "99.0.0/x64/Microsoft.VC999.CRT") -Force)
    [void](New-Item -ItemType Directory -Path (Join-Path $testRoot "unexpected-name") -Force)
    $runtime = Get-VisualCppRuntimeDirectory -RedistRoot $testRoot
    if ($null -eq $runtime -or $runtime.FullName -ne (Get-Item -LiteralPath $alias).FullName) {
        throw "A complete v145 runtime directory was not selected"
    }
    Remove-Item -LiteralPath (Join-Path $alias "vcruntime140_1.dll")
    if ($null -ne (Get-VisualCppRuntimeDirectory -RedistRoot $testRoot)) {
        throw "An incomplete runtime directory was selected"
    }
    Write-Host "Visual C++ runtime discovery tests passed"
} finally {
    if (Test-Path -LiteralPath $testRoot) { Remove-Item -LiteralPath $testRoot -Recurse -Force }
}
