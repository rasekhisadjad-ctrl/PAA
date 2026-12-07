$ErrorActionPreference = 'Stop'
function Get-ProjectRoot { return (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path }
function Get-FeatureDir { param([string]$Root) $f=Get-Content (Join-Path $Root '.specify\feature.json') -Raw | ConvertFrom-Json; return (Join-Path $Root $f.feature_dir) }
