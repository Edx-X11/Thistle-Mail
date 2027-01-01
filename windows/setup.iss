; The installer. It only touches the person's own account, so it needs no administrator.
[Setup]
AppId={{8D0B6A0E-6E0B-4E52-9E9A-6D1D7E3A5C21}
AppName=Thistle Mail
AppVersion={#Version}
AppPublisher=RBIndustries
AppPublisherURL=https://github.com/Edx-X11/Thistle-Mail
DefaultDirName={localappdata}\Programs\Thistle Mail
DisableProgramGroupPage=yes
DisableDirPage=auto
PrivilegesRequired=lowest
#if Arch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
MinVersion=10.0
OutputBaseFilename=thistle-mail-{#Version}-windows-{#Arch}-setup
SetupIconFile=..\packaging\thistle-mail.ico
UninstallDisplayIcon={app}\Thistle Mail.exe
LicenseFile=..\LICENSE
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ChangesEnvironment=yes
CloseApplications=yes

[Files]
Source: "..\build\windows-{#Arch}\Thistle Mail\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs

[Icons]
Name: "{userprograms}\Thistle Mail"; Filename: "{app}\Thistle Mail.exe"
Name: "{userdesktop}\Thistle Mail"; Filename: "{app}\Thistle Mail.exe"; Tasks: desktop

[Tasks]
Name: desktop; Description: "Put an icon on the desktop"; Flags: unchecked
Name: path; Description: "Let me type thistle-mail in a terminal"; Flags: unchecked

[Registry]
; lets people choose it for email links in Windows' Default apps
Root: HKCU; Subkey: "Software\Classes\ThistleMail.mailto"; ValueType: string; ValueData: "Email link"; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\Classes\ThistleMail.mailto"; ValueName: "URL Protocol"; ValueType: string; ValueData: ""
Root: HKCU; Subkey: "Software\Classes\ThistleMail.mailto\DefaultIcon"; ValueType: string; ValueData: "{app}\Thistle Mail.exe,0"
Root: HKCU; Subkey: "Software\Classes\ThistleMail.mailto\shell\open\command"; ValueType: string; ValueData: """{app}\Thistle Mail.exe"" ""%1"""
Root: HKCU; Subkey: "Software\Clients\Mail\Thistle Mail"; ValueType: string; ValueData: "Thistle Mail"; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\Clients\Mail\Thistle Mail\Capabilities"; ValueName: "ApplicationName"; ValueType: string; ValueData: "Thistle Mail"
Root: HKCU; Subkey: "Software\Clients\Mail\Thistle Mail\Capabilities"; ValueName: "ApplicationDescription"; ValueType: string; ValueData: "All your mail in one place, with no server in between."
Root: HKCU; Subkey: "Software\Clients\Mail\Thistle Mail\Capabilities\UrlAssociations"; ValueName: "mailto"; ValueType: string; ValueData: "ThistleMail.mailto"
Root: HKCU; Subkey: "Software\RegisteredApplications"; ValueName: "Thistle Mail"; ValueType: string; ValueData: "Software\Clients\Mail\Thistle Mail\Capabilities"; Flags: uninsdeletevalue
Root: HKCU; Subkey: "Environment"; ValueName: "Path"; ValueType: expandsz; ValueData: "{olddata};{app}"; Tasks: path; Check: NotOnPath

[Run]
Filename: "{app}\Thistle Mail.exe"; Description: "Open Thistle Mail"; Flags: nowait postinstall skipifsilent

; after an update the app was closed for, when it should come back
Filename: "{app}\Thistle Mail.exe"; Flags: nowait; Check: Relaunch

[Code]
function Relaunch: Boolean;
begin
  Result := ExpandConstant('{param:relaunch|0}') = '1';
end;
function NotOnPath: Boolean;
var P: string;
begin
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', P) then P := '';
  Result := Pos(';' + Uppercase(ExpandConstant('{app}')) + ';', ';' + Uppercase(P) + ';') = 0;
end;
