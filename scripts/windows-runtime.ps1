function Get-VisualCppRuntimeDirectory {
    param([Parameter(Mandatory = $true)][string]$RedistRoot)

    $requiredFiles = @("msvcp140.dll", "vcruntime140.dll", "vcruntime140_1.dll")
    $candidates = foreach ($root in Get-ChildItem -LiteralPath $RedistRoot -Directory) {
        $architecture = Join-Path $root.FullName "x64"
        if (-not (Test-Path -LiteralPath $architecture -PathType Container)) { continue }
        foreach ($directory in Get-ChildItem -LiteralPath $architecture -Directory -Filter 'Microsoft.VC*.CRT') {
            $complete = $true
            foreach ($name in $requiredFiles) {
                if (-not (Test-Path -LiteralPath (Join-Path $directory.FullName $name) -PathType Leaf)) {
                    $complete = $false
                    break
                }
            }
            if (-not $complete) { continue }
            # Visual Studio includes aliases such as v145 alongside numeric
            # directories. Compare the DLL version, not the directory name.
            $runtime = Get-Item -LiteralPath (Join-Path $directory.FullName "vcruntime140.dll")
            $info = $runtime.VersionInfo
            [pscustomobject]@{
                Directory = $directory
                Version = [version]::new($info.FileMajorPart, $info.FileMinorPart, $info.FileBuildPart, $info.FilePrivatePart)
            }
        }
    }
    $candidates | Sort-Object Version -Descending | Select-Object -First 1 -ExpandProperty Directory
}
