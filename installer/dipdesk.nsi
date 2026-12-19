; DipDesk installer. Build from the project folder, after building dist/DipDesk.exe:
;   makensis -DVERSION=0.2.5 installer/dipdesk.nsi
; Installs for the current user only, so Windows does not ask for an administrator.

Target amd64-unicode
!ifndef VERSION
  !error "Pass the version: makensis -DVERSION=x.y.z installer/dipdesk.nsi"
!endif
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\DipDesk"
!define HOME "https://github.com/myqrplife/DipDesk"

Name "DipDesk"
OutFile "../dist/DipDesk-${VERSION}-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\DipDesk"
InstallDirRegKey HKCU "${UNINST}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "DipDesk ${VERSION}"
ManifestDPIAware true

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "DipDesk"
VIAddVersionKey "FileDescription" "DipDesk setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "GNU GPL v3 or later"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "FileFunc.nsh"

!define MUI_ICON "dipdesk.ico"
!define MUI_UNICON "dipdesk.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Install DipDesk ${VERSION}"
!define MUI_WELCOMEPAGE_TEXT "DipDesk is an antenna analyzer app for the NanoVNA-H4.$\r$\n$\r$\nIf DipDesk is open, close it first. Calibrations, saved results and settings from an earlier version are kept.$\r$\n$\r$\nClick Next to continue."
!insertmacro MUI_PAGE_WELCOME
!define MUI_LICENSEPAGE_BUTTON "&Next >"
!define MUI_LICENSEPAGE_TEXT_BOTTOM "DipDesk is free software. You don't have to accept the license to use it, only to share or change it."
!insertmacro MUI_PAGE_LICENSE "../LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\DipDesk.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Start DipDesk"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; A running program cannot be replaced: wait until it is closed
!macro WAITCLOSED un
Function ${un}WaitClosed
  retry:
  ${If} ${FileExists} "$INSTDIR\DipDesk.exe"
    ClearErrors
    FileOpen $0 "$INSTDIR\DipDesk.exe" a
    ${If} ${Errors}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "DipDesk is still open. Close it, then choose Retry." /SD IDCANCEL IDRETRY retry
      SetErrorLevel 2
      Abort "DipDesk is still open."
    ${EndIf}
    FileClose $0
  ${EndIf}
FunctionEnd
!macroend
!insertmacro WAITCLOSED ""
!insertmacro WAITCLOSED "un."

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "DipDesk needs 64-bit Windows 10 or 11." /SD IDOK
    SetErrorLevel 3
    Abort
  ${EndIf}
FunctionEnd

Section "DipDesk" SecMain
  SectionIn RO
  Call WaitClosed
  SetOutPath "$INSTDIR"
  File "../dist/DipDesk.exe"
  File /oname=LICENSE.txt "../LICENSE"
  File /oname=README.txt "../README.md"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\DipDesk.lnk" "$INSTDIR\DipDesk.exe" "" "$INSTDIR\DipDesk.exe" 0 SW_SHOWNORMAL "" "Antenna analyzer for the NanoVNA-H4"
  WriteRegStr HKCU "${UNINST}" "DisplayName" "DipDesk"
  WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\DipDesk.exe"
  WriteRegStr HKCU "${UNINST}" "Publisher" "myqrplife"
  WriteRegStr HKCU "${UNINST}" "URLInfoAbout" "${HOME}"
  WriteRegStr HKCU "${UNINST}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINST}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINST}" "EstimatedSize" "$0"
SectionEnd

Section "Desktop shortcut" SecDesk
  CreateShortcut "$DESKTOP\DipDesk.lnk" "$INSTDIR\DipDesk.exe" "" "$INSTDIR\DipDesk.exe" 0 SW_SHOWNORMAL "" "Antenna analyzer for the NanoVNA-H4"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "The app, with a Start menu shortcut."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesk} "A DipDesk icon on your desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  Call un.WaitClosed
  ; Only what was installed: never a whole folder the user may have chosen
  Delete "$INSTDIR\DipDesk.exe"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\README.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\DipDesk.lnk"
  Delete "$DESKTOP\DipDesk.lnk"
  DeleteRegKey HKCU "${UNINST}"
  ; Measurements are the user's own work, so they stay unless asked for
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Also delete your calibrations, saved results and settings?$\r$\n$\r$\nChoose No to keep them for a later install. Files you exported to Documents are kept either way." /SD IDNO IDNO keep
    RMDir /r "$APPDATA\DipDesk"
  keep:
SectionEnd
