# adr-intent

[日本語](README.md) | English

adr-intent is a plugin that checks a draft Architecture Decision Record (ADR) against what you agreed with an AI agent. Before you approve the draft, you can trace each decision back to the conversation that led to it.

An ADR records a design decision and the reasons behind it. When the open-source [adr-tools](https://github.com/npryce/adr-tools) package is available, the [adr-agreement skill](skills/adr-agreement/SKILL.md#adr-の記載) uses its `adr` command to create numbered ADR files. You can check an existing ADR without installing `adr-tools`.

## When a draft leaves out a condition

Suppose you and your agent agree to cache search results.

> **Agent** Should we cache search results?
>
> **You** Yes, but only for searches of public articles.

If the draft says “Cache search results,” someone reading it could reasonably include searches of private articles. You only agreed to cache results for public articles.

adr-intent checks each decision against the conversation, including the scope of the agreement and any conditions added or decisions withdrawn later. In this example, a reviewer can go back to “only for searches of public articles” to verify the scope.

## Reading the results

If adr-intent cannot confirm agreement on a decision or its scope, it returns `NO` and shows [possible reasons and supporting messages](docs/en/adr-intent/README.md#diagnosing-and-resolving-no-results).

The agent reads the surrounding messages to see whether the draft is inaccurate, part of the conversation is missing, a question remains open, or the verdict itself may be wrong. It can check a proposed revision without editing the original ADR.

If there is too little history to reach a verdict, the decision remains unevaluated and the ADR stays in Draft. The check never changes the text or approval status automatically. The approved ADR remains the official record of the decision.

## Supported hosts and conversation data

The plugin works with Claude Code, Codex CLI, and Antigravity CLI (agy).

Live checks use a metered external API. Before running a check, the agent confirms the destination and which messages to include. The check sends those messages and the decisions in the specified ADR to your chosen provider. It requires no interactive input while it runs.

## Installation

Building from source requires Bash, Make, devenv, and either uv or Python 3.11 or later. On macOS or Linux, run the command for your host from the repository root.

```sh
./scripts/install.sh --claude
./scripts/install.sh --codex
./scripts/install.sh --agy
```

To try the build without registering the plugin, run `make adr-source-stage`. It checks the files packaged for all three hosts and evaluates synthetic examples. It uses no API keys or real conversations.

## Setup

After registration, the Trinity installer creates `~/.local/bin/adr-intent`, replacing any file with that name. If you register multiple hosts, the command uses the package from the most recently registered host.

If `~/.local/bin` is missing from your PATH, run `export PATH="$HOME/.local/bin:$PATH"` first.

```sh
adr-intent setup
```

Choose Gemini or OpenAI. SecretSpec manages API keys in your operating system’s keychain. You can reuse an existing key without entering it in a conversation or configuration file.

## Checking an ADR

In your host, ask the `adr-intent:adr-agreement` skill to “Check whether docs/adr/0001-example.md matches what we agreed.” The agent retrieves the conversation and passes the [history JSON](docs/en/adr-intent/history.md) to the following command on standard input. You do not need to prepare a history file.

```sh
adr-intent evaluate --adr docs/adr/0001-example.md
```

We recommend `ctx` for searching past conversations. With the [adr-agreement skill](skills/adr-agreement/SKILL.md#合意に関する会話の取得), you can limit searches to a project and review the messages around an agreement, including conditions added later.

Without `ctx`, each host retrieves conversations from its own history. The `adr-intent` CLI never reads host logs directly.

## Evaluating other text

The separate [`adr-intent:decisions-raw` skill](skills/decisions-raw/SKILL.md) supports binary decisions, classification, and scoring. For example, ask it to “Use Gemini to classify this request as shipping or billing.” You need neither an ADR nor a conversation history. For CLI usage, see the [input examples for `evaluate --mode raw`](docs/en/adr-intent/README.md#trying-the-decisions-api-directly).

## Further reading

[Installation, provider selection, and evaluation](docs/en/adr-intent/README.md)

## Acknowledgments

We record each design decision and its rationale in a short document, following the approach Michael Nygard described in [Documenting Architecture Decisions](https://www.cognitect.com/blog/2011/11/15/documenting-architecture-decisions).

We use Nat Pryce’s [adr-tools](https://github.com/npryce/adr-tools) to create ADRs and nanaism’s [yomiyasu](https://github.com/nanaism/yomiyasu) to edit the Japanese documentation.

Thank you to everyone who helped popularize ADRs and shared tools for writing and editing these documents.

## License

The original adr-intent code, accompanying documentation, and shared installer (`scripts/install.sh` and `scripts/installer.pyz`) are available under the [MIT License](LICENSE).

The [adr-tools license](https://github.com/npryce/adr-tools/blob/master/LICENSE.txt) covers the tool itself under GPL-3.0-or-later and the content it adds to a project under CC BY 4.0.

See also [Third-party software and licenses](THIRD_PARTY.md#third-party-software-and-licenses).
