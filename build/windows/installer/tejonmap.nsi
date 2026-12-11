; TejonMap Custom Branded Windows Installer (NSIS Modern UI 2)
; Per-user installation (%LOCALAPPDATA%\Programs\TejonMap) without UAC prompts.
; Supports Install, Update, Reinstall, Downgrade protection, offline WebView2 check,
; bilingual es/en UI, and safe cleanup of temporary update downloads.

Unicode True
SetCompressor /SOLID lzma
RequestExecutionLevel user
ManifestDPIAware true

!ifndef APP_VERSION
  !define APP_VERSION "2.4.0"
!endif
!ifndef WIN_VERSION
  !define WIN_VERSION "2.4.0.0"
!endif
!ifndef WIN_VERSION_SHORT
  !define WIN_VERSION_SHORT "2.4.0"
!endif
!ifndef EXE_PATH
  !define EXE_PATH "..\..\bin\TejonMap.exe"
!endif
!ifndef OUT_FILE
  !define OUT_FILE "..\..\bin\TejonMap-setup.exe"
!endif

!define APP_NAME "TejonMap"
!define APP_PUBLISHER "Inkun Software"
!define UNINSTALL_REG_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\TejonMap"
!define WEBVIEW2_CLIENT_GUID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "WordFunc.nsh"
!include "LogicLib.nsh"
!include "WinMessages.nsh"
!include "WinVer.nsh"
!include "x64.nsh"

Name "${APP_NAME}"
OutFile "${OUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\${APP_NAME}"
InstallDirRegKey HKCU "${UNINSTALL_REG_KEY}" "InstallLocation"
BrandingText "${APP_NAME} · ${APP_PUBLISHER}"
Caption "$WinTitle"

VIProductVersion "${WIN_VERSION}"
VIAddVersionKey "ProductName" "${APP_NAME}"
VIAddVersionKey "CompanyName" "${APP_PUBLISHER}"
VIAddVersionKey "FileDescription" "${APP_NAME} Setup"
VIAddVersionKey "FileVersion" "${WIN_VERSION}"
VIAddVersionKey "ProductVersion" "${APP_VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 ${APP_PUBLISHER}. All rights reserved."

; Runtime state variables
Var IsUpdate
Var IsReinstall
Var InstalledVer
Var InstalledVerNum
Var PrevInstDir
Var CleanupDir
Var WaitPid
Var WebView2Missing

; Dynamic localized UI text variables
Var WinTitle
Var WelcomeTitle
Var WelcomeText
Var InstBtnText
Var InstHeaderText
Var InstHeaderSub
Var FinishTitle
Var FinishText
Var RunAppText
Var CloseAppPrompt
Var DowngradeMsg
Var UninstFinishText

; Branded MUI2 visual assets
!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "assets\welcome.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "assets\welcome.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "assets\header.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE_3LINES

; Install / Update pages
!define MUI_WELCOMEPAGE_TITLE "$WelcomeTitle"
!define MUI_WELCOMEPAGE_TEXT "$WelcomeText"
!define MUI_PAGE_CUSTOMFUNCTION_SHOW UpdatePrimaryBtnOnWelcome
!insertmacro MUI_PAGE_WELCOME

!define MUI_PAGE_CUSTOMFUNCTION_PRE SkipDirPageOnUpdate
!define MUI_PAGE_CUSTOMFUNCTION_SHOW UpdatePrimaryBtnOnDir
!insertmacro MUI_PAGE_DIRECTORY

!define MUI_INSTFILESPAGE_FINISHHEADER_TEXT "$InstHeaderText"
!define MUI_INSTFILESPAGE_FINISHHEADER_SUBTEXT "$InstHeaderSub"
!insertmacro MUI_PAGE_INSTFILES

!define MUI_FINISHPAGE_TITLE "$FinishTitle"
!define MUI_FINISHPAGE_TEXT "$FinishText"
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "$RunAppText"
!define MUI_FINISHPAGE_RUN_FUNCTION "LaunchTejonMap"
!insertmacro MUI_PAGE_FINISH

