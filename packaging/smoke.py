"""Start a packaged Stabbur host on loopback, verify a synthetic file, then stop it."""

import argparse
import http.client
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time


def request(port, method, path, token=None):
    connection = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
    headers = {"Authorization": "Bearer " + token} if token else {}
    try:
        connection.request(method, path, headers=headers)
        response = connection.getresponse()
        if response.status != 200:
            raise RuntimeError(f"{method} {path} returned HTTP {response.status}.")
        return response.read()
    finally:
        connection.close()


def run(package):
    with tempfile.TemporaryDirectory(prefix="stabbur-smoke-") as temp:
        work = Path(temp).resolve()
        if sys.platform == "darwin" and package.suffix == ".zip":
            subprocess.run(["/usr/bin/ditto", "-x", "-k", package, work], check=True)
            app = work / "Stabbur.app"
            subprocess.run(["/usr/bin/codesign", "--verify", "--strict", "--all-architectures", app], check=True)
            binary = app / "Contents/MacOS/Stabbur"
        elif os.name == "nt" and package.suffix.lower() == ".exe":
            binary = package
        else:
            raise ValueError("Choose the Windows EXE on Windows or the universal Mac ZIP on macOS.")

        folder, config = work / "files", work / "config"
        folder.mkdir()
        name = "smoke-test.txt"
        data = b"Packaged Stabbur test\n"
        (folder / name).write_bytes(data)
        host = subprocess.Popen(
            [binary, "-no-browser", "-bind", "127.0.0.1", "-port", "0", "-folder", folder],
            cwd=work, env={**os.environ, "STABBUR_CONFIG_DIR": str(config)},
            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
        )
        try:
            deadline = time.monotonic() + 30
            while time.monotonic() < deadline:
                if host.poll() is not None:
                    raise RuntimeError(f"Host exited during startup with code {host.returncode}.")
                launch = next(config.glob(".host-[0-9]*"), None)
                if launch and launch.is_file():
                    break
                time.sleep(0.1)
            else:
                raise RuntimeError("Timed out waiting for the test host.")
            port = int(launch.name.removeprefix(".host-"))
            guest = json.loads(request(port, "GET", "/api/state"))
            if guest.get("role") != "guest" or guest.get("files"):
                raise RuntimeError("Unexpected unpaired-device state.")
            token = launch.read_text(encoding="ascii").strip()
            state = json.loads(request(port, "GET", "/api/state", token))
            if state.get("role") != "host" or [f["name"] for f in state["files"]] != [name]:
                raise RuntimeError("Host could not list its isolated storehouse.")
            if request(port, "GET", "/api/download?name=" + name, token) != data:
                raise RuntimeError("Downloaded bytes differ from the test file.")
            request(port, "POST", "/api/local/quit", token)
            if host.wait(timeout=10) != 0:
                raise RuntimeError(f"Host exited with code {host.returncode}.")
        finally:
            if host.poll() is None:
                host.kill()
                host.wait()
    print(f"PASS {package.name}: guest access, host access, file retrieval and shutdown.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path)
    args = parser.parse_args()
    try:
        run(args.package.resolve(strict=True))
    except (ValueError, OSError, RuntimeError, subprocess.SubprocessError) as error:
        parser.exit(1, f"Packaged host check failed: {error}\n")
