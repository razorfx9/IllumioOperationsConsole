param(
    [Parameter(Mandatory = $true)]
    [string]$RuntimeSource
)

$ErrorActionPreference = 'Stop'
$projectRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$releaseRoot = [IO.Path]::GetFullPath((Join-Path $projectRoot 'release'))
$packageRoot = [IO.Path]::GetFullPath((Join-Path $projectRoot 'build\release-package'))
$bundleName = 'Illumio-Operations-Console-1.0.0-windows-x64'
$releaseTag = 'operations-console-v1.0.0'
$expectedRuntimeExeSha256 = '5453D483F34635062EFA0AC43BE98FFB62A10542821361AE3A759DDD96629430'
$stage = [IO.Path]::GetFullPath((Join-Path $packageRoot $bundleName))
$archive = [IO.Path]::GetFullPath((Join-Path $releaseRoot ($bundleName + '.zip')))
$runtimeSourcePath = [IO.Path]::GetFullPath((Join-Path $projectRoot $RuntimeSource))
$runtimeExe = Join-Path $runtimeSourcePath 'msedgewebview2.exe'

function Assert-ChildPath([string]$Path, [string]$Parent) {
    $resolvedPath = [IO.Path]::GetFullPath($Path)
    $resolvedParent = [IO.Path]::GetFullPath($Parent).TrimEnd('\') + '\'
    if (-not $resolvedPath.StartsWith($resolvedParent, [StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing operation outside $resolvedParent : $resolvedPath"
    }
}

function Get-RelativePath([string]$Base, [string]$Path) {
    $baseUri = New-Object Uri(([IO.Path]::GetFullPath($Base).TrimEnd('\') + '\'))
    $pathUri = New-Object Uri([IO.Path]::GetFullPath($Path))
    return [Uri]::UnescapeDataString($baseUri.MakeRelativeUri($pathUri).ToString()).Replace('/', '\')
}

Assert-ChildPath $stage $packageRoot
Assert-ChildPath $archive $releaseRoot
if (-not (Test-Path -LiteralPath $runtimeExe -PathType Leaf)) {
    throw "Fixed WebView2 runtime is incomplete: $runtimeExe was not found"
}
$runtimeHash = (Get-FileHash -LiteralPath $runtimeExe -Algorithm SHA256).Hash
if ($runtimeHash -ne $expectedRuntimeExeSha256) {
    throw "Fixed WebView2 runtime hash mismatch: expected $expectedRuntimeExeSha256, got $runtimeHash"
}

New-Item -ItemType Directory -Force -Path $releaseRoot | Out-Null
New-Item -ItemType Directory -Force -Path $packageRoot | Out-Null
if (Test-Path -LiteralPath $stage) {
    Remove-Item -LiteralPath $stage -Recurse -Force
}
if (Test-Path -LiteralPath $archive) {
    Remove-Item -LiteralPath $archive -Force
}

$env:GOCACHE = Join-Path $projectRoot '.gocache'
Push-Location $projectRoot
try {
	$localWails = Join-Path $projectRoot '.tools\wails.exe'
	if (Test-Path -LiteralPath $localWails -PathType Leaf) {
		& $localWails build -clean -m -trimpath -webview2 error -o IllumioOperationsConsole.exe -ldflags "-X github.com/razorfx9/IllumioOperationsConsole/utils.Version=1.0.0 -X github.com/razorfx9/IllumioOperationsConsole/utils.Commit=$releaseTag"
	} else {
		& go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build -clean -m -trimpath -webview2 error -o IllumioOperationsConsole.exe -ldflags "-X github.com/razorfx9/IllumioOperationsConsole/utils.Version=1.0.0 -X github.com/razorfx9/IllumioOperationsConsole/utils.Commit=$releaseTag"
	}
    if ($LASTEXITCODE -ne 0) { throw "Wails build failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}

New-Item -ItemType Directory -Force -Path $stage | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $stage 'runtime\WebView2') | Out-Null
foreach ($dataDirectory in @('config', 'logs', 'monitoring', 'runs', 'webview2')) {
    New-Item -ItemType Directory -Force -Path (Join-Path $stage "data\$dataDirectory") | Out-Null
}
New-Item -ItemType Directory -Force -Path (Join-Path $stage 'LICENSES\go') | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $stage 'LICENSES\npm') | Out-Null

Copy-Item -LiteralPath (Join-Path $projectRoot 'build\bin\IllumioOperationsConsole.exe') -Destination $stage
Copy-Item -Path (Join-Path $runtimeSourcePath '*') -Destination (Join-Path $stage 'runtime\WebView2') -Recurse -Force
Copy-Item -LiteralPath (Join-Path $projectRoot 'packaging\portable.manifest.json') -Destination $stage
Copy-Item -LiteralPath (Join-Path $projectRoot 'packaging\README-PORTABLE.txt') -Destination $stage
Copy-Item -LiteralPath (Join-Path $projectRoot 'packaging\THIRD-PARTY-NOTICES.txt') -Destination $stage
Copy-Item -LiteralPath (Join-Path $projectRoot 'packaging\BUILDING.txt') -Destination $stage
Copy-Item -LiteralPath (Join-Path $projectRoot 'PROVENANCE.md') -Destination $stage
Copy-Item -LiteralPath (Join-Path $projectRoot 'LICENSE') -Destination (Join-Path $stage 'LICENSES\Illumio-Operations-Console-Apache-2.0.txt')
Set-Content -LiteralPath (Join-Path $stage 'data\config\pce.yaml') -Value "{}" -Encoding ascii

$forbiddenPortableFiles = @('vault.dat', 'settings.json', 'metrics.db', 'monitoring.log')
$unexpectedPortableData = Get-ChildItem -LiteralPath (Join-Path $stage 'data') -Recurse -File | Where-Object { $forbiddenPortableFiles -contains $_.Name }
if ($unexpectedPortableData) {
    throw "Clean portable package contains state or secrets: $($unexpectedPortableData.FullName -join ', ')"
}

Push-Location $projectRoot
try {
    # License collection is deliberately offline: release packaging must not
    # fetch test-only transitive metadata after the application has built.
    $previousGoProxy = $env:GOPROXY
    try {
        $env:GOPROXY = 'off'
        $moduleLines = @(& go list -e -m -f '{{if .Dir}}{{.Path}}|{{.Dir}}{{end}}' all 2>$null)
    } finally {
        $env:GOPROXY = $previousGoProxy
    }
    foreach ($line in $moduleLines) {
        $parts = $line -split '\|', 2
        if ($parts.Count -ne 2 -or [string]::IsNullOrWhiteSpace($parts[1])) { continue }
        $license = Get-ChildItem -LiteralPath $parts[1] -File -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(LICENSE|LICENCE|COPYING|NOTICE)(\..*)?$' } | Select-Object -First 1
        if ($license) {
            $safeName = ($parts[0] -replace '[^a-zA-Z0-9._-]', '_') + '.txt'
            Copy-Item -LiteralPath $license.FullName -Destination (Join-Path $stage "LICENSES\go\$safeName") -Force
        }
    }
} finally {
    Pop-Location
}

$nodeModules = Join-Path $projectRoot 'frontend\node_modules'
if (Test-Path -LiteralPath $nodeModules) {
    Get-ChildItem -LiteralPath $nodeModules -Directory | ForEach-Object {
        $packageDirectories = if ($_.Name.StartsWith('@')) { Get-ChildItem -LiteralPath $_.FullName -Directory } else { @($_) }
        foreach ($packageDirectory in $packageDirectories) {
            $license = Get-ChildItem -LiteralPath $packageDirectory.FullName -File -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^(LICENSE|LICENCE|COPYING|NOTICE)(\..*)?$' } | Select-Object -First 1
            if ($license) {
                $relative = Get-RelativePath $nodeModules $packageDirectory.FullName
                $safeName = ($relative -replace '[^a-zA-Z0-9._-]', '_') + '.txt'
                Copy-Item -LiteralPath $license.FullName -Destination (Join-Path $stage "LICENSES\npm\$safeName") -Force
            }
        }
    }
}

$bundleChecksums = foreach ($file in Get-ChildItem -LiteralPath $stage -Recurse -File | Where-Object { $_.Name -ne 'checksums.txt' } | Sort-Object FullName) {
    $relative = Get-RelativePath $stage $file.FullName
    $hash = Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256
    "$($hash.Hash) *$relative"
}
$bundleChecksums | Set-Content -LiteralPath (Join-Path $stage 'checksums.txt') -Encoding ascii

Compress-Archive -LiteralPath $stage -DestinationPath $archive -CompressionLevel Optimal
$archiveHash = Get-FileHash -LiteralPath $archive -Algorithm SHA256
"$($archiveHash.Hash) *$([IO.Path]::GetFileName($archive))" | Set-Content -LiteralPath (Join-Path $releaseRoot 'checksums.txt') -Encoding ascii

Write-Host "Portable bundle: $archive"
Write-Host "Archive SHA-256: $($archiveHash.Hash)"
