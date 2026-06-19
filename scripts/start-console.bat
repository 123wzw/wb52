@echo off
echo ========================================
echo  Starting Web Console
echo ========================================

cd /d "%~dp0.."
cd console

echo Installing dependencies...
call npm install

if %errorlevel% neq 0 (
    echo npm install failed!
    pause
    exit /b 1
)

echo Starting dev server...
call npm run dev

pause
