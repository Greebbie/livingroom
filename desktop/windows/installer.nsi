; The Windows installer. Built by scripts/build-windows.sh, which passes
; VERSION, EXE, WEBVIEW2 and OUT. It installs for the current user only, so
; Windows never asks for an administrator.
Unicode true
SetCompressor /SOLID lzma
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

!define NAME "LivingRoom"
!define PROGID "LivingRoom.resident"
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\${NAME}"
; The id Microsoft documents for the evergreen WebView2 runtime.
!define WV2 "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${NAME}"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
InstallDirRegKey HKCU "${UNINST}" "InstallLocation"
RequestExecutionLevel user
ManifestDPIAware true
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "FileDescription" "${NAME} Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "MIT"

!define MUI_ICON "app.ico"
!define MUI_UNICON "app.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${NAME}.exe"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

LangString InUse ${LANG_SIMPCHINESE} "LivingRoom 正在运行。请通过托盘图标退出，然后点击“重试”。"
LangString InUse ${LANG_ENGLISH} "LivingRoom is still running. Quit it from its tray icon, then choose Retry."
LangString NeedX64 ${LANG_SIMPCHINESE} "LivingRoom 需要 64 位 Windows 10 或更高版本。"
LangString NeedX64 ${LANG_ENGLISH} "LivingRoom needs 64-bit Windows 10 or later."
LangString NoWebView ${LANG_SIMPCHINESE} "未能安装 LivingRoom 所需的 Microsoft Edge WebView2。请连接网络，然后重新运行安装程序。"
LangString NoWebView ${LANG_ENGLISH} "Microsoft Edge WebView2, which LivingRoom needs, could not be installed. Connect to the internet and run this installer again."
LangString PackType ${LANG_SIMPCHINESE} "LivingRoom 居民"
LangString PackType ${LANG_ENGLISH} "LivingRoom resident"
LangString DataStays ${LANG_SIMPCHINESE} "居民及其记录仍保留在 $APPDATA\LivingRoom。如不再需要，可手动删除。"
LangString DataStays ${LANG_ENGLISH} "The residents and their records are still in $APPDATA\LivingRoom. Delete that folder yourself if you no longer need them."

; Asks a running copy to quit and waits until its file can be replaced.
!macro CloseApp un
Function ${un}CloseApp
	${IfNot} ${FileExists} "$INSTDIR\${NAME}.exe"
		Return
	${EndIf}
	ask:
	ExecWait '"$INSTDIR\${NAME}.exe" --quit'
	StrCpy $0 0
	${Do}
		ClearErrors
		Delete "$INSTDIR\${NAME}.exe"
		${IfNot} ${Errors}
			Return
		${EndIf}
		Sleep 500
		IntOp $0 $0 + 1
	${LoopUntil} $0 >= 20
	MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(InUse)" /SD IDCANCEL IDRETRY ask
	Abort
FunctionEnd
!macroend
!insertmacro CloseApp ""
!insertmacro CloseApp "un."

; Leaves the installed WebView2 version in $0, or "" if there is none.
Function WebViewVersion
	SetRegView 64
	ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WV2}" "pv"
	${If} $0 == ""
	${OrIf} $0 == "0.0.0.0"
		ReadRegStr $0 HKCU "Software\${WV2}" "pv"
	${EndIf}
	${If} $0 == "0.0.0.0"
		StrCpy $0 ""
	${EndIf}
FunctionEnd

Function .onInit
	${IfNot} ${RunningX64}
		MessageBox MB_OK|MB_ICONSTOP "$(NeedX64)" /SD IDOK
		Abort
	${EndIf}
	SetRegView 64
FunctionEnd

Section
	Call CloseApp
	SetOutPath "$INSTDIR"
	File "/oname=${NAME}.exe" "${EXE}"
	File "resident.ico"
	WriteUninstaller "$INSTDIR\uninstall.exe"

	Call WebViewVersion
	${If} $0 == ""
		InitPluginsDir
		File "/oname=$PLUGINSDIR\webview2.exe" "${WEBVIEW2}"
		ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install'
		Call WebViewVersion
		${If} $0 == ""
			MessageBox MB_OK|MB_ICONEXCLAMATION "$(NoWebView)" /SD IDOK
		${EndIf}
	${EndIf}

	CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${NAME}.exe"

	WriteRegStr HKCU "Software\Classes\.resident" "" "${PROGID}"
	WriteRegStr HKCU "Software\Classes\${PROGID}" "" "$(PackType)"
	WriteRegStr HKCU "Software\Classes\${PROGID}\DefaultIcon" "" "$INSTDIR\resident.ico"
	WriteRegStr HKCU "Software\Classes\${PROGID}\shell\open\command" "" '"$INSTDIR\${NAME}.exe" "%1"'
	System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'

	WriteRegStr HKCU "${UNINST}" "DisplayName" "${NAME}"
	WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
	WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\${NAME}.exe"
	WriteRegStr HKCU "${UNINST}" "Publisher" "${NAME}"
	WriteRegStr HKCU "${UNINST}" "InstallLocation" "$INSTDIR"
	WriteRegStr HKCU "${UNINST}" "UninstallString" '"$INSTDIR\uninstall.exe"'
	WriteRegStr HKCU "${UNINST}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
	WriteRegDWORD HKCU "${UNINST}" "NoModify" 1
	WriteRegDWORD HKCU "${UNINST}" "NoRepair" 1
SectionEnd

Section "Uninstall"
	SetRegView 64
	Call un.CloseApp
	Delete "$INSTDIR\resident.ico"
	Delete "$INSTDIR\uninstall.exe"
	RMDir "$INSTDIR"
	Delete "$SMPROGRAMS\${NAME}.lnk"
	; What "登录时打开" wrote. The name is the one Wails derives from the app name.
	DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "livingroom"
	ReadRegStr $0 HKCU "Software\Classes\.resident" ""
	${If} $0 == "${PROGID}"
		DeleteRegKey HKCU "Software\Classes\.resident"
	${EndIf}
	DeleteRegKey HKCU "Software\Classes\${PROGID}"
	DeleteRegKey HKCU "${UNINST}"
	System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
	DetailPrint "$(DataStays)"
	MessageBox MB_OK|MB_ICONINFORMATION "$(DataStays)" /SD IDOK
SectionEnd
