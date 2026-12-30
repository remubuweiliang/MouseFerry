Unicode True
!include "MUI2.nsh"
!include "x64.nsh"
!include "WinVer.nsh"

Name "MouseFerry"
OutFile "dist\MouseFerry-Windows-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\MouseFerry"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "MouseFerry"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "MouseFerry Windows Setup"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 MouseFerry contributors"
!define REGKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\MouseFerry"
!define MUI_LANGDLL_REGISTRY_ROOT HKCU
!define MUI_LANGDLL_REGISTRY_KEY "${REGKEY}"
!define MUI_LANGDLL_REGISTRY_VALUENAME "InstallerLanguage"
!define MUI_LANGDLL_ALWAYSSHOW
!define MUI_LANGDLL_ALLLANGUAGES
!define MUI_LANGDLL_WINDOWTITLE "MouseFerry"
!define MUI_LANGDLL_INFO "Language  /  语言  /  語言"
!define MUI_ICON "build\mark.ico"
!define MUI_UNICON "build\mark.ico"
!define MUI_WELCOMEPAGE_TITLE "$(setupTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(setupWelcome)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\MouseFerry.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(setupRun)"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!include "build\languages.nsh"

!macro CheckRunning
  FindWindow $0 "MouseFerryDesktop"
  ${If} $0 != 0
    MessageBox MB_ICONEXCLAMATION|MB_OK "$(setupRunning)" /SD IDOK
    Abort
  ${EndIf}
!macroend

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP|MB_OK "$(setupVersion)" /SD IDOK
    Abort
  ${EndIf}
  !insertmacro CheckRunning
FunctionEnd

Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
  !insertmacro CheckRunning
FunctionEnd

Section "MouseFerry"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  ${If} ${IsNativeARM64}
    File /oname=MouseFerry.exe "build\win-arm64.exe"
  ${ElseIf} ${IsNativeAMD64}
    File /oname=MouseFerry.exe "build\win-amd64.exe"
  ${Else}
    MessageBox MB_ICONSTOP|MB_OK "$(setupArch)" /SD IDOK
    Abort
  ${EndIf}
  File "LICENSE"
  File "THIRD_PARTY_NOTICES.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\MouseFerry.lnk" "$INSTDIR\MouseFerry.exe"
  CreateShortcut "$DESKTOP\MouseFerry.lnk" "$INSTDIR\MouseFerry.exe"
  WriteRegStr HKCU "${REGKEY}" "DisplayName" "MouseFerry"
  WriteRegStr HKCU "${REGKEY}" "Publisher" "MouseFerry contributors"
  WriteRegStr HKCU "${REGKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${REGKEY}" "DisplayIcon" "$INSTDIR\MouseFerry.exe"
  WriteRegStr HKCU "${REGKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${REGKEY}" "URLInfoAbout" "https://github.com/remubuweiliang/MouseFerry"
  WriteRegDWORD HKCU "${REGKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${REGKEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Delete "$SMPROGRAMS\MouseFerry.lnk"
  Delete "$DESKTOP\MouseFerry.lnk"
  Delete "$INSTDIR\MouseFerry.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${REGKEY}"
  MessageBox MB_YESNO|MB_DEFBUTTON2 "$(setupForget)" /SD IDNO IDNO keep
  Delete "$LOCALAPPDATA\MouseFerry\settings.json"
  Delete "$LOCALAPPDATA\MouseFerry\identity"
  RMDir "$LOCALAPPDATA\MouseFerry"
  keep:
SectionEnd
