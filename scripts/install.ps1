<#
.SYNOPSIS
Installs Irkki with a desktop shortcut on Windows.

.DESCRIPTION
Without -Binary it builds .\cmd\irkki from this checkout, which needs Go
and a C compiler (for example MSYS2 or TDM-GCC). The program goes to
%LOCALAPPDATA%\Programs\Irkki with its icon, and a Start Menu shortcut is
created. The shortcut starts irkki.exe with --gui. Running irkki.exe in a console
still opens the terminal client. -Uninstall removes both.

.EXAMPLE
.\scripts\install.ps1
.\scripts\install.ps1 -Binary C:\Downloads\irkki.exe
.\scripts\install.ps1 -Uninstall
#>
param(
	[string]$Binary,
	[string]$Prefix = (Join-Path $env:LOCALAPPDATA 'Programs\Irkki'),
	[switch]$Uninstall
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'Irkki.lnk'

if ($Uninstall) {
	Remove-Item -Force -ErrorAction SilentlyContinue $shortcut
	Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $Prefix
	Write-Host "removed Irkki from $Prefix"
	return
}

$built = $null
if (-not $Binary) {
	if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
		throw 'Go is not installed. Install it, or pass -Binary PATH.'
	}
	$built = Join-Path ([IO.Path]::GetTempPath()) ('irkki-' + [guid]::NewGuid() + '.exe')
	$version = (git -C $root describe --tags --always 2>$null) -replace '^v', ''
	if (-not $version) { $version = 'dev' }
	$date = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
	$pkg = 'github.com/rnocx/irkki'
	Write-Host 'building irkki'
	Push-Location $root
	try {
		$env:CGO_ENABLED = '1'
		go build -tags gui -trimpath -ldflags "-s -w -X $pkg/internal/version.Version=$version -X $pkg/internal/version.BuildDate=$date" -o $built ./cmd/irkki
		if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
	} finally {
		Pop-Location
	}
	$Binary = $built
}
if (-not (Test-Path $Binary)) { throw "no such file: $Binary" }

New-Item -ItemType Directory -Force -Path $Prefix | Out-Null
$exe = Join-Path $Prefix 'irkki.exe'
$icon = Join-Path $Prefix 'irkki.ico'
Copy-Item -Force $Binary $exe
Copy-Item -Force (Join-Path $root 'packaging\irkki.ico') $icon
if ($built) { Remove-Item -Force $built }

$link = (New-Object -ComObject WScript.Shell).CreateShortcut($shortcut)
$link.TargetPath = $exe
$link.Arguments = '--gui'
$link.WorkingDirectory = $Prefix
$link.IconLocation = $icon
$link.Description = 'Irkki IRC client'
$link.Save()
Write-Host "installed $exe"
Write-Host "Start Menu shortcut: $shortcut"
