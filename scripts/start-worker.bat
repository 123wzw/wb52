@echo off
echo ========================================
echo  Starting Distributed Crawler Worker
echo ========================================

if "%1"=="" (
    set WORKER_ID=worker-%random%
) else (
    set WORKER_ID=%1
)

cd /d "%~dp0.."
cd worker

echo Building worker...
go build -o worker.exe ./cmd/worker

if %errorlevel% neq 0 (
    echo Build failed!
    pause
    exit /b 1
)

echo Starting worker: %WORKER_ID%
start "Crawler Worker %WORKER_ID%" worker.exe -config config.yaml -id %WORKER_ID%

echo Worker %WORKER_ID% started successfully!
echo.
pause
