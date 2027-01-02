Unicode true

####
## Please note: Template replacements don't work in this file. They are provided with default defines like
## mentioned underneath.
## If the keyword is not defined, "wails_tools.nsh" will populate them.
## If they are defined here, "wails_tools.nsh" will not touch them. This allows you to use this project.nsi manually
## from outside of Wails for debugging and development of the installer.
## 
## For development first make a wails nsis build to populate the "wails_tools.nsh":
## > wails build --target windows/amd64 --nsis
## Then you can call makensis on this file with specifying the path to your binary:
## For a AMD64 only installer:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app.exe
## For a ARM64 only installer:
## > makensis -DARG_WAILS_ARM64_BINARY=..\..\bin\app.exe
## For a installer with both architectures:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app-amd64.exe -DARG_WAILS_ARM64_BINARY=..\..\bin\app-arm64.exe
####
## The following information is taken from the wails_tools.nsh file, but they can be overwritten here.
####
## !define INFO_PROJECTNAME    "my-project" # Default "KeyLint"
## !define INFO_COMPANYNAME    "My Company" # Default "KeyLint"
## !define INFO_PRODUCTNAME    "My Product Name" # Default "KeyLint"
## !define INFO_PRODUCTVERSION "1.0.0"     # Default "0.1.0"
## !define INFO_COPYRIGHT      "(c) Now, My Company" # Default "© 2026, KeyLint"
###
## !define PRODUCT_EXECUTABLE  "Application.exe"      # Default "${INFO_PROJECTNAME}.exe"
## !define UNINST_KEY_NAME     "UninstKeyInRegistry"  # Default "${INFO_COMPANYNAME}${INFO_PRODUCTNAME}"
####
## !define REQUEST_EXECUTION_LEVEL "admin"            # Default "admin"  see also https://nsis.sourceforge.io/Docs/Chapter4.html
####
## Include the wails tools
####
!include "wails_tools.nsh"

# The version information for this two must consist of 4 numeric parts (X.X.X.X)
# Strip any pre-release suffix (e.g. "4.1.6-alpha" → "4.1.6") before appending ".0"
!searchparse /noerrors "${INFO_PRODUCTVERSION}" "" VI_VERSION_CLEAN "-"
!ifndef VI_VERSION_CLEAN
  !define VI_VERSION_CLEAN "${INFO_PRODUCTVERSION}"
!endif
VIProductVersion "${VI_VERSION_CLEAN}.0"
VIFileVersion    "${VI_VERSION_CLEAN}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"
!include "LogicLib.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
# !define MUI_WELCOMEFINISHPAGE_BITMAP "resources\leftimage.bmp" #Include this to add a bitmap on the left side of the Welcome Page. Must be a size of 164x314

# One page, and nothing to click: whoever starts this has decided already, in the
# app or by opening the file. It shows its progress, closes and starts KeyLint.
# A folder can be given on the command line (/D=C:\Tools\KeyLint, as the last
# argument); /S installs without a window and without starting KeyLint.
# CI runs it for real: scripts/test-installer.ps1.
!insertmacro MUI_PAGE_INSTFILES

!insertmacro MUI_UNPAGE_INSTFILES # Uninstalling page

!insertmacro MUI_LANGUAGE "English" # Set the Language of the installer

## The following two statements can be used to sign the installer and the uninstaller. The path to the binaries are provided in %1
#!uninstfinalize 'signtool --file "%1"'
#!finalize 'signtool --file "%1"'

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe" # Name of the installer's file.
# No InstallDir: .onInit picks the folder, and has to see whether /D= gave one.
ShowInstDetails hide # The list of steps is one click away when something fails.
BrandingText "${INFO_PRODUCTNAME} ${INFO_PRODUCTVERSION}"
AllowSkipFiles off # A KeyLint.exe that cannot be replaced is no installation: retry or cancel.

Function .onInit
   !insertmacro wails.checkArchitecture

   ${If} $INSTDIR == ""
      StrCpy $INSTDIR "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"

      ; An update goes where KeyLint is. The entry reads "C:\...\uninstall.exe",
      ; quotes included.
      SetRegView 64
      ReadRegStr $0 HKLM "${UNINST_KEY}" "UninstallString"
      StrCpy $0 $0 "" 1
      ${GetParent} $0 $0
      ${If} $0 != ""
      ${AndIf} ${FileExists} "$0\${PRODUCT_EXECUTABLE}"
         StrCpy $INSTDIR $0
      ${EndIf}
   ${EndIf}
