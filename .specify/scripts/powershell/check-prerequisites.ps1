# PAA adapter for Spec Kit's active-feature prerequisite contract.
param([switch]$Json,[switch]$RequireSpec,[switch]$RequireTasks,[switch]$IncludeTasks,[switch]$PathsOnly,[switch]$Help)
$ErrorActionPreference='Stop'
. "$PSScriptRoot\common.ps1"
if($Help){Write-Output 'check-prerequisites.ps1 [-Json] [-RequireSpec] [-RequireTasks] [-IncludeTasks] [-PathsOnly]';exit 0}
$root=Get-ProjectRoot
$feature=[IO.Path]::GetFullPath((Get-FeatureDir $root))
$prefix=[IO.Path]::GetFullPath((Join-Path $root 'specs'))+[IO.Path]::DirectorySeparatorChar
if(-not $feature.StartsWith($prefix,[StringComparison]::OrdinalIgnoreCase)){throw 'Unsafe feature_dir'}
$need=@((Join-Path $root '.specify/memory/constitution.md'),(Join-Path $feature 'plan.md'))
if($RequireSpec){$need+=(Join-Path $feature 'spec.md')}
if($RequireTasks){$need+=(Join-Path $feature 'tasks.md')}
foreach($p in $need){if(-not(Test-Path -LiteralPath $p -PathType Leaf)){throw "Missing required file: $p"}}
$docs=@('research.md','data-model.md','contracts/','quickstart.md') | Where-Object {Test-Path (Join-Path $feature $_)}
if($IncludeTasks -and (Test-Path (Join-Path $feature 'tasks.md'))){$docs+= 'tasks.md'}
$out=@{FEATURE_DIR=$feature;AVAILABLE_DOCS=@($docs)}
if($PathsOnly){$out=@{REPO_ROOT=$root;BRANCH=(Split-Path $feature -Leaf);FEATURE_DIR=$feature;FEATURE_SPEC=(Join-Path $feature 'spec.md');IMPL_PLAN=(Join-Path $feature 'plan.md');TASKS=(Join-Path $feature 'tasks.md')}}
if($Json){$out | ConvertTo-Json -Depth 4 -Compress}else{$out}