; Uninstaller pages
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!define MUI_FINISHPAGE_TEXT "$UninstFinishText"
!insertmacro MUI_UNPAGE_FINISH

; Languages (must follow all MUI_PAGE_* macros)
!insertmacro MUI_LANGUAGE "Spanish"
!insertmacro MUI_LANGUAGE "English"

; Helper: strip optional -suffix (e.g., 2.3.2-abc1234 -> 2.3.2) for VersionCompare
Function StripSemVerSuffix
  Exch $0
  Push $1
  Push $2
  StrCpy $1 0
  loop_strip:
    StrCpy $2 $0 1 $1
    StrCmp $2 "" done_strip
    StrCmp $2 "-" found_strip
    StrCmp $2 "+" found_strip
    IntOp $1 $1 + 1
    Goto loop_strip
  found_strip:
    StrCpy $0 $0 $1
  done_strip:
  Pop $2
  Pop $1
  Exch $0
FunctionEnd

; Helper: strip optional leading 'v' or 'V'
Function StripLeadingV
  Exch $0
  Push $1
  StrCpy $1 $0 1
  StrCmp $1 "v" 0 +2
    StrCpy $0 $0 "" 1
  Pop $1
  Exch $0
FunctionEnd

; Helper: validate /CLEANUP path strictly under $TEMP\TejonMap-update-* without traversal
Function ValidateCleanupDir
  Exch $0
  Push $1
  Push $2
  Push $3

  StrCmp $0 "" reject_cleanup

  ; Reject quotes or parent-directory traversal
  ${WordFind} $0 ".." "E+1" $1
  IfErrors +2 0
    Goto reject_cleanup
  ${WordFind} $0 '"' "E+1" $1
  IfErrors +2 0
    Goto reject_cleanup

  StrCpy $1 "$TEMP\TejonMap-update-"
  StrLen $2 $1
  StrCpy $3 $0 $2
  StrCmp $3 $1 accept_cleanup reject_cleanup

  reject_cleanup:
    StrCpy $0 ""
  accept_cleanup:
  Pop $3
  Pop $2
  Pop $1
  Exch $0
FunctionEnd

; Helper: offline registry check for Microsoft Edge WebView2 Runtime (Windows 10/11 x64)
Function CheckWebView2Offline
  Push $0
  StrCpy $WebView2Missing "1"

  ; 32-bit registry view covers WOW6432Node on 64-bit Windows 10/11 without double redirection
  SetRegView 32
  ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT_GUID}" "pv"
  StrCmp $0 "" +3 0
  StrCmp $0 "0.0.0.0" +2 0
    Goto wv2_found

  ; Native 64-bit registry view
  SetRegView 64
  ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT_GUID}" "pv"
  StrCmp $0 "" +3 0
  StrCmp $0 "0.0.0.0" +2 0
    Goto wv2_found

  ; Per-user WebView2 installation
  SetRegView 32
  ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT_GUID}" "pv"
  StrCmp $0 "" +3 0
  StrCmp $0 "0.0.0.0" +2 0
    Goto wv2_found

  Goto wv2_done

  wv2_found:
    StrCpy $WebView2Missing "0"
  wv2_done:
  SetRegView 32
  Pop $0
FunctionEnd

