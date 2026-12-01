"""Build a Windows GUI executable and universal macOS application with Go and Python 3."""

import argparse
import concurrent.futures
import os
from pathlib import Path
import plistlib
import shutil
import struct
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
VERSION = "1.0.4"
MAC_EXECUTABLE = "Stabbur"


def go_value(go, *args):
    return subprocess.check_output([go, *args], cwd=ROOT, text=True, encoding="utf-8").strip()


def notices(go):
    runtime = Path(go_value(go, "env", "GOROOT"))
    qr = Path(go_value(go, "list", "-m", "-f", "{{.Dir}}", "github.com/skip2/go-qrcode"))
    sys_module = Path(go_value(go, "list", "-m", "-f", "{{.Dir}}", "golang.org/x/sys"))
    sources = [
        ("Go runtime and standard library", runtime / "LICENSE"),
        ("Go vendored cryptography packages", runtime / "src/vendor/golang.org/x/crypto/LICENSE"),
        ("Go vendored network packages", runtime / "src/vendor/golang.org/x/net/LICENSE"),
        ("Go system packages (golang.org/x/sys and runtime-vendored code)", sys_module / "LICENSE"),
        ("Go vendored text packages", runtime / "src/vendor/golang.org/x/text/LICENSE"),
        ("go-qrcode", qr / "LICENSE"),
        ("Fraunces typeface", ROOT / "web/assets/fraunces-LICENSE.txt"),
        ("Geist typeface", ROOT / "web/assets/geist-LICENSE.txt"),
    ]
    project_license = (ROOT / "LICENSE").read_text(encoding="utf-8").strip()
    sections = ["Stabbur · Software licenses", project_license, "Third-party notices"]
    for name, path in sources:
        sections.append(name + "\n\n" + path.read_text(encoding="utf-8-sig").strip())
    result = ROOT / "web/assets/licenses.txt"
    result.write_bytes(("\n\n\n".join(sections) + "\n").encode("utf-8"))
    return result


def compile_host(go, target_os, arch, output):
    print(f"Building {target_os}/{arch}", flush=True)
    env = {**os.environ, "GOOS": target_os, "GOARCH": arch, "CGO_ENABLED": "0"}
    flags = "-s -w"
    if target_os == "windows":
        flags += " -H=windowsgui"
    subprocess.run(
        [go, "build", "-trimpath", "-buildvcs=false", "-ldflags", flags, "-o", output, "."],
        cwd=ROOT, env=env, check=True,
    )


def universal_macho(paths):
    # A fat_arch table points to the original, unmodified little-endian Mach-O slices.
    alignment = 14
    cpu_types = {"amd64": 0x01000007, "arm64": 0x0100000C}
    header = bytearray(struct.pack(">II", 0xCAFEBABE, len(paths)))
    result = bytearray(8 + 20 * len(paths))
    for arch, path in paths.items():
        data = path.read_bytes()
        magic, cpu, subtype, filetype = struct.unpack_from("<IIII", data)
        if (magic, cpu, filetype) != (0xFEEDFACF, cpu_types[arch], 2):
            raise ValueError(f"Unexpected {arch} Mach-O header")
        offset = (len(result) + (1 << alignment) - 1) & ~((1 << alignment) - 1)
        header.extend(struct.pack(">IIIII", cpu, subtype, offset, len(data), alignment))
        result.extend(bytes(offset - len(result)))
        result.extend(data)
    result[:len(header)] = header
    return result


