"""Combine platform artifacts with verified hashes into one draft release."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

DEFAULT_TARGETS = [
    "windows/amd64",
    "windows/arm64",
    "linux/amd64",
    "darwin/amd64",
    "darwin/arm64",
]

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("source", type=Path)
parser.add_argument("destination", type=Path)
parser.add_argument("--targets", default=",".join(DEFAULT_TARGETS),
                    help="comma-separated required OS/arch targets")
args = parser.parse_args()

root = Path(__file__).resolve().parents[1]
config = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
version = config["version"]
required_targets = [item.strip() for item in args.targets.split(",") if item.strip()]
if not required_targets:
    raise SystemExit("At least one release target is required.")

source, destination = args.source.resolve(), args.destination.resolve()
if not source.is_dir():
    raise SystemExit(f"Release artifact source directory does not exist: {source}")
if destination == source or destination in source.parents or source in destination.parents:
    raise SystemExit("Source and destination directories must not overlap.")

manifests = sorted(source.rglob("SHA256SUMS"))
if not manifests:
    raise SystemExit("No platform SHA256SUMS manifests found to assemble.")

staging = destination.parent / f".assemble-{destination.name}-{os.getpid()}"
if staging.exists():
    shutil.rmtree(staging)
staging.mkdir(parents=True)

try:
    seen = {}
    for manifest in manifests:
        platform = manifest.parent
        subprocess.run([sys.executable, "scripts/check_artifacts.py", "--directory", str(platform)], check=True)
        for line in (platform / "SHA256SUMS").read_text(encoding="utf-8").splitlines():
            expected, name = line.split("  ", 1)
            if name in seen:
                if seen[name] != expected:
                    raise SystemExit(f"conflicting release asset: {name}")
                # MyGo's Linux archive is both a portable package and a signed
                # update. Identical copies become one immutable release asset.
                continue
            seen[name] = expected
            shutil.copy2(platform / name, staging / name)

    if not seen:
        raise SystemExit("No release assets were assembled.")

    missing = []
    for target in required_targets:
        operating_system, architecture = target.split("/", 1)
        prefix = f"rclonego-{version}-{operating_system}-{architecture}"
        expected_files = [
            f"{prefix}.sbom.json",
            f"update-{operating_system}-{architecture}.json",
        ]
        if operating_system == "windows":
            expected_files += [f"{prefix}.exe", f"{prefix}.zip", f"rclonego-setup-{version}-{architecture}.exe"]
        elif operating_system == "darwin":
            expected_files += [f"{prefix}.zip", f"rclonego-{version}-{architecture}.dmg"]
        else:
            expected_files += [f"{prefix}.deb", f"{prefix}.rpm", f"rclonego-{version}-linux-{architecture}.tar.gz"]
        for name in expected_files:
            if name not in seen:
                missing.append(f"{target}:{name}")
    if missing:
        raise SystemExit("Missing required release assets: " + ", ".join(missing))

    checksums = []
    for name in sorted(seen):
        path = staging / name
        with path.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").hexdigest()
        checksums.append(f"{digest}  {name}\n")
    (staging / "SHA256SUMS").write_text("".join(checksums), encoding="utf-8")
    subprocess.run([sys.executable, "scripts/check_artifacts.py", "--directory", str(staging), "--require-signed-updates"], check=True)

    if destination.exists():
        shutil.rmtree(destination)
    staging.replace(destination)
    print(f"Assembled {len(checksums)} verified release assets.")
except BaseException:
    shutil.rmtree(staging, ignore_errors=True)
    raise
