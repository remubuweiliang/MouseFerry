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
!define MUI_ICON "build\mark.ico"
!define MUI_UNICON "build\mark.ico"
!define MUI_WELCOMEPAGE_TITLE "安装 MouseFerry"
!define MUI_WELCOMEPAGE_TEXT "用 Mac 上的鼠标操作这台 Windows 电脑。$\r$\n$\r$\n软件安装在当前用户目录，不需要管理员权限。启动后，请在本机开启配对，并在 Mac 上选择这台电脑。$\r$\n$\r$\n仅在可信任的专用网络上允许防火墙访问。"
!define MUI_FINISHPAGE_RUN "$INSTDIR\MouseFerry.exe"
!define MUI_FINISHPAGE_RUN_TEXT "打开 MouseFerry"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!define REGKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\MouseFerry"

!macro CheckRunning
  FindWindow $0 "MouseFerryDesktop"
  ${If} $0 != 0
    MessageBox MB_ICONEXCLAMATION|MB_OK "请先从系统托盘退出正在运行的 MouseFerry。" /SD IDOK
    Abort
  ${EndIf}
!macroend

Function .onInit
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP|MB_OK "需要 Windows 10 或更新版本。" /SD IDOK
    Abort
  ${EndIf}
  !insertmacro CheckRunning
FunctionEnd

Function un.onInit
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
    MessageBox MB_ICONSTOP|MB_OK "仅支持 64 位 Windows（x64 或 ARM64）。" /SD IDOK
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
  MessageBox MB_YESNO|MB_DEFBUTTON2 "同时删除本机身份和配对设置？下次安装后需要重新配对。" /SD IDNO IDNO keep
  Delete "$LOCALAPPDATA\MouseFerry\settings.json"
  Delete "$LOCALAPPDATA\MouseFerry\identity"
  RMDir "$LOCALAPPDATA\MouseFerry"
  keep:
SectionEnd
