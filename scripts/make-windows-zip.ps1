[CmdletBinding()]
param(
    [string]$Dist = ''
)

$ErrorActionPreference = 'Stop'
if ($Dist -eq '') {
    $Dist = Join-Path (Split-Path -Parent $PSScriptRoot) 'dist\windows-amd64'
}
Add-Type -AssemblyName System.IO.Compression.FileSystem
Add-Type -AssemblyName System.IO.Compression
if (-not (Test-Path -LiteralPath $Dist -PathType Container)) {
    Write-Error "Windows distribution directory not found: $Dist"
    exit 1
}

$distDir = (Resolve-Path -LiteralPath $Dist).Path
$zipPath = Join-Path $distDir 'Vessel-windows-amd64.zip'
if (Test-Path -LiteralPath $zipPath) {
    Remove-Item -LiteralPath $zipPath -Force
}
$tempZip = Join-Path ([IO.Path]::GetTempPath()) ('Vessel-windows-amd64-' + [guid]::NewGuid().ToString('N') + '.zip')
try {
    $files = @(Get-ChildItem -LiteralPath $distDir -Recurse -File -Force | Where-Object { $_.FullName -ne $zipPath })
    $stream = [IO.File]::Open($tempZip, [IO.FileMode]::CreateNew)
    try {
        $archive = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Create)
        try {
            foreach ($file in $files) {
                $relative = $file.FullName.Substring($distDir.Length + 1).Replace('\', '/')
                $entry = $archive.CreateEntry($relative, [IO.Compression.CompressionLevel]::Optimal)
                $entry.LastWriteTime = $file.LastWriteTime
                $input = [IO.File]::OpenRead($file.FullName)
                $output = $entry.Open()
                try { $input.CopyTo($output) }
                finally { $output.Dispose(); $input.Dispose() }
            }
        }
        finally { $archive.Dispose() }
    }
    finally { $stream.Dispose() }
    Move-Item -LiteralPath $tempZip -Destination $zipPath
}
catch {
    if (Test-Path -LiteralPath $tempZip) { Remove-Item -LiteralPath $tempZip -Force }
    throw
}
Write-Host ("Windows zip: {0} ({1:N1} MB)" -f $zipPath, ((Get-Item -LiteralPath $zipPath).Length / 1MB))
