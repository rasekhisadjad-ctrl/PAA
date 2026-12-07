# One entry point for analysts, maintainers and CI. Compatible with PowerShell 5.1.
param(
    [Parameter(Position=0,Mandatory=$true)]
    [ValidateSet('check','build','scan','smoke','github-setup','package')][string]$Command,
    [switch]$Browser,
    [switch]$Race,
    [switch]$History
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$python = Get-Command python -ErrorAction Stop
$arguments = @('-X','utf8',(Join-Path $PSScriptRoot 'maintenance.py'),$Command)
if ($Browser) { $arguments += '--browser' }
if ($Race) { $arguments += '--race' }
if ($History) { $arguments += '--history' }
Push-Location $root
try {
    & $python.Source @arguments
    $result = $LASTEXITCODE
} finally {
    Pop-Location
}
exit $result
