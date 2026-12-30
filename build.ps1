param([string]$Sdk=$env:ANDROID_HOME,[string]$Jdk=$env:JAVA_HOME)
$ErrorActionPreference='Stop'
$root=$PSScriptRoot
if (-not $Sdk -or -not $Jdk){throw 'Set ANDROID_HOME and JAVA_HOME or specify -Sdk and -Jdk.'}
if (Test-Path "$root/.tools/go/bin/go.exe"){
    $env:GOROOT="$root\.tools\go"
    $env:GOPATH="$root\.tools\gopath"
    $env:GOCACHE="$root\.tools\gocache"
    $env:Path="$env:GOROOT\bin;$env:Path"
}
$env:CGO_ENABLED="0"
$env:GOARCH="amd64"
New-Item -Type Directory -Force "$root/dist" | Out-Null
function Assert-BuildSucceeded {if ($LASTEXITCODE -ne 0){throw "Command failed ($LASTEXITCODE)"}}
Push-Location "$root/desktop"
try {
    $env:GOOS="windows"
    go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico voice.ico -o icon_windows_amd64.syso
    Assert-BuildSucceeded
    go test -count=1 .
    Assert-BuildSucceeded
    go vet .
    Assert-BuildSucceeded
    go build -trimpath -ldflags '-s -w -H=windowsgui' -o ../dist/TypeMobileWiFi.exe .
    Assert-BuildSucceeded
    $env:GOOS="linux"
    go vet .
    Assert-BuildSucceeded
    go build -trimpath -ldflags '-s -w' -o ../dist/TypeMobileWiFi .
    Assert-BuildSucceeded
} finally {
    $env:GOOS="windows"
    Pop-Location
}
& "$root/android/build.ps1" -Sdk $Sdk -Jdk $Jdk
python "$root/package_release.py"
Assert-BuildSucceeded
