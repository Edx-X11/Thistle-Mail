# Builds Thistle Mail for Windows.   windows\build.ps1 -Arch x64 [-Out dist]
param([ValidateSet('x64', 'arm64')] [string] $Arch = 'x64', [string] $Out = 'dist')
$ErrorActionPreference = 'Stop'; Set-Location (Join-Path $PSScriptRoot '..'); $v = (Get-Content VERSION).Trim(); $d = "build\windows-$Arch\Thistle Mail"
Remove-Item -Recurse -Force "build\windows-$Arch" -ErrorAction Ignore; New-Item -ItemType Directory -Force $d, $Out | Out-Null
function Ok { if ($LASTEXITCODE) { throw "That step failed ($LASTEXITCODE)" } }
$env:CGO_ENABLED = '0'; $env:GOOS = 'windows'; $env:GOARCH = @{ x64 = 'amd64'; arm64 = 'arm64' }[$Arch]
go build -trimpath -ldflags "-s -w -X main.version=$v -X github.com/Edx-X11/Thistle-Mail/internal/engine.MicrosoftClient=$env:MS_CLIENT_ID -X github.com/Edx-X11/Thistle-Mail/internal/engine.GoogleClient=$env:GOOGLE_CLIENT_ID -X github.com/Edx-X11/Thistle-Mail/internal/engine.GoogleSecret=$env:GOOGLE_CLIENT_SECRET -X github.com/Edx-X11/Thistle-Mail/internal/engine.YahooClient=$env:YAHOO_CLIENT_ID -X github.com/Edx-X11/Thistle-Mail/internal/engine.YahooSecret=$env:YAHOO_CLIENT_SECRET -X github.com/Edx-X11/Thistle-Mail/internal/update.Test=$env:UPDATE_TEST" -o "$d\thistle-mail.exe" ./cmd/thistle-mail; Ok
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
$n = 'build\webview2'; if (!(Test-Path "$n\lib")) { Invoke-WebRequest https://www.nuget.org/api/v2/package/Microsoft.Web.WebView2 -OutFile build\webview2.zip; Expand-Archive -Force build\webview2.zip $n }
$lib = Get-ChildItem "$n\lib" -Directory | Where-Object Name -match '^net4' | Select-Object -First 1; Copy-Item "$($lib.FullName)\Microsoft.Web.WebView2.Core.dll", "$($lib.FullName)\Microsoft.Web.WebView2.WinForms.dll", "$n\runtimes\win-$Arch\native\WebView2Loader.dll", LICENSE $d
$fx = "$env:SystemRoot\Microsoft.NET\Framework64\v4.0.30319"; Set-Content build\version.cs "[assembly: System.Reflection.AssemblyVersion(`"$v.0`")]"
& "$fx\csc.exe" /nologo /target:winexe /optimize /platform:anycpu "/win32icon:packaging\thistle-mail.ico" "/out:$d\Thistle Mail.exe" "/r:$d\Microsoft.Web.WebView2.Core.dll" "/r:$d\Microsoft.Web.WebView2.WinForms.dll" "/r:$fx\System.Web.Extensions.dll" /r:System.Windows.Forms.dll /r:System.Drawing.dll windows\Window.cs build\version.cs; Ok
Compress-Archive -Force $d "$Out\thistle-mail-$v-windows-$Arch.zip"
$iscc = 'C:\Program Files (x86)\Inno Setup 6\ISCC.exe'; if (!(Test-Path $iscc)) { choco install innosetup -y --no-progress; Ok }
& $iscc /Q "/DVersion=$v" "/DArch=$Arch" "/O$((Resolve-Path $Out).Path)" windows\setup.iss; Ok
