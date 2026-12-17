"""SecretSpec の取得失敗時のキャッシュと、空のキャッシュからの導入を検証する。"""
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest


SCRIPT = Path("scripts/adr-secretspec.sh").resolve()


def cold_stage(make):
    with tempfile.TemporaryDirectory(prefix="adr-download-") as cache:
        subprocess.run([make, "--no-print-directory", "adr-dual-source-stage"],
                       env=dict(os.environ, ADR_DOWNLOAD_CACHE=cache), check=True)
        files = [p.name for p in Path(cache).iterdir() if p.is_file()]
        if not (any(f.startswith("libsecretspec-") for f in files)
                and any(f.endswith(".tar.xz") for f in files)):
            raise RuntimeError("一時キャッシュにライブラリと CLI が揃っていません")


class DownloadTest(unittest.TestCase):
    def test_interrupted_cli(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            cache = root / "cache"
            target = "secretspec-" + os.uname().machine.replace("arm64", "aarch64") + "-unknown-linux-gnu"
            lib = "lib" + target + ".so"
            cli = target + ".tar.xz"
            (root / lib).write_bytes(b"library")
            (root / "secretspec.toml").touch()
            with tarfile.open(root / cli, "w:xz") as archive:
                for name in ("secretspec", "LICENSE"):
                    archive.add(root / lib, arcname=target + "/" + name)
            checks = root / "tests/adrintent/dual/secretspec.sha256"
            checks.parent.mkdir(parents=True)
            checks.write_text("".join(
                hashlib.sha256((root / f).read_bytes()).hexdigest() + "  " + f + "\n"
                for f in (lib, cli)))
            curl = root / "curl"
            curl.write_text("""#!/bin/bash
set -eu
while [[ $1 != -o ]]; do url=$1; shift; done
file=${url##*/}
echo "$file" >> requests
if [[ $file == *.tar.xz && $mode != ok ]]; then
    echo partial > "$2"
    if [[ $mode == reset ]]; then exit 56; fi
else
    cp "$file" "$2"
fi
""")
            curl.chmod(0o755)

            def run(mode):
                env = dict(os.environ, PATH=tmp + os.pathsep + os.environ["PATH"],
                           ADR_DOWNLOAD_CACHE=str(cache), mode=mode)
                return subprocess.run(["bash", SCRIPT, "out", "linux"], cwd=root,
                                      env=env, capture_output=True, text=True)

            failed = run("reset")
            self.assertEqual(failed.returncode, 56, failed.stderr)
            self.assertIn(cli, failed.stderr)
            self.assertFalse((cache / cli).exists())
            self.assertNotEqual(run("corrupt").returncode, 0)
            self.assertFalse((cache / cli).exists())
            for _ in range(2):
                result = run("ok")
                self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual((root / "requests").read_text().splitlines(), [lib, cli, cli, cli])
            self.assertEqual((root / "out/bin/secretspec").read_bytes(), b"library")


if __name__ == "__main__":
    if sys.argv[1:2] == ["--cold"]:
        cold_stage(sys.argv[2])
    else:
        unittest.main()