Function .onInit
  StrCpy $IsUpdate "0"
  StrCpy $IsReinstall "0"
  StrCpy $InstalledVer ""
  StrCpy $InstalledVerNum ""
  StrCpy $PrevInstDir ""
  StrCpy $CleanupDir ""
  StrCpy $WaitPid ""

  ; Parse CLI parameters
  ${GetParameters} $R0

  ${GetOptions} $R0 "/LANG=" $R1
  IfErrors detect_os_lang 0
    StrCmp $R1 "en" 0 +3
      StrCpy $LANGUAGE ${LANG_ENGLISH}
      Goto lang_ready
    StrCmp $R1 "es" 0 detect_os_lang
      StrCpy $LANGUAGE ${LANG_SPANISH}
      Goto lang_ready

  detect_os_lang:
    IntOp $R2 $LANGUAGE & 0x03FF
    ${If} $R2 == 10
      StrCpy $LANGUAGE ${LANG_SPANISH}
    ${Else}
      StrCpy $LANGUAGE ${LANG_ENGLISH}
    ${EndIf}

  lang_ready:

  ; Enforce 64-bit Windows 10 or Windows 11 requirement
  ${IfNot} ${AtLeastWin10}
  ${OrIfNot} ${RunningX64}
    ${If} $LANGUAGE == ${LANG_SPANISH}
      MessageBox MB_ICONSTOP|MB_OK "TejonMap requiere Windows 10 o Windows 11 de 64 bits."
    ${Else}
      MessageBox MB_ICONSTOP|MB_OK "TejonMap requires 64-bit Windows 10 or Windows 11."
    ${EndIf}
    Abort
  ${EndIf}

  ${GetOptions} $R0 "/WAITPID=" $WaitPid
  ClearErrors

  ${GetOptions} $R0 "/CLEANUP=" $R1
  IfErrors +4 0
    Push $R1
    Call ValidateCleanupDir
    Pop $CleanupDir
  ClearErrors

  ; Detect existing installation in HKCU
  ReadRegStr $InstalledVer HKCU "${UNINSTALL_REG_KEY}" "DisplayVersion"
  ReadRegStr $PrevInstDir HKCU "${UNINSTALL_REG_KEY}" "InstallLocation"
  ${If} $PrevInstDir != ""
    StrCpy $INSTDIR $PrevInstDir
  ${EndIf}

  ${If} $InstalledVer != ""
    Push $InstalledVer
    Call StripLeadingV
    Call StripSemVerSuffix
    Pop $InstalledVerNum

    ${VersionCompare} "${WIN_VERSION_SHORT}" "$InstalledVerNum" $R3
    ${If} $R3 == 2
      ; Downgrade blocked to protect forward-only local SQLite schema migrations
      ${If} $LANGUAGE == ${LANG_SPANISH}
        StrCpy $DowngradeMsg "Ya tienes instalada una versión más reciente de TejonMap (v$InstalledVer).$\r$\n$\r$\nPara proteger tu base de datos local, desinstala primero la versión actual antes de instalar v${APP_VERSION}."
      ${Else}
        StrCpy $DowngradeMsg "A newer version of TejonMap (v$InstalledVer) is already installed.$\r$\n$\r$\nTo protect your local SQLite database, uninstall the current version first before installing v${APP_VERSION}."
      ${EndIf}
      MessageBox MB_ICONSTOP|MB_OK "$DowngradeMsg"
      Abort
    ${ElseIf} $R3 == 0
      StrCpy $IsUpdate "1"
      StrCpy $IsReinstall "1"
    ${Else}
      StrCpy $IsUpdate "1"
      StrCpy $IsReinstall "0"
    ${EndIf}
  ${EndIf}

  ; Explicit /UPDATE flag from in-app updater
  ${GetOptions} $R0 "/UPDATE" $R1
  IfErrors +2 0
    StrCpy $IsUpdate "1"
  ClearErrors

  Call CheckWebView2Offline
  Call InitLocalizedCopy
FunctionEnd

