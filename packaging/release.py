"""Build a local release candidate from exactly one tagged Stabbur source tree."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import plistlib
import re
import shutil
import struct
import subprocess
import sys
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def sha256(path):
    result = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            result.update(block)
    return result.hexdigest()


def tool(name):
    path = shutil.which(name)
    if not path:
        raise ValueError(f"Cannot find {name}. Install it or pass its executable path.")
    return str(Path(path).resolve())


def check_windows_version(snapshot, version):
    # VS_FIXEDFILEINFO stores each four-part version in two 32-bit words.
    major, minor, patch = (int(part) for part in version.split("."))
    if max(major, minor, patch) > 65535:
        raise ValueError("Version components exceed the Windows resource format.")
    high, low = (major << 16) | minor, patch << 16
    fixed = struct.pack("<6I", 0xFEEF04BD, 0x10000, high, low, high, low)
    resource = (snapshot / "stabbur_windows_amd64.syso").read_bytes()
    versions = resource.count(fixed[:8])
    if not versions or resource.count(fixed) != versions:
        raise ValueError("Windows file/product version does not match the tag. Regenerate the version resource before tagging.")


def package(args):
    tag = args.tag
    if not re.fullmatch(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", tag):
        raise ValueError("Choose an existing release tag in the form v1.2.3.")
    version = tag[1:]
    commit = git("rev-parse", "--verify", f"refs/tags/{tag}^{{commit}}")
    target = (args.output or ROOT / "dist" / "candidates" / tag).resolve()
    if target.exists():
        raise ValueError(f"Choose an unused output directory. Already exists: {target}")
    go = tool(args.go)
    signer = tool("/usr/bin/codesign") if sys.platform == "darwin" else tool(args.rcodesign)
    env = {**os.environ, "GOWORK": "off", "GOENV": "off", "GOTOOLCHAIN": "local",
           "GOFLAGS": "-mod=readonly", "GOEXPERIMENT": "", "GOAMD64": "v1", "GOARM64": "v8.0"}
    target.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=target.parent, prefix=".stabbur-build-") as temp:
        work = Path(temp)
        snapshot = work / "source"
        archive = work / "source.zip"
        subprocess.run(["git", "archive", "--format=zip", "-o", archive, commit], cwd=ROOT, check=True)
        with zipfile.ZipFile(archive) as source:
            source.extractall(snapshot)
        check_windows_version(snapshot, version)

        script = snapshot / "packaging/build.py"
        command = [sys.executable, script, "--go", go]
        if sys.platform != "darwin":
            command.extend(["--rcodesign", signer])
        subprocess.run(command, cwd=snapshot, env=env, check=True)

        output = snapshot / "dist"
        exe = output / f"Stabbur-{version}-Windows-x64.exe"
        mac = output / f"Stabbur-{version}-macOS-Universal.zip"
        if not exe.is_file() or not mac.is_file():
            raise ValueError("The tagged packaging script produced filenames for a different release.")
        with zipfile.ZipFile(mac) as bundle:
            info = plistlib.loads(bundle.read("Stabbur.app/Contents/Info.plist"))
            if info["CFBundleShortVersionString"] != version or info["CFBundleVersion"] != version:
                raise ValueError("The macOS bundle version does not match the tag.")
            if not bundle.read("Stabbur.app/Contents/_CodeSignature/CodeResources"):
                raise ValueError("The macOS application has no bundle resource seal.")

        staged = work / "candidate"
        staged.mkdir()
        for artifact in (exe, mac):
            artifact.replace(staged / artifact.name)
        provenance = staged / "BUILDINFO.json"
        metadata = {
            "tag": tag, "commit": commit, "tree": git("rev-parse", f"{commit}^{{tree}}"),
            "builder": "packaging/build.py", "builder_sha256": sha256(script),
            "go": subprocess.check_output([go, "version"], cwd=snapshot, env=env, text=True).strip(),
            "python": platform.python_version(),
            "targets": ["windows/amd64", "darwin/amd64", "darwin/arm64"],
            "mac_signing": "ad-hoc", "mac_signing_tool": Path(signer).stem,
        }
        provenance.write_bytes((json.dumps(metadata, indent=2) + "\n").encode("utf-8"))
        files = sorted(staged.iterdir())
        sums = "".join(f"{sha256(file)}  {file.name}\n" for file in files)
        (staged / "SHA256SUMS").write_bytes(sums.encode("utf-8"))
        staged.rename(target)
    print(f"Candidate {tag} from {commit}\n{target}", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag")
    parser.add_argument("--go", default="go")
    parser.add_argument("--rcodesign", default="rcodesign", help="ad-hoc macOS signer on a non-Mac host")
    parser.add_argument("--output", type=Path, help="new output directory (default: dist/candidates/TAG)")
    args = parser.parse_args()
    try:
        package(args)
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"Could not prepare release: {error}\n")


if __name__ == "__main__":
    main()
