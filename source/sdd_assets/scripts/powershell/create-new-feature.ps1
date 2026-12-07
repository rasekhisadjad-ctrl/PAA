param([Parameter(Mandatory=$true)][string]$Feature)
. "$PSScriptRoot\common.ps1"
$root=Get-ProjectRoot
if($Feature -notmatch '^[0-9]{3}-[a-z0-9-]{3,80}$'){throw 'Use 001-feature-name format'}
$path=Join-Path $root "specs\$Feature"
if(Test-Path $path){throw 'Feature already exists'}
New-Item -ItemType Directory -Path $path -Force | Out-Null
Copy-Item (Join-Path $root '.specify\templates\spec-template.md') (Join-Path $path 'spec.md')
Copy-Item (Join-Path $root '.specify\templates\plan-template.md') (Join-Path $path 'plan.md')
Copy-Item (Join-Path $root '.specify\templates\tasks-template.md') (Join-Path $path 'tasks.md')
New-Item -ItemType Directory -Path (Join-Path $path 'contracts') -Force | Out-Null
New-Item -ItemType Directory -Path (Join-Path $path 'checklists') -Force | Out-Null
Copy-Item (Join-Path $root '.specify\templates\checklist-template.md') (Join-Path $path 'checklists\requirements.md')
@{feature_dir="specs/$Feature"} | ConvertTo-Json | Set-Content -Encoding UTF8 (Join-Path $root '.specify\feature.json')
Write-Host "Created $path"
