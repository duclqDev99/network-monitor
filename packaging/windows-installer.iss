; Inno Setup script — tạo bản cài .exe cho Windows.
; Mở file này bằng Inno Setup Compiler (https://jrsoftware.org/isinfo.php) trên Windows,
; bấm Compile để ra "ip-mang-agent-setup.exe".
; Bản cài sẽ hỏi địa chỉ server rồi tự đăng ký dịch vụ chạy ngầm.

[Setup]
AppName=IP Mang Agent
AppVersion=0.1.0
DefaultDirName={autopf}\ip-mang-agent
DefaultGroupName=IP Mang Agent
PrivilegesRequired=admin
OutputBaseFilename=ip-mang-agent-setup
Compression=lzma2
SolidCompression=yes
DisableProgramGroupPage=yes

[Files]
; Đổi sang agent-windows-arm64.exe nếu máy đích là ARM64
Source: "..\bin\release\agent-windows-amd64.exe"; DestDir: "{app}"; DestName: "ip-mang-agent.exe"; Flags: ignoreversion

[Run]
; Sau khi chép file: đăng ký + khởi động dịch vụ với server URL người dùng nhập
Filename: "{app}\ip-mang-agent.exe"; Parameters: "install -server ""{code:GetServer}"""; Flags: runhidden waituntilterminated

[UninstallRun]
Filename: "{app}\ip-mang-agent.exe"; Parameters: "uninstall"; Flags: runhidden waituntilterminated

[Code]
var
  ServerPage: TInputQueryWizardPage;

procedure InitializeWizard;
begin
  ServerPage := CreateInputQueryPage(wpWelcome,
    'Cấu hình server', 'Nhập địa chỉ server quản lý',
    'Ví dụ: http://192.168.1.10:8080');
  ServerPage.Add('Địa chỉ server:', False);
  ServerPage.Values[0] := 'http://192.168.1.10:8080';
end;

function GetServer(Param: String): String;
begin
  Result := ServerPage.Values[0];
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if (CurPageID = ServerPage.ID) and (Trim(ServerPage.Values[0]) = '') then
  begin
    MsgBox('Vui lòng nhập địa chỉ server.', mbError, MB_OK);
    Result := False;
  end;
end;
