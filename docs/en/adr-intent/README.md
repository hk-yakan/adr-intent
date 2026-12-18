# Checking ADR agreement

[日本語](../../ja/adr-intent/README.md) | English

The `adr-intent:adr-agreement` skill for Claude Code, Codex CLI, and Antigravity CLI (agy) checks decisions in a Draft ADR against conversations the user has authorized it to use. It retrieves text messages from the relevant sessions, asks about all decision items together, and checks scope and later changes or withdrawals in a separate request.

## Installing and switching providers

From the repository root, run the command for your host.

```sh
./scripts/install.sh --claude
./scripts/install.sh --codex
./scripts/install.sh --agy
```

Running the installer requires Bash and either uv or Python 3.11 or later. Source installation also requires Make and devenv. The first run downloads build dependencies. At the repository root, `make adr-dual-source` runs automatically. Use `make adr-source-stage` to check builds for all three hosts and evaluate synthetic examples without host registration.

Installation builds the Go CLI, downloads the SecretSpec CLI and shared library, and verifies their SHA-256 hashes. After registration succeeds, Trinity's `[commands]` creates or replaces `~/.local/bin/adr-intent`, which launches `bin/adr-intent` from the most recently registered distribution. Add `~/.local/bin` to PATH before running `adr-intent setup`. Each host's plugin also contains `bin/adr-intent`.

The shared installer follows the layout instructions in Trinity Agent Plugin Kit 0.0.1's `scripts/README.md` and is verified against `tests/adrintent/dual/installer.sha256`.

## Managing keys with SecretSpec

