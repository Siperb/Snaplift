@echo off
REM Build a portable, no-installer Snaplift.exe for Windows.
REM Output: build\bin\Snaplift.exe  (copy anywhere; no installer).
REM
REM Version: read from .\VERSION (Siperb convention). The __VERSION__
REM placeholders in wails.json and version.go are swapped in for the build and
REM put back afterwards, so the committed files always keep the placeholder.
REM
REM Prerequisites on the BUILD machine only (end users need nothing but
REM Windows 10/11, which ships the WebView2 runtime):
REM   * Go (version per go.mod)   https://go.dev/dl/
REM   * Wails CLI                 go install github.com/wailsapp/wails/v2/cmd/wails@latest
setlocal
cd /d "%~dp0"

where wails >nul 2>nul
if %errorlevel%==0 (
  set "WAILS=wails"
) else (
  for /f "delims=" %%i in ('go env GOPATH') do set "GOPATH=%%i"
  call set "WAILS=%%GOPATH%%\bin\wails.exe"
)

set /p VERSION=<VERSION
if "%VERSION%"=="" (
  echo VERSION file is empty.
  exit /b 1
)

REM Swap the version placeholders in (UTF-8, no BOM, so wails.json stays valid).
copy /y wails.json wails.json.versionbak >nul
copy /y version.go version.go.versionbak >nul
powershell -NoProfile -Command "foreach ($f in 'wails.json','version.go') { $p = Join-Path '%~dp0' $f; [IO.File]::WriteAllText($p, [IO.File]::ReadAllText($p + '.versionbak').Replace('__VERSION__', '%VERSION%')) }"

echo ==^> Building Snaplift %VERSION% (windows/amd64)
"%WAILS%" build -clean -platform windows/amd64
set BUILD_ERR=%errorlevel%

REM Always put the placeholders back.
move /y wails.json.versionbak wails.json >nul
move /y version.go.versionbak version.go >nul

if not "%BUILD_ERR%"=="0" (
  echo Build failed.
  exit /b %BUILD_ERR%
)

echo.
echo ==^> Done:  build\bin\Snaplift.exe  (v%VERSION%)
echo     Put your exported "snapcraft-login" file next to the .exe and run it.
echo.
echo     NOTE: unsigned builds trigger a SmartScreen warning. To ship to
echo     resellers cleanly, sign with a code-signing certificate (see README).
endlocal
