@echo off
echo ========================================
echo  Adding Test Tasks
echo ========================================

setlocal enabledelayedexpansion

set "BASE_URL=http://127.0.0.1:8080/api/v1"

echo.
echo Creating 10 test tasks...
echo.

set "URLS="
for /l %%i in (1,1,10) do (
    set "URLS=!URLS!\"https://example.com/page%%i\","
)

set "URLS=!URLS:~0,-1!"

curl -X POST "%BASE_URL%/tasks" ^
  -H "Content-Type: application/json" ^
  -d "{\"urls\": [%URLS%], \"priority\": 0, \"max_retries\": 3}"

echo.
echo.
echo Tasks created successfully!
echo You can check the dashboard at http://localhost:5173
echo.
pause
