@echo off
echo ========================================
echo  Starting Distributed Crawler Master
echo ========================================

cd /d "%~dp0.."
cd master

echo Building master...
go build -o master.exe ./cmd/master

if %errorlevel% neq 0 (
    echo Build failed!
    pause
    exit /b 1
)

echo Starting master server...
start "Crawler Master" master.exe -config config.yaml

echo Master started successfully!
echo gRPC port: 50051
echo HTTP port: 8080
echo.
pause
