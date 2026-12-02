; NSIS installer script for You're Missing a Meeting
; Requires NSIS 3.x and the ymm.exe binary in the same directory.

!define APP_NAME "You're Missing a Meeting"
!define APP_EXE "ymm.exe"
!define APP_REG_KEY "Software\YoureM​issingAMeeting"
!define UNINSTALL_REG_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\YoureM​issingAMeeting"

Name "${APP_NAME}"
OutFile "ymm_installer.exe"
InstallDir "$PROGRAMFILES64\YoureM​issingAMeeting"
InstallDirRegKey HKLM "${APP_REG_KEY}" "InstallPath"
RequestExecutionLevel admin
SetCompressor /SOLID lzma

Page directory
Page instfiles

Section "Install"
  SetOutPath "$INSTDIR"
  File "${APP_EXE}"

  ; Write registry keys for uninstall
  WriteRegStr HKLM "${APP_REG_KEY}" "InstallPath" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTALL_REG_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKLM "${UNINSTALL_REG_KEY}" "UninstallString" "$INSTDIR\uninstall.exe"
  WriteRegStr HKLM "${UNINSTALL_REG_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKLM "${UNINSTALL_REG_KEY}" "Publisher" "dirtybirthdaycake"
  WriteRegStr HKLM "${UNINSTALL_REG_KEY}" "URLInfoAbout" "https://github.com/dirtybirthdaycake/youre-missing-a-meeting"

  ; Create Start Menu shortcut
  CreateDirectory "$SMPROGRAMS\${APP_NAME}"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}\Uninstall.lnk" "$INSTDIR\uninstall.exe"

  ; Write uninstaller
  WriteUninstaller "$INSTDIR\uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk"
  Delete "$SMPROGRAMS\${APP_NAME}\Uninstall.lnk"
  RMDir "$SMPROGRAMS\${APP_NAME}"

  DeleteRegKey HKLM "${UNINSTALL_REG_KEY}"
  DeleteRegKey HKLM "${APP_REG_KEY}"
SectionEnd
