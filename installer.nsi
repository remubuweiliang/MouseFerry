Unicode True
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"
!include "WinVer.nsh"

!define REGKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\MouseFerry"
Var PreviousDir
Name "MouseFerry"
BrandingText "MouseFerry ${VERSION}"
OutFile "dist\MouseFerry-Windows-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\MouseFerry"
; 旧版没有 InstallLocation。NSIS 会剥掉引号和卸载程序名，并优先使用显式 /D 参数。
InstallDirRegKey HKCU "${REGKEY}" "UninstallString"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "MouseFerry"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "MouseFerry Windows Setup"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 MouseFerry contributors"
!define MUI_LANGDLL_REGISTRY_ROOT HKCU
!define MUI_LANGDLL_REGISTRY_KEY "${REGKEY}"
!define MUI_LANGDLL_REGISTRY_VALUENAME "InstallerLanguage"
!define MUI_LANGDLL_ALWAYSSHOW
!define MUI_LANGDLL_ALLLANGUAGES
!define MUI_LANGDLL_WINDOWTITLE "MouseFerry"
!define MUI_LANGDLL_INFO "Language  /  语言  /  語言"
!define MUI_ICON "build\mark.ico"
!define MUI_UNICON "build\mark.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "build\installer.bmp"
!define MUI_WELCOMEPAGE_TITLE "$(setupTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(setupWelcome)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\MouseFerry.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(setupRun)"
!insertmacro MUI_PAGE_WELCOME
!define MUI_DIRECTORYPAGE_TEXT_TOP "$(setupDirectory)"
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE ValidateDirectory
!insertmacro MUI_PAGE_DIRECTORY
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

; 切换目录和卸载时均只删除安装包提供的文件，保留目录中后来加入的内容。
!macro RemoveProgramFiles dir
  Delete "${dir}\MouseFerry.exe"
  ${IfNot} ${FileExists} "${dir}\MouseFerry.exe"
    Delete "${dir}\LICENSE"
    Delete "${dir}\THIRD_PARTY_NOTICES.txt"
    Delete "${dir}\Uninstall.exe"
    RMDir "${dir}"
  ${EndIf}
!macroend

Function ValidateDirectory
  ClearErrors
  StrLen $1 "$INSTDIR\THIRD_PARTY_NOTICES.txt"
  IntCmp $1 260 invalid +1 invalid
  ; NSIS 的 GetFullPathName 依赖已存在的目录。新输入的多级目录要先创建。
  CreateDirectory "$INSTDIR"
  IfErrors invalid
  GetFullPathName $0 "$INSTDIR"
  IfErrors invalid
  StrCpy $INSTDIR $0
  System::Call 'shlwapi::PathIsRootW(w r0) i.r1'
  StrCmp $1 0 0 invalid
  StrCmp $INSTDIR $PreviousDir writable
  System::Call 'shlwapi::PathIsDirectoryEmptyW(w r0) i.r1'
  StrCmp $1 0 0 writable
  MessageBox MB_ICONEXCLAMATION|MB_OK "$(setupNotEmpty)" /SD IDOK
  Abort

  writable:
  ClearErrors
  GetTempFileName $0 "$INSTDIR"
  IfErrors invalid
  Delete "$0"
  IfErrors invalid
  Return

  invalid:
  MessageBox MB_ICONEXCLAMATION|MB_OK "$(setupDirectoryError)" /SD IDOK
  Abort
FunctionEnd

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_ICONSTOP|MB_OK "$(setupVersion)" /SD IDOK
    Abort
  ${EndIf}
  !insertmacro CheckRunning
  ; 核对两条注册记录和磁盘上的程序。单个程序丢失时，两份附带的声明可辅助识别原目录。
  ReadRegStr $0 HKCU "${REGKEY}" "DisplayIcon"
  ReadRegStr $1 HKCU "${REGKEY}" "UninstallString"
  ${GetParent} "$0" $2
  ${If} $2 != ""
  ${AndIf} $0 == "$2\MouseFerry.exe"
  ${AndIf} $1 == '"$2\Uninstall.exe"'
    ${If} ${FileExists} "$2\MouseFerry.exe"
    ${AndIf} ${FileExists} "$2\Uninstall.exe"
      GetFullPathName $PreviousDir "$2"
    ${ElseIf} ${FileExists} "$2\LICENSE"
    ${AndIf} ${FileExists} "$2\THIRD_PARTY_NOTICES.txt"
      ${If} ${FileExists} "$2\MouseFerry.exe"
      ${OrIf} ${FileExists} "$2\Uninstall.exe"
        GetFullPathName $PreviousDir "$2"
      ${EndIf}
    ${EndIf}
  ${EndIf}
