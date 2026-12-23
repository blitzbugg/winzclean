; Compile with scripts/build-installer.ps1, not directly.
#ifndef AppVersion
  #error AppVersion must be supplied
#endif
#ifndef PayloadDir
  #error PayloadDir must be supplied
#endif

[Setup]
AppId=Blitzbugg.WinzClean.Setup
AppName=WinzClean
AppVersion={#AppVersion}
AppPublisher=Ananthapadmanabhan M
AppPublisherURL=https://github.com/blitzbugg/winzclean
AppSupportURL=https://github.com/blitzbugg/winzclean/issues
AppUpdatesURL=https://github.com/blitzbugg/winzclean/releases
DefaultDirName={localappdata}\Programs\WinzClean
UsePreviousAppDir=no
DisableDirPage=yes
DefaultGroupName=WinzClean
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
MinVersion=10.0
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
ChangesEnvironment=yes
UninstallDisplayIcon={app}\winzclean.exe
LicenseFile={#PayloadDir}\LICENSE
OutputBaseFilename=winzclean-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no

[Files]
Source: "{#PayloadDir}\winzclean.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#PayloadDir}\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#PayloadDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#PayloadDir}\THIRD-PARTY-NOTICES.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\WinzClean"; Filename: "{app}\winzclean.exe"; WorkingDir: "{%USERPROFILE}"

[Registry]
Root: HKCU; Subkey: "Software\Blitzbugg\WinzCleanInstaller"; ValueType: string; ValueName: "InstallDir"; ValueData: "{app}"; Flags: uninsdeletevalue

[Code]
const
  EnvironmentKey = 'Environment';
  OwnerKey = 'Software\Blitzbugg\WinzCleanInstaller';
  OwnerValue = 'PathAdded';

{ Read only string PATH values. Never overwrite an unreadable value. }
function ReadUserPath(var Value: String): Boolean;
begin
  Value := '';
  if RegQueryStringValue(HKCU, EnvironmentKey, 'Path', Value) then
    Result := True
  else
    Result := not RegValueExists(HKCU, EnvironmentKey, 'Path');
end;

{ RegWriteStringValue preserves the existing REG_EXPAND_SZ type, if any. }
function WriteUserPath(const Value: String): Boolean;
begin
  Result := RegWriteStringValue(HKCU, EnvironmentKey, 'Path', Value);
end;

{ Find the last literal matching PATH token. Do not match substrings. }
function FindPathToken(const Value, Target: String; var First, Last: Integer): Boolean;
var
  I, Start: Integer;
  Token: String;
begin
  Result := False;
  First := 0;
  Last := 0;
  Start := 1;
  for I := 1 to Length(Value) + 1 do
  begin
    if I > Length(Value) then
      Token := Copy(Value, Start, I - Start)
    else if Value[I] = ';' then
      Token := Copy(Value, Start, I - Start)
    else
      continue;
    if CompareText(Token, Target) = 0 then
    begin
      First := Start;
      Last := I - 1;
      Result := True;
    end;
    Start := I + 1;
  end;
end;

function AddCommandToPath: Boolean;
var
  Current, Target, NewValue, Owned: String;
  First, Last: Integer;
begin
  Result := False;
  Target := ExpandConstant('{app}');
  if Pos(';', Target) > 0 then
    exit;
  if not ReadUserPath(Current) then
    exit;
  if FindPathToken(Current, Target, First, Last) then
  begin
    { Do not claim an entry that existed before setup. }
    Result := True;
    exit;
  end;

  { Refuse to replace ownership metadata for another installation. }
  if RegQueryStringValue(HKCU, OwnerKey, OwnerValue, Owned) then
  begin
    if CompareText(Owned, Target) <> 0 then
      exit;
  end
  else if RegValueExists(HKCU, OwnerKey, OwnerValue) then
    exit;

  if Current = '' then
    NewValue := Target
  else if Current[Length(Current)] = ';' then
    NewValue := Current + Target
  else
    NewValue := Current + ';' + Target;

  if Length(NewValue) >= 32767 then
    exit;

  { Save ownership first, but roll it back if the PATH update fails. }
  if not RegWriteStringValue(HKCU, OwnerKey, OwnerValue, Target) then
    exit;
  if not WriteUserPath(NewValue) then
  begin
    RegDeleteValue(HKCU, OwnerKey, OwnerValue);
    exit;
  end;
  Result := True;
end;

function RemoveCommandFromPath: Boolean;
var
  Current, Target, Owned: String;
  First, Last: Integer;
begin
  Result := False;
  Target := ExpandConstant('{app}');
  if not RegQueryStringValue(HKCU, OwnerKey, OwnerValue, Owned) then
  begin
    Result := not RegValueExists(HKCU, OwnerKey, OwnerValue);
    exit;
  end;
  if CompareText(Owned, Target) <> 0 then
    exit;
  if not ReadUserPath(Current) then
    exit;
  if FindPathToken(Current, Owned, First, Last) then
  begin
    { Remove a single owned token and one adjoining separator. }
    if First > 1 then
      First := First - 1
    else if Last < Length(Current) then
      Last := Last + 1;
    Delete(Current, First, Last - First + 1);
    if not WriteUserPath(Current) then
      exit;
  end;
  Result := RegDeleteValue(HKCU, OwnerKey, OwnerValue);
end;

function DirectoryContainsFiles(const Path: String): Boolean;
var
  FindRec: TFindRec;
begin
  Result := False;
  if FindFirst(AddBackslash(Path) + '*', FindRec) then
  begin
    try
      repeat
        if (FindRec.Name <> '.') and (FindRec.Name <> '..') then
        begin
          Result := True;
          exit;
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Target, Owned: String;
begin
  Result := '';
  Target := ExpandConstant('{app}');
  if CompareText(Target, ExpandConstant('{localappdata}\Programs\WinzClean')) <> 0 then
  begin
    Result := 'This installer uses the fixed per-user WinzClean directory.';
    exit;
  end;
  { Protect a manually installed copy or unrelated existing files. }
  if DirectoryContainsFiles(Target) then
  begin
    if not RegQueryStringValue(HKCU, OwnerKey, 'InstallDir', Owned) then
      Result := 'The installation folder is not empty. Move the existing files to a safe location first: ' + Target
    else if CompareText(Owned, Target) <> 0 then
      Result := 'The installation folder belongs to another installation: ' + Target;
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    if not AddCommandToPath then
    begin
      Log('WinzClean: PATH update failed.');
      SuppressibleMsgBox('WinzClean was installed, but its command could not be added to PATH. ' +
        'You can launch it from the Start menu. Installation folder: ' + ExpandConstant('{app}'),
        mbError, MB_OK, IDOK);
    end;
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    if not RemoveCommandFromPath then
    begin
      Log('WinzClean: PATH removal failed.');
      SuppressibleMsgBox('WinzClean could not remove its PATH entry. Review your user PATH after uninstalling.',
        mbError, MB_OK, IDOK);
    end;
  end;
end;
