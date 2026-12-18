@echo off
setlocal EnableExtensions

rem Build the Vessel desktop app for Windows amd64 with MyGo.
rem Usage: build.bat [--clean] [--no-pause]

set "ROOT=%~dp0"
set "OUT_DIR=dist\windows-amd64"
set "APP=%OUT_DIR%\Vessel.exe"
set "CLEAN=0"
set "PAUSE_ON_EXIT=1"
set "EXIT_CODE=0"

:parse_args
if "%~1"=="" goto :args_parsed
if /i "%~1"=="--clean" goto :opt_clean
if /i "%~1"=="--no-pause" goto :opt_no_pause
if /i "%~1"=="--help" goto :opt_help
if /i "%~1"=="-h" goto :opt_help
if /i "%~1"=="/?" goto :opt_help
echo [ERROR] Unknown option: "%~1"
goto :usage_error

:opt_clean
set "CLEAN=1"
shift
goto :parse_args

:opt_no_pause
set "PAUSE_ON_EXIT=0"
shift
goto :parse_args

:opt_help
set "PAUSE_ON_EXIT=0"
goto :print_usage

:usage_error
set "EXIT_CODE=2"
set "PAUSE_ON_EXIT=0"
goto :print_usage

:print_usage
echo Usage: build.bat [--clean] [--no-pause]
echo.
echo Builds Vessel for windows/amd64 into %OUT_DIR%.
echo Staged .img files from %%VESSEL_BUNDLE_IMAGE_DIR%% (default:
echo %%APPDATA%%\Vessel\workspace\artifacts) are bundled with the app.
echo.
echo   --clean      remove the previous Windows build before compiling
echo   --no-pause   do not wait for a key press when the script ends
echo   -h, --help   show this help
goto :finish

:args_parsed
cd /d "%ROOT%"
if errorlevel 1 goto :chdir_failed

if not "%CLEAN%"=="1" goto :check_go
if not exist "%OUT_DIR%" goto :check_go
echo Cleaning "%OUT_DIR%"...
rmdir /s /q "%OUT_DIR%"
if errorlevel 1 goto :clean_failed

:check_go
where go >nul 2>nul
if errorlevel 1 goto :go_missing

set "IMAGE_DIR=%VESSEL_BUNDLE_IMAGE_DIR%"
if not defined IMAGE_DIR set "IMAGE_DIR=%APPDATA%\Vessel\workspace\artifacts"
if not exist "%IMAGE_DIR%\*.img" goto :stage_images_none
echo Staging .img files from "%IMAGE_DIR%"...
powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\stage-images.ps1" -Source "%IMAGE_DIR%" -Clean
if errorlevel 1 goto :stage_images_failed
goto :build_vessel

:stage_images_none
echo No .img files found in "%IMAGE_DIR%"; continuing without bundled images.

:build_vessel
echo Building Vessel for windows/amd64...
echo.
set "GOTOOLCHAIN=auto"
go tool mygo build -platform windows/amd64 -skip-installer
set "BUILD_EXIT=%errorlevel%"
if not "%BUILD_EXIT%"=="0" goto :build_failed

if not exist "%APP%" goto :output_missing
echo Creating Windows distribution zip...
powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\make-windows-zip.ps1"
if errorlevel 1 goto :zip_failed
echo.
echo Build succeeded: "%CD%\%APP%"
echo Windows zip: "%CD%\dist\windows-amd64\Vessel-windows-amd64.zip"
goto :finish

:finish
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b %EXIT_CODE%

:chdir_failed
echo [ERROR] Cannot change to the project directory: "%ROOT%"
set "EXIT_CODE=1"
goto :finish

:clean_failed
echo [ERROR] Failed to remove "%OUT_DIR%". Close any running Vessel.exe and try again.
set "EXIT_CODE=1"
goto :finish

:go_missing
echo [ERROR] Go was not found in PATH. Install Go 1.27.3 or newer from https://go.dev/dl/ and reopen the terminal.
set "EXIT_CODE=1"
goto :finish

:stage_images_failed
echo.
echo [ERROR] Could not stage .img files from "%IMAGE_DIR%".
set "EXIT_CODE=1"
goto :finish

:build_failed
echo.
echo [ERROR] Build failed with exit code %BUILD_EXIT%.
set "EXIT_CODE=%BUILD_EXIT%"
goto :finish

:output_missing
echo.
echo [ERROR] MyGo finished, but "%APP%" was not found.
set "EXIT_CODE=1"
goto :finish

:zip_failed
echo.
echo [ERROR] Could not create the Windows distribution zip.
set "EXIT_CODE=1"
goto :finish
