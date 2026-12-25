@echo off
title Stuyou OS
cd /d "%~dp0"
if not exist stuyou_os.py goto missing
py -3 --version >nul 2>nul
if not errorlevel 1 (
  py -3 stuyou_os.py
  goto end
)
python --version >nul 2>nul
if not errorlevel 1 (
  python stuyou_os.py
  goto end
)
echo Python is not installed. Get it from https://www.python.org/downloads/
echo During setup, tick "Add python.exe to PATH". Then open this file again.
goto end
:missing
echo stuyou_os.py is missing. Put all three files in the same folder.
:end
pause