Function InitLocalizedCopy
  ${If} $LANGUAGE == ${LANG_SPANISH}
    StrCpy $CloseAppPrompt "TejonMap está en ejecución. Ciérralo y presiona Reintentar para continuar."
    ${If} $IsReinstall == "1"
      StrCpy $WinTitle "Reinstalar TejonMap v${APP_VERSION}"
      StrCpy $WelcomeTitle "Reinstalar TejonMap"
      StrCpy $WelcomeText "Ya tienes instalada la versión v$InstalledVer de TejonMap.$\r$\n$\r$\nEste asistente reinstalará la aplicación en la misma ubicación conservando intactos tus servidores, catálogos, bitácora y bóveda local en %APPDATA%\TejonMap."
      StrCpy $InstBtnText "Reinstalar"
      StrCpy $InstHeaderText "Reinstalación completada"
      StrCpy $InstHeaderSub "TejonMap v${APP_VERSION} se reinstaló correctamente."
      StrCpy $FinishTitle "Reinstalación completada"
      StrCpy $FinishText "TejonMap v${APP_VERSION} está listo para usarse."
      StrCpy $RunAppText "Abrir TejonMap"
    ${ElseIf} $IsUpdate == "1"
      StrCpy $WinTitle "Actualizar TejonMap"
      StrCpy $WelcomeTitle "Actualizar TejonMap"
      ${If} $InstalledVer != ""
        StrCpy $WelcomeText "Versión actual instalada: v$InstalledVer  →  Nueva versión: v${APP_VERSION}$\r$\n$\r$\nTejonMap se actualizará en su ubicación actual sin dejar versiones duplicadas. Tus servidores, catálogos, bitácora y bóveda local en %APPDATA%\TejonMap se conservarán intactos."
      ${Else}
        StrCpy $WelcomeText "Actualizando TejonMap a la versión v${APP_VERSION}.$\r$\n$\r$\nTus servidores, catálogos, bitácora y bóveda local en %APPDATA%\TejonMap se conservarán intactos."
      ${EndIf}
      StrCpy $InstBtnText "Actualizar"
      StrCpy $InstHeaderText "Actualización completada"
      StrCpy $InstHeaderSub "TejonMap se actualizó a la versión v${APP_VERSION}."
      StrCpy $FinishTitle "Actualización completada"
      StrCpy $FinishText "TejonMap v${APP_VERSION} se actualizó correctamente."
      StrCpy $RunAppText "Abrir TejonMap"
    ${Else}
      StrCpy $WinTitle "Instalar TejonMap v${APP_VERSION}"
      StrCpy $WelcomeTitle "Instalar TejonMap"
      StrCpy $WelcomeText "Descubrimiento y mapeo estrictamente de solo lectura para SQL Server y PostgreSQL.$\r$\n$\r$\nTejonMap v${APP_VERSION} se instalará para tu usuario en Windows 10/11 (64 bits) sin requerir permisos de administrador."
      StrCpy $InstBtnText "Instalar"
      StrCpy $InstHeaderText "Instalación completada"
      StrCpy $InstHeaderSub "TejonMap v${APP_VERSION} se instaló correctamente."
      StrCpy $FinishTitle "TejonMap está listo"
      StrCpy $FinishText "TejonMap v${APP_VERSION} se instaló correctamente en tu equipo."
      StrCpy $RunAppText "Iniciar TejonMap"
    ${EndIf}

    ${If} $WebView2Missing == "1"
      StrCpy $WelcomeText "$WelcomeText$\r$\n$\r$\nAviso: No se detectó Microsoft Edge WebView2 Runtime en este equipo (Windows 10/11). Puedes instalarlo desde https://developer.microsoft.com/microsoft-edge/webview2/."
    ${EndIf}
  ${Else}
    StrCpy $CloseAppPrompt "TejonMap is currently running. Please close it and click Retry to continue."
    ${If} $IsReinstall == "1"
      StrCpy $WinTitle "Reinstall TejonMap v${APP_VERSION}"
      StrCpy $WelcomeTitle "Reinstall TejonMap"
      StrCpy $WelcomeText "TejonMap v$InstalledVer is already installed.$\r$\n$\r$\nThis wizard will reinstall the application in place while keeping your servers, scanned catalog, logbook, and local vault in %APPDATA%\TejonMap intact."
      StrCpy $InstBtnText "Reinstall"
      StrCpy $InstHeaderText "Reinstallation complete"
      StrCpy $InstHeaderSub "TejonMap v${APP_VERSION} was reinstalled successfully."
      StrCpy $FinishTitle "Reinstallation complete"
      StrCpy $FinishText "TejonMap v${APP_VERSION} is ready to use."
      StrCpy $RunAppText "Open TejonMap"
    ${ElseIf} $IsUpdate == "1"
      StrCpy $WinTitle "Update TejonMap"
      StrCpy $WelcomeTitle "Update TejonMap"
      ${If} $InstalledVer != ""
        StrCpy $WelcomeText "Current installed version: v$InstalledVer  →  New version: v${APP_VERSION}$\r$\n$\r$\nTejonMap will update in place without leaving duplicate versions. Your servers, scanned catalog, logbook, and local vault in %APPDATA%\TejonMap will remain intact."
      ${Else}
        StrCpy $WelcomeText "Updating TejonMap to v${APP_VERSION}.$\r$\n$\r$\nYour servers, scanned catalog, logbook, and local vault in %APPDATA%\TejonMap will remain intact."
      ${EndIf}
      StrCpy $InstBtnText "Update"
      StrCpy $InstHeaderText "Update complete"
      StrCpy $InstHeaderSub "TejonMap was updated to v${APP_VERSION}."
      StrCpy $FinishTitle "Update complete"
      StrCpy $FinishText "TejonMap v${APP_VERSION} was updated successfully."
      StrCpy $RunAppText "Open TejonMap"
    ${Else}
      StrCpy $WinTitle "Install TejonMap v${APP_VERSION}"
      StrCpy $WelcomeTitle "Install TejonMap"
      StrCpy $WelcomeText "Strictly read-only discovery and mapping for SQL Server and PostgreSQL.$\r$\n$\r$\nTejonMap v${APP_VERSION} will be installed for your user account on Windows 10/11 (64-bit) without requiring administrator privileges."
      StrCpy $InstBtnText "Install"
      StrCpy $InstHeaderText "Installation complete"
      StrCpy $InstHeaderSub "TejonMap v${APP_VERSION} was installed successfully."
      StrCpy $FinishTitle "TejonMap is ready"
      StrCpy $FinishText "TejonMap v${APP_VERSION} has been installed on your computer."
      StrCpy $RunAppText "Launch TejonMap"
    ${EndIf}

    ${If} $WebView2Missing == "1"
      StrCpy $WelcomeText "$WelcomeText$\r$\n$\r$\nNotice: Microsoft Edge WebView2 Runtime was not detected on this Windows 10/11 PC. You can install it from https://developer.microsoft.com/microsoft-edge/webview2/."
    ${EndIf}
  ${EndIf}