The plugin uses the [SecretSpec Go SDK](https://secretspec.dev/sdk/go/) and [official 0.20.0 distribution](https://github.com/cachix/secretspec/releases/tag/v0.20.0), licensed under Apache-2.0. It loads the shared library using [purego 0.8.2](https://github.com/ebitengine/purego/tree/v0.8.2) (Apache-2.0). Licenses are in the distribution's bin directory. SecretSpec declarations use the distribution's `secretspec.toml`, regardless of the caller's working directory.

Within the OS user's keyring, project `adr-intent` uses `GEMINI_API_KEY` in profile `gemini` and `OPENAI_API_KEY` in profile `openai`. Keys already registered for this project need not be entered again. Updates and removals affect other environments using the same project and profile. Keys in the old version's custom storage are not migrated automatically.

macOS requires Keychain. Linux requires the user's D-Bus session and an unlocked Secret Service. Keys are not transferred between operating systems. On Linux, registration status and lookup use the Go SDK, while registration, updates, and removal use the bundled CLI. On macOS, all operations use the same SecretSpec CLI. A Nix executable found on PATH is used only if its SHA-256 matches the verified 0.20.0 executable. Otherwise, the bundled executable is used. Denials and timeouts do not trigger a switch to another executable. Status checks do not display values. During transmission, key values pass through a private pipe into product memory only.

Use `adr-intent auth set gemini` to register or update a key, `adr-intent auth status` to check registration, and `adr-intent auth remove gemini` to remove it. For OpenAI, specify `openai`. The `doctor` command checks configuration and registration for the selected provider. The `version` command displays the version.

Use `adr-intent config show` to inspect configuration alone. Because `doctor` accesses the selected provider's key and `auth status` accesses both providers' keys, the OS may request permission. Checks stop if key storage returns an error or times out.

`adr-intent config set provider openai` saves only the provider name in `~/.config/adr-intent/config.toml`, shared by all three hosts. Selection precedence is `--provider`, then `ADR_INTENT_PROVIDER`, the saved value, and finally Gemini. The `adr-intent config show` command displays the value after applying the environment variable.

- [Gemini Decisions](https://ai.google.dev/gemini-api/docs/decisions) uses noul with `gemini-decision-2`.
- [OpenAI Decisions](https://developers.openai.com/api/reference/resources/decisions/methods/create) uses predicate with `gpt-6-luna`.

## Trying the Decisions API directly

`evaluate --mode raw` sends input JSON to the specified provider without generating questions from an ADR. It does not check agreement or issue verification records. Do not include keys or authorization headers in the input. A registered key is required, and requests incur charges.

```sh
adr-intent evaluate --mode raw --provider gemini --input gemini.json
adr-intent evaluate --mode raw --provider openai --input openai.json
```

These examples independently check the delivery date, classify the topic, and score urgency for the same text. Keep only the questions you need.

### Gemini example (gemini.json)

```json
{
  "model": "gemini-decision-2",
  "input": "Delivery is tomorrow. Please change the delivery address urgently.",
  "questions": {
    "tomorrow": {"type": "noul", "instructions": "Is delivery scheduled for tomorrow?"},
    "topic": {"type": "choice", "instructions": "Classify the topic.", "criteria": {"shipping": "Shipping", "billing": "Billing"}},
    "urgency": {"type": "score", "instructions": "Score the urgency of the request.", "criteria": ["Normal", "High", "Urgent"]}
  }
}
```

Even in `raw` mode, Gemini's `model` must be `gemini-decision-2`. Specifying an older model stops execution before sending.

### OpenAI example (openai.json)

```json
{
  "model": "gpt-6-luna",
  "input": "Delivery is tomorrow. Please change the delivery address urgently.",
  "questions": [
    {"name": "tomorrow", "type": "predicate", "instructions": "Is delivery scheduled for tomorrow?"},
    {"name": "topic", "type": "choice", "instructions": "Classify the topic.", "choices": [{"value": "shipping", "description": "Shipping"}, {"value": "billing", "description": "Billing"}]},
    {"name": "urgency", "type": "score", "instructions": "Score the urgency of the request.", "levels": [{"label": "normal", "description": "Normal"}, {"label": "high", "description": "High"}, {"label": "urgent", "description": "Urgent"}]}
  ]
}
```

See [Gemini Decisions API](https://ai.google.dev/gemini-api/docs/decisions) and [OpenAI Decisions API](https://developers.openai.com/api/docs/guides/decisions) for format details.

Provide one request containing text `input`, `model`, and `questions`, or an array of requests for the same provider. Each request is limited to 32 KiB, the entire input to 256 KiB, and an array to 256 requests. For an array, the CLI validates the entire input and request count, looks up the key once, and sends requests in order. Standard output contains one response JSON line per successful request. Numeric answers are returned unchanged. Communication failures or missing usage data stop execution without automatic retries. Lines already printed correspond to requests already sent.

## Checking agreement for an ADR

The agent passes retrieved history JSON to the following command through standard input. From the working root, specify one user-selected Markdown file directly under `docs/adr/`, excluding index.md. For a symbolic link to a regular file, the CLI reads the target file's content.

```sh
adr-intent evaluate --adr docs/adr/0001-example.md
```

Every run uses [conversation history retrieved by the agent](history.md). The same ADR content is evaluated again on each run, so rerunning incurs another charge. Before sending, check conversation scope, message order, changed conditions or withdrawals, questions and answers, destination, and limits. Cancel sending if anything is missing or extraneous.

Empty, malformed, or oversized history is not sent and produces an unevaluated result. Agreement checks can run using standard input alone.

Results are returned as JSON containing the target ADR and evaluation. An overall YES exits with code 0, NO or unevaluated with code 1, and a missing target with code 2. The finalized ADR is the official decision record. The user approves its content separately.

## Diagnosing and resolving NO results

Only after decision and scope evaluation completes with an overall NO does `evaluate` send one more request to the same provider's Decisions API. It uses the same input as the scope check and asks about causes and relevant messages for NO targets only. It does not use an external text-generation API.

NO results in `items[]` or `scope` receive a `diagnosis`. Candidates scoring at least 0.5 are listed. These additional answers do not guarantee that they explain the original NO.

| Field | Contents |
|---|---|
| `causes` | Candidate causes are undecided, explicit rejection (conflict), withdrawal or change (withdrawn), missing conditions (omission), and additions without agreement (addition). Each includes a score and suggested action. |
| `evidence` | Candidates selected from user messages or tool records corresponding to answers. Includes numbers, IDs, original text, and scores. |
| `action` | What to check next, taking overlapping candidates and insufficient evidence into account. |
| `error` | Why diagnosis failed. The original NO remains unchanged. |

In the [skill's correction procedure](../../../skills/adr-agreement/SKILL.md#no-から是正まで), the harness checks original messages and retrieves missing history as needed. Proposed corrections are independently reevaluated using the same history. The CLI alone does not rewrite the original ADR or generate text.

## Limits, failures, and usage

Agreement checks and raw mode automatically calculate a reserved amount for the current run from the request count and provider-specific unit prices. No amount or count needs to be entered. Sending begins after validation passes. Calculations exist only during execution. Evaluation creates no billing records or lock files.

Conservative estimates for two requests, based on [Gemini standard pricing](https://ai.google.dev/gemini-api/docs/pricing) and [OpenAI model pricing](https://developers.openai.com/api/docs/models/gpt-6-luna), are 6 US cents for Gemini and 54 US cents for OpenAI. For three requests including diagnosis, estimates are 8 US cents for Gemini and 81 US cents for OpenAI. Reevaluation after adding history and evaluation of corrections are charged as separate runs. Check your pricing agreement and retention terms before execution. After interrupted communication, do not rerun until actual charges have been confirmed.

- The ADR and history are each limited to 256 KiB. Each JSON request, including questions, is limited to 32 KiB. If a limit is exceeded, the CLI preserves the full text, returns unevaluated, and sends nothing.
- Each agreement check makes at most 3 POST requests. The normal question count is the number of decision items plus one scope question. Additional diagnosis groups five cause questions per NO target with questions for each candidate evidence message. It is not sent if it exceeds 1,000 questions or 32 KiB. Communication failures and rate limits stop execution without automatic retries.
- `usage` aggregates requests for which the provider returns both input and output usage. Results where `requests_measured` is less than `requests_attempted` are partially measured. Estimated input charges use the comparison reference price of USD 0.10 per million input tokens.

## Live API acceptance tests

Run `make adr-product-preflight` from the repository root to create a synthetic ADR about storing the authoritative document on a shared server in isolated Claude Code and Codex sessions. ADR creation uses mock responses, and two requests each for Gemini and OpenAI are checked before sending. No API key is required.

After approval to send the synthetic example and incur the cost, run `make adr-product-live`. The test driver first checks the provider and request body's SHA-256, then passes synthetic history through standard input. No manual input is required. The test driver is not included in the product. Live requests incur charges. A positive example returning YES sends two requests per provider. An unexpected NO that triggers diagnosis increases this to at most three requests per provider. Each run generates new synthetic history, so reruns may incur new charges. Failures are not retried automatically. Check sending records and unconfirmed charges. To run only a provider that has not yet been tested, use `make adr-product-live-openai` or `make adr-product-live-gemini`.
