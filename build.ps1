param([string]$Go = "go", [string]$Python = "python", [string]$Rcodesign)
$ErrorActionPreference = "Stop"
$argsForBuild = @((Join-Path $PSScriptRoot "packaging/build.py"), "--go", $Go)
if ($Rcodesign) { $argsForBuild += @("--rcodesign", $Rcodesign) }
& $Python @argsForBuild
exit $LASTEXITCODE