FunctionEnd

Function SkipDirPageOnUpdate
  ${If} $IsUpdate == "1"
    Abort
  ${EndIf}
FunctionEnd

Function UpdatePrimaryBtnOnWelcome
  ; When updating or reinstalling, Welcome leads directly to InstFiles: label Next button as Update/Reinstall
  ${If} $IsUpdate == "1"
    GetDlgItem $0 $HWNDPARENT 1
    SendMessage $0 ${WM_SETTEXT} 0 "STR:$InstBtnText"
  ${EndIf}
FunctionEnd

Function UpdatePrimaryBtnOnDir
  ; On fresh install, Directory page leads directly to InstFiles: label button as Install/Instalar
  GetDlgItem $0 $HWNDPARENT 1
  SendMessage $0 ${WM_SETTEXT} 0 "STR:$InstBtnText"
FunctionEnd

Function LaunchTejonMap
  SetOutPath "$INSTDIR"
  ExecShell "open" "$INSTDIR\TejonMap.exe" "" SW_SHOWNORMAL
FunctionEnd

; Wait up to ~15s for existing TejonMap.exe to unlock before replacing it
Function WaitForAppExit
  ${IfNot} ${FileExists} "$INSTDIR\TejonMap.exe"
    Return
  ${EndIf}

  retry_wait:
    StrCpy $R4 0
  wait_loop:
    ClearErrors
    FileOpen $R5 "$INSTDIR\TejonMap.exe" a
    ${IfNot} ${Errors}
      FileClose $R5
      Return
    ${EndIf}
    IntOp $R4 $R4 + 1
    ${If} $R4 < 50
      Sleep 300
      Goto wait_loop
    ${EndIf}

  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$CloseAppPrompt" IDRETRY retry_wait
  Abort
