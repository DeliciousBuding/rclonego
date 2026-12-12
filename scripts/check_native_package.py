"""Run the built application's CLI on its matching native release runner."""
import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import tempfile
import time
import urllib.request

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--platform", required=True)
parser.add_argument("--directory", default="build")
parser.add_argument("--binary", help="optional executable from an extracted native package")
args = parser.parse_args()
root = Path(__file__).resolve().parents[1]
config = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
operating_system = {"Windows": "windows", "Linux": "linux", "Darwin": "darwin"}[platform.system()]
architecture = {"amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine().lower()]
if args.platform != f"{operating_system}/{architecture}":
    raise SystemExit("native package verification must run on the target architecture")
stage = Path(args.directory).resolve() / f"{operating_system}-{architecture}"
name = config["name"]
if args.binary:
    executable = Path(args.binary).absolute()
elif operating_system == "darwin":
    executable = stage / f"{name}.app" / "Contents" / "MacOS" / name
else:
    executable = stage / (f"{name}.exe" if operating_system == "windows" else config["slug"])

with tempfile.TemporaryDirectory(prefix="rclonego-package-check-") as profile:
    env = os.environ.copy()
    env["RCLONEGO_DATA"] = profile
    options = {"creationflags": subprocess.CREATE_NO_WINDOW} if operating_system == "windows" else {}
    version = subprocess.check_output([str(executable), "--version"], env=env,
                                      text=True, encoding="utf-8", timeout=30, **options).strip()
    if version != config["version"]:
        raise SystemExit("packaged executable version differs from mygo.json")
    licenses = json.loads(subprocess.check_output([str(executable), "licenses", "--json"],
                                                  env=env, text=True, encoding="utf-8",
                                                  timeout=30, **options))
    if not licenses.get("LICENSE") or not licenses.get("NOTICE"):
        raise SystemExit("packaged executable is missing its embedded license notices")
    if not any(key.startswith("third_party/licenses/") and value for key, value in licenses.items()):
        raise SystemExit("packaged executable is missing third-party licenses")
    # Exercise SQLite initialization and local HTTP API startup via headless serve.
    def verify_serve(binary_path, profile_dir):
        serve_env = os.environ.copy()
        serve_env["RCLONEGO_DATA"] = str(profile_dir)
        process = subprocess.Popen(
            [str(binary_path), "serve", "-data", str(profile_dir), "-api-listen", "127.0.0.1:0"],
            env=serve_env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, encoding="utf-8", **options,
        )
        try:
            instance_file = Path(profile_dir) / "instance.json"
            deadline = time.monotonic() + 20.0
            while time.monotonic() < deadline:
                if process.poll() is not None:
                    err = process.stderr.read() if process.stderr else ""
                    raise SystemExit(f"packaged serve exited early ({process.returncode}): {err.strip()}")
                if instance_file.is_file():
                    info = json.loads(instance_file.read_text(encoding="utf-8"))
                    with urllib.request.urlopen(info["api"] + "/api/v1/health", timeout=5) as resp:
                        health = json.loads(resp.read().decode("utf-8"))
                    if not health.get("ok") or not health.get("service", {}).get("ready"):
                        raise SystemExit(f"packaged serve reported unhealthy state: {health}")
                    return
                time.sleep(0.1)
            raise SystemExit("packaged serve did not publish instance.json within 20s")
        finally:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)

    verify_serve(executable, Path(profile) / "staged-serve")
    if operating_system == "windows":
        # Verify the standalone executable extracts its embedded SQLite module
        # even with no adjacent DLL in the same folder.
        standalone_dir = Path(profile) / "standalone-bin"
        standalone_dir.mkdir()
        standalone_exe = standalone_dir / executable.name
        shutil.copy2(executable, standalone_exe)
        verify_serve(standalone_exe, Path(profile) / "standalone-serve")
print(f"Native packaged CLI and SQLite startup passed ({args.platform}, {version}).")
