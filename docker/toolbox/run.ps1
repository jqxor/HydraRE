param(
  [Parameter(ValueFromRemainingArguments = $true)]
  [string[]] $Command
)
$ErrorActionPreference = 'Stop'
$root = Resolve-Path (Join-Path $PSScriptRoot '..\..')
if (-not $env:HYDRARE_WORKSPACE) { $env:HYDRARE_WORKSPACE = $root.Path }
if (-not $Command -or $Command.Count -eq 0) {
  Write-Host '用法: .\docker\toolbox\run.ps1 <命令>' -ForegroundColor Yellow
  Write-Host '示例: .\docker\toolbox\run.ps1 "jadx --version"'
  exit 1
}
docker compose -f (Join-Path $PSScriptRoot 'compose.yml') run --rm toolbox ($Command -join ' ')
exit $LASTEXITCODE
