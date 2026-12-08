; Baozi 安装器（Inno Setup 6）。
;
; 编译：tools/build-installer.ps1（CI 的 build.yml 也调它做校验）。
; 前提：dist/ 里有三个 exe（tools/build.ps1 产出），installer/ 里有图标。
;
; 两个安装选项（[Tasks] 里都默认勾选）：
;   taskindexservice  安装并立即启动索引服务 BaoziIndex —— 走 baozi-index.exe --install。
;                     索引服务是机器级服务，装它必须提权：安装器以
;                     PrivilegesRequired=admin 运行，--install 子进程继承管理员
;                     令牌，全程只弹这一次 UAC。
;   taskautostart     开机自启 —— 写 HKCU Run 键（值名 Baozi，命令带
;                     --mygo-opened-at-login），和程序内"开机启动"开关
;                     （mygo SetOpenAtLogin）同一条路，两边状态互通。
;                     不需要提权。
;
; 卸载：[UninstallRun] 先跑 `baozi.exe --uninstall`（停服务 + 删数据目录，
; 继承提权令牌不弹 UAC），[Code] 再摘 Run 键与 StartupApproved 残留。

#define MyAppName "Baozi"
#define MyAppExeName "baozi.exe"
#define MyAppPublisher "l0rraine"
#define MyAppURL "https://github.com/l0rraine/baozi"
; 占位版本号：tools/build-installer.ps1 编译时替换成真实值（如 0.4.6）
#define MyAppVersion "0.0.0"

[Setup]
; AppId 只认十六进制字符（0-9A-F），GUID 格式但字符集要合法
AppId={{B0Z15E7A-4C8D-9F2E-A1B2-C3D4E5F60001}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}
AppUpdatesURL={#MyAppURL}/releases
DefaultDirName={autopf}\{#MyAppName}
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
; 装服务必须提权：默认就是管理员安装，不允许降权（降权了索引服务装不上，
; 用户会莫名其妙少一个默认勾选的功能）
PrivilegesRequired=admin
OutputDir=..\dist
OutputBaseFilename=baozi-{#MyAppVersion}-setup
SetupIconFile=baozi-icon.ico
UninstallDisplayName={#MyAppName}
UninstallDisplayIcon={app}\{#MyAppExeName}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
; 界面语言：跟随系统（中文版 Windows 自动用中文）
ShowLanguageDialog=no

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"
; 简体中文语言文件随仓库入库（官方翻译，Zhenghan Yang 维护，需 Inno Setup 6.5+），
; 不依赖编译机上是否装过语言包，CI 也能编。
Name: "zh"; MessagesFile: "ChineseSimplified.isl"

[Tasks]
; 两个任务都默认勾选
Name: "taskindexservice"; Description: "安装索引服务（后台索引文件，搜索更快；需要一次管理员权限）"
Name: "taskautostart"; Description: "开机时自动启动 Baozi"

[Files]
Source: "..\dist\baozi.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\baozi-hook.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\baozi-index.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{group}\卸载 {#MyAppName}"; Filename: "{uninstallexe}"
; 桌面快捷方式无条件创建（"开机自启"任务只管 Run 键，不该连带决定图标放不放）
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"

[Run]
; 装完立即启动一次（不想启动取消勾选即可）
Filename: "{app}\{#MyAppExeName}"; Description: "启动 {#MyAppName}"; \
  Flags: nowait postinstall skipifsilent
; 索引服务：提权装服务并立即启动。--install 对"服务已存在"是幂等的。
; [Run] 条目支持 Tasks 参数：只有勾了对应任务才执行。
Filename: "{app}\baozi-index.exe"; \
  Parameters: "--install"; \
  StatusMsg: "正在安装索引服务…"; Tasks: taskindexservice; Flags: skipifsilent
; 开机自启：写 HKCU Run 键。值内容带引号（路径可能含空格），reg.exe 的
; /d 外面还要再包一层引号。
Filename: "reg.exe"; \
  Parameters: "add ""HKCU\Software\Microsoft\Windows\CurrentVersion\Run"" /v Baozi /t REG_SZ /d ""\""{app}\baozi.exe"" --mygo-opened-at-login"" /f"; \
  StatusMsg: "正在设置开机启动…"; Tasks: taskautostart; Flags: skipifsilent runhidden

[UninstallRun]
; 停索引服务 + 删用户数据目录（%LOCALAPPDATA%\Baozi）。
; 安装器提权运行，子进程继承管理员令牌，这一步不会弹 UAC。
; RunOnceId 保证卸载重试时不重复执行。
Filename: "{app}\{#MyAppExeName}"; Parameters: "--uninstall"; \
  RunOnceId: "BaoziDataCleanup"

[Code]
// 卸载收尾：摘掉开机自启的 Run 键，清掉任务管理器"启动应用"里的残留状态
// （StartupApproved，用户在那里面关过自启时会有这条）。
// 用户数据目录已由上面的 --uninstall 删除。
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  ResultCode: Integer;
begin
  if CurUninstallStep = usUninstall then
  begin
    // reg.exe delete 对"值不存在"返回非 0，属正常情况，忽略
    Exec(ExpandConstant('{win}\System32\reg.exe'),
      'delete "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v Baozi /f',
      '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
    Exec(ExpandConstant('{win}\System32\reg.exe'),
      'delete "HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" /v Baozi /f',
      '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  end;
end;