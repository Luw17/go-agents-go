@echo off
chcp 65001 >nul
setlocal
title Instalar Go Agents Go! v1.0.0

set "INSTALL_DIR=%LOCALAPPDATA%\Programs\Go Agents Go"
set "EXE_SRC=%~dp0go-agents-go.exe"
set "EXE_DST=%INSTALL_DIR%\go-agents-go.exe"

if not exist "%EXE_SRC%" (
    echo [ERRO] Arquivo go-agents-go.exe nao encontrado na mesma pasta deste instalador.
    pause
    exit /b 1
)

echo Instalando Go Agents Go! em "%INSTALL_DIR%"...
if not exist "%INSTALL_DIR%" mkdir "%INSTALL_DIR%"
copy /Y "%EXE_SRC%" "%EXE_DST%" >nul
if errorlevel 1 (
    echo [ERRO] Nao foi possivel copiar o executavel. Feche o Go Agents Go! se estiver aberto e tente novamente.
    pause
    exit /b 1
)

echo Criando atalhos no Menu Iniciar e na Area de Trabalho...
powershell -NoProfile -ExecutionPolicy Bypass -Command ^
  "$ws = New-Object -ComObject WScript.Shell; " ^
  "$sm = [Environment]::GetFolderPath('Programs'); " ^
  "$s1 = $ws.CreateShortcut((Join-Path $sm 'Go Agents Go!.lnk')); " ^
  "$s1.TargetPath = '%EXE_DST%'; " ^
  "$s1.WorkingDirectory = '%INSTALL_DIR%'; " ^
  "$s1.IconLocation = '%EXE_DST%,0'; " ^
  "$s1.Description = 'Go Agents Go! - Cliente nativo para Claude Code, ChatGPT (Codex) e Gemini'; " ^
  "$s1.Save(); " ^
  "$dt = [Environment]::GetFolderPath('Desktop'); " ^
  "$s2 = $ws.CreateShortcut((Join-Path $dt 'Go Agents Go!.lnk')); " ^
  "$s2.TargetPath = '%EXE_DST%'; " ^
  "$s2.WorkingDirectory = '%INSTALL_DIR%'; " ^
  "$s2.IconLocation = '%EXE_DST%,0'; " ^
  "$s2.Description = 'Go Agents Go! - Cliente nativo para Claude Code, ChatGPT (Codex) e Gemini'; " ^
  "$s2.Save();"

echo.
echo [OK] Go Agents Go! instalado com sucesso!
echo Abrindo o aplicativo...
start "" "%EXE_DST%"
endlocal
