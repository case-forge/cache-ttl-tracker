# Cache TTL Tracker

A Claude plugin with one skill, `prompt-cache`. It explains the state and cost of
your prompt cache: whether your next message is likely to reuse cached context or
pay to rebuild it, and what to do about it.

## Why it matters

Claude re-reads the whole conversation on every request. While the cache is warm,
that costs a small fraction of the normal input price. After it expires (5 minutes
or 1 hour without use), the next message writes everything again at 1.25 or 2 times
the input price. For 200,000 tokens on Opus 5.6 with the 1-hour lifetime, that is
about $0.04 warm and $1.60 cold at list price.

## What to ask

Claude uses the skill when your question calls for it:

- "Is my cache still warm? I last sent a message 40 minutes ago."
- "What will it cost if I come back to this after lunch?"
- "Why was that last turn so expensive?"
- "Should I use the 5-minute or the 1-hour cache?"
- "Should I compact before I stop for the day?"

In Claude Code you can also run `/cache-ttl-tracker:prompt-cache`.

For the most reliable answer, run `/usage` and paste the `Prompt cache (main)` line
(Claude Code 2.1.251 or later).

## What it does not do

- It does not measure your cache. Claude cannot see the cache from inside a
  conversation, so without the `/usage` line the answer is an estimate from elapsed
  time, and the skill tells Claude to say so.
- It has no live display. The status line version is a separate build on the
  [main branch](https://github.com/case-forge/cache-ttl-tracker/tree/main).
- Its prices are Anthropic list prices checked on 2026-12-28. The
  [pricing page](https://platform.claude.com/docs/en/about-claude/pricing) is
  authoritative.

## What it runs, sends or fetches

Nothing. The plugin is text and an icon: no hooks, scripts, executables, MCP servers or
dependencies. See [PRIVACY.md](PRIVACY.md).

## Try it from a clone

```sh
git clone --branch directory https://github.com/case-forge/cache-ttl-tracker.git
claude --plugin-dir ./cache-ttl-tracker
```

## Licence

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE). CaseForge publishes this
plugin independently; it is not an Anthropic product.
