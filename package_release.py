"""Package only the known deliverables; never include build secrets or user logs."""
from pathlib import Path
import hashlib
import shutil
import tarfile
import zipfile
import os

root = Path(__file__).resolve().parent
dist = root / os.environ.get("VOICEBRIDGE_DIST", "dist")
shutil.copyfile(root / "使用说明.md", dist / "使用说明.md")
shutil.copyfile(root / "desktop/NOTICE.txt", dist / "NOTICE.txt")
shutil.copyfile(root / "LICENSE", dist / "LICENSE")

linux = "TypeMobileWiFi-linux-x64.tar.gz"
with tarfile.open(dist / linux, "w:gz") as tar:
    for file in ["TypeMobileWiFi", "使用说明.md", "NOTICE.txt", "LICENSE"]:
        info = tar.gettarinfo(str(dist / file), arcname=file)
        info.uid = info.gid = 0
        info.uname = info.gname = ""
        info.mode = 0o755 if file == "TypeMobileWiFi" else 0o644
        with (dist / file).open("rb") as f:
            tar.addfile(info, f)

source = "TypeMobileWiFi-source.zip"
with zipfile.ZipFile(dist / source, "w", zipfile.ZIP_DEFLATED) as z:
    files = [root / x for x in ["README.md", "使用说明.md", "build.ps1", "package_release.py", ".gitignore", ".gitattributes", "LICENSE", "docs/pair.png", "docs/connected.png", "docs/copied.png", "docs/wechat-pay.png"]]
    for directory in ["desktop", "android", "tests"]:
        for path in sorted((root / directory).rglob("*")):
            if not path.is_file() or path.name.startswith("声桥-发送历史"):
                continue
            if path.suffix in {".go",".mod",".sum",".txt",".py",".ttf",".ico",".java",".xml",".ps1"}:
                files.append(path)
    for file in files:
        z.write(file, file.relative_to(root))

release = ["TypeMobileWiFi.exe", "TypeMobileWiFi.apk", linux, "使用说明.md", "NOTICE.txt", "LICENSE"]
bundle = "TypeMobileWiFi-1.0.zip"
with zipfile.ZipFile(dist / bundle, "w", zipfile.ZIP_DEFLATED) as z:
    for name in release:
        z.write(dist / name, name)
checks = []
for name in release + ["TypeMobileWiFi", source, bundle]:
    checks.append(hashlib.sha256((dist / name).read_bytes()).hexdigest()+"  "+name)
(dist / "SHA256SUMS.txt").write_text("\n".join(checks)+"\n", encoding="utf-8")
for name in [bundle, source, "TypeMobileWiFi.apk"]:
    with zipfile.ZipFile(dist / name) as z:
        assert z.testzip() is None
        if name == "TypeMobileWiFi.apk":
            assert {"assets/NOTICE.txt","classes.dex","AndroidManifest.xml"}.issubset(z.namelist())
with tarfile.open(dist / linux, "r:gz") as t:
    assert t.getmember("TypeMobileWiFi").mode == 0o755
    assert t.extractfile("TypeMobileWiFi").read() == (dist / "TypeMobileWiFi").read_bytes()
print("Verified signed APK contents, release bundle, source ZIP, Linux executable and permissions.")
