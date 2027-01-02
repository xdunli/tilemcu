Unicode True

!include "MUI2.nsh"

; Optional defines supplied by build-installer.ps1
!ifndef APP_VERSION
  !define APP_VERSION "0.0.7"
!endif
!ifndef VI_VERSION
  !define VI_VERSION "0.0.7.0"
!endif
!ifndef EST_SIZE_KB
  !define EST_SIZE_KB 64000
!endif
!ifndef OUTFILE
  !define OUTFILE "..\dist\TileMCU-Setup-${APP_VERSION}.exe"
!endif
!ifndef APP_ARCH
  !define APP_ARCH "x64"
!endif

!define APP_NAME "TileMCU"
!define APP_PUBLISHER "xdunli"
!define APP_EXE "tilemcu.exe"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\TileMCU"

Name "${APP_NAME}"
Caption "${APP_NAME} 安装程序"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\TileMCU"
InstallDirRegKey HKCU "Software\TileMCU" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
; The executable is a thin shell; catalogs, templates and chunks are installed
; next to it under resources/ and loaded from disk at runtime.
SetCompressorDictSize 64
ShowInstDetails show
ShowUninstDetails show
BrandingText "${APP_NAME} ${APP_VERSION} (${APP_ARCH})"

VIProductVersion "${VI_VERSION}"
VIAddVersionKey /LANG=2052 "ProductName" "${APP_NAME}"
VIAddVersionKey /LANG=2052 "FileDescription" "${APP_NAME} 安装程序"
VIAddVersionKey /LANG=2052 "CompanyName" "${APP_PUBLISHER}"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Copyright (C) 2026 ${APP_PUBLISHER}"
VIAddVersionKey /LANG=2052 "FileVersion" "${APP_VERSION}"
VIAddVersionKey /LANG=2052 "ProductVersion" "${APP_VERSION}"

!define MUI_ICON "..\assets\icon.ico"
!define MUI_UNICON "..\assets\icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "运行 ${APP_NAME}"
!define MUI_FINISHPAGE_LINK "首次使用？来教程文档站快速上手: docs.tilemcu.com"
!define MUI_FINISHPAGE_LINK_LOCATION "https://docs.tilemcu.com"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Section "安装 ${APP_NAME}" SecMain
  SectionIn RO
  SetShellVarContext current
  SetOutPath "$INSTDIR"

  File "..\tilemcu.exe"
  ; 外部资源目录（目录/目录数据/模板/分块），运行时从程序目录读取，不内嵌进 exe
  SetOutPath "$INSTDIR\resources"
  File /r "..\resources\*.*"
  SetOutPath "$INSTDIR"
  ; 外部界面语言包（运行时按需从程序目录 i18n 读取，不内嵌进 exe）
  SetOutPath "$INSTDIR\i18n"
  File "..\i18n\*.json"
  SetOutPath "$INSTDIR"
  ; 清理旧版本安装的重复 CLI 主程序
  Delete "$INSTDIR\tilemcu-cli.exe"
  File "..\README.md"
  File "..\LICENSE"

  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APP_NAME}"
  CreateShortcut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
  CreateShortcut "$SMPROGRAMS\${APP_NAME}\卸载 ${APP_NAME}.lnk" "$INSTDIR\Uninstall.exe" "" "$INSTDIR\Uninstall.exe" 0
  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0

  WriteRegStr HKCU "Software\${APP_NAME}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\${APP_NAME}" "Version" "${APP_VERSION}"

  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "${APP_PUBLISHER}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE},0"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" ${EST_SIZE_KB}

  ; 关联 .tilemcu 工程文件（当前用户）
  WriteRegStr HKCU "Software\Classes\.tilemcu" "" "TileMCU.Project"
  WriteRegStr HKCU "Software\Classes\TileMCU.Project" "" "TileMCU 工程"
  WriteRegStr HKCU "Software\Classes\TileMCU.Project\DefaultIcon" "" "$INSTDIR\${APP_EXE},0"
  WriteRegStr HKCU "Software\Classes\TileMCU.Project\shell\open\command" "" '"$INSTDIR\${APP_EXE}" "%1"'
SectionEnd

Section "Uninstall"
  SetShellVarContext current

  ; 卸载前尝试关闭正在运行的 TileMCU
  nsExec::ExecToLog 'taskkill /F /IM ${APP_EXE}'

  Delete "$DESKTOP\${APP_NAME}.lnk"
  RMDir /r "$SMPROGRAMS\${APP_NAME}"

  Delete "$INSTDIR\${APP_EXE}"
  ; 旧版本可能残留的重复 CLI 主程序
  Delete "$INSTDIR\tilemcu-cli.exe"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir /r "$INSTDIR\resources"
  RMDir /r "$INSTDIR\i18n"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  DeleteRegKey HKCU "Software\${APP_NAME}"

  ; 仅移除指向本程序的 .tilemcu 文件关联
  ReadRegStr $0 HKCU "Software\Classes\.tilemcu" ""
  StrCmp $0 "TileMCU.Project" 0 skipExt
    DeleteRegKey HKCU "Software\Classes\.tilemcu"
  skipExt:
  ReadRegStr $0 HKCU "Software\Classes\TileMCU.Project\shell\open\command" ""
  StrCmp $0 '"$INSTDIR\${APP_EXE}" "%1"' 0 skipProg
    DeleteRegKey HKCU "Software\Classes\TileMCU.Project"
  skipProg:

  SetAutoClose true
SectionEnd