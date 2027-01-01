# How the status line works

## The clock

| Colour | 1-hour cache | 5-minute cache |
| --- | --- | --- |
| Green (`warm`) | 0 to 30 min | 0 to 2 min |
| Yellow (`cooling`) | 30 to 55 min | 2 to 4 min |
| Bold red (`expiring`) | 55 to 60 min | 4 to 5 min |
| Red (`cold`) | 60 min and over | 5 min and over |

Bold green and bold yellow mark the fresher half of each colour.

## Which TTL you are on

Claude Code reports this from version 2.1.251, and the status line uses what it says. Without a report the clock assumes one hour, does not name a TTL, and adds `since HH:MM` once the hour has passed.

If you are on paid extra usage your cache lasts 5 minutes. When Claude Code does not report that, the clock would say `warm` long after the cache had gone cold. To assume 5 minutes instead:

```sh
touch ~/.claude/cache-ttl-overage-monitor.on
```

Delete the file to go back. Either change applies to your next message. Between 5 minutes and an hour the line then says `warm on plan / cold on extra usage`, because it depends on which you are using.

## The context gauge

The gauge measures against the size at which Claude Code compacts the conversation, about 32K tokens below its autocompact window. It finds that window in `CLAUDE_CODE_AUTO_COMPACT_WINDOW`, then in your settings files, and otherwise assumes 400K. On versions before 2.1.334 it uses the model's whole window.

Once a conversation has been compacted for its size, the gauge uses the size at which that happened. It cannot see the `--autocompact` flag, so a session started with it shows the default until its first compaction.

## Rewrites

The `$` signs appear when a request over 50K tokens found less than a tenth of its context in the cache. That happens on a cold start, after a compaction or when you switch model. There is one `$` for every 200K tokens, rounded up, to a maximum of five.

They count tokens, not money: the cost depends on the model and the TTL. Only the largest rewrite of the current turn is shown. If Claude Code gives a reason, it follows the figure in the same colour: `$$ 300k (tools changed)`.

## Idle compaction

From version 2.1.299, Claude Code compacts a conversation of 200K tokens or more after about 54 idle minutes, before its one-hour cache expires. The clock then counts to 54 minutes, so each colour arrives 10% sooner, and `compacting in 5m` replaces `expiring`.

This does not apply on a 5-minute cache, when `idleCompaction` is `false` in your settings, or below the size in `CLAUDE_CODE_IDLE_COMPACT_MIN_TOKENS` if you have set it. If the compaction does not happen, the ordinary clock resumes.

## After a compaction

The line reads `compacted 12:34 / since 14:32`, counting up until your next message. The gauge keeps showing the size the conversation had reached.

## During a usage limit

A request refused by a usage limit never reaches the model, so it does not refresh the cache. The clock keeps running from the last response you were given, and no compaction is forecast until the limit ends.

The tracker finds refusals in Claude Code's own transcript. If that format changes, the clock carries on as if there were no limit.