FunctionEnd

Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
  !insertmacro CheckRunning
  ReadRegStr $0 HKCU "${REGKEY}" "InstallLocation"
  ${If} $0 != $INSTDIR
    MessageBox MB_ICONEXCLAMATION|MB_OK "$(setupNotCurrent)" /SD IDOK
    Abort
  ${EndIf}
FunctionEnd

Section "MouseFerry"
  SetShellVarContext current
  !insertmacro CheckRunning
  ; 静默安装跳过向导，同样需要目录检查。
  ${If} ${Silent}
    Call ValidateDirectory
  ${EndIf}
  ClearErrors
  SetOutPath "$INSTDIR"
  IfErrors failed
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
  IfErrors failed
  WriteRegStr HKCU "${REGKEY}" "DisplayName" "MouseFerry"
  WriteRegStr HKCU "${REGKEY}" "Publisher" "MouseFerry contributors"
  WriteRegStr HKCU "${REGKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${REGKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${REGKEY}" "DisplayIcon" "$INSTDIR\MouseFerry.exe"
  WriteRegStr HKCU "${REGKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${REGKEY}" "URLInfoAbout" "https://github.com/remubuweiliang/MouseFerry"
  WriteRegDWORD HKCU "${REGKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${REGKEY}" "NoRepair" 1
  IfErrors failed
  ; 桌面可能被策略设为只读，快捷方式失败不应中断已经登记成功的迁移。
  CreateShortcut "$SMPROGRAMS\MouseFerry.lnk" "$INSTDIR\MouseFerry.exe"
  CreateShortcut "$DESKTOP\MouseFerry.lnk" "$INSTDIR\MouseFerry.exe"
  ${If} ${Errors}
    MessageBox MB_ICONEXCLAMATION|MB_OK "$(setupShortcutFailed)$\r$\n$INSTDIR\MouseFerry.exe" /SD IDOK
    ClearErrors
  ${EndIf}
  ${If} $PreviousDir != ""
  ${AndIf} $PreviousDir != $INSTDIR
    !insertmacro RemoveProgramFiles "$PreviousDir"
    ${If} ${FileExists} "$PreviousDir\MouseFerry.exe"
    ${OrIf} ${FileExists} "$PreviousDir\Uninstall.exe"
      MessageBox MB_ICONEXCLAMATION|MB_OK "$(setupOldFiles)$\r$\n$PreviousDir" /SD IDOK
    ${EndIf}
  ${EndIf}
  Goto done
  failed:
  MessageBox MB_ICONSTOP|MB_OK "$(setupInstallFailed)" /SD IDOK
  Abort
  done:
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  !insertmacro CheckRunning
  SetOutPath "$TEMP"
  !insertmacro RemoveProgramFiles "$INSTDIR"
  ${If} ${FileExists} "$INSTDIR\MouseFerry.exe"
  ${OrIf} ${FileExists} "$INSTDIR\Uninstall.exe"
    MessageBox MB_ICONSTOP|MB_OK "$(setupRemoveFailed)" /SD IDOK
    Abort
  ${EndIf}
  Delete "$SMPROGRAMS\MouseFerry.lnk"
  Delete "$DESKTOP\MouseFerry.lnk"
  DeleteRegKey HKCU "${REGKEY}"
  MessageBox MB_YESNO|MB_DEFBUTTON2 "$(setupForget)" /SD IDNO IDNO keep
  Delete "$LOCALAPPDATA\MouseFerry\settings.json"
  Delete "$LOCALAPPDATA\MouseFerry\identity"
  RMDir "$LOCALAPPDATA\MouseFerry"
  keep:
SectionEnd
