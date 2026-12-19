@echo off
rem Add this copy to Open With for the current user without changing the default.
setlocal
set "key=HKCU\Software\Classes"
reg add "%key%\Sail.Desktop\shell\open\command" /ve /d "\"%~dp0rela-sail-desktop.exe\" \"%%1\"" /f || exit /b 1
reg add "%key%\.rela\OpenWithProgids" /v Sail.Desktop /t REG_NONE /f || exit /b 1
