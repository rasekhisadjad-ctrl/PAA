. "$PSScriptRoot\common.ps1"
$root=Get-ProjectRoot; $feature=Get-FeatureDir $root
foreach($entry in @('research.md','data-model.md','quickstart.md')) { $target=Join-Path $feature $entry; if(!(Test-Path $target)){Set-Content -Encoding UTF8 $target "# $entry`n`n[Document evidence, not assumptions]"}}
Write-Host "Plan artifacts: $feature"
