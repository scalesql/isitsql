param(
    # Build with the Go race detector (needs cgo and a working gcc)
    [switch]$race
)
$ErrorActionPreference = "Stop"
$sha1 = (git describe --tags --dirty --always).Trim()
# Write-Output "Git: $sha1"
$now = Get-Date -Format "yyyy'-'MM'-'dd'T'HH':'mm':'sszzz"
$path = "github.com/scalesql/isitsql/internal/build"
$flags = @()
$flags += "-X main.buildGit=$($sha1)"
$flags += "-X main.buildDate=$($now)"
$flags += "-X '$path.builtFlag=$now'"
$flags += "-X '$path.commitFlag=$sha1'" 
$flags += "-X '$path.versionFlag=0.1'"
# $flags += "-trimpath=C:\\dev\\github.com\\isitsql"
$flagParameters = $flags -Join " "

$buildArgs = @("build", "-tags", "dev", "-ldflags", $flagParameters, "-trimpath")
if ($race) {
    $env:CGO_ENABLED = "1"
    $buildArgs += "-race"
    # Race reports go to log\race.<pid> instead of stderr. Clear old ones first.
    New-Item -ItemType Directory -Force -Path .\log | Out-Null
    Remove-Item .\log\race.* -ErrorAction SilentlyContinue
    $env:GORACE = "log_path=log/race"
    Write-Output "Building (race detector enabled, reports to log\race.<pid>)..."
} else {
    Write-Output "Building..."
}
$buildArgs += "./cmd/isitsql"

# Remove the old exe so a failed build can never run a stale binary
if (Test-Path .\isitsql.exe) {
    Remove-Item .\isitsql.exe
}

& go @buildArgs
# go build  -ldflags "$($flagParameters)" -trimpath ./cmd/isitsql
if ($LastExitCode -ne 0) {
    Write-Host "BUILD FAILED (exit code $LastExitCode). Not running isitsql.exe." -ForegroundColor Red
    exit $LastExitCode
}
if (-not (Test-Path .\isitsql.exe)) {
    Write-Host "BUILD FAILED: isitsql.exe was not produced. Not running." -ForegroundColor Red
    exit 1
}
Write-Output "----------------------------------------------------"
.\isitsql.exe -debug
Write-Output "LastExitCode: $($LastExitCode)"
if ($race) {
    $raceLogs = Get-ChildItem .\log\race.* -ErrorAction SilentlyContinue
    if ($raceLogs) {
        Write-Host "Race reports written to:" -ForegroundColor Yellow
        $raceLogs | ForEach-Object { Write-Host "  $($_.FullName)" -ForegroundColor Yellow }
    } else {
        Write-Output "No race reports written."
    }
}
