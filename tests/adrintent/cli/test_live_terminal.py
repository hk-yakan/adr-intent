import json
from pathlib import Path
import shutil
import tempfile
import unittest

from live_terminal import examples, run_offline


class NonInteractiveTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.app = shutil.copy("dist/adr-intent-dual/native/bin/adr-intent", tmp.name)

    def test_raw_examples_without_terminal(self):
        requests = examples("skills/decisions-raw/SKILL.md")
        self.assertEqual(len(requests), 2)
        self.assertEqual(requests, examples("docs/ja/adr-intent/README.md"))
        self.check_raw_examples(requests)

    def test_english_raw_examples_without_terminal(self):
        requests = examples("docs/en/adr-intent/README.md")
        self.assertEqual(len(requests), 2)
        self.check_raw_examples(requests)

    def check_raw_examples(self, requests):
        for provider, example in zip(("gemini", "openai"), requests):
            path = self.root / "request.json"
            path.write_text(example, encoding="utf-8")
            args = ["--mode", "raw", "--provider", provider, "--input", str(path)]
            result = run_offline(self.app, self.root, args)
            self.assertEqual(result.returncode, 1, result.stderr)
            self.assertIn("SecretSpec", result.stderr.decode())
            self.assertFalse((self.root / ".config").exists())

    def test_live_history_pipe_without_terminal(self):
        history, = examples("skills/adr-agreement/SKILL.md")
        path = self.root / "docs/adr/example.md"
        path.parent.mkdir(parents=True)
        path.write_text("## 決定 (Decision)\n\n- Use the shared server.\n", encoding="utf-8")
        for provider in ("gemini", "openai"):
            result = run_offline(self.app, self.root, ["--provider", provider, "--adr",
                                 str(path.relative_to(self.root))], history.encode())
            self.assertEqual(result.returncode, 1, result.stderr)
            report = json.loads(result.stdout)
            self.assertIn("SecretSpec", report["reason"])
            self.assertEqual(report["requests_attempted"], 0)
            self.assertEqual(report["verdict"], "unresolved")
            self.assertEqual(report["items"][0]["text"], "Use the shared server.")
            self.assertFalse((self.root / ".config").exists())
