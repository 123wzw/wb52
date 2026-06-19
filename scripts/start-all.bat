@echo off
echo ========================================
echo  Distributed Crawler System
echo ========================================
echo.
echo Starting all services...
echo.

cd /d "%~dp0.."

echo [1/4] Starting Master...
start "Crawler Master" cmd /c "cd master && go run ./cmd/master -config config.yaml"

timeout /t 3 /nobreak > nul

echo [2/4] Starting Worker 1...
start "Crawler Worker 1" cmd /c "cd worker && go run ./cmd/worker -config config.yaml -id worker-001"

timeout /t 2 /nobreak > nul

echo [3/4] Starting Worker 2...
start "Crawler Worker 2" cmd /c "cd worker && go run ./cmd/worker -config config.yaml -id worker-002"

timeout /t 2 /nobreak > nul

echo [4/4] Starting Web Console...
start "Web Console" cmd /c "cd console && npm run dev"

echo.
echo ========================================
echo  All services started!
echo ========================================
echo.
echo Master gRPC: :50051
echo Master HTTP: :8080
echo Web Console: http://localhost:5173
echo.
echo Press any key to stop all services...
pause > nul

echo.
echo Stopping all services...
taskkill /F /FI "WINDOWTITLE eq Crawler Master*"
taskkill /F /FI "WINDOWTITLE eq Crawler Worker*"
taskkill /F /FI "WINDOWTITLE eq Web Console*"

echo All services stopped.
pause
