"""公開ソースをビルドする前に、ファイルの種類と範囲を確認する。"""
from pathlib import Path
import os
import shutil
import sys
import subprocess
import tempfile


REQUIRED = set("""
.antigravity-plugin/plugin.json .claude-plugin/marketplace.json .claude-plugin/plugin.json .envrc .gitattributes
.gitignore LICENSE Makefile README.md README.en.md THIRD_PARTY.md
adr-intent.config.toml devenv.lock devenv.nix devenv.yaml go.mod go.sum
docs/ja/adr-intent/README.md docs/ja/adr-intent/history.md docs/ja/development.md
docs/en/adr-intent/README.md docs/en/adr-intent/history.md
make/adr-intent.mk make/quality.mk scripts/adr-intent-prebuilt.toml
scripts/adr-intent.sh scripts/adr-secretspec.sh scripts/install.sh scripts/installer.pyz secretspec.toml
skills/adr-agreement/SKILL.md skills/decisions-raw/SKILL.md tests/adrintent/check_source.py
tests/adrintent/cli/live_terminal.py tests/adrintent/cli/test_live_terminal.py
tests/adrintent/dual/e2e tests/adrintent/dual/installer.sha256
tests/adrintent/dual/isolated tests/adrintent/dual/keyring-mac
tests/adrintent/dual/keyring-probe tests/adrintent/dual/keyring.Dockerfile
tests/adrintent/dual/secretspec.sha256 tests/adrintent/dual/startup
tests/adrintent/dual/terminal.sh tests/adrintent/dual/test_download.py
tests/adrintent/fixtures/agreement.json
""".split())
GO_DIRS = {"cmd/adr-intent", "internal/adrintent", "tests/adrintent",
           "tests/adrintent/cli", "tests/adrintent/probe"}


def check(root):
    missing = REQUIRED.copy()
    for path in root.rglob("*"):
        rel = path.relative_to(root)
        if path.is_symlink():
            raise ValueError(f"シンボリックリンクを検出 {rel}")
        if path.is_dir():
            continue
        if rel.as_posix() in REQUIRED:
            missing.remove(rel.as_posix())
        elif rel.parent.as_posix() not in GO_DIRS or rel.suffix != ".go":
            raise ValueError(f"公開対象外のファイル {rel}")
    if missing:
        raise ValueError(f"必要なファイルがありません {sorted(missing)}")
    print("公開対象の照合に合格", flush=True)


if __name__ == "__main__":
    # 内部資料は対象外。評価コードが追跡に戻った場合は属性にかかわらず失敗させる。
    tree = subprocess.check_output(["git", "rev-parse", "HEAD"]).strip().decode()
    entries = subprocess.check_output(["git", "ls-tree", "-rzt", tree]).split(b"\0")[:-1]
    paths = [entry.split(b"\t", 1)[1] for entry in entries]
    blocked = (b"evaluation/", b"cmd/openjev-router/", b"tools/litellm-decision/",
               b"deps/openjev/", b"internal/router/", b"make/litellm.mk", b"make/openjev.mk")
    if any(name.startswith(blocked) or name.endswith(b"/uv.lock") for name in paths):
        raise ValueError("評価コードまたは uv.lock が Git の追跡対象です")
    attrs = subprocess.check_output(
        ["git", "check-attr", "--source=" + tree, "-z", "--stdin", "export-ignore"],
        input=b"\0".join(paths) + b"\0",
    ).split(b"\0")
    excluded = {Path(p.decode()) for p, flag in zip(attrs[::3], attrs[2::3]) if flag == b"set"}
    with tempfile.TemporaryDirectory(prefix="adr-source-") as tmp:
        root = Path(tmp)
        for entry, name in zip(entries, paths):
            mode, kind, oid = entry.split(b"\t", 1)[0].split()
            rel = Path(name.decode())
            if kind == b"tree" or rel in excluded or excluded.intersection(rel.parents):
                continue
            if mode not in (b"100644", b"100755"):
                raise ValueError(f"通常ファイルではありません {rel}")
            dest = root / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(subprocess.check_output(["git", "cat-file", "blob", oid]))
            dest.chmod(int(mode, 8) & 0o777)
        check(root)
        # 共通インストーラが uv なしでシステムの Python を使えることを確認する。
        with tempfile.TemporaryDirectory(prefix="adr-path-") as tools:
            for name in ("devenv", "make", "python3"):
                Path(tools, name).symlink_to(shutil.which(name))
            dirs = [d for d in os.get_exec_path() if d and not (Path(d) / "uv").exists()]
            path = os.pathsep.join([tools, *dirs])
            if shutil.which("uv", path=path):
                raise ValueError("試験環境の PATH に uv があります")
            subprocess.run([sys.argv[1], "--no-print-directory", "verify-source"],
                           cwd=root, env=dict(os.environ, PATH=path), check=True)
            print("uv なしのソース導入に合格")
