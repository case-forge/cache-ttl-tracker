# Privacy

cache-ttl-tracker runs on your machine and sends nothing anywhere. It has no
server, no account, no analytics and no telemetry. This page says what it reads,
what it keeps and the one network request it makes. The same facts, in more
detail and with the exact file paths, are in [SECURITY.md](SECURITY.md).

## What it reads

- **The session transcript** that Claude Code names in each hook, to find token
  counts, cache timings, the Claude Code version, compactions and usage-limit
  notices. It does not use the text of your prompts or responses, and does not
  copy, store or transmit it.
- **Claude Code settings files**, for a few named keys about compaction. Nothing
  else in them is read or kept.

## What it keeps

Small state files under `~/.claude/cache-ttl-tracker/`: timestamps, token
counts, model names and window sizes. They stay on your machine. Delete the
folder at any time and the plugin starts again from nothing. Retention is
however long you leave the folder; the plugin does not upload or share it.

## The one network request

On first run, and again when the plugin's version changes, the install script
downloads the program for your machine from this repository's GitHub Releases,
together with a `SHA256SUMS` file used to check it. GitHub, as the host,
receives that request in the way it receives any download, including your IP
address; the plugin adds no identifier and sends no data about you or your
sessions. The program itself makes no network connections.

## Who is responsible

CaseForge publishes this plugin. Questions or concerns:
[open an issue](https://github.com/case-forge/cache-ttl-tracker/issues).
Security reports are described in [SECURITY.md](SECURITY.md).
