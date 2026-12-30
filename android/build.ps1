param(
    [string]$Sdk = $env:ANDROID_HOME,
    [string]$Jdk = $env:JAVA_HOME
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$tool = Join-Path $root '.tools'
$out = Join-Path $tool 'apk'
$bt = Join-Path $Sdk 'build-tools/34.0.0'
$android = Join-Path $Sdk 'platforms/android-34/android.jar'
$env:JAVA_HOME = $Jdk
$java = Join-Path $Jdk 'bin/java.exe'
$jar = Join-Path $Jdk 'bin/jar.exe'
$apk = Join-Path $root 'dist/TypeMobileWiFi.apk'
New-Item -ItemType Directory -Force -Path "$root/dist","$out/classes","$out/gen","$out/dex","$out/assets" | Out-Null
Copy-Item "$root/desktop/NOTICE.txt" "$out/assets/NOTICE.txt" -Force
$zxing = "$tool/core-3.5.3.jar"
if (!(Test-Path $zxing)){
    Invoke-WebRequest https://repo.maven.apache.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar -OutFile $zxing
}
if ((Get-FileHash $zxing -Algorithm SHA256).Hash -ne '8D8064C1636FDAEF7189DD9055C7D59950A8940A12F2293956446EC3C109FD82'){throw 'Invalid ZXing dependency'}
function Assert-ToolSuccess { if ($LASTEXITCODE -ne 0){throw "Build failed ($LASTEXITCODE)"} }
& "$bt/aapt2.exe" compile --dir "$PSScriptRoot/res" -o "$out/res.zip"
Assert-ToolSuccess
& "$bt/aapt2.exe" link -o "$out/base.apk" -I $android --manifest "$PSScriptRoot/AndroidManifest.xml" --java "$out/gen" -A "$out/assets" --version-code 1 --version-name '1.0.0' "$out/res.zip"
Assert-ToolSuccess
$sources = (Get-ChildItem "$PSScriptRoot/src","$out/gen" -Recurse -Filter '*.java').FullName
& "$Jdk/bin/javac.exe" -source 8 -target 8 -Xlint:-options -encoding UTF-8 -bootclasspath $android -classpath "$zxing;$bt/core-lambda-stubs.jar" -d "$out/classes" $sources
Assert-ToolSuccess
& $jar cf "$out/app.jar" -C "$out/classes" .
Assert-ToolSuccess
& $java -cp "$bt/lib/d8.jar" com.android.tools.r8.D8 --release --min-api 26 --lib $android --output "$out/dex" "$out/app.jar" $zxing
Assert-ToolSuccess
& $jar uf "$out/base.apk" -C "$out/dex" classes.dex
Assert-ToolSuccess
& "$bt/zipalign.exe" -f 4 "$out/base.apk" "$out/aligned.apk"
Assert-ToolSuccess
$key = "$tool/shengqiao.p12"
$pass = "$tool/shengqiao.pass"
if (!(Test-Path $key)){
    [IO.File]::WriteAllText($pass,[Guid]::NewGuid().ToString('N'))
    & "$Jdk/bin/keytool.exe" -genkeypair -keystore $key -alias shengqiao -storepass:file $pass -keyalg RSA -keysize 3072 -validity 10000 -dname 'CN=ShengQiao Local Build'
    Assert-ToolSuccess
}
& $java -jar "$bt/lib/apksigner.jar" sign --ks $key --ks-pass "file:$pass" --v4-signing-enabled false --out $apk "$out/aligned.apk"
Assert-ToolSuccess
& $java -jar "$bt/lib/apksigner.jar" verify --verbose $apk
Assert-ToolSuccess
& "$bt/aapt2.exe" dump badging $apk | Select-String 'package:|uses-permission|launchable-activity|sdkVersion'
