@echo off
REM Build a portable, no-installer Snap Uploader.exe for Windows.
REM Output: dist\Snap Uploader\Snap Uploader.exe  (copy the folder anywhere; no installer).
setlocal
cd /d "%~dp0"

set PY=python
where %PY% >nul 2>nul || set PY=py

echo ==^> Creating build virtualenv
%PY% -m venv .buildenv
call .buildenv\Scripts\activate.bat
python -m pip install --quiet --upgrade pip
python -m pip install --quiet -r requirements.txt

echo ==^> Building with PyInstaller
pyinstaller --noconfirm --clean ^
  --name "Snap Uploader" ^
  --windowed ^
  --add-data "ui;ui" ^
  app.py

call deactivate
echo.
echo ==^> Done.
echo     App:  dist\Snap Uploader\Snap Uploader.exe
echo     Put your exported "snapcraft-login" file next to the .exe and run it.
echo     (For a single .exe instead of a folder, add --onefile to the line above.)
endlocal
