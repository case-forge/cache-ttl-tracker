---
name: prompt-cache
description: Explains prompt-cache state and cost in Claude Code and the Claude API. Use when the user asks whether their cache is warm or cold, when it expires, what the next message or a break will cost, why a turn was slow, expensive or a cache miss, whether to use the 5-minute or 1-hour lifetime, whether to compact or clear before stepping away, or what cache_read_input_tokens and cache_creation_input_tokens mean.
---

# Prompt-cache state and cost

Answer the user's question first, in a sentence or two, then show the figures
behind it. Do not recite this whole page.

## What you can and cannot know

You cannot see the cache from inside a conversation, and no API reports whether
an entry is still live. State is either reported by Claude Code or inferred from
time. Say which one your answer rests on.

- **Reported.** In Claude Code 2.1.251 or later, `/usage` has a
  `Prompt cache (main)` line: requests, share of input served from cache, misses,
  and warm or cold with the lifetime in effect. From 2.1.260 it can also name the
  likely cause of the last miss. Only the user can run `/usage`, so ask them to
  paste that line. It covers the main conversation, not subagents.
- **Inferred.** Otherwise ask how long ago the last response was, and which
  lifetime applies. Less time than the lifetime: probably warm. More: treat it as
  cold.

Never invent a countdown, token count or hit rate. If a number is missing, ask
for it or label it as an assumption.

## Which lifetime applies

There are two: 5 minutes and 1 hour. Every request that hits the cache restarts
the timer at no extra charge. Claude Code's defaults are:

| Requests | Claude subscription, within plan usage | Usage credits, API key or cloud provider |
| - | - | - |
| Main conversation | 1 hour | 5 minutes |
| Subagents and most other background requests | 5 minutes | 5 minutes |

In Claude Code 2.1.242 or later the user can override these with the
`promptCacheTtl` setting (main conversation) and `subagentPromptCacheTtl`
(everything else). Each takes `5m` or `1h`. Direct API calls get 5 minutes unless
`cache_control` sets `"ttl": "1h"`.

## What it costs

Multiples of the model's base input price:

| Input tokens | Multiple |
| - | - |
| Cache read (warm) | 0.1x on most models, 0.05x or 0.025x on those listed below |
| Not cached | 1x |
| Cache write, 5-minute lifetime | 1.25x |
| Cache write, 1-hour lifetime | 2x |

A cold cache therefore costs more than the plain input price, because the context
is written again.

Anthropic list prices in USD per million tokens, checked 2026-12-28:

| Model | Input | Read | 5m write | 1h write |
| - | - | - | - | - |
| Fable 5.2 (read 0.025x) | 8.00 | 0.20 | 10.00 | 16.00 |
| Opus 5.6, Opus 5.5 (read 0.05x) | 4.00 | 0.20 | 5.00 | 8.00 |
| Sonnet 5.6, Sonnet 5.5 (read 0.05x) | 2.00 | 0.10 | 2.50 | 4.00 |
| Haiku 5.5, prompts up to 100K tokens | 0.10 | 0.01 | 0.125 | 0.20 |
| Haiku 5.5, prompts over 100K tokens | 0.50 | 0.05 | 0.625 | 1.00 |

For any other model, or if these may be out of date, use the
[pricing page](https://platform.claude.com/docs/en/about-claude/pricing). Bedrock
and Google Cloud set their own prices.

To estimate the next message's input cost for a context of N tokens:

- warm: N / 1,000,000 x read price
- cold: N / 1,000,000 x write price for the lifetime in effect

Example, 200,000 tokens on Opus 5.6 with the 1-hour lifetime: $0.04 warm, $1.60
cold. New input and output are extra in both cases, and one turn can send several
requests, each reading the context again.

On a subscription within plan usage these dollars are not a bill. Give them as
relative weight: a cold turn uses far more than a warm one.

## Reading usage numbers

- `cache_read_input_tokens`: served from cache.
- `cache_creation_input_tokens`: written to cache. The `cache_creation` object
  splits it into `ephemeral_5m_input_tokens` and `ephemeral_1h_input_tokens`,
  which shows the lifetime actually used.
- `input_tokens`: only what was neither read nor written, not the whole prompt.
- Total input is the sum of the three.

High reads with small writes are healthy. One large write is a rebuild. Large
writes turn after turn mean something keeps changing early in the prompt. Both
cache fields at zero mean nothing was cached: caching is off, a gateway removed
the markers, or the prompt is under the model's minimum (512 to 4,096 tokens).

## Why a miss happened

The cache matches the prompt from the start, in the order tools, system prompt,
messages. A change at one point loses everything after it.

Check time first: was the gap longer than the lifetime? If not, look for:

- a model switch, including `opusplan` entering or leaving plan mode
- turning fast mode on or off
- an effort change, on models or setups that do not keep the cache
- tool definitions changing, such as an MCP server connecting when tool search is
  off
- compaction, which rebuilds the conversation part on purpose
- old images being dropped from a long conversation
- in API code: a timestamp or ID in the system prompt, unstable JSON key order, or
  a tool list that varies between requests

These do not cause a miss: editing files, editing the project's main CLAUDE.md
mid-session, changing permission mode (except with `opusplan`), invoking a skill
that sets no other model, and `/rewind`.

## Giving advice

- **Short break, within the lifetime:** do nothing.
- **Long break, context still needed:** `/compact` before leaving, while the cache
  is warm. Compacting after it goes cold reprocesses the full history first.
- **Moving to unrelated work:** `/clear`. It costs nothing, and the old context
  stops being re-read.
- **Switching model or effort:** do it at the start of a session or just after
  `/clear`.
- **5 minutes or 1 hour:** 1 hour suits pauses of 5 to 60 minutes. It adds 0.75x to
  every token written; avoiding one full rebuild saves at least 1.15x of the
  context. Steady work with no pause over 5 minutes is cheaper on 5 minutes, and
  pauses over an hour gain nothing from either.
- **Keep-alive messages:** do not recommend them by default. Each one re-reads the
  whole context and generates output.

Claude Code can compact a long idle conversation by itself on the 1-hour lifetime;
the `idleCompaction` setting controls that.

Do not change settings unless the user asks.

## Sources

- [How Claude Code uses prompt caching](https://code.claude.com/docs/en/prompt-caching)
- [Prompt caching in the Claude API](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)
