# Conversation history for ADR agreement checks

[日本語](../../ja/adr-intent/history.md) | English

For [manual checks](README.md), the agent first searches for the relevant conversation with `ctx`. If `ctx` is unavailable, it uses the host harness's history retrieval features. The evaluation CLI does not search local conversation records directly.

The agent follows the [history format and synthetic example](../../../skills/adr-agreement/SKILL.md#判定用-cli-への受け渡し), keeping messages in their original order. It links questions and answers to their original messages and includes later conditions and withdrawals without omission. The request authorizing transmission is recorded in `authorization_reference`.

The agent writes exactly one UTF-8 history JSON object to the evaluation CLI's standard input, then closes standard input. History is limited to 256 KiB.

A matching filename does not establish that a conversation concerns the target ADR or contains every required message. If the relevant conversation cannot be identified, no new agreement check is performed.

Sending data externally requires the user's permission. The agent checks the content before execution and cancels sending if, for example, another file with the same name has been included, question choices are missing, or a withdrawal has been overlooked. Conversation text and evaluation results are not saved in the project.

`--input` is available only in raw mode, which sends custom questions.
