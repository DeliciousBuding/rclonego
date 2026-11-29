"""Prepare public no-install artifacts, checksums and dependency inventory."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import uuid
import zipfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--platform", required=True)
args = parser.parse_args()
root = Path(__file__).resolve().parents[1]
config = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
version, slug = config["version"], config["slug"]
operating_system, architecture = args.platform.split("/")
build = root / "build" / f"{operating_system}-{architecture}"
prefix = f"rclonego-{version}-{operating_system}-{architecture}"
dist = root / "dist" / prefix
if dist.exists():
    shutil.rmtree(dist)
dist.mkdir(parents=True)
if operating_system == "windows":
    executable = dist / f"{prefix}.exe"
    shutil.copy2(build / "RcloneGo.exe", executable)
    with zipfile.ZipFile(dist / f"{prefix}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
        archive.write(executable, "RcloneGo.exe")
        for name in ["LICENSE", "NOTICE", "docs/third-party.md"]:
            archive.write(root / name, name)
    for installer in build.glob(f"{slug}-setup-{version}-{architecture}.exe"):
        shutil.copy2(installer, dist / installer.name)
elif operating_system == "darwin":
    # Preserve native bundle symlinks and code-signature metadata on macOS.
    if shutil.which("ditto"):
        staging = dist / ".bundle-stage"
        staging.mkdir()
        try:
            subprocess.run(["ditto", str(build / "RcloneGo.app"), str(staging / "RcloneGo.app")], check=True)
            for name in ["LICENSE", "NOTICE"]:
                shutil.copy2(root / name, staging / name)
            (staging / "docs").mkdir(exist_ok=True)
            shutil.copy2(root / "docs/third-party.md", staging / "docs/third-party.md")
            subprocess.run(["ditto", "-c", "-k", "--sequesterRsrc", str(staging), str(dist / f"{prefix}.zip")], check=True)
        finally:
            shutil.rmtree(staging, ignore_errors=True)
    else:
        with zipfile.ZipFile(dist / f"{prefix}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
            for path in (build / "RcloneGo.app").rglob("*"):
                if path.is_file():
                    member = zipfile.ZipInfo(path.relative_to(build).as_posix())
                    member.create_system = 3
                    member.external_attr = (0o100755 if "MacOS" in path.parts else 0o100644) << 16
                    member.compress_type = zipfile.ZIP_DEFLATED
                    archive.writestr(member, path.read_bytes())
            archive.write(root / "LICENSE", "LICENSE")
            archive.write(root / "NOTICE", "NOTICE")
            archive.write(root / "docs/third-party.md", "docs/third-party.md")
    for image in build.glob(f"{slug}-{version}-{architecture}.dmg"):
        shutil.copy2(image, dist / image.name)
else:
    debian_version = version.replace("-", "~", 1)
    rpm_base, rpm_build = (version.split("+", 1) + [""])[:2]
    rpm_ver, rpm_pre = (rpm_base.split("-", 1) + [""])[:2]
    if rpm_pre:
        rpm_ver += "~" + rpm_pre
    if rpm_build:
        rpm_ver += "+" + rpm_build
    rpm_ver = re.sub(r"[^A-Za-z0-9._+~^]+", "_", rpm_ver)
    for pattern in [f"{slug}_{debian_version}_{architecture}.deb",
                    f"{slug}-{rpm_ver}-*.rpm",
                    f"{slug}-{version}-linux-{architecture}.tar.gz"]:
        for path in build.glob(pattern):
            if path.suffix == ".deb":
                name = f"{prefix}.deb"
            elif path.suffix == ".rpm":
                name = f"{prefix}.rpm"
            else:
                name = path.name
            shutil.copy2(path, dist / name)

modules = []
raw = subprocess.check_output(["go", "list", "-m", "-json", "all"], cwd=root, text=True)
decoder = json.JSONDecoder()
while raw.strip():
    raw = raw.lstrip()
    module, index = decoder.raw_decode(raw)
    raw = raw[index:]
    modules.append({"type": "library", "name": module["Path"],
                    **({"version": module["Version"]} if "Version" in module else {})})
bom_uuid = uuid.uuid5(uuid.NAMESPACE_URL, f"https://github.com/DeliciousBuding/rclonego/releases/tag/v{version}#{prefix}")
inventory = {"bomFormat": "CycloneDX", "specVersion": "1.5", "serialNumber": f"urn:uuid:{bom_uuid}", "version": 1,
             "metadata": {"component": {"type": "application", "name": "RcloneGo", "version": version}},
             "components": modules}
module_dir = json.loads(subprocess.check_output(["go", "mod", "download", "-json", "github.com/egoist/mygo"], cwd=root))["Dir"]
native = json.loads((Path(module_dir) / "plugins/sqlite/internal/sqlitecore/mygo-plugin.json").read_text(encoding="utf-8"))["libraries"][0]
library = native["files"][f"{operating_system}-{architecture}"]
sqlite_version = native.get("version") or library.get("version")
sqlite_component = {
    "type": "library",
    "name": "MyGo SQLite runtime",
    "hashes": [{"alg": "SHA-256", "content": library["sha256"]}],
    "externalReferences": [{"type": "distribution", "url": library["url"]}],
}
if sqlite_version:
    sqlite_component["version"] = sqlite_version
modules.append(sqlite_component)
(dist / f"{prefix}.sbom.json").write_text(json.dumps(inventory, indent=2) + "\n", encoding="utf-8")
files = sorted(path for path in dist.iterdir() if path.is_file() and path.name != "SHA256SUMS")
(dist / "SHA256SUMS").write_text("".join(
    f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n" for path in files), encoding="utf-8")
print(f"Prepared {prefix}")