def mac_app(work, slices, license_file, rcodesign):
    bundle = work / "Stabbur.app"
    contents = bundle / "Contents"
    resources = contents / "Resources"
    executable = contents / "MacOS" / MAC_EXECUTABLE
    resources.mkdir(parents=True)
    executable.parent.mkdir()
    executable.write_bytes(universal_macho(slices))
    executable.chmod(0o755)
    with (contents / "Info.plist").open("wb") as handle:
        plistlib.dump({
            "CFBundleDevelopmentRegion": "en",
            "CFBundleDisplayName": "Stabbur",
            "CFBundleExecutable": MAC_EXECUTABLE,
            "CFBundleIconFile": "Stabbur.icns",
            "CFBundleIdentifier": "com.mossyware.stabbur",
            "CFBundleInfoDictionaryVersion": "6.0",
            "CFBundleLocalizations": ["en", "zh-Hans"],
            "CFBundleName": "Stabbur",
            "CFBundlePackageType": "APPL",
            "CFBundleShortVersionString": VERSION,
            "CFBundleVersion": VERSION,
            "LSApplicationCategoryType": "public.app-category.utilities",
            "LSMinimumSystemVersion": "13.0",
            "LSUIElement": True,
            "NSLocalNetworkUsageDescription": "Paired devices on your local network can save and retrieve files from the folder you choose.",
        }, handle)
    for locale, name, permission in [
        ("en", "Stabbur", "Paired devices on your local network can save and retrieve files from the folder you choose."),
        ("zh-Hans", "Stabbur 文件谷仓", "已配对的局域网设备可以在你选择的文件夹中存取文件。"),
    ]:
        lproj = resources / (locale + ".lproj")
        lproj.mkdir()
        (lproj / "InfoPlist.strings").write_text(
            f'"CFBundleDisplayName" = "{name}";\n"NSLocalNetworkUsageDescription" = "{permission}";\n',
            encoding="utf-16",
        )
    shutil.copyfile(ROOT / "packaging/Stabbur.icns", resources / "Stabbur.icns")
    shutil.copyfile(license_file, resources / "Licenses.txt")
    if sys.platform == "darwin":
        subprocess.run(["/usr/bin/codesign", "--force", "--sign", "-", str(bundle)], check=True)
        subprocess.run(["/usr/bin/codesign", "--verify", "--strict", "--all-architectures", str(bundle)], check=True)
    elif rcodesign:
        subprocess.run([rcodesign, "sign", "--timestamp-url", "none", str(bundle)], check=True)
        if not (contents / "_CodeSignature/CodeResources").is_file():
            raise ValueError("The macOS bundle resource seal was not created")
    return bundle


def zip_bundle(bundle, target):
    # Set Unix file modes explicitly when the build machine itself runs Windows.
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED, compresslevel=7) as archive:
        for path in sorted(bundle.rglob("*")):
            if path.is_file():
                info = zipfile.ZipInfo(path.relative_to(bundle.parent).as_posix())
                info.create_system = 3
                executable = path.parent.name == "MacOS"
                info.external_attr = (0o100755 if executable else 0o100644) << 16
                archive.writestr(info, path.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)
    with zipfile.ZipFile(target) as archive:
        if archive.testzip() is not None:
            raise ValueError("macOS archive failed integrity check")
        mode = archive.getinfo(f"Stabbur.app/Contents/MacOS/{MAC_EXECUTABLE}").external_attr >> 16
        if not mode & 0o111:
            raise ValueError("Archived Mach-O is missing executable permission")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--go", default="go")
    parser.add_argument("--rcodesign", default=shutil.which("rcodesign"))
    parser.add_argument("--notices-only", action="store_true")
    args = parser.parse_args()
    subprocess.run([args.go, "mod", "download"], cwd=ROOT, check=True)
    license_file = notices(args.go)
    if args.notices_only:
        return
    dist = ROOT / "dist"
    dist.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="stabbur-pack-") as temp:
        work = Path(temp)
        win_exe = work / f"Stabbur-{VERSION}-Windows-x64.exe"
        mac_zip = work / f"Stabbur-{VERSION}-macOS-Universal.zip"
        slices = {arch: work / ("stabbur-" + arch) for arch in ("amd64", "arm64")}
        targets = [("windows", "amd64", win_exe), *(("darwin", arch, path) for arch, path in slices.items())]
        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            jobs = [pool.submit(compile_host, args.go, *target) for target in targets]
            for job in jobs:
                job.result()
        zip_bundle(mac_app(work, slices, license_file, args.rcodesign), mac_zip)
        for artifact in (win_exe, mac_zip):
            shutil.copyfile(artifact, dist / artifact.name)
            print(dist / artifact.name)


if __name__ == "__main__":
    main()
