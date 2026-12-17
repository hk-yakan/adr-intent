"""配布物から CLI だけを隔離し、認証情報の取得と実送信を防ぐ。"""
import os
from pathlib import Path
import subprocess


def run_offline(binary, root, args, data=b""):
    # No SecretSpec manifest or runtime is present in this isolated copy.
    return subprocess.run([binary, "evaluate", *args], cwd=root,
                          env=dict(os.environ, HOME=str(root)),
                          input=data, capture_output=True, timeout=10,
                          start_new_session=True)


def examples(path):
    text = Path(path).read_text(encoding="utf-8")
    return [s.split("\n```")[0] for s in text.split("```json\n")[1:]]
