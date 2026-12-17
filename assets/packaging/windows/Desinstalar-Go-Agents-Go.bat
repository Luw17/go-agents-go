@echo off
chcp 65001 >nul
setlocal
title Desinstalar Go Agents Go!

set "INSTALL_DIR=%LOCALAPPDATA%\Programs\Go Agents Go"

echo Removendo atalhos...
powershell -NoProfile -ExecutionPolicy Bypass -Command ^
  "$sm = [Environment]::GetFolderPath('Programs'); " ^
  "Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $sm 'Go Agents Go!.lnk'); " ^
  "$dt = [Environment]::GetFolderPath('Desktop'); " ^
  "Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $dt 'Go Agents Go!.lnk');"

echo Removendo arquivos do programa...
if exist "%INSTALL_DIR%" rmdir /S /Q "%INSTALL_DIR%"

echo.
echo [OK] Go Agents Go! desinstalado. Suas configuracoes e chats em %%APPDATA%%\go-agents-go foram preservados.
pause
endlocal
