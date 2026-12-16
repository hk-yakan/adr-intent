import hashlib
import os
import json
import shutil
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from live_terminal import CASES, PROMPT, answer, drive, main


class TerminalTest(unittest.TestCase):
    def test_raw_examples_cancel_before_access(self):
        docs = Path("docs/adr-intent/README.md").read_text(encoding="utf-8")
        examples = [s.split("\n```")[0] for s in docs.split("```json\n")[1:]]
        self.assertEqual(len(examples), 2)
        with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, {"HOME": tmp}):
            app = shutil.copy("dist/adr-intent-dual/native/bin/adr-intent", tmp)
            for provider, example in zip(("gemini", "openai"), examples):
                path = Path(tmp) / "request.json"
                path.write_text(example, encoding="utf-8")
                observed = []

                def cancel(display):
                    self.assertIn(f"送信先 {provider}", display)
                    self.assertIn("今回の予約は1件", display)
                    self.assertEqual(json.loads(display.splitlines()[3]), example)
                    observed.append(True)
                    return b"\n"

                self.assertEqual(drive([app, "evaluate", "--mode", "raw", "--provider",
                                        provider, "--input", str(path)], cancel), 1)
                self.assertEqual(observed, [True])

    def test_terminal_echo_and_exit(self):
        with tempfile.TemporaryDirectory() as tmp:
            app = Path(tmp) / "fixture"
            app.write_text(
                f"#!{sys.executable}\n"
                "import sys\n"
                f"print({PROMPT!r}, end='', file=sys.stderr, flush=True)\n"
                "sys.exit(0 if input() == '6 2' else 1)\n",
                encoding="utf-8",
            )
            app.chmod(0o700)
            with patch.object(sys, "argv", ["test", str(app), "gemini", "draft"]), \
                    patch("live_terminal.answer", return_value=b"6 2\n"):
                self.assertEqual(main(), 0)

    def test_limits(self):
        for provider, (cap, terms, _, _) in CASES.items():
            display = (
                f"送信先 {provider} ／ 保持条件 {terms}\n"
                "契約の保持条件と標準テキスト料金を確認してください。確認できない場合は中止してください。\n"
                '送信する2要求\n"first"\n"second"\n'
                f"同じ本文・履歴・提供者の累計 0/0 件、0/0 米セント（うち費用未確定 0）。今回の予約は2件、{cap} 米セントです。\n"
                + PROMPT
            )
            with self.assertRaises(ValueError):
                answer(provider, display)
            case = (cap, terms, hashlib.sha256(b"first").hexdigest(),
                    hashlib.sha256(b"second").hexdigest())
            with patch.dict(CASES, {provider: case}):
                self.assertEqual(answer(provider, display), f"{cap} 2\n".encode())
                for old, new in [(provider, "other"), (terms, "other"),
                                 ("0/0", "1/2"), ("2件", "3件"),
                                 ("first", "other"), ("second", "other"),
                                 (f"{cap} 米", "99 米"), (PROMPT, "other")]:
                    with self.assertRaises(ValueError):
                        answer(provider, display.replace(old, new))
