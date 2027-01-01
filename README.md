<p align="center">
  <a href="https://github.com/orgs/openapi/discussions">
    <picture>
      <source media="(prefers-color-scheme: dark)"
              srcset="https://raw.githubusercontent.com/openapi/pulse/main/public/ticker-dark.svg">
      <source media="(prefers-color-scheme: light)"
              srcset="https://raw.githubusercontent.com/openapi/pulse/main/public/ticker.svg">
      <img alt="OpenAPI Pulse — this week in the OpenAPI community"
           src="https://raw.githubusercontent.com/openapi/pulse/main/public/ticker.svg">
    </picture>
  </a>
</p>

---

<div align="center">
  <a href="https://openapi.com/">
    <img alt="Openapi Alex" src=".github/assets/images/repo-header-a4.png" >
  </a>

  <h1>🤖 Openapi® Alex</h1>
  <h4>The coding agent for your terminal, powered by the <a href="https://openapi.com/">Openapi®</a> AI API</h4>

[![Status](https://img.shields.io/badge/status-beta-yellow.svg)](#beta)
[![Build Status](https://github.com/openapi/openapi-alex/actions/workflows/go.yml/badge.svg)](https://github.com/openapi/openapi-alex/actions/workflows/go.yml)
[![Release](https://img.shields.io/github/v/release/openapi/openapi-alex)](https://github.com/openapi/openapi-alex/releases/latest)
[![License](https://img.shields.io/github/license/openapi/openapi-alex)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.25+-00ADD8.svg)](https://go.dev/)
<br>
[![Linux Foundation Member](https://img.shields.io/badge/Linux%20Foundation-Silver%20Member-003778?logo=linux-foundation&logoColor=white)](https://www.linuxfoundation.org/about/members)
</div>

> [!IMPORTANT]
> **🚀 Alex is in Beta, and it runs fast.** AI changes every week, and Alex changes with it: expect frequent releases, new features and a few rough edges.
> Try it, put it to work on something real, and [tell us what you think](https://github.com/openapi/openapi-alex/issues). What you report now shapes what Alex becomes.

## Overview

Alex is a coding agent that lives in your terminal. It reads your code, edits files and runs commands, using the models served by the [Openapi®](https://openapi.com) AI API: Claude, GPT and Gemini, all with one account and one wallet.

You choose the model, never the provider: Alex speaks only to Openapi®. In return, it can show you **exactly what every request costs**, using the amounts Openapi® reports as charged rather than its own estimates.

## Pre-requisites

Before using Alex, you will need an account at [Openapi®](https://console.openapi.com/) with some credit, and its API key.

## What you can do

- Ask about a codebase, fix bugs, write features and tests in plain language
- Watch every file edit and command as it happens, and stop it with `Esc`
- Switch between Claude, GPT and Gemini in the middle of a conversation
- See the cost of each request, prompt, session, day and month
- Cap what a single request may cost, and what the token may ever spend
- Run read-only commands such as `ls` or `git status` without calling the model, at no cost

> [!WARNING]
> Alex edits files and runs commands in the directory you start it in **without asking first**. Use it in a Git repository, so you can review and undo its work.

## Installation

### From the latest release

Linux and macOS, x86_64 and ARM64:

```bash
curl -fsSL https://github.com/openapi/openapi-alex/releases/latest/download/install.sh | bash
```

The script is a file of the release itself. It downloads the build for your system, verifies its SHA-256 checksum and installs `alex` in `~/.local/bin/`. Run it again to update.

```bash
# Another directory, or a given version
curl -fsSL https://github.com/openapi/openapi-alex/releases/latest/download/install.sh | ALEX_INSTALL_DIR=/opt/bin ALEX_VERSION=v0.1.0 bash
```

On Windows, download `alex-windows-amd64.zip` or `alex-windows-arm64.zip` from the [latest release](https://github.com/openapi/openapi-alex/releases/latest).

### From source

```bash
git clone https://github.com/openapi/openapi-alex.git
cd openapi-alex
make install
```

### Build without installing

```bash
make build
```

The binary will be available at `./alex`.

## Getting started

```bash
cd your-project
alex
```

Type `/login`, enter the email of your account and its API key, then write what you need. The key is used once, to create a token limited to the AI Chat API, and is never saved. The token is stored in `~/.config/alex/credentials.json`, readable only by you.

## Costs, in full view

Every request ends with what Openapi® charged for it, and the bar at the bottom always shows where you stand (the figures here are an example):

```text
13:00:08 task claude-sonnet-5-5
The tool said what I needed. All done.
13:00:08 cost €0.00071 · 1.5k in (96% cached) · 10 out · 0.0s
13:00:08 done in 0.0s · 2 requests · €0.00176 · 2.8k in (97% cached) · 46 out · session €0.00580

 Alex v0.1.0 beta  claude-sonnet-5-5 · session €0.00580 · prompt €0.00176 · wallet €9.99 · 3 included left · today €0.00580 · context 1.5k
```

| Figure | Meaning |
|---|---|
| `cost` | What Openapi® reported as charged for that request |
| `€0 included` | The request used one of the calls included in your subscription |
| `€…+` | At least this much: Openapi® did not report the cost of some requests |
| `wallet ~€…` | Estimate: the last balance read, less what Alex spent since. Without `~` it was read from Openapi® |

An answer you interrupt is still completed and charged by the API. Alex waits for its cost in the background and shows it, instead of hiding it.

### Keep spending under control

```bash
alex login --budget 20        # this token can never spend more than €20
alex --max-credit 0.5         # no single request may cost more than €0.50 (default: €2)
alex usage --days 7           # what was charged on this machine
alex usage --json             # the same, for your scripts
```

The history is kept on your computer, in `~/.local/state/alex/usage.jsonl`. It holds tokens and costs, never your prompts.

## Models

| Family | Models |
|---|---|
| Claude | `claude-opus-5-5`, `claude-sonnet-5-5` (default), `claude-haiku-5-5` |
| GPT | `gpt-6.1-sol`, `gpt-6-luna` |
| Gemini | `gemini-3.6-flash`, `gemini-3.5-flash-lite` |

Choose one with `/model` inside Alex or with `alex --model <id>`. `alex models` lists them with the prices of your account.

## Available commands

### In the terminal

| Command | Description |
|---|---|
| `alex [prompt]` | Start Alex, optionally with a first prompt |
| `alex login` | Connect your Openapi® account |
| `alex logout` | Forget the token |
| `alex status` | Account, wallet, included calls and token |
| `alex models` | Models and prices |
| `alex usage` | What Alex was charged on this machine |
| `alex env` | The description of your system given to the model |

Use `--continue` to resume the last conversation of the directory. Run `alex --help` for every option.

### Inside Alex

| Command | Description |
|---|---|
| `/login`, `/logout` | Connect or forget your account |
| `/model`, `/models` | Choose a model, list them with prices |
| `/cost` | Charges by prompt, session, day, month and request |
| `/wallet` | Read wallet and included calls now |
| `/cap` | Show or set the most one request may cost |
| `/reset` | Start a new conversation |
| `/clear` | Clear the screen |
| `/status` | Show the current status |
| `/quit` | Exit |
| `!<command>` | Run a shell command without the model |
| `Esc` | Stop the answer in progress |

## Project instructions (AGENTS.md)

If the project root has an `AGENTS.md` file, Alex loads it into the system prompt, before the list of project files, so your conventions reach the model on every request. The prompt is paid for at every request, so the file is cut at 8,000 bytes; when that happens, and how much was loaded, is shown in the context line when the project opens. The prompt is built once per session, so it stays identical and the provider's cache keeps working.

## Configuration

Alex uses the same environment variables as [openapi-cli](https://github.com/openapi/openapi-cli). They are all optional.

```bash
export OPENAPI_TOKEN="your-bearer-token"             # use Alex without /login
export OPENAPI_SANDBOX_TOKEN="your-sandbox-token"
export OPENAPI_USERNAME="your-username"              # login without questions,
export OPENAPI_KEY="your-api-key"                    # and the wallet always up to date
export OPENAPI_SANDBOX_KEY="your-sandbox-key"
```

A token created elsewhere needs the scopes `POST:ai.openapi.com/chat` and `DELETE:ai.openapi.com/chat`.

## Sandbox mode

```bash
alex --sandbox
```

The sandbox always gives sample answers and charges nothing: use it to try the interface, not the models.

## Beta

What to know today:

- **Some prompts are blocked.** The firewall in front of the Openapi® AI API can take code, SQL or file paths in a message for an attack, and reject it. Alex tells you when it happens, and a blocked request is not charged. The fix belongs on the server: Alex does not try to get around it.
- **Tools travel as text.** The API has no native tool calling yet, so Alex describes its tools in the message. Now and then a model gets the format wrong, and Alex asks it to try again.
- **Sign-in uses the API key.** Sign-in from the browser will come when the console supports it.

Found something else? [Open an issue](https://github.com/openapi/openapi-alex/issues).

## Development

```bash
# Build
make build

# Run tests
make test

# Formatting, vet and tests with the race detector
make check

# A fake Openapi, to try Alex with no account and no credit
make demo

# Every file of a release
make dist VERSION=0.1.0
```

The tests in `tests/` drive the real binary in a terminal, and need `tmux`. Pushing a `v*` tag builds and publishes a release.

## Contributing

Contributions are always welcome! Whether you want to report bugs, suggest new features, improve documentation, or contribute code, your help is appreciated.

## Acknowledgements

Alex's terminal interface comes from [OpenCola](https://github.com/francescobianco/opencola) by Francesco Bianco (MIT License).

## Authors

- Francesco Bianco ([@francescobianco](https://www.github.com/francescobianco))
- Openapi Team ([@openapi-it](https://github.com/openapi-it))

## Partners

Meet our partners using Openapi or contributing to this project:

- [Blank](https://www.blank.app/)
- [Credit Safe](https://www.creditsafe.com/)
- [Deliveroo](https://deliveroo.it/)
- [Gruppo MOL](https://molgroupitaly.it/it/)
- [Jakala](https://www.jakala.com/)
- [Octotelematics](https://www.octotelematics.com/)
- [OTOQI](https://otoqi.com/)
- [PWC](https://www.pwc.com/)
- [QOMODO S.R.L.](https://www.qomodo.me/)
- [SOUNDREEF S.P.A.](https://www.soundreef.com/)

## Our Commitments

We believe in open source and we act on that belief. We became Silver Members 
of the Linux Foundation because we wanted to formally support the ecosystem 
we build on every day. Open standards, open collaboration, and open governance 
are part of how we work and how we think about software.

## License

This project is licensed under the [MIT License](LICENSE).

The MIT License is a permissive open-source license that allows you to freely use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the software, provided that the original copyright notice and this permission notice are included in all copies or substantial portions of the software.

For more details, see the full license text at the [MIT License page](https://choosealicense.com/licenses/mit/).
