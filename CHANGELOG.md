# Changelog

## 1.8.1

The reason for a rewrite takes the colour of its size, so `$$$$ 639k (server side)` is red throughout.
It was grey.

What the next message will re-write takes the colour of its size too. It was always red.

With the extra usage setting on, the line says `extra usage` in place of `ovg`. Between 5 minutes and an
hour it says `warm on plan / cold on extra usage` in yellow; it was a red clock with no word beside it.

The README's pictures show the reasons and the cost after a cold cache. `scripts/draw-pictures.py` draws
them from the program's own output.

## 1.8.0

A subagent's tool calls no longer reset the main conversation's clock. A subagent
has a cache of its own, so a long one could leave the line reading `warm` after the
main cache had gone cold.

Once a turn has finished, the clock uses the expiry Claude Code reports
(`prompt_cache.expires_at`, 2.1.251 and later). It also works straight away when the
plugin is installed part-way through a session.

A rewrite says why it happened when Claude Code knows: `$$ 300k (tools changed)`.

A cold cache says what the next message will re-write: `next $$ 312k`.

During a usage limit the line no longer names the limit or comments on idle
compaction, which Claude Code reports itself. The clock still runs from the last
message that was really answered.

The manifest has a display name and lists the hosts the download uses.

## 1.7.2

The plugin can be installed from CaseForge's own marketplace:
`/plugin marketplace add case-forge/cache-ttl-tracker`, then
`/plugin install cache-ttl-tracker@caseforge`.

A marketplace install lives in a folder named after its version, so the
`SessionStart` hook now moves your `statusLine` entry to the new folder after an
update. It only changes an entry that points at an older marketplace copy of this
plugin, and backs `settings.json` up first.

After a compaction the context gauge keeps showing the size the conversation had
reached, in the usual form, instead of going blank until the next response. The
status line keeps the latest figure in `<session>.context`, rewritten only when it
changes.

The line after a model switch reads `new model / full write next turn`, with a slash
like the rest of the cache segment, not a colon.

## 1.7.1

The icon moves into the `.claude-plugin` folder, where Anthropic's directory
expects it. Nothing else changes.

## 1.7.0

Downloads are checked, and the plugin has what a directory listing needs.

- **The binary download is verified.** Each release now publishes
  `SHA256SUMS`. The dispatcher installs a download only if its SHA-256 matches;
  a mismatch, a missing or incomplete `SHA256SUMS`, or no `sha256sum`/`shasum`
  on the machine installs nothing and leaves the working binary running. This
  is an integrity check, not a signature (see SECURITY.md).
- `PRIVACY.md`: what is read, what is stored and the one network request.
- `plugin.json` gains `icon`, `documentationUrl`, `supportUrl` and
  `privacyPolicyUrl`, which Anthropic's directory reads and Claude Code ignores.

## 1.6.2

The licence is now Apache 2.0.

- **MIT to Apache License 2.0.** Apache 2.0 adds an express patent grant and
  keeps the attribution requirement (the `NOTICE` file travels with
  redistributions). The code is unchanged. Releases up to 1.6.1 stay under MIT
  for anyone who already has them.

## 1.6.1

The binary download no longer breaks when sessions refresh together.

- **A truncated binary could be installed and stamped as current.** The
  dispatcher downloaded to one fixed file name. The status line runs once a
  second in every open session, so right after a release two sessions fetched
  at once and one truncated the other's download. The half-written binary was
  moved into place, recorded as the new version, and crashed with a
  segmentation fault, which also made every hook fail. Each fetch now has its
  own temporary file, and a test runs six dispatchers at once.
- If an install is already stuck on a broken binary, delete
  `bin/cache-ttl-tracker-<os>-<arch>` and `bin/*.version`; the next run fetches
  it again.

## 1.6.0

The context gauge follows the autocompact threshold.

- **`context 312k/368k 85%`, not `312k/1M 31%`.** Claude Code 2.1.334 compacts
  near 400k tokens by default instead of 1M, so a gauge against the whole
  window stayed green until the compaction was already due. The gauge is now
  against the size the session compacts at, when that can be established:
  `CLAUDE_CODE_AUTO_COMPACT_WINDOW`, then `autoCompactWindow` and
  `modelSettings.<model>.autoCompactWindow` (what `/autocompact` writes), the
  highest settings layer first; `auto` or nothing means 400k on Claude Code
  2.1.334 or later. On an older Claude Code, or with a threshold past the
  window, nothing changes.
- **Full is where compaction fires,** about 32k under the autocompact window.
- **The last size-triggered compaction corrects it.** The `Stop` hook finds it
  in the transcript, so a default that moves shows after one compaction.
  Idle and manual compactions are not counted.
- The `--autocompact` flag never reaches a status line command, so a session
  started with it shows the default until one of its compactions is seen.

## 1.5.0

A usage-limit pause is its own state.

- **A message that could not be served no longer restarts the clock.** While
  the plan's five-hour or weekly limit is refusing requests, the cache clock
  runs from the last response that was actually served. Before, typing during
  the pause showed the cache as warm when it was cooling or cold, and the first
  request afterwards re-wrote the whole context unannounced.
- **The line names the limit and its reset:** `5-hour limit until 00:00`,
  `weekly limit until 09:00`, or `usage limit` when the record names neither.
