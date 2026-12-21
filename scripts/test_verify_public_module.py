"""Offline failure controls for final module readback."""
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest import mock
import warnings
import zipfile

import verify_public_module as public


class PublicModuleTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.version = "v1.2.3"
        self.commit = "a" * 40
        self.saved = dict(version=self.version, commit=self.commit, tag_object="b" * 40)
        self.prefix = f"{public.MODULE}@{self.version}/"
        self.archive = self.root / "module.zip"
        self.content = b"module github.com/marcuoli/go-oracle-info\n"
        self.write_archive([("go.mod", self.content)])
        self.mod = self.root / "go.mod"
        self.mod.write_bytes(self.content)
        self.module = dict(Path=public.MODULE, Version=self.version, Sum="h1:module", GoModSum="h1:mod",
                           Zip=str(self.archive), GoMod=str(self.mod),
                           Origin=dict(Hash=self.commit, VCS="git", Ref="refs/tags/v1.2.3",
                                       URL="https://" + public.MODULE))
        self.record = (self.root / "pkg/mod/cache/download/sumdb/sum.golang.org/lookup" /
                       f"{public.MODULE}@{self.version}")
        self.record.parent.mkdir(parents=True)
        self.record.write_text(f"{public.MODULE} v1.2.3 h1:module\n{public.MODULE} v1.2.3/go.mod h1:mod\n")
        patch = mock.patch.object(public.subprocess, "check_output", side_effect=self.command)
        patch.start()
        self.addCleanup(patch.stop)

    def write_archive(self, files):
        with zipfile.ZipFile(self.archive, "w") as archive:
            for name, data in files:
                archive.writestr(self.prefix + name, data)

    def command(self, args, **kwargs):
        if args[0] == "go":
            self.assertEqual(args[1:], ["mod", "download", "-json", public.MODULE + "@v1.2.3"])
            env = kwargs["env"]
            self.assertEqual(kwargs["cwd"], self.root)
            self.assertEqual(env["GOPROXY"], "https://proxy.golang.org")
            self.assertEqual(env["GOSUMDB"], "sum.golang.org")
            self.assertEqual(env["GOVCS"], "*:off")
            self.assertEqual(env["GOWORK"], "off")
            self.assertEqual(env["GONOSUMDB"], "")
            return json.dumps(self.module).encode()
        self.assertEqual(args[:2], ["git", "--no-replace-objects"])
        if "ls-tree" in args:
            digest = hashlib.sha1(b"blob %d\0" % len(self.content) + self.content).hexdigest()
            return f"100644 blob {digest}\tgo.mod\0".encode()
        if "show" in args:
            return self.content
        if "rev-parse" in args:
            return b"c" * 40
        self.fail(f"unexpected command {args}")

    def test_official_receipt(self):
        proof, _ = public.download(self.saved, self.root)
        self.assertEqual(proof["blobs"], 1)
        self.assertEqual(proof["module"], "h1:module")
        self.assertEqual(proof["goMod"], "h1:mod")
        self.assertEqual(proof["origin"], self.commit)

    def test_wrong_origin(self):
        self.module["Origin"]["Hash"] = "d" * 40
        with self.assertRaisesRegex(ValueError, "origin"):
            public.download(self.saved, self.root)

    def test_missing_signed_go_mod(self):
        self.record.write_text(f"{public.MODULE} v1.2.3 h1:module\n")
        with self.assertRaisesRegex(ValueError, "GoModSum"):
            public.download(self.saved, self.root)

    def test_modified_go_mod(self):
        self.mod.write_bytes(b"wrong\n")
        with self.assertRaisesRegex(ValueError, "proxy go.mod"):
            public.download(self.saved, self.root)

    def test_malformed_zip_inventory_or_blob(self):
        entry = ("go.mod", self.content)
        for files in ([], [entry, entry], [entry, ("extra", b"")], [("go.mod", b"changed")]):
            with self.subTest(files=files), warnings.catch_warnings():
                warnings.filterwarnings("ignore", message="Duplicate name:")
                self.write_archive(files)
                with self.assertRaisesRegex(ValueError, "ZIP"):
                    public.download(self.saved, self.root)


if __name__ == "__main__":
    unittest.main()