FunctionEnd

; The window of a running KeyLint's single-instance guard (the ID in
; internal/features/instance, the rest is Wails'). It tells of a portable KeyLint
; too, which is another file in another folder.
!define GUARD_WINDOW "wails-app-KeyLint-sic"

; Waits until no KeyLint runs: the guard is gone, or the one started at the end
; would hand over to the old one and exit, and KeyLint.exe can be written. Sets
; the error flag when that is not so after six seconds.
Function WaitUntilClosed
   StrCpy $1 0
   ${While} $1 < 30
      FindWindow $0 "${GUARD_WINDOW}"
      ${If} $0 = 0
         ${IfNot} ${FileExists} "$INSTDIR\${PRODUCT_EXECUTABLE}"
            ClearErrors
            Return
         ${EndIf}
         ClearErrors
         FileOpen $0 "$INSTDIR\${PRODUCT_EXECUTABLE}" a
         ${IfNot} ${Errors}
            FileClose $0
            Return
         ${EndIf}
      ${EndIf}
      Sleep 200
      IntOp $1 $1 + 1
   ${EndWhile}
   SetErrors
FunctionEnd

; Ends the KeyLint that is still there. By its full path, taskkill: this runs as
; administrator from the temp folder, and one lying there would be found first.
Function EndKeyLint
   FindWindow $0 "${GUARD_WINDOW}"
   ${If} $0 <> 0
      System::Call 'user32::GetWindowThreadProcessId(p r0, *i .r0)'
      nsExec::Exec '"$SYSDIR\taskkill.exe" /F /PID $0'
   ${Else}
      ; No guard, but the file is in use: a KeyLint older than the guard, or one
      ; that another user of this PC has open.
      nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM ${PRODUCT_EXECUTABLE}'
   ${EndIf}
   Pop $0
FunctionEnd

; Through Explorer, so KeyLint runs as the user: started from here directly it
; would be elevated like this installer, and starting KeyLint again could not
; reach it (internal/features/instance).
Function .onInstSuccess
   ${IfNot} ${Silent}
      Exec '"$WINDIR\explorer.exe" "$INSTDIR\${PRODUCT_EXECUTABLE}"'
   ${EndIf}
FunctionEnd

Section
    SetAutoClose true
    !insertmacro wails.setShellContext

    # An update from inside the app starts this installer and then quits KeyLint,
    # which takes it a few seconds (SetQuitFunc in main.go). A KeyLint in the tray
    # does not quit when it is asked to close, so one that is still there after
    # that is ended.
    SetDetailsPrint both
    DetailPrint "Waiting for ${INFO_PRODUCTNAME} to close"
    Call WaitUntilClosed
    ${If} ${Errors}
        Call EndKeyLint
        Call WaitUntilClosed
    ${EndIf}
    ClearErrors
    DetailPrint "Installing ${INFO_PRODUCTNAME} ${INFO_PRODUCTVERSION}"
    SetDetailsPrint listonly

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR
    
    !insertmacro wails.files

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.associateFiles
    !insertmacro wails.associateCustomProtocols
    
    !insertmacro wails.writeUninstaller
SectionEnd

Section "uninstall" 
    !insertmacro wails.setShellContext

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}" # Remove the WebView2 DataPath

    RMDir /r $INSTDIR

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    # Notification registration the app writes for its user on every start
    # (internal/features/notify). HKCU of whoever runs the uninstaller - the
    # same user unless UAC elevated a different account, in which case two
    # harmless keys stay behind.
    DeleteRegKey HKCU "Software\Classes\AppUserModelId\${INFO_PRODUCTNAME}"
    DeleteRegKey HKCU "Software\Classes\CLSID\{CEF3EFCF-75E1-4709-9868-A73D680E3BEE}"
    # "Start on boot" (internal/features/autostart), and what Task Manager
    # remembers about it. Same user caveat as above.
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "KeyLint"
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "KeyLint"
    # The toast icon the app writes to its user's cache (os.UserCacheDir).
    # RMDir without /r: the folder goes only if nothing else is in it.
    SetShellVarContext current
    Delete "$LOCALAPPDATA\KeyLint\notification-icon.png"
    RMDir "$LOCALAPPDATA\KeyLint"
    !insertmacro wails.setShellContext

    !insertmacro wails.unassociateFiles
    !insertmacro wails.unassociateCustomProtocols

    !insertmacro wails.deleteUninstaller
SectionEnd