- **Idle compaction during a pause is reported.** No compaction can run while
  requests are refused, so the `compacts HH:MM` forecast is withdrawn and the
  line reads `idle compaction on hold`, then `idle compaction skipped` once the
  54 minutes have passed.
- A placeholder record for any other failed request is no longer read as the
  session's newest model.

See [During a usage limit](docs/how-it-works.md#during-a-usage-limit).

## 1.4.0

- **No TTL named until Claude Code reports one.** Without `prompt_cache.ttl`
  the status line no longer says `(1h TTL assumed)` or forecasts a `cold by`
  time from the guess. The clock and colours still run on the
  one-hour default, and `since HH:MM` still appears once the hour has passed;
  the TTL and the forecast return with the next response.
- **After a compaction, how long ago.** The cache segment now reads
  `cache: compacted 12:34 / since 14:32`, in green with a bold heading, and the
  age keeps running instead of showing only the time. It shares its clock with
  the cold state, which now also moves to days, weeks, months and years
  (`1d0h00m` after 23h59m, `1w1d8h05m`, up to `1y2mo3w4d5h06m`) in place of
  `200h05m`.

## 1.3.0

The TTL comes from Claude Code, and a compaction no longer starts a clock.

- **The TTL is what Claude Code reports.** The status line reads
  `prompt_cache.ttl` from the payload (Claude Code 2.1.251 and later). The
  transcript's `cache_creation` figures are no longer used to work it out. A
  payload without one shows the one-hour default, labelled `(1h TTL assumed)`.
  The `cache-ttl-overage-monitor.on` flag still decides when there is none.
- **A 5-minute scale of its own.** On a 5-minute TTL the colours change by the
  minute: green to 2:00, yellow to 4:00, red after. The fractional scale
  gave only the last 25 seconds as red. See [The clock](docs/how-it-works.md#the-clock).
- **After a compaction, the time instead of a clock.** Until your next message
  the cache segment reads `cache: compacted at 14:32` and nothing else: the
  separate `context: just compacted` note is gone. The clock used to restart
  at the compaction and run through yellow and red over a cache that held only
  the replaced conversation. See [After a compaction](docs/how-it-works.md#after-a-compaction).
- **The binary follows the plugin version.** The dispatcher fetches the
  release named by `version` in `plugin.json` and records it, so a `git pull`
  that moves the version on now brings the matching binary instead of leaving
  the first one downloaded. A failed download keeps the existing binary and is
  retried at most hourly. `make build` records the version so local builds are
  left alone.
- **Merging publishes the release.** The release workflow now runs on a push
  to `main` as well as on a `v*` tag: if the version in `plugin.json` has no
  release, it builds the six binaries and publishes `v<version>`. A tag
  pushed by hand still works, and must match the version.
- SECURITY.md now describes the dispatcher's downloads, which it did not.

## 1.2.0

The status line now needs no settings.

- **Rewrites replace the full-price segment.** When a request re-wrote most of
  its context (under a tenth read from cache, over 50K tokens), the status
  line shows `$` to `$$$$$`, one per 200K tokens, with the amount: `$$$ 412k`.
  It stays up for the turn it happened in, and a first request or a
  compaction counts too. It is on for everyone and has no setting, replacing
  the opt-in `show_full_price` segment, which fired on a large share of ordinary turns.
  See [Rewrites](docs/how-it-works.md#rewrites).
- **No options.** `display_tz`, `context_limit`, `show_full_price` and
  `show_200k_check` are gone, and so is the install-time prompt for them. The
  clock follows the machine's time zone (set `TZ` to show another), and the
  window comes from Claude Code. A leftover `pluginConfigs` entry for any of
  them is ignored.
- **The 200k calibration check is removed.** It compared our input-side count
  with a flag that includes output tokens, so the two could disagree without
  either being wrong.
- **The per-model context table is removed.** The window is the size Claude
  Code reports. If none is reported, the segment shows the token count with
  no percentage instead of a guessed one.

Also in 1.2.0, following Claude Code's new behaviour: idle compaction (2.1.299), and the
cache being refreshed the moment a prompt is sent.

- **Idle compaction notice.** When Claude Code 2.1.299 or newer is running,
  `idleCompaction` is not switched off, the cache is on the one-hour TTL and
  the context is at or over the floor (default 200K tokens), the clock counts
  to 54 minutes instead of 60, every colour arrives 10% sooner, and the red
  stretch reads `compacting in Nm` instead of `expiring`. Below the floor, or
  with the feature off or absent, the ordinary clock is unchanged. See
  [Idle compaction](docs/how-it-works.md#idle-compaction).
- **The clock starts when a prompt is sent.** A new `UserPromptSubmit` hook
  records the submit time. Previously the clock started at the first tool
  call or turn end, which is later than the request that refreshes the cache,
  and an interrupted turn (which fires no `Stop`) never restarted it at all.
- **A compaction restarts the clock even if no hook saw it.** The status line
  now also reads the compaction summary's own timestamp from the transcript.
- The status line reads `idleCompaction` and the idle-compaction floor from
  settings files (see SECURITY.md).
- Removed the Roadmap section (Zellij tab titling, Telegram alerting and
  manual-wait detection), which is no longer planned.
