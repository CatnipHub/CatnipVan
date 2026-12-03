# Build catnipvan-host.exe (Win32/x86) with MSVC — no csc required for MC path.
# Usage (from repo root): powershell -File native/host/build.ps1

$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$build = Join-Path $here "build"

if (-not (Get-Command cmake -ErrorAction SilentlyContinue)) {
  Write-Error "cmake not found; install CMake and Visual Studio C++ workload."
}

$vsWhere = "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe"
if (-not (Test-Path $vsWhere)) {
  Write-Error "vswhere not found; install Visual Studio."
}
$vsPath = & $vsWhere -latest -products * -requires Microsoft.Component.MSBuild -property installationPath
$devCmd = Join-Path $vsPath "Common7\Tools\VsDevCmd.bat"
if (-not (Test-Path $devCmd)) {
  Write-Error "VsDevCmd.bat not found."
}

$cfg = "Release"
cmd /c "`"$devCmd`" -arch=x86 && cmake -S `"$here`" -B `"$build`" -A Win32 && cmake --build `"$build`" --config $cfg"
$exe = Join-Path $build "$cfg\catnipvan-host.exe"
if (Test-Path $exe) {
  Write-Host "OK: $exe"
} else {
  Write-Error "Build failed; expected $exe"
}