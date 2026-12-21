"""Verify the official Go download of an already published GitHub module."""

import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
import zipfile

from refresh_release_catalog import VERSION, git, verify_transaction

MODULE = "github.com/marcuoli/go-oracle-info"
PROXY = "https://proxy.golang.org"
SUMDB = "sum.golang.org"


def verify_zip(archive, version, commit):
    tree = subprocess.check_output(["git", "--no-replace-objects", "ls-tree", "-r", "-z", commit])
    expected = {}
    for entry in tree.split(b"\0"):
        if not entry:
            continue
        header, path = entry.split(b"\t", 1)
        mode, kind, digest = header.split()
        if kind != b"blob" or mode not in (b"100644", b"100755"):
            raise ValueError("unexpected Git entry in public tree")
        expected[f"{MODULE}@{version}/{path.decode()}"] = digest.decode()
    with zipfile.ZipFile(archive) as z:
        if len(z.namelist()) != len(expected) or set(z.namelist()) != set(expected):
            raise ValueError("module ZIP file inventory differs from Git")
        for name, digest in expected.items():
            data = z.read(name)
            # Compare Git object IDs in addition to Go's signed module checksum.
            if hashlib.sha1(b"blob %d\0" % len(data) + data).hexdigest() != digest:
                raise ValueError(f"module ZIP differs from Git at {name}")
    return len(expected)


def download(saved, root):
    version, commit = saved["version"], saved["commit"]
    cache = root / "pkg" / "mod"
    env = dict(os.environ, GOENV="off", GOWORK="off", GOFLAGS="", GOTOOLCHAIN="local",
               GOPATH=str(root), GOMODCACHE=str(cache), GOCACHE=str(root / "build"),
               GOPROXY=PROXY, GOSUMDB=SUMDB, GOVCS="*:off", GOPRIVATE="", GONOPROXY="",
               GONOSUMDB="", GOINSECURE="", GOTMPDIR=str(root), TEMP=str(root),
               TMP=str(root), TMPDIR=str(root))
    raw = subprocess.check_output(["go", "mod", "download", "-json", f"{MODULE}@{version}"],
                                  cwd=root, env=env)
    module = json.loads(raw)
    origin = module.get("Origin") or json.loads(Path(module["Info"]).read_bytes())["Origin"]
    if (module.get("Error") or module["Path"] != MODULE or module["Version"] != version
            or origin["VCS"] != "git" or origin["URL"] != f"https://{MODULE}"
            or origin["Hash"] != commit or origin["Ref"] != f"refs/tags/{version}"):
        raise ValueError("official proxy origin differs from the tagged commit")

    # The Go command authenticates the log. Check that its fresh lookup
    # contains both hashes rather than trusting a pre-existing go.sum.
    lookup = cache / "cache/download/sumdb" / SUMDB / "lookup" / f"{MODULE}@{version}"
    record = lookup.read_text(encoding="utf-8")
    for suffix, key in (("", "Sum"), ("/go.mod", "GoModSum")):
        if f"{MODULE} {version}{suffix} {module[key]}" not in record.splitlines():
            raise ValueError(f"missing signed checksum for {key}")
    archive = Path(module["Zip"])
    count = verify_zip(archive, version, commit)
    if Path(module["GoMod"]).read_bytes() != subprocess.check_output(["git", "--no-replace-objects", "show", f"{commit}:go.mod"]):
        raise ValueError("proxy go.mod differs from Git")
    return dict(version=version, origin=commit, tag=saved["tag_object"],
                tree=git("rev-parse", f"{commit}^{{tree}}"), module=module["Sum"],
                goMod=module["GoModSum"], zip=hashlib.sha256(archive.read_bytes()).hexdigest(),
                blobs=count, proxy=PROXY, sumdb=SUMDB, vcs=env["GOVCS"],
                utc=datetime.now(timezone.utc).isoformat()), record


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--transaction", required=True, type=Path)
    path = parser.parse_args().transaction.resolve(strict=True)
    saved = json.loads(path.read_bytes())
    if not VERSION.fullmatch(saved["version"]) or saved["public_repository"] != MODULE.split("/", 1)[1]:
        raise ValueError("wrong public module transaction")
    verify_transaction(saved, saved["version"])
    with TemporaryDirectory(dir=path.parent, prefix="official-") as scratch:
        proof, record = download(saved, Path(scratch))
    path.with_name("official-sumdb-record.txt").write_text(record, encoding="utf-8")
    path.with_name("official-proxy.json").write_text(json.dumps(proof, indent=2) + "\n", encoding="utf-8")
    print(f"Verified {MODULE}@{proof['version']} at {proof['origin']} ({proof['blobs']} blobs)")


if __name__ == "__main__":
    main()