FunctionEnd

Section "TejonMap" SecMain
  SetShellVarContext current
  SetOutPath "$INSTDIR"

  Call WaitForAppExit

  File "/oname=TejonMap.exe" "${EXE_PATH}"
  File "/oname=tejonmap.ico" "..\icon.ico"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  ; Start Menu shortcut (use standalone .ico so explorer.exe never maps the PE executable just to render icons)
  CreateDirectory "$SMPROGRAMS\${APP_NAME}"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\TejonMap.exe" "" "$INSTDIR\tejonmap.ico" 0

  ; Desktop shortcut: create on fresh install, refresh only if already present on update
  ${If} $IsUpdate != "1"
    CreateShortCut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\TejonMap.exe" "" "$INSTDIR\tejonmap.ico" 0
  ${ElseIf} ${FileExists} "$DESKTOP\${APP_NAME}.lnk"
    CreateShortCut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\TejonMap.exe" "" "$INSTDIR\tejonmap.ico" 0
  ${EndIf}

  ; Single per-user Uninstall registry entry updated in-place
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0

  WriteRegStr HKCU "${UNINSTALL_REG_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNINSTALL_REG_KEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNINSTALL_REG_KEY}" "Publisher" "${APP_PUBLISHER}"
  WriteRegStr HKCU "${UNINSTALL_REG_KEY}" "DisplayIcon" "$INSTDIR\tejonmap.ico"
  WriteRegStr HKCU "${UNINSTALL_REG_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_REG_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_REG_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_REG_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_REG_KEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINSTALL_REG_KEY}" "EstimatedSize" "$0"
SectionEnd

Function .onGUIEnd
  ; Hidden delayed cleanup of downloaded update directory (runs on both completion and cancel)
  ${If} $CleanupDir != ""
    System::Call 'shell32::ShellExecuteW(p 0, w "open", w "cmd.exe", w "/D /C ping -n 3 127.0.0.1 >nul & rmdir /S /Q $\"$CleanupDir$\"", p 0, i 0)'
  ${EndIf}
FunctionEnd

Function un.onInit
  IntOp $R2 $LANGUAGE & 0x03FF
  ${If} $R2 == 10
    StrCpy $LANGUAGE ${LANG_SPANISH}
    StrCpy $CloseAppPrompt "TejonMap está en ejecución. Ciérralo y presiona Reintentar para continuar la desinstalación."
    StrCpy $UninstFinishText "TejonMap se desinstaló correctamente.$\r$\n$\r$\nTus datos locales y bóveda cifrada en %APPDATA%\TejonMap se conservaron intactos."
  ${Else}
    StrCpy $LANGUAGE ${LANG_ENGLISH}
    StrCpy $CloseAppPrompt "TejonMap is currently running. Please close it and click Retry to continue uninstalling."
    StrCpy $UninstFinishText "TejonMap has been uninstalled.$\r$\n$\r$\nYour local data and encrypted vault in %APPDATA%\TejonMap were kept intact."
  ${EndIf}
FunctionEnd

Function un.WaitForAppExit
  ${IfNot} ${FileExists} "$INSTDIR\TejonMap.exe"
    Return
  ${EndIf}

  un_retry_wait:
    ClearErrors
    FileOpen $R5 "$INSTDIR\TejonMap.exe" a
    ${IfNot} ${Errors}
      FileClose $R5
      Return
    ${EndIf}

  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$CloseAppPrompt" IDRETRY un_retry_wait
  Abort
FunctionEnd

Section "Uninstall"
  SetShellVarContext current
  Call un.WaitForAppExit

  Delete "$INSTDIR\TejonMap.exe"
  Delete "$INSTDIR\tejonmap.ico"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk"
  RMDir "$SMPROGRAMS\${APP_NAME}"
  Delete "$DESKTOP\${APP_NAME}.lnk"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "${UNINSTALL_REG_KEY}"
SectionEnd
