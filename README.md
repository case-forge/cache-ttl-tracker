# cache-ttl-tracker

A Claude Code plugin that shows in your status line whether your next message will use a warm prompt cache or pay to rebuild a cold one.

> [!IMPORTANT]
> **The status line is not shown until you turn it on.** After installing, start a new session and ask Claude: *"set up the cache-ttl-tracker status line"*.

![Opus 5.6 on a one-hour TTL: warm, warm, cooling, cooling, expiring, then cold with what the next message will re-write](docs/statusline-1-cache-ageing-1h.png)

From left to right: the model, the cache state and its timer, and how full the context is.

## Why it matters

Reading from the cache costs a tenth of the normal input price on most models, and less on some of the newest. Once the cache goes cold, your next message has to write it again, at 1.25 times the normal price on a 5-minute cache or twice the price on a 1-hour one. See Anthropic's [pricing page](https://platform.claude.com/docs/en/about-claude/pricing).

## Install

In Claude Code:

```
/plugin marketplace add case-forge/cache-ttl-tracker
/plugin install cache-ttl-tracker@caseforge
```

Then turn the status line on, as in the box at the top. A plugin cannot do that itself.

Turning it on adds one entry to `~/.claude/settings.json` and backs the file up first. If you already have a different status line, it leaves that alone and tells you what to change.

To update, run `/plugin marketplace update caseforge`, then `/plugin update cache-ttl-tracker@caseforge`.

It runs on Linux, macOS and Windows, on Intel/AMD and ARM. There is nothing to build.

### Install by cloning

On macOS and Linux:

```sh
git clone https://github.com/case-forge/cache-ttl-tracker.git ~/.claude/skills/cache-ttl-tracker
~/.claude/skills/cache-ttl-tracker/bin/cache-ttl-tracker install
```

On Windows, in PowerShell:

```powershell
git clone https://github.com/case-forge/cache-ttl-tracker.git "$HOME\.claude\skills\cache-ttl-tracker"
```

> [!WARNING]
> **On Windows, use `$HOME`, not `~`.** PowerShell passes `~` to git as it is, so the clone goes into a folder actually named `~` and the plugin never loads. If that has happened, move the clone to the path above.

Start a new session after cloning. On Windows, ask Claude to set up the status line, as in the box at the top. To update, run `git pull`.

<details>
<summary>Set the status line up by hand, or build the program yourself</summary>

Add this to `~/.claude/settings.json`. On Windows, use the full path to `cache-ttl-tracker-windows-amd64.exe` in the same `bin` folder, with forward slashes.

```json
"statusLine": {
  "type": "command",
  "command": "~/.claude/skills/cache-ttl-tracker/bin/cache-ttl-tracker statusline",
  "refreshInterval": 1
}
```

To build it, run `make build`. Without `make`:

```sh
go build -ldflags="-s -w" -o "bin/cache-ttl-tracker-$(go env GOOS)-$(go env GOARCH)" ./cmd/cache-ttl-tracker
```

Then write the plugin's version to `bin/<binary>.version`, or the released program replaces your build. Never build to `bin/cache-ttl-tracker` itself, which is the script that picks the right program.
</details>

## What you will see

| Status line | Meaning |
| --- | --- |
| `warm`, `cooling`, `expiring` | The cache is live. The colour goes from green to yellow to red as time runs out. |
| `cold` | The cache has expired, so your next message rebuilds it. |
| `next $$ 312k` | What that rebuild will write, in tokens. |
| `$` to `$$$$$` | This turn re-wrote most of the context: one `$` for every 200K tokens. |
| `compacting in 4m` | Claude Code is about to compact an idle conversation. |
| `compacted` | It has been compacted. The clock starts again with your next message. |
| `context 312k/368k 85%` | How close the conversation is to being compacted. |

**Idle compaction.** Claude Code compacts a large conversation that has been idle for about 54 minutes, so the clock counts to that instead of 60.

![Sonnet 5.6 with idle compaction: warm, warm, cooling, cooling, compacting, compacted](docs/statusline-2-idle-compaction-1m.png)

**Five-minute cache.** The same stages, over five minutes.

![Haiku 5.5 on a five-minute TTL: warm, warm, cooling, cooling, expiring, then cold with what the next message will re-write](docs/statusline-3-five-minute-ttl.png)

**Rewrites.** Before the first response, then each size of rewrite, then a switch to another model.

![Fable 5.2: no messages yet, then $ to $$$$$ with the reason for each, then a switch to Haiku 5.5](docs/statusline-4-rewrite-cost.png)

[docs/how-it-works.md](docs/how-it-works.md) has the exact timings and rules.

## Settings

There are none you need to set. Two optional files change its behaviour:

- `~/.claude/cache-ttl-tracker-quiet` stops the reminder to set up the status line.
- `~/.claude/cache-ttl-overage-monitor.on` assumes a 5-minute cache when Claude Code does not report which one you have. Create it if you are on paid extra usage.

## Known limitation

After a long answer, the cache can go cold a little before the clock says so. Claude Code dates the expiry from the end of its response, but the cache was refreshed when the request went out.

## Privacy

It has no telemetry and runs nothing in the background. The only network request is the download of the program itself from this repository's releases, which is checked before it is installed. See [PRIVACY.md](PRIVACY.md) and [SECURITY.md](SECURITY.md).

## Licence

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE). Copyright CaseForge. Versions up to and including 1.6.1 were released under the MIT licence and remain available under it.
