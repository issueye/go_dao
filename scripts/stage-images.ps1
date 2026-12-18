[CmdletBinding()]
param(
    [string]$Source = (Join-Path $env:APPDATA 'Vessel\workspace\artifacts'),
    [switch]$Clean
)

$ErrorActionPreference = 'Stop'
$targetDir = Join-Path (Split-Path -Parent $PSScriptRoot) 'resources\images'

if (-not (Test-Path -LiteralPath $Source -PathType Container)) {
    Write-Error "Image directory not found: $Source"
    exit 1
}

$sourceDir = (Resolve-Path -LiteralPath $Source).Path
$images = @(Get-ChildItem -LiteralPath $sourceDir -File -Filter '*.img' | Sort-Object Name)
if ($images.Count -eq 0) {
    Write-Error "No .img files found in $sourceDir"
    exit 1
}

if (-not (Test-Path -LiteralPath $targetDir -PathType Container)) {
    New-Item -ItemType Directory -Path $targetDir -Force | Out-Null
}
$resolvedTarget = (Resolve-Path -LiteralPath $targetDir).Path
if ($sourceDir -eq $resolvedTarget) {
    Write-Error "Source and destination must be different directories: $sourceDir"
    exit 1
}
if ($Clean) {
    Get-ChildItem -LiteralPath $resolvedTarget -File -Filter '*.img' | Remove-Item -Force
}

foreach ($image in $images) {
    Copy-Item -LiteralPath $image.FullName -Destination (Join-Path $resolvedTarget $image.Name) -Force
    Write-Host ("  {0}  {1:N1} MB" -f $image.Name, ($image.Length / 1MB))
}
$total = ($images | Measure-Object Length -Sum).Sum
Write-Host ("Staged {0} .img file(s) in {1} ({2:N1} MB)" -f $images.Count, $resolvedTarget, ($total / 1MB))
