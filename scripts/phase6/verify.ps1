# Run in a fresh pwsh process. All writes stay in the generated directory.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$binary = (Resolve-Path 'bin/shelldrift.exe').Path
$base = [System.IO.Directory]::CreateTempSubdirectory('shelldrift-').FullName
$project = Join-Path $base 'Örnek proje SECRET_6'
$env:USERPROFILE = Join-Path $base 'home'
$env:APPDATA = Join-Path $env:USERPROFILE 'AppData\Roaming'
$env:FAKE_TOKEN = 'SECRET_6'
New-Item -ItemType Directory -Path $project,$env:APPDATA | Out-Null
Push-Location $project
try {
    Set-Content -LiteralPath '.env' -Value 'TOKEN=SECRET_6'
    Set-Content -LiteralPath 'node.cmd' -Value '@echo SECRET_6 > executed'
    $env:Path = $project
    $env:PATHEXT = '.CMD;.EXE'
    $clock = [Diagnostics.Stopwatch]::StartNew()
    $raw = & $binary baseline --tool node --source simulation --json
    $code = $LASTEXITCODE
    $clock.Stop()
    if ($raw -match 'SECRET_6' -or $code -ne 2) { throw 'Unexpected baseline output' }
    $report = $raw | ConvertFrom-Json
    if ($report.result -ne 'REFERENCE_INCOMPLETE' -or $report.tools[0].current.state -ne 'path_only') {
        throw 'Expected a path-only command'
    }
    if (Test-Path 'executed') { throw 'The project wrapper ran' }
    Write-Output "PASS project wrapper, Path, PATHEXT and privacy ($($clock.ElapsedMilliseconds) ms)"
} finally {
    Pop-Location
    Remove-Item -Recurse -Force -LiteralPath $base
}
exit 0
