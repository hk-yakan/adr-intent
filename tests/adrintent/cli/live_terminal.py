"""合成事例専用。製品の端末表示と事前検査済みの要求を照合する。"""
import errno
import hashlib
import json
import os
import pty
import select
import sys
import time

CASES = {
    "gemini": (6, "https://ai.google.dev/gemini-api/terms",
               "20b4dba8a7efb993e8f1c0707b87659aeed2327c9058c443090a76be09026f6f",
               "55aa66f045471dbe76ee7e85c69eaabbd41872c153b0d474973beabafb9cbdbf"),
    "openai": (54, "https://developers.openai.com/api/docs/guides/your-data",
               "179e804a890e62096e21b93a81ae8362ffbccad2873d9c1c26aa29bfd8d61094",
               "0fe5a52157b90bda5c92866399b2370707cbb7944e62eb4c429d0dd14b009a89"),
}
PROMPT = "送信を許可する場合は累計上限を「米セント 要求数」で入力（既存枠は use、空欄で中止）> "


def answer(provider, display):
    cents, terms, first, second = CASES[provider]
    lines = display.replace("\r\n", "\n").split("\n")
    if len(lines) != 7 or lines[:3] != [
        f"送信先 {provider} ／ 保持条件 {terms}",
        "契約の保持条件と標準テキスト料金を確認してください。確認できない場合は中止してください。",
        "送信する2要求",
    ] or lines[5:] != [
        f"同じ本文・履歴・提供者の累計 0/0 件、0/0 米セント（うち費用未確定 0）。今回の予約は2件、{cents} 米セントです。",
        PROMPT,
    ]:
        raise ValueError("送信先・条件・未使用枠の不一致")
    for line, digest in zip(lines[3:5], (first, second)):
        if hashlib.sha256(json.loads(line).encode()).hexdigest() != digest:
            raise ValueError("合成要求の不一致")
    return f"{cents} 2\n".encode()


def main():
    binary, provider, draft = sys.argv[1:]
    return drive([binary, "evaluate", "--mode", "live", "--provider", provider,
                  "--adr", draft],
                 lambda text: answer(provider, text), stdin_fd=sys.stdin.fileno())


def drive(argv, confirm, output_fd=1, max_display=32768, timeout=120, stdin_fd=None):
    output = os.dup(output_fd)
    # pty.fork replaces fd 0. Keep the history pipe separate from /dev/tty.
    source = os.dup(stdin_fd) if stdin_fd is not None else None
    pid, master = pty.fork()
    if pid == 0:
        if source is not None:
            os.dup2(source, 0)
        os.dup2(output, 1)
        os.execv(argv[0], argv)
    if source is not None:
        os.close(source)
    os.close(output)
    try:
        display = bytearray()
        deadline = time.monotonic() + 15
        while not display.endswith(PROMPT.encode()):
            remaining = deadline - time.monotonic()
            if remaining <= 0 or not select.select([master], [], [], remaining)[0]:
                raise TimeoutError
            part = os.read(master, 8192)
            if not part or len(display) + len(part) > max_display:
                raise ValueError
            display.extend(part)
        os.write(master, confirm(display.decode()))
        # macOS waits for the terminal echo to drain before the child exits.
        deadline = time.monotonic() + timeout
        while True:
            remaining = deadline - time.monotonic()
            finished, status = os.waitpid(pid, os.WNOHANG)
            if finished:
                return os.waitstatus_to_exitcode(status)
            if remaining <= 0:
                raise TimeoutError
            if not select.select([master], [], [], min(remaining, 0.1))[0]:
                continue
            try:
                if not os.read(master, 8192):
                    break
            except OSError as error:
                if error.errno != errno.EIO:
                    raise
                break
        return os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
    except (OSError, ValueError, AttributeError):
        print("送信前の端末照合に失敗。自動再試行しません", file=sys.stderr)
        return 1
    finally:
        os.close(master)


if __name__ == "__main__":
    sys.exit(main())
