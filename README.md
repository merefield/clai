> [!NOTE]
> We don’t accept pull requests. To report a problem or request a feature, please [open a GitHub issue](https://github.com/merefield/clai/issues/new).

# CLAI

[![CI](https://img.shields.io/github/actions/workflow/status/merefield/clai/ci.yml?branch=main&label=CI&logo=github&style=flat-square)](https://github.com/merefield/clai/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/merefield/clai?display_name=tag&sort=semver&style=flat-square&cacheSeconds=300)](https://github.com/merefield/clai/releases/latest)
[![Go 1.27.5](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white&style=flat-square)](go.mod)
[![License](https://img.shields.io/github/license/merefield/clai?style=flat-square&cacheSeconds=300)](LICENSE.txt)

CLAI is an AI-powered terminal assistant that answers questions and turns natural-language requests into Bash command proposals. Review, edit, or copy a command before running it under your configured risk policy.

```text
clai list files by size
clai how much is 3 times pi
clai --question "¿Cómo puedo ver los archivos ocultos?"
clai "「日次 レポート.txt」というファイルの末尾5行を表示して。"
```

![CLAI runs ls after approval, interprets the listing and cancels a proposed deletion.](docs/assets/examples.png)

This example has [command-result sharing](#history-and-command-result-sharing) enabled. It is off by default for ordinary commands.

## Features

- [Multilingual requests](#ask-in-your-language) with answers and command explanations in your language, depending on the model
- Direct prompts without wrapping the whole request in quotes
- Interactive sessions when `clai` is run without a request
- OpenAI, OpenAI-compatible, Ollama, Anthropic, and Gemini API adapters
- Structured command, explanation, risk, and missing-variable responses
- Green, amber, and red command risk levels
- Optional [intent routing and risk review](#intent-routing-and-risk-auditing) with OpenAI Decisions or TypeSafe Jev
- Review, edit, approval, and additional danger-zone confirmation
- Copy proposed commands and shell examples to the clipboard, including over supported SSH terminals
- Hand off interactive commands to your shell for review and execution
- Live command stdout and stderr
- Optional error analysis after a command fails
- Persistent conversation history with configurable retention
- [Privacy and risk controls](#privacy-and-risk) for file access, command approvals, output sharing and history
- [Read-only project questions](#ask-about-a-project) with permission to list, search and read files for one request
- [Agent mode](#run-a-multi-step-task) for one task under your command risk policy, with a configurable action limit
- Hot-loaded MCP tool servers exposed through provider function calling
- A standalone Go Wikipedia server that doubles as a copyable plugin tutorial
- Shell integration for unquoted `*` and `?` in Bash and zsh
- Layered `AGENTS.md` guidance and portable Agent Skills with local selection and on-demand documentation

## Requirements

To run a compiled CLAI binary:

- Linux, macOS, or Windows on AMD64 or ARM64
- Bash on `PATH`, used to execute approved commands (Git Bash is suitable on Windows)
- An API key, provider credential, or non-empty placeholder required by a local service configuration

The Go binary implements HTTP, JSON, and tool handling itself. Normal requests do not require `curl` or `jq`; the optional updater uses the release installer described below.

Building from source requires Go 1.27.5 as declared in [`go.mod`](go.mod).

## Quickstart

The recommended installer downloads the pre-built release for the current operating system and architecture, verifies it against the release SHA-256 checksum, checks the binary's reported version, and installs it as `/usr/local/bin/clai`:

```bash
curl -fsSL https://raw.githubusercontent.com/merefield/clai/main/install-release.sh | sh
```

The bootstrap requires `curl` or `wget`, `tar`, and either `sha256sum` (Linux) or `shasum` (macOS). It uses `sudo` only when the destination is not writable.

For a user-local installation that does not require `sudo`:

```bash
curl -fsSL https://raw.githubusercontent.com/merefield/clai/main/install-release.sh |
  CLAI_BIN_DIR="$HOME/.local/bin" sh
```

Ensure `$HOME/.local/bin` is on `PATH` if you use that location. To install a particular release reproducibly, replace `vX.Y.Z` with a tag from [Releases](https://github.com/merefield/clai/releases):

```bash
release_tag=vX.Y.Z
curl -fsSL https://raw.githubusercontent.com/merefield/clai/main/install-release.sh |
  sh -s -- --version "$release_tag"
```

On Windows, download and inspect the PowerShell installer, then run it for the current process without changing the machine-wide execution policy:

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/merefield/clai/main/install-release.ps1 -OutFile install-release.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File .\install-release.ps1
```

The Unix installer supports `--help`, `--version TAG`, and `--bin-dir DIR`; the PowerShell installer accepts `-Version`, `-BinDir`, and `-Repository`. Both also support the corresponding `CLAI_*` environment variables.

The Windows installer defaults to `%LOCALAPPDATA%\Programs\clai\bin` and reports when that directory must be added to `PATH`. CLAI still invokes Bash for approved commands, so install Git Bash or another Windows Bash and ensure `bash.exe` is on `PATH`.

After installation, configure a provider and try a request:

```bash
clai setup
clai list files by size
```

Setup also offers an optional command name for voice input, such as `computer`. Press Enter to skip it. On Bash, zsh, and PowerShell, setup checks for existing commands, aliases, functions, and shell keywords, then asks before saving shell integration to your profile. See [Calling CLAI by another name](#calling-clai-by-another-name).

## Update an existing installation

**On v3.0.1 or earlier?** Repeat the [release installation](#quickstart) once to get the update command.

Run these commands from your shell:

```sh
clai update --check   # compare against the latest stable GitHub release
clai update           # install it if newer
```

No provider, API key or model request is needed. Phrases such as `clai update my packages` still go to CLAI as ordinary requests. Updates are opt-in: there is no check at startup. `--check` does not download an archive or change anything.

The updater follows symlinks and keeps the executable’s name and location. Release binaries use their bundled installer and verify the archive’s SHA-256 checksum and the new binary’s version before replacement. The usual installer prerequisites apply, including a possible `sudo` prompt for protected Unix directories. On Windows the installer runs in a separate PowerShell process. Your provider settings, history and shell aliases stay in place.

For a source build, update the checkout and repeat your original build or `./install.sh`. Use your package manager for managed installations. The updater leaves local builds and recognised package-manager paths alone and never downgrades.

## Install from source

Clone the repository and run the installer from its root:

```bash
git clone https://github.com/merefield/clai.git
cd clai
./install.sh
```

The installer builds `./cmd/clai` in a temporary directory and installs the result as `/usr/local/bin/clai`. It uses `sudo` only when the destination is not writable.

For a user-local installation:

```bash
CLAI_BIN_DIR="$HOME/.local/bin" ./install.sh
```

Ensure `$HOME/.local/bin` is on `PATH` if you use that location.

For development, build and run without installing:

```bash
make build
./clai --version
./clai setup
./clai list files by size
```

`make install` is also available and honours `DESTDIR` and `PREFIX`:

```bash
make install PREFIX="$HOME/.local"
```

Release archives are configured through [GoReleaser](.goreleaser.yaml) for Linux, macOS, and Windows on AMD64 and ARM64. Release binaries report the release tag as their version. Local builds read the maintained version from [`internal/app/VERSION`](internal/app/VERSION); the release workflow refuses a tag that does not match it.

## First run and setup

Run the setup wizard explicitly:

```bash
clai setup
```

`clai --setup` is an equivalent compatibility form. If no API key is configured, an ordinary invocation starts setup automatically.

The wizard asks for the following settings.

- API key or local-service token
- API endpoint
- model
- risk appetite
- optional [decision provider](#openai-decisions-or-typesafe-jev) for intent routing and risk review
- optional [command alias](#calling-clai-by-another-name) on supported shells

The defaults are:

```ini
api=https://api.openai.com/v1/chat/completions
model=gpt-6-luna
temp=
risk_appetite=0
use_tools=false
```

For GPT-6 Luna tools on Chat Completions, leave `reasoning=` blank or set `reasoning=none`. CLAI defaults to `none` for that combination. To use Luna tools with higher reasoning effort, switch to the OpenAI Responses endpoint.

Upgrades preserve existing settings. In an interactive terminal, press Enter at each prompt to keep its current value. Decision calls are off on a fresh install. When switching main models, check [temperature](#optional-temperature) and the [GPT-6.2 Sol and Astra settings](#gpt-62-sol-and-astra).

Configuration is stored in `~/.config/clai.cfg`. See [Privacy and risk](#privacy-and-risk) before enabling automatic execution, sharing output or working with a sensitive project.

### Inspect your settings offline

Run these commands before setup or whenever you want to check what CLAI can do.

```bash
clai config show
clai config --help
```

`clai config show` displays the active config path, provider host, model, risk auditor, approval policy, agent action limit and sharing settings. It also shows whether project reads are available with the selected provider. These are local settings. CLAI does not test the key or contact the provider.

Both commands work without an API key. They leave your config and history untouched and start no external tools. If the config file is missing, `show` previews the first-run defaults without creating it. API keys, URL credentials, endpoint paths, query strings and custom prompts stay hidden. Review the file path, hostnames and model name before sharing a screenshot.

Inside a session, use `/config show` to see the settings in memory, including changes made with `/skills off`. Use `clai setup` or edit the displayed file to change saved settings, then restart CLAI. To start a natural-language request with the word `config`, use `clai -- config ...`.

## Usage

Pass a request as separate shell arguments:

```bash
clai show the ten largest files under this directory
```

Run `clai` without arguments for an interactive session. Enter `exit` to leave it.

Use `--question` to ask for an answer without executing a command, or `--execute` to explicitly request a command proposal under your normal risk policy:

```bash
clai --question "how do I show hidden files?"
clai --execute show hidden files
```

### Ask in your language

Ask a question or describe a task in a language your model understands. There's no language setting to change. For example, this Spanish request produced a Bash command and a Spanish explanation.

```bash
clai "Muestra las últimas cinco líneas del archivo «informe diario.txt»."
```

```text
  ▸ Command
    tail -n 5 -- 'informe diario.txt'
  │ Muestra las últimas cinco líneas de informe diario.txt.
```

Language support depends on your model. In tests with GPT-6.2 Sol, explanations matched the request language in all 15 languages we tried, including Arabic, Hindi, Japanese, Persian and Spanish.

CLAI's menus and approval prompts stay in English. Live command output appears as the program prints it. If you enable [command-result sharing](#history-and-command-result-sharing), the model can also interpret the output in your language. Sharing is off by default for ordinary commands.

If a short follow-up gets an explanation without a command, repeat the filename or use `clai --execute` to request a proposal under your usual risk policy.

### Ask about a project

From your checkout, try the following request in a terminal.

```bash
clai read the readme and summarise how to run this application
```

When the model requests a file for the first time, CLAI shows the project directory and provider host. Type `y` to allow project access for this request. Press Enter to cancel. For example, a project with a separate setup guide might produce this exchange.

```text
  › allow read-only project access? [y/N]: y
  ▸ Read "README.md"
  ▸ Searched "docs"
  ▸ Read "docs/setup.md"

  ◆ Answer
  Run npm ci followed by npm run dev. The setup guide lists
  http://localhost:3000 as the development URL.
```

CLAI displays the commands in the answer for you to review. For ordinary requests and questions, once a project tool is requested the rest of that request is read-only. CLAI blocks shell execution and external MCP calls, even at the highest risk appetite. Use a separate `clai --execute` request to run one command, or start a new [agent task](#run-a-multi-step-task) to work through several steps.

Use **`--project`** to grant access up front for one read-only question. This also works with redirected input, where CLAI skips automatic file access and its prompt. The flag bypasses intent routing and external MCP discovery.

```bash
clai --project "Which prerequisites does the README list?"
clai --project "Where is the development port configured? Cite the files."
clai --project "Compare the startup script in package.json with the setup guide."
```

Ordinary requests and `--question` can ask for access in a terminal. `--execute` and generic shell examples use their existing command workflows. Set `project_files_enabled=false` to disable these three tools, including `--project`. Neither `use_tools` nor `share_command_results` needs to be enabled. A model with tool calling is required through the OpenAI, OpenAI-compatible or Ollama adapter.

If the provider reports that a project answer hit the output token limit after reading files, CLAI asks once for a shorter summary using the same excerpts. That extra request has tools and execution disabled. If it also runs out of space, ask a narrower question or increase `tokens` in your config.

| Built-in tool | What the provider can request |
| --- | --- |
| `list_files` | List one directory, optionally filtering names with a glob such as `*.md`. |
| `search_files` | Find literal text recursively, ignoring case. Results include relative paths, line numbers and short excerpts. |
| `read_file` | Read up to 200 lines of a UTF-8 file, optionally starting and ending at specific line numbers. Long results include the next line to request. |

Paths start at the nearest Git root, or the current directory outside a Git checkout. Run inside a project below your home directory or filesystem root if either would be the search root. CLAI skips symlinks, dotfiles and hidden directories, common credential and key filenames, its config and history, `node_modules`, `vendor` and `__pycache__`. It reads only regular text files up to 1 MiB. Each request allows eight project tool calls with up to 32 KiB of encoded results per call. Listings and searches examine up to 2,048 entries and return up to 64 results. A search reads at most 8 MiB. Truncated results can be narrowed by directory, filename glob or line range.

> [!IMPORTANT]
> Use this reader only in a project you are willing to share with the provider. See [what goes to the language model](#what-goes-to-the-language-model), including guidance CLAI can send before you grant project access.

### Run a multi-step task

In a terminal, just describe the outcome. When a task needs several commands and later steps depend on earlier results, CLAI can offer **agent mode** automatically.

```bash
clai read the readme and summarise how to run this application
clai find the documented build command, run it and verify the binary
```

The first request is a read-only question. CLAI can ask to read the project and follow links to other files. The second asks CLAI to take action. If CLAI recognises the dependent steps, it suggests agent mode and discards any command included in the routing decision.

CLAI decides whether to offer agent mode before the first tool call for each ordinary request. By default, the main model can offer it in its first reply without an extra API call. If you enable a [decision provider](#intent-routing-and-risk-auditing), it makes that choice in a separate routing call. Explicit modes, redirected input and follow-up tool results cannot trigger the offer. Set `agent_auto_offer=false` to disable suggestions.

Use **`clai --agent`** to select the mode directly, including when the model missed a multi-step task.

```bash
clai --agent "Read the README, run the documented tests and explain any failures"
clai agent check the build and verify the expected binary exists
```

`clai agent` is the same command and works well with dictation. In an interactive session, enter `/agent <task>`. The next prompt returns to ordinary mode. To start an ordinary request with the literal word `agent`, use `clai -- agent ...`.

| Goal | Command |
| --- | --- |
| Find out how to run the application | `clai --project "How do I start this application?"` |
| Get one command proposal | `clai --execute "Run the unit tests"` |
| Let CLAI inspect the project, act and check the result | `clai --agent "Find the documented build command, build the app and verify the binary"` |

Agent mode requires a terminal. Each task starts with a compact summary of its action limit, command policy and where results go. If you enable a risk reviewer, CLAI shows its name and any separate destination. For example, with `risk_appetite=1` and OpenAI Decisions enabled, an explicit agent request starts like this.

```text
  ▌ Agent mode · up to 10 actions · auto-run green
    Results → api.openai.com · Risk review → OpenAI Decisions

  › allow agent mode and result sharing? [y/N/?]: y
  › allow read-only project access? [y/N]: y
```

**Type `?` and press Enter** at the agent prompt to see what commands can access, what each provider receives and what goes into history. CLAI then asks again. Only `y` or `yes` starts the task. Press Enter to cancel.

The default `agent_appetite=0` asks before starting. With `agent_appetite=1`, CLAI shows the compact summary and starts automatically, sharing results even when ordinary command sharing is off. Your [command risk policy](#command-safety-workflow) still applies. Project reads and an optional [final check](#verify-an-agent-task-with-your-own-command) need separate approval.

![CLAI reads README.md, asks before running make build, checks the executable's version and gives startup instructions.](docs/assets/agent-terminal.png)

CLAI allows ten actions per task by default. To allow up to 15, add this line to `~/.config/clai.cfg`.

```ini
agent_max_actions=15
```

Choose a whole number from 1 to 50. Higher limits can increase API costs and the amount of output shared. The limit applies to explicit and automatically offered tasks. It leaves command approvals and the separate eight-call project reader limit unchanged. Decline a command or press Ctrl+C to stop. See [agent mode safeguards](#agent-mode-safeguards) and [what gets saved](#history-and-command-result-sharing).

### Verify an agent task with your own command

Use `--check` when you know which command should decide whether the result passes. For example, ask CLAI to fix a parser test and use the full Go test suite as the final check.

```bash
clai --agent --check 'go test ./...' 'Fix the failing parser test'
clai agent --check 'test -x ./bin/app' 'Build the application'
```

Supply one Bash command as a quoted argument **before the task**. Run either form from a terminal. Automatic agent offers and the interactive `/agent` prompt do not set a check. To mention the flag literally in an agent task, quote the whole task (`clai --agent 'Explain git diff --check'`) or use `clai --agent -- Explain git diff --check`.

Run the check in the foreground. Bash can return zero after starting a background job even if that job later fails. CLAI rejects comment-only checks and obvious trailing background jobs such as `go test ./... &`. If you need a background job, finish with `wait "$!"` to return its exit status. For a script, make sure the script itself returns the status you want to test.

CLAI checks the Bash syntax locally before starting work. After a normal agent summary, it shows your exact command for approval. Press `y` to run it once in the original working directory, `c` to copy it or Enter to decline. You can also use `t` to return to your shell. CLAI offers no edits or automatic repairs for this command.

The check is separate from the agent's actions and always requires your approval. Without a risk auditor, the [red-command safeguards](#agent-mode-safeguards) apply, so the default prompts look like this.

```text
  ▸ Verification
    go test ./...
  ! DANGER ZONE:

  › run verification? [y/c/t/N] (c: copy, t: return to shell): y
  › danger zone command, are you sure? [y/c/N] (c: copy): y

  ! Verification · Failed (exit 1)
```

CLAI prints the last line from the actual result, even if the agent reports success. A pass means the command returned zero. Choose a check that covers the outcome you care about.

| Verdict | Meaning |
| --- | --- |
| **Passed (exit 0)** | The check completed successfully. |
| **Failed (exit N)** | Bash ran the check and returned a non-zero status. |
| **Not run** | You declined, handed off to your shell or the task stopped before verification, including at the action limit. |
| **Interrupted** or **Could not start** | CLAI could not obtain a completed result. |
| **Could not complete** | A local error occurred after launch, such as a failed output stream. The command may have run. |

With `--check`, status `0` means the check passed. A failed or unverified task returns `1`. A [shell handoff](#commands-that-need-a-full-terminal) still queues the command for review, but the Bash and zsh integrations return `1` so a following `&&` command cannot run on the strength of an unverified task. Refresh older shell integrations after upgrading. A failed check ends the task immediately. CLAI does not ask the model to interpret it, retry it or make further changes.

### Markdown responses

CLAI formats answers and command explanations as Markdown when standard output is a terminal. Headings, bold and italic text, lists, task lists, quotations, inline code, fenced code blocks, links, and tables become readable terminal output. For example:

```sh
clai --question "Compare git merge and git rebase in a short Markdown table"
```

CLAI uses your terminal's palette and width. **▸** marks actions in cyan. A blue **│** separates the explanation from the command, whose green, amber or red color indicates risk. **›** marks a prompt. **── Output** appears only when a command writes to stdout or stderr. CLAI leaves that live output untouched. **◆** marks the answer, interpretation or agent summary in magenta.

Terminal status lines pair a symbol with readable text, such as `✓ Done`, `× Cancelled` or `! Failed (exit 7)`. Redirected output keeps the existing `[ok]`, `[cancel]` and `[error]` markers. Wrapped prompts and explanations line up under their text. In help and settings, long values move below their labels on narrow screens. Context, skill and tool listings keep paths and descriptions with their entries.

Set `hi_contrast=true` to keep the terminal's default text color for prose, including commentary, while retaining Markdown emphasis. `NO_COLOR=1` keeps the labels and layout without ANSI styling. Very narrow terminals, `TERM=dumb`, and redirected output show the original Markdown. Oversized or unusually large table layouts also fall back to the original text.

To always show the original Markdown, set this in your CLAI configuration file (`~/.config/clai.cfg` on typical Linux systems):

```ini
markdown=false
```

Commands, approval prompts, live command output, and history remain literal. Only the explanatory response is rendered; code examples do not become executable commands. Links display their destinations without opening them or downloading content. Custom `exec_query`, `question_query`, and `error_query` prompts can request Markdown in the JSON `info` string, with escaped newlines, while keeping `cmd` as ordinary shell syntax.

### Built-in commands

| Command | Purpose |
| --- | --- |
| `clai setup` | Choose your main model, command approvals and optional decision provider. |
| `clai --setup` | Compatibility alias for `setup`. |
| `clai config show` | [Inspect effective settings offline](#inspect-your-settings-offline). Use `/config show` in a session. |
| `clai config --help` | Show local configuration help and explain the approval and agent settings. |
| `clai --question <question>` | Answer-only mode using `question_query`. Skips intent routing and prevents proposed shell commands from running. |
| `clai --project <question>` | Grant read-only project access for one question, including when input is redirected. |
| `clai --execute <request>` | Request a command directly, bypassing intent routing. Syntax checks, risk auditing, and approval still apply. |
| `clai --agent <task>` or `clai agent <task>` | Work through one task in a terminal. Use `/agent <task>` inside an interactive session. |
| `clai --agent --check '<command>' <task>` | [Verify the result](#verify-an-agent-task-with-your-own-command) with one user-supplied Bash command after the summary. |
| `clai copy` | Copy the command or shell example from the latest recorded request. |
| `clai --show-history` | Render persisted conversation history. |
| `clai --show-history --verbose` | Include full stored command stdout and stderr. |
| `clai --clear-history` | Remove persisted conversation history. |
| `clai --show-results-sharing` | Check ordinary command-result sharing. Agent tasks have separate consent. |
| `clai --toggle-results-sharing` | Turn ordinary command-result sharing and interpretation on or off. |
| `clai shell-init bash` | Print Bash integration for literal glob characters. |
| `clai shell-init zsh` | Print zsh integration for literal glob characters. |
| `clai shell-init pwsh` | Print PowerShell integration (`powershell` is also accepted). |
| `clai --version` | Print the CLAI version. |
| `clai update [--check]` | [Install the latest stable release](#update-an-existing-installation), or check without installing. |
| `clai --help` | Print command help. |

Natural-language requests such as `clai clear your history` are recognized locally for common history-clearing phrases and do not call the model.

## Shell parsing and unquoted prompts

CLAI joins all request arguments with spaces, so ordinary prompts do not need surrounding quotes:

```bash
clai create a directory named reports
```

Your parent shell still interprets syntax such as `*`, `?`, `$`, quotes, redirections, and command substitutions before CLAI starts. Without shell integration, reword, escape, or quote those characters:

```bash
clai how much is 3 times pi
clai how much is 3 \* pi
clai "how much is 3 * pi"
```

To support the exact unquoted form, add the appropriate integration to your shell profile:

```bash
# ~/.bashrc
eval "$(clai shell-init bash)"
```

```zsh
# ~/.zshrc
eval "$(clai shell-init zsh)"
```

Start a new shell or reload its profile. Glob characters following `clai` will then be passed literally:

```bash
clai how much is 3 * pi
```

The integration affects only the `clai` invocation and restores Bash globbing afterwards.

### Calling CLAI by another name

Run `clai setup` and enter `computer` (or another lowercase command name) at the optional command-alias prompt. A familiar word can be easier to dictate than `clai`; test your choice with your voice recognizer, including whether it adds capitalization or punctuation.

Setup checks for conflicts in a fresh shell and asks before updating your shell profile:

- **Bash:** `~/.bashrc` on Linux, or the first existing login profile (`~/.bash_profile`, `~/.bash_login`, or `~/.profile`) on macOS, creating `~/.bash_profile` if needed.
- **zsh:** `${ZDOTDIR:-$HOME}/.zshrc`, including `ZDOTDIR` set in `.zshenv`.
- **PowerShell 7 or Windows PowerShell 5.1:** the shell's reported `$PROFILE.CurrentUserAllHosts`, so redirected Documents folders and the separate PowerShell editions use the correct location. Setup saves a native alias directly to the executable, preserving PowerShell's normal argument handling and native exit status. Existing UTF-8/UTF-16 profile encodings and line endings are retained; UTF-8 profiles receive a byte-order mark for Windows PowerShell compatibility. Your execution policy must permit loading the profile; setup does not change it.

It saves one managed block and checks for conflicts when the profile loads. Bash/zsh integration preserves unquoted `*` and `?` arguments. PowerShell retains native command parsing: Windows passes those characters literally; on macOS/Linux, quote wildcard characters as you would when calling `clai` directly (for example, `computer how much is 3 '*' pi`).

Setup detects a PowerShell parent process on Windows, macOS, and Linux; otherwise it uses the login shell (or an available PowerShell edition on Windows). Set `CLAI_SHELL` to `bash`, `zsh`, `pwsh`, `powershell`, or the shell executable's path to select it explicitly. Other shells are left unchanged.

Start a new shell or run the activation command printed by setup (`source 'profile-path'` in Bash/zsh, `. 'profile-path'` in PowerShell), then use the new name:

```bash
computer show the ten largest files
computer how much is 3 * pi
```

Running setup again lets you keep, replace, or remove the managed alias. Enter keeps the current alias; `-` removes it after confirmation. Start a new shell after replacing or removing an alias to clear its previous definition.

The saved alias invokes the installed executable by its absolute path. Run setup again if you move the executable. Both names use the same configuration and history.

You can also configure an alias manually. For example, add the following to `~/.bashrc` to use `ask`:

```bash
eval "$(clai shell-init bash)"
alias ask='clai'
```

For zsh, add this to `~/.zshrc` instead:

```zsh
eval "$(clai shell-init zsh)"
alias ask='clai'
```

If shell initialization is already configured, add only the alias after it. This order preserves CLAI's handling of unquoted `*` and `?` through the alias.

Start a new shell or reload your profile with `source ~/.bashrc` (Bash) or `source ~/.zshrc` (zsh), then pass requests as usual:

```bash
ask show the ten largest files
ask how much is 3 * pi
```

The alias forwards the same command-line arguments to CLAI. Both command names use the same configuration and history.

## Privacy and risk

[Settings](#choose-what-to-allow) · [Data sent to the model](#what-goes-to-the-language-model) · [Command approvals](#command-safety-workflow) · [Intent and risk review](#intent-routing-and-risk-auditing) · [Agent safeguards](#agent-mode-safeguards) · [History](#history-and-command-result-sharing)

**By default, CLAI asks before running each Bash command.** Sending a request to a model happens earlier. Declining a command stops execution, but the provider may already have received your question, previous conversation and local guidance.

> [!CAUTION]
> Bash runs with your account's permissions and can read files outside the project, use credentials in its environment, change files or contact other services. A model can misjudge a command or follow misleading text in a file. Check the whole command, especially pipelines and scripts. Even a green command can print a secret.

### Choose what to allow

| What you want | How to do it |
| --- | --- |
| Ask for an explanation without running Bash | `clai --question "What does git rebase do?"` Leave `use_tools=false` to keep external tools off. |
| Get instructions from this checkout | `clai --project "How do I run this application?"` grants read-only access for that question up front. CLAI can send excerpts to the provider. Bash and external tools are disabled. |
| Review a single proposal | Set `risk_appetite=0` and run `clai --execute "Show disk usage"`. You can copy or decline it. |
| Work through a task one command at a time | Keep `agent_appetite=0` and `risk_appetite=0`. Try `clai --agent "Build the app and verify the binary"`. You approve result sharing first, then each command. |
| Start recognised tasks automatically but still approve every command | Keep `agent_auto_offer=true` and `risk_appetite=0`. Set `agent_appetite=1` to preauthorise result sharing for automatic and explicit agent tasks. |
| Choose agent mode yourself every time | Set `agent_auto_offer=false`. Explicit `--agent`, `agent` and `/agent` requests still work. |

Run `clai setup` to choose the main provider, command risk level and optional decision provider. For finer control, edit the matching lines in [`~/.config/clai.cfg`](#configuration-reference) and start a new CLAI process. For example, this profile limits automatic context and requires explicit review.

```ini
risk_appetite=0
confirm_dangerous_commands=true
agent_auto_offer=false
agent_appetite=0
share_command_results=false
project_files_enabled=false
agents_enabled=false
skills_enabled=false
use_tools=false
expose_current_dir=false
```

Set `project_files_enabled=true` again to allow the built-in project reader. This setting does not limit which files a Bash command can read. `agents_enabled` controls **AGENTS.md guidance** independently of **agent mode**. The profile still sends your request and saved conversation to the configured provider.

### What goes to the language model

The main model is the one configured with `api` and `model`. Check the endpoint before sharing sensitive information. An optional [decision provider](#intent-routing-and-risk-auditing) receives separate requests, even when your main model runs locally.

| When | What CLAI can send |
| --- | --- |
| A normal model request | Your request, conversation history, prompt instructions, OS and architecture, username, home directory, locale, config and history paths. `expose_current_dir=true` also sends the working directory. Turning it off removes that field, though paths can still appear elsewhere. |
| You enable OpenAI Decisions or System One | Routing sends your current request and whether history exists. Risk review sends your request, the proposed command, its risk label and explanation. This includes agent edits and any final check before approval. |
| Local context is enabled | Applicable [AGENTS.md](#agentsmd-guidance) text, a [skill](#agent-skills) index, active skill instructions and requested references. These can be sent **before any project access prompt**. `skills_auto_activate=false` requires explicit selection. Use `skills_enabled=false` to omit the index too. |
| You grant [project access](#ask-about-a-project) | File names, search matches and text excerpts from the project root for this request. The reader skips hidden files, symlinks and common credential files. Git ignore rules do not control access. |
| A model proposal fails the local syntax check | The proposed command and a Bash diagnostic for one repair attempt. If you filled in placeholders, CLAI uses the original template and a diagnostic for that template or a generic explanation. |
| You enable ordinary result sharing or approve an agent task | The command that ran, including edits and filled values, its edit flag, exit code and the tail of stdout and stderr. See [output limits and history](#history-and-command-result-sharing). |
| You answer `y` to `examine error?` | The command and captured stderr become a new request, even with `share_command_results=false`. This can include up to 256 KiB of stderr. The shorter `result_lines` limit does not apply. |
| You enable [external MCP tools](#hot-loaded-tools) | The provider can receive tool descriptions, arguments and results. Tool servers can receive arguments and contact their own services. They run separately from Bash approvals. Leave `use_tools=false` unless you trust the servers. |

Keep passwords, tokens and private keys out of requests, prompt values, commands and guidance files. CLAI limits the volume of output it shares. It cannot reliably detect or remove secrets. Each model call, including retries and agent steps, may incur charges.

### Command safety workflow

The same checks apply to **each Bash proposal**, including every step of an agent task. CLAI assesses a pipeline or script invocation as one command. It cannot review every instruction inside a script.

1. **Prepare the proposal.** The model returns a Bash command (`cmd`), explanation (`info`), risk level and any missing `variables`. CLAI asks for missing values, shell-quotes substitutions and blocks unresolved placeholders.
2. **Check syntax locally.** CLAI runs Bash in parse-only mode (`bash -n`) with startup hooks disabled. This checks grammar without executing the command. A valid proposal needs no repair call. If the single repair also fails, CLAI stops. The parser cannot verify flags, paths, permissions or intent.
3. **Assess the final command.** CLAI uses the model's risk label and any [independent risk review](#intent-routing-and-risk-auditing) after repairs. An unknown risk on a command is treated as red.
4. **Apply your policy.** CLAI displays the command and explanation. The table shows when it can run automatically. Additional safeguards can still require confirmation or stop execution.

| Proposed risk | `risk_appetite=0` (default) | `risk_appetite=1` | `risk_appetite=2` |
| --- | --- | --- | --- |
| Green · `none` · read-only inspection | Ask | Run | Run |
| Amber · `reversible change` · normally undoable | Ask | Ask | Run |
| Red · `danger zone` · deletion, overwrite, reset or other hard-to-reverse action | Ask | Ask | Ask |

**Red always requires approval.** With the default `confirm_dangerous_commands=true`, CLAI also asks `danger zone command, are you sure? [y/c/N]`. Setting it to `false` removes only this second prompt. Invalid `risk_appetite` values fall back to `0`.

At `execute command? [y/e/c/t/N]`, choose one response.

- `y` or `yes` approves. Both confirmation prompts check the entire response, so `yarn test` cannot grant approval.
- `e` or `edit` lets you replace the command. CLAI checks the new Bash syntax locally. In ordinary mode, submitting the edit can run it under the original risk label without another audit, and a blank edit keeps the original command. Agent edits always require fresh approval.
- `c` or `copy` [copies the command](#copying-commands) and repeats this prompt.
- `t` or `terminal` [returns to your shell](#commands-that-need-a-full-terminal) without running the proposal. If you run it there, CLAI no longer checks it or captures the result.
- Enter or any other answer cancels.

Approved commands run through `bash -o errexit -o pipefail -c`. They inherit terminal input, so you can answer a program's own prompts. Redirected file input is passed through. Without an input file, commands receive EOF. Output streams to the terminal through pipes. On Unix, CLAI gives the command foreground terminal control and restores the terminal afterwards.

### Intent routing and risk auditing

You can [choose OpenAI Decisions or TypeSafe Jev](#openai-decisions-or-typesafe-jev) for two jobs. Both services are off on a fresh installation. When enabled, each decision is a separate API call and may incur charges.

- **Routing** sends the current request and a yes/no indication of whether history exists. It can select an answer, shell instructions, a command proposal, a history reset or an eligible agent task. For example, “show free disk space” needs live data, while “how do I show free disk space?” can use a command example. Explicit modes skip this call.
- **Risk review** sends the request, final proposed command, risk label and explanation after any syntax repair and **before you see the command**. Filled values, edits in agent mode and the optional `--check` command can be shared. Explanations can quote file contents or command output. This applies even with `share_command_results=false`.

The auditor can raise the main model's risk rating. It cannot lower it. A risk decision with confidence below `0.65` forces confirmation. If the chosen service fails, refuses a decision or returns an invalid answer, CLAI stops the request. It does not switch services or silently skip the review.

For a request routed to execution or selected with `--execute`, CLAI retries once if the provider omits the command. It also retries a missing shell example when the router selects how-to guidance. If the retry fails, CLAI shows any clarification or blocker.

### Agent mode safeguards

Even with `agent_appetite=1` and `risk_appetite=2`, a task can run green and amber steps automatically but must pause before a red step. For example, CLAI might run an amber build, then ask before deleting an old build directory labelled red.

- **One task at a time.** An explicit agent request asks before contacting the model by default. An automatic offer follows the initial routing decision. CLAI discards any command in that decision. Only `agent_appetite=1` skips task consent. Project reads still require separate permission. External MCP calls are disabled during the task.
- **Every command is checked.** Each step starts a fresh Bash process in the original directory. Edits get another syntax check and, when configured, another audit. Without a separate auditor, an edited agent command is treated as red. The next step sees the approved edit and its final risk.
- **Your final check always requires approval.** Neither appetite setting can authorise `--check`. If enabled, the decision provider receives the check for risk review before approval. An audit error blocks the check. Without an auditor or with low confidence, CLAI uses red-command approval because there is no risk label from the main model. The usual `confirm_dangerous_commands` setting controls the second prompt.
- **Action limit.** Each command proposal, syntax repair and individual tool call counts towards `agent_max_actions`. CLAI can spend one action checking for a missed initial file read. A file tool name in the command field cannot grant a read. At the limit CLAI requests a summary with tools and execution disabled. It blocks duplicate reads between commands and requires approval for repeated commands without new evidence.
- **Recursion checks.** Agent mode rejects direct calls to CLAI in Bash command positions. Before execution, Linux and macOS register a temporary file lock and Windows registers a named event. This lets ordinary and agent requests detect a live CLAI ancestor, even with a renamed binary or cleared environment. Registration failure blocks execution. Detection depends on the operating system exposing the parent processes.
- **Stopping.** Declining, handing off to the shell or pressing Ctrl+C ends the task. On Unix, Ctrl+C gives the foreground group 500 ms to clean up before SIGTERM and another 250 ms before SIGKILL. Detached processes may survive. Stopping cannot undo changes already made.

### History and command-result sharing

CLAI saves the conversation locally and can include it in later requests, even in a different project or after changing providers. **Turning off result sharing does not erase past results or stop conversation history.**

| Workflow | What is shared and saved |
| --- | --- |
| Ordinary command, `share_command_results=false` (default) | CLAI saves the request and proposal, including filled values, even when declined. An edit can be saved for `clai copy`. CLAI skips automatic output sharing. Choosing `examine error` is a separate request. |
| Ordinary command, `share_command_results=true` | CLAI saves bounded results from successful and failed commands. It requests and saves a separate interpretation with tools and execution disabled. A terminal handoff skips interpretation. |
| [Agent task](#run-a-multi-step-task) | Agent consent allows bounded results to inform the next step regardless of `share_command_results`. Only the request and final answer enter saved history. The answer may quote files, commands or output. CLAI keeps the [final check](#verify-an-agent-task-with-your-own-command), its output and its verdict out of the main model's requests and CLAI history. Your shell may still record the command line. |
| File and tool calls | Raw project reads, expanded guidance and skill reference text stay out of saved history. Ordinary external MCP calls and results can persist. Answers may quote any of these sources. |

The terminal shows live stdout and stderr. CLAI captures up to the last 256 KiB of each. For interpretation and agent steps it sends the last `result_lines` lines (default `20`), capped at **64 KiB per stream**. A single long line is capped too.

Inspect the current settings and conversation locally. Verbose history can reveal sensitive output on screen.

```bash
clai context show
clai --show-results-sharing
clai --show-history
clai --show-history --verbose
```

Use `clai --toggle-results-sharing` to change ordinary sharing. Use `clai --clear-history` to delete the selected local history file. This leaves your config, provider records, shell history and clipboard untouched.

On exit, CLAI keeps up to `max_history_turns` user turns (default `10`, minimum `1`). A running interactive session can still use earlier turns. To separate projects, use a distinct [history path](#path-overrides) for each. For example, in Bash or zsh, use the same path for each request in the Harbour project.

```bash
CLAI_HISTORY="$HOME/.local/state/clai/harbour.json" clai --project "How do I run Harbour?"
```

The config holds your credentials. CLAI saves history in a separate JSON file. Both are plain text. On Unix, CLAI writes these files with mode `0600` and creates private state directories. Protect both locations and check your provider's own retention settings.

## Copying commands

Use `c` at an execution or shell-handoff prompt. The execution prompt stays open after copying. The handoff prompt returns you to your shell after copying. After a one-shot request, run `clai copy`. In an interactive CLAI session, enter `/copy`. Copying works locally without an API key.

Long commands can wrap across lines. The preview can also omit zero-width characters used in Persian text and some emoji. CLAI copies the original command, including those characters. If a filename looks different, paste the command into an editor and check it before running it.

Copy uses the latest recorded request, including an edited command, a command that ran with result sharing off, a declined proposal, or a shell example from an advice-only reply. For Markdown advice with several tagged shell code blocks, it uses the last shell block. A prose-only request leaves nothing to copy.

During an agent task, use `c` at the approval prompt to copy a particular step. After the task, `clai copy` can copy a shell example from the final summary. Intermediate commands stay out of saved history.

CLAI uses the local clipboard when available through `pbcopy` on macOS, PowerShell on Windows or WSL, `wl-copy` on Wayland, and `xclip` or `xsel` on X11. Over SSH, or when a local helper is unavailable, it can send an OSC 52 clipboard request to the visible terminal. Terminal and tmux settings determine whether that request reaches your clipboard.

## Commands that need a full terminal

CLAI captures command output through pipes. It supports ordinary input prompts, but it cannot provide the full terminal interface required by applications such as `tmux attach`, screen editors and interactive process monitors.

CLAI handles this in two ways:

```text
Recognized interactive command ────────────────┐
                                               ▼
Other command → run once → terminal error → offer shell handoff
                                               │
                                  c: copy and exit CLAI
                                  t: exit CLAI with the command
                                  N: cancel handoff
```

Before execution, a conservative local check recognizes simple interactive invocations of tmux, screen, vi/vim/nvim, nano, emacs, less/more, top/htop/btop and watch. Clear batch or inspection forms such as `tmux list-sessions`, `tmux new-session -d` (including bundled flags such as `-dA`), `screen -ls`, `top -b` and `nvim --headless` continue through normal execution. Recognized interactive commands receive a handoff prompt even when `risk_appetite` would normally allow automatic execution.

For other commands, CLAI checks failed stdout/stderr for specific terminal diagnostics such as `not a terminal`, `not a tty`, and `Inappropriate ioctl for device`. It then offers the same handoff instead of asking the model to repair the error. The command is never retried automatically: earlier steps of a compound command may already have completed, so review the whole command before running it again. Detection is best-effort; unfamiliar syntax, localized diagnostics, and programs that hang or exit successfully without a usable screen may not be detected. You can choose `t` at any ordinary command confirmation to request a handoff yourself; use `risk_appetite=0` to see that confirmation for every command.

Selecting `t` returns control to your shell, including from a CLAI interactive session. What happens next depends on the integration:

| Shell | Handoff behavior |
| --- | --- |
| zsh with current integration | The command appears in the next editable prompt. Review it, then press Enter to run it. |
| Bash with current integration | Press Up to retrieve the command from shell history, review it, then press Enter. Bash does not automatically prefill its next prompt. |
| PowerShell, other shells, or no integration | CLAI displays a copyable command and exits. Run it directly in Bash, which is CLAI's command language. |

If the handoff prompt reaches EOF without an answer, CLAI also displays the copyable command and exits; it does not queue a command without a selection.

To enable or refresh the integration, evaluate the output of the updated executable in your current shell and save the same line in your shell profile:

```bash
# Bash
eval "$(clai shell-init bash)"
```

```zsh
# zsh
eval "$(clai shell-init zsh)"
```

An alias installed by `clai setup` also receives the current integration when you rerun setup and reload its profile. Older saved integration blocks must be refreshed after upgrading. Handoff preparation requires an interactive shell with terminal input/output; redirected output uses the copyable fallback.

The integrated handoff uses a private temporary directory for each invocation, creates the command file without overwriting existing files, and removes it afterward. Wrappers consume the file only when CLAI explicitly signals a successfully prepared handoff for the current invocation. Files from ordinary runs, cancellations and failed writes are ignored, and the private handoff path is not passed to executed commands or MCP servers. Handed-off commands run through `bash -o errexit -o pipefail -c '…'` to preserve CLAI's Bash semantics in zsh; the wrapper never evaluates the returned text. Multiline commands, control characters and commands exceeding 64 KiB use the copyable fallback. Shell history follows your shell's usual persistence settings. Execution after you press Enter happens outside CLAI's approval, output capture and result-sharing flow.

## Providers

CLAI selects its native adapter from the configured `api` URL:

| Provider | Typical endpoint | Authentication and behavior |
| --- | --- | --- |
| OpenAI Chat Completions | `https://api.openai.com/v1/chat/completions` | Bearer token. Supports native JSON Schema and local tool calls on compatible models. Sol and Astra require Responses for tools. |
| OpenAI Responses | `https://api.openai.com/v1/responses` | Bearer token; supports native JSON Schema, reasoning effort, and local tool calls through the Responses API. |
| OpenAI-compatible | Provider-specific Chat Completions URL | Bearer token; uses the OpenAI-compatible message and tool format. |
| Ollama | `http://localhost:11434/api/chat` | Uses the configured model, disables streaming, and supports Ollama tool-call responses. Keep `key` non-empty even if the service ignores it. |
| Anthropic | `https://api.anthropic.com/v1/messages` | Uses `x-api-key` and the Messages payload. Local CLAI tools are not sent. |
| Gemini | A `generativelanguage.googleapis.com` `generateContent` URL | Uses `x-goog-api-key`; the configured model replaces the model segment in the request URL. Local CLAI tools are not sent. |

Provider detection is URL-based. Use `/v1/responses` for OpenAI models that require or work best with the Responses API. Other URLs use the generic OpenAI-compatible adapter, so use a Chat Completions-compatible endpoint and model unless the provider explicitly implements the Responses request and response shape.

When `json_mode=true`, CLAI requests provider-enforced structured JSON:

- OpenAI Chat Completions uses JSON Schema through `response_format`.
- OpenAI Responses uses JSON Schema through `text.format`.
- Generic OpenAI-compatible endpoints request a JSON object.
- Ollama sends `format: "json"`.
- Anthropic uses structured output configuration.
- Gemini uses a JSON response schema.

For recognised OpenAI reasoning models, CLAI sends `reasoning` as `reasoning.effort` on Responses and `reasoning_effort` on Chat Completions. Generic compatible completion endpoints receive the configured value directly. For Ollama, any non-empty `reasoning` value enables `think: true` and also requests JSON output.

### Optional temperature

If a model reports `Unsupported value: 'temperature'`, clear the value in `~/.config/clai.cfg` and start CLAI again. Keep the line as a reminder or remove it entirely.

```ini
temp=
```

| Setting | What CLAI sends |
| --- | --- |
| `temp=` or no `temp` line | Omits `temperature` so the provider chooses its default. New configs use this setting. |
| `temp=0` | Sends the number `0` on models that support temperature. |
| `temp=0.1` | Requests the previous CLAI default on models that support it. Existing values are preserved on upgrade. |

This applies across all providers. CLAI also omits temperature for known reasoning models on OpenAI Responses and for GPT-6 Luna on Chat Completions when reasoning is enabled.

**Upgrading from v2.4.8** — That version sends `0.1` when `temp` is blank or missing. If the error says only the default value of `1` is supported, try `temp=1` until you upgrade.

### GPT-6.2 Sol and Astra

For project reads, skill references and external tools, keep your existing API key and set these lines in `~/.config/clai.cfg`. Use `model=gpt-6.2-astra` for Astra.

```ini
api=https://api.openai.com/v1/responses
model=gpt-6.2-sol
temp=
reasoning=low
```

On the official OpenAI API, CLAI automatically omits temperature for both models, even if your old config still has `temp=0.1`. You can leave `reasoning=` blank for the model default. CLAI maps older `none` and `minimal` settings to `low`, following [OpenAI’s migration guide](https://developers.openai.com/api/docs/guides/latest-model?model=gpt-6.2-astra).

Chat Completions still works for conversation and Bash proposals. These models require Responses for tool calls. CLAI keeps your chosen endpoint and leaves prior tool exchanges out of Chat Completions requests without changing saved history. OpenAI-compatible services keep their own settings.

### Other provider examples

An OpenAI Responses configuration for GPT-5.2 looks like this.

```ini
key=sk-...
api=https://api.openai.com/v1/responses
model=gpt-5.2
json_mode=true
reasoning=medium
```

Example Ollama configuration:

```ini
key=ollama
api=http://localhost:11434/api/chat
model=gemma4:latest
json_mode=true
temp=0.1
reasoning=true
```

### OpenAI Decisions or TypeSafe Jev

Your main provider still writes the answers and proposes commands. Choose one optional service to [route requests and review commands](#intent-routing-and-risk-auditing).

#### Switch an existing install to OpenAI Decisions

1. Run `clai setup` in a terminal. Press Enter four times to keep your main key, endpoint, model and risk appetite.
2. At **Decision provider**, type `1` and press Enter. CLAI uses a saved separate OpenAI key first, then your main key if it connects directly to `https://api.openai.com`. Otherwise, enter an OpenAI key at the hidden prompt. A blank key takes you back to the menu.
3. Press Enter to keep or skip the optional command alias. Run `clai config show` to check the risk auditor, decision model and key source offline.

For example, an existing Jev user with OpenAI as the main provider sees this choice.

```text
  0  Off · keep saved keys
  1  OpenAI Decisions · gpt-6-luna · api.openai.com · main OpenAI key
  2  TypeSafe Jev · jev-latest · api.typesafe.ai · saved Jev key

› Decision provider [2]: 1
```

The number in brackets is the current choice. Press Enter to keep it. Choose `2` to switch back to Jev or `0` to turn off both services. CLAI keeps saved keys and custom Jev settings when you switch. Setup displays the destination and hides the keys. Enabling a service sends it requests and command details for review and can incur additional API charges.

#### Configure the service in a file

When setup reads piped input, it skips the decision menu to preserve the prompt order for scripts. To enable **OpenAI Decisions** with the official OpenAI HTTPS endpoint, set one line in your CLAI config.

```ini
decision_provider=openai
```

CLAI reuses your existing `key` unless you have saved a separate `openai_decisions_key`, which takes precedence. Keep your usual `api` and `model`. The [Decisions API](https://developers.openai.com/api/docs/guides/decisions) uses its own endpoint (`https://api.openai.com/v1/decisions`) and model (`gpt-6-luna`), even when the main model is different.

**With another provider**, including Ollama or an OpenAI-compatible gateway, supply a separate OpenAI key. This also lets you override the main OpenAI key for decision calls.

```ini
decision_provider=openai
openai_decisions_key=sk-...
```

CLAI only reuses the main key on the official OpenAI HTTPS origin. It never uses `system_one_key` for OpenAI Decisions. A missing required key blocks model requests. You can still inspect the settings with `clai config show` or use `clai setup` to supply the missing key or change providers.

Existing System One configurations keep working without edits. To switch back to **TypeSafe Jev**, use the following settings.

```ini
decision_provider=system_one
system_one_key=ts-...
system_one_api=https://api.typesafe.ai/v1/systemone
system_one_model=jev-latest
```

**Turn off both services** with `decision_provider=off` to keep the saved keys for later. Restart CLAI after editing the file. Run `clai config show` to check the active auditor and, for OpenAI Decisions, the model and key source. This inspection works offline and hides the keys.

## Local context quickstart

This walkthrough uses the portable OpenAI CLI example. Install a CLAI build containing this feature first; `clai skills --help` should display the local context commands. Provider setup is only needed when making a model request, not for inspecting guidance or skills.

1. **Add project preferences.** Create `AGENTS.md` at your repository root, for example:

   ```markdown
   # Project guidance
   Prefer concise explanations and show commands before running them.
   Use the project's documented development and test commands.
   ```

   Add more specific guidance in a nested directory when needed. Invoke CLAI from that directory to apply its instructions. Use `clai context show` to check the chain before making a request.

2. **Choose a skill scope.** Use `~/.agents/skills/` for skills shared across projects, or `<project>/.agents/skills/` for a project's skills. A nested project's `.agents/skills/` applies only when invoking CLAI from that directory or below it. Existing skills in these locations are discovered automatically.

3. **Install a whole skill folder.** For a first installation of the bundled example, run from a CLAI source checkout with no existing `openai-cli` destination folder:

   Bash/zsh:

   ```bash
   mkdir -p "$HOME/.agents/skills"
   cp -R examples/skills/openai-cli "$HOME/.agents/skills/"
   ```

   PowerShell:

   ```powershell
   $skillRoot = Join-Path $HOME '.agents/skills'
   New-Item -ItemType Directory -Path $skillRoot -Force | Out-Null
   Copy-Item -LiteralPath ./examples/skills/openai-cli -Destination $skillRoot -Recurse
   ```

   Copy the whole folder, including `references/`, rather than just `SKILL.md`. To keep the skill project-local, use the project's `.agents/skills/` as the destination instead. No CLAI-specific package installation is needed.

4. **Inspect before using it.** These commands do not call a provider:

   ```bash
   clai skills list
   clai skills show openai-cli
   clai skills show openai-cli --body
   clai skills list --all
   clai context show
   ```

   `show` prints the selected source path. Use `clai skills validate <that-path>` to check an installed skill, or `clai skills validate examples/skills/openai-cli` to check the bundled source. `list --all` explains invalid or shadowed copies. `--body` and `context show --verbose` deliberately display document contents.

5. **Make a request.** After `clai setup` if needed, try either local automatic matching or explicit selection:

   ```bash
   clai list the OpenAI API models I have access to
   clai --skill openai-cli list my available OpenAI models
   clai --question --skill openai-cli explain how to list models
   ```

   An activation line such as `skill: openai-cli (local relevance match)` identifies the skill in use. CLAI can then propose `openai models list` through its normal review flow. The separate `openai` executable and its credentials must already be configured to execute that command. A request such as `clai list the files in this directory` does not activate this skill.

6. **Use or change skills interactively.** Start `clai`, then enter:

   ```text
   /skills list
   /skills use openai-cli
   list my available OpenAI models
   /skills off
   /context show
   exit
   ```

   Explicit selections last for that session. `/skills off` clears them and disables automatic activation for the rest of the session, until `/skills use` selects a skill again. Edit files and make another request to pick up changes; `/skills reload` also performs a fresh scan. Set `skills_auto_activate=false` for explicit-only selection, `skills_enabled=false` to disable skills, or `agents_enabled=false` to disable AGENTS guidance.

If a skill is missing, inspect `clai skills list --all`, its filename/frontmatter, the current working directory and the search limits below. If a skill is listed but not selected automatically, improve its description or use `--skill`. If references are unavailable, the main instructions still work; check the provider's tool-calling support and the documentation path rules. External MCP does not need to be enabled for skill references.

## AGENTS.md guidance

CLAI discovers [AGENTS.md](https://agents.md/) instructions locally on every request:

1. `<os.UserConfigDir()>/clai/AGENTS.md` for global preferences (`~/.config/clai/AGENTS.md` on typical Linux systems).
2. The nearest Git project root, recognized by either a `.git` directory or a worktree `.git` file.
3. Each directory from that root down to the invocation's current directory.

Without a Git root, only the current directory supplies project guidance. Siblings, descendants and ancestors above the root are not searched. In each applicable directory, the first non-empty valid `AGENTS.override.md` or `AGENTS.md` is used, in that order. Closer project documents take precedence within the guidance layer; skills supplement those instructions. The user's request remains the task, and CLAI's built-in JSON contract, tool restrictions and approval rules retain priority.

Inspect the chain without a provider key:

```bash
clai context show
clai context show --verbose
```

Default inspection shows paths, scopes, byte counts and diagnostics. `--verbose` displays file contents. UTF-8 files exceeding a per-file or aggregate budget are omitted with a warning. Existing documents are refreshed on the next request, including in interactive sessions.

## Agent Skills

CLAI reads the published [Agent Skills format](https://agentskills.io/specification). Skills live in directories containing YAML-frontmatter `SKILL.md` files:

```text
~/.agents/skills/<name>/SKILL.md
<project-root>/.agents/skills/<name>/SKILL.md
<applicable-nested-directory>/.agents/skills/<name>/SKILL.md
```

Collections may also use grouping folders:

```text
.agents/skills/
├── openai-cli/                     # direct skill
│   ├── SKILL.md
│   └── references/commands.md     # read only on demand
└── api-tools/                      # organizational group, no SKILL.md
    └── model-inspection/           # grouped skill
        └── SKILL.md                # name: model-inspection
```

Discovery walks each collection breadth-first with sorted directory names. It skips hidden folders and `node_modules`, and stops descending once a directory contains `SKILL.md`, so a bundle's examples, scripts and references cannot become accidental skills. Grouping folders do not change a skill's name: select the leaf skill as `--skill model-inspection`.

The nearest valid project skill wins when names overlap, followed by project-root and user skills. Within one collection, the first valid copy in breadth-first, name-sorted traversal wins: direct children are considered before grouped copies. `skills list --all` shows shadowed paths. Higher-priority roots are scanned first so user collections cannot exhaust the discovery budget before project overrides. Files in unrelated repositories are not searched. No CLAI-specific installation or copy is needed for skills already in these locations; `~/.codex` and `~/.claude` are not fallback roots.

Discovery reads only YAML metadata. Names must match their directory, use 1–64 lowercase ASCII letters/digits with single intervening hyphens, and descriptions must contain 1–1024 characters. Standard optional fields are accepted; unknown optional fields are ignored. `allowed-tools` is metadata and grants no permissions. Only selected skills' Markdown bodies enter the request. The metadata index is bounded separately and shortens descriptions before omitting entries.

Selection uses local name/description matching, without embeddings or an extra model call. Casual topic mentions do not suffice; tied matches produce a diagnostic directing you to explicit selection. Up to two skills activate automatically by default. Explicit selection takes precedence and can name up to eight skills:

```bash
clai skills list
clai skills list --all
clai skills show openai-cli
clai skills show openai-cli --body
clai skills validate examples/skills/openai-cli
clai skills reload
clai --skill openai-cli list my available OpenAI models
clai --question --skill openai-cli explain how to list models
```

All inspection commands work without a provider key. `list --all` includes invalid and shadowed sources. `validate` checks UTF-8 text and frontmatter within a 1 MiB file limit. `reload` rebuilds discovery; normal requests also rescan, so file changes do not require restarting CLAI. Interactive equivalents include `/skills list`, `/skills use openai-cli`, `/skills off` and `/context show`. Selections and deactivation are session-local. Activation prints `skill: <name>` with its selection reason; set `skills_quiet=true` to suppress routine notices.

### On-demand references and boundaries

With a tool-capable provider, an active skill with eligible documentation exposes `clai_read_skill_reference({"skill":"name","path":"references/guide.md"})`. This read-only internal tool works with `use_tools=false`; it does not enable external MCP tools. Providers without tool calling still receive the selected skill's main instructions and display a notice when references are unavailable.

Eligible references are `.md`, `.txt`, `.rst` and `.adoc` files at the skill root (except `SKILL.md`) or within `references/`. Scripts, assets, hidden files and arbitrary filesystem paths are excluded. Only paths listed at activation can be read. Absolute/drive/UNC paths, traversal, escaping symlinks and non-regular files are rejected. Active skill directories are pinned for the request; repeated reference reads use request-local cached text. Oversized files are rejected with a diagnostic, never executed.

Discovery is limited to six directory levels below each collection root, 2,000 scheduled directories and 512 candidate skills, with at most 512 entries in each scanned directory. Cycles and duplicate directory aliases are skipped; limit and traversal diagnostics are visible. Reference listings allow 32 paths, four nested levels and 256 examined entries; a reference subdirectory with over 128 entries is omitted. Each request permits eight reference calls. YAML frontmatter is capped at 8 KiB. Relative symlinks are accepted only within the applicable allowed root: global configuration directory for AGENTS, project root for project AGENTS, the selected skills collection for skill discovery, or the active skill directory for references. Collection roots must themselves resolve within the home/project scope. Absolute symlinks are unsupported even when their apparent target is inside a permitted root. These are deliberate compatibility limits.

Applicable guidance, the bounded skill metadata index, activated instructions and requested references are sent to the configured response provider. They are untrusted content and cannot change CLAI configuration, execute scripts, grant tool permissions, or bypass command review. CLAI does not attach these documents to intent or risk requests. A proposed command or its explanation may still quote them. Expanded instruction documents are not stored in history, and reference results are redacted before history is saved; model answers and user messages retain normal history behavior. Only use local instructions you are willing to share with that provider.

### OpenAI CLI example

[examples/skills/openai-cli](examples/skills/openai-cli) is a portable, optional example. Copy that entire directory into a discovered `.agents/skills` directory to try it; it is not installed automatically. Its basic model-list command is verified against the [official CLI reference](https://developers.openai.com/api/reference/cli/resources/models/methods/list), and its bundled reference links to version-aware documentation without fixed model IDs or credentials.

With that skill installed, `clai list the OpenAI API models I have access to` activates `openai-cli` and can propose `openai models list` through the normal approval flow. `clai --skill openai-cli ...` forces selection. `clai list the files in this directory` does not activate it.

## Configuration reference

CLAI creates `~/.config/clai.cfg` on first use. It uses the established CLAI `key=value` format. The config path must be a regular file rather than a directory or symbolic link; CLAI enforces mode `0600` before reading it.

| Key | Default | Purpose |
| --- | --- | --- |
| `key` | empty | Provider credential. It must be non-empty before a request is made. |
| `hi_contrast` | `false` | Use the terminal's default text color for prose and disable colored italic notices. |
| `markdown` | `true` | Format response prose as Markdown on terminal output. Set `false` to show the original Markdown. |
| `expose_current_dir` | `true` | Include the current working directory in model context. |
| `max_history_turns` | `10` | Maximum number of user turns retained in persisted history. |
| `api` | `https://api.openai.com/v1/chat/completions` | Provider endpoint used for requests and adapter detection. |
| `model` | `gpt-6-luna` | Model sent to the provider. |
| `json_mode` | `false` | Ask the provider to enforce CLAI's structured response schema. |
| `temp` | empty | [Optional sampling temperature](#optional-temperature). A missing or blank value uses the provider default. Zero is explicit. Invalid non-empty values fall back to `0.1`. |
| `tokens` | `500` | Maximum requested output tokens. Invalid or non-positive values fall back to `500`. |
| `reasoning` | empty | Optional reasoning-effort value; provider behavior is described above. |
| `decision_provider` | `system_one` | [Select the router and auditor](#openai-decisions-or-typesafe-jev). `system_one` uses Jev when configured. `openai` selects Decisions. `off` disables both. |
| `openai_decisions_key` | empty | Overrides `key` for OpenAI Decisions only. Required when the main endpoint is outside the official OpenAI HTTPS origin. |
| `system_one_key` | empty | Separate Jev credential. Leave blank to keep System One disabled. |
| `system_one_api` | `https://api.typesafe.ai/v1/systemone` | System One-compatible HTTPS evaluation endpoint. Used only when key, API, and model are all present. Redirects must remain on the configured HTTPS origin (same host and port). |
| `system_one_model` | `jev-latest` | System One model used for typed judgments. |
| `use_tools` | `false` | Enable external MCP discovery and invocation. Internal project and skill readers operate independently. |
| `project_files_enabled` | `true` | Allow CLAI to request permission to read project files and accept `--project` for one question. |
| `agent_auto_offer` | `true` | Recognise multi-step actions in ordinary terminal requests. Set to `false` for explicit agent requests only. |
| `agent_appetite` | `0` | `0` asks before starting agent mode and sharing task results. `1` preauthorises both. Other values fall back to `0`. Command risk policy and file permissions still apply. |
| `agent_max_actions` | `10` | Maximum actions per agent task. Accepts integers from 1 to 50. Missing or invalid settings fall back to 10. |
| `share_command_results` | `false` | Send bounded results from ordinary commands for interpretation and retain them for later context. Agent mode uses its own sharing policy. |
| `result_lines` | `20` | Recent lines per stdout and stderr stream for ordinary result sharing and agent steps. Each stream is capped at 64 KiB. |
| `confirm_dangerous_commands` | `true` | Require a second confirmation for danger-zone commands. |
| `risk_appetite` | `0` | Automatic execution policy from `0` through `2`; invalid values fall back to `0`. |
| `exec_query` | empty | Replace the built-in command-generation guidance when set. |
| `question_query` | empty | Replace answer-only guidance for `clai --question <question>` or requests routed as questions by a decision provider. Ordinary requests without a decision provider use `exec_query`, regardless of punctuation. |
| `error_query` | empty | Replace the built-in error-recovery guidance when set. |
| `agents_enabled` | `true` | Discover applicable AGENTS guidance. |
| `agents_max_bytes` | `32768` | Aggregate guidance bytes; capped at 4 MiB. |
| `agents_file_max_bytes` | `16384` | Per-file guidance bytes; capped at 1 MiB. |
| `skills_enabled` | `true` | Discover and activate local Agent Skills. |
| `skills_auto_activate` | `true` | Allow deterministic local relevance matching. |
| `skills_max_index_chars` | `8000` | Serialized metadata index characters; capped at 65,536. |
| `skills_max_active` | `2` | Automatically selected skills, from 0 through 8. Explicit selections can still activate up to eight. |
| `skills_file_max_bytes` | `24576` | Per-selected-SKILL.md bytes, including frontmatter; capped at 1 MiB. |
| `skills_reference_max_bytes` | `16384` | Per-reference text bytes, capped at 16 KiB. Tool results also retain the registry's 32 KiB serialized-result limit. |
| `skills_quiet` | `false` | Suppress routine skill activation/reference notices. Warnings remain visible. |

Re-run `clai setup` to change the main credential, endpoint, model, risk appetite or decision provider. Edit the file directly to replace an existing decision key or change other settings.

### Path overrides

The default paths are:

| Data | Default path | Override |
| --- | --- | --- |
| Configuration | `~/.config/clai.cfg` | `CLAI_CONFIG` |
| History | `${XDG_STATE_HOME:-$HOME/.local/state}/clai/history_com.json` | `CLAI_HISTORY` |

Path overrides are useful for tests or separate profiles:

```bash
export CLAI_CONFIG=/tmp/clai-profile/config.cfg
export CLAI_HISTORY=/tmp/clai-profile/history.json
```

## Hot-loaded tools

CLAI loads tools from independent [Model Context Protocol](https://modelcontextprotocol.io/) servers at runtime. A tool server is a separate executable, can live in its own repository, and does not require an import, registry edit, CLAI branch, or CLAI rebuild. CLAI uses the official [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) over stdin/stdout.

External tools are disabled by default. Opt in by editing `~/.config/clai.cfg`:

```ini
use_tools=true
```

When `use_tools=false`, ordinary and interactive requests do not scan MCP manifests, load cached MCP definitions, start tool servers, expose external tool schemas, or execute external tools. The explicit `clai tools list|reload` and interactive `/tools list|reload` management commands remain available for inspecting and developing installed tools, but those tools are not exposed to normal requests until enabled. The separate, read-only [skill reference reader](#agent-skills) can operate with external tools disabled.

CLAI scans `${XDG_CONFIG_HOME:-$HOME/.config}/clai/tools.d/*.json`. Set `CLAI_TOOLS_DIR` to override that location. Tool definitions are cached in a private `.tool-cache` file in that directory, so an unchanged server does not start merely to advertise its tools. The server process starts lazily only if the model actually calls one of its tools, then remains available for the rest of that CLAI process.

The first request after installing or changing a manifest or executable must discover that server's definitions. Executable contents—not only timestamps and file sizes—participate in cache invalidation. CLAI discovers all new or stale servers concurrently and refreshes the cache. Interactive sessions check for those changes before each request. Normal requests through providers without tool-call support skip external-tool loading entirely.

These commands are also available:

```bash
clai tools list
clai tools reload
```

Inside an interactive session, use `/tools list` or `/tools reload`. `tools list` uses valid cached definitions and discovers only new or changed servers. `tools reload` deliberately starts every enabled server and rediscovers all definitions, which is useful while developing a plugin.

Each server's ID namespaces its tools. A server with ID `wikipedia` and MCP tool `lookup` is exposed to the LLM as `wikipedia__lookup`, preventing collisions between independently maintained plugins. Broken manifests and servers produce warnings and are omitted without disabling healthy plugins.

Tool calls are available through supported OpenAI models and endpoints, generic OpenAI-compatible endpoints and Ollama. [GPT-6.2 Sol and Astra](#gpt-62-sol-and-astra) require Responses for tool calls. Anthropic and Gemini requests do not yet include CLAI tool definitions.

### Install the Wikipedia tutorial

[`examples/wikipedia/main.go`](examples/wikipedia/main.go) is a complete standalone Go MCP server. It searches Wikipedia, retrieves the best matching introductory plain-text extract, and returns structured title, summary, language, and source URL fields. Its [`wikipedia.json`](examples/wikipedia/wikipedia.json) manifest is deliberately copyable.

Install it independently of the CLAI binary:

```bash
make install-wikipedia
clai tools list
```

The target builds the server as `~/.config/clai/tools.d/wikipedia` and installs its private manifest beside it. CLAI will then report successful calls without exposing raw arguments:

```text
Used the Wikipedia tool with query "Margaret Thatcher".
```

### Create a separately versioned Go tool

Start a new repository rather than adding the tool to CLAI:

```bash
mkdir my-clai-tool
cd my-clai-tool
git init
go mod init example.com/my-clai-tool
go get github.com/modelcontextprotocol/go-sdk/mcp
```

The essential server shape is:

```go
package main

import (
	"context"
	"errors"
	"io"
	"log"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Arguments struct {
	Query string `json:"query" jsonschema:"topic to find"`
}

type Result struct {
	Answer string `json:"answer"`
	Source string `json:"source"`
}

func lookup(_ context.Context, _ *mcp.CallToolRequest, input Arguments) (*mcp.CallToolResult, Result, error) {
	return nil, Result{Answer: "...", Source: "https://example.com/..."}, nil
}

func main() {
	server := mcp.NewServer(&mcp.Implementation{Name: "my-service", Version: "1.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "lookup",
		Title:       "My Service",
		Description: "Look up information using My Service.",
	}, lookup)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil &&
		!errors.Is(err, io.EOF) && !strings.Contains(err.Error(), "server is closing: EOF") {
		log.Print(err)
	}
}
```

MCP derives the JSON input and output schemas from the typed structs. Keep stdout exclusively for MCP messages; write diagnostics to stderr. Unit-test API behaviour with an injected HTTP client, as the Wikipedia example does.

Build the executable, place it anywhere you control, and add a manifest under `tools.d`:

```json
{
  "id": "my_service",
  "command": "/home/alice/.local/bin/my-clai-tool",
  "capabilities": ["network-read"],
  "safe_arguments": {
    "lookup": ["query"]
  },
  "timeout_seconds": 20
}
```

`command` may be absolute or relative to the manifest. Manifests must be regular files that are not group- or world-writable. Commands must be executable regular files and must not be group- or world-writable.

| Manifest field | Purpose |
| --- | --- |
| `id` | Required server namespace of up to 32 letters, digits, `_`, or `-`. |
| `command` | Required absolute executable path or path relative to the manifest. |
| `args` | Optional fixed command arguments. |
| `environment` | Environment-variable names explicitly inherited from CLAI. |
| `capabilities` | Descriptive `network-read`, `local-read`, or `local-write` metadata; it is not an OS sandbox. |
| `safe_arguments` | Per-tool string arguments that may appear in invocation notices. |
| `timeout_seconds` | Startup, discovery, and per-call timeout from 1 to 300 seconds; defaults to 15. |
| `enabled` | Optional boolean; defaults to `true`. |

`safe_arguments` controls which string arguments CLAI may show in an invocation notice. Omit it for tools whose arguments may be sensitive. CLAI never displays raw arguments automatically.

Commit the tool's source, tests, `go.mod`, `go.sum`, README, and an example manifest to its own repository. Publish binaries or let users install with `go install`; only the local manifest and executable belong on the CLAI machine.

### Use third-party API keys safely

External servers inherit no environment variables by default. A manifest allowlists names whose current values CLAI may pass to that process:

```json
{
  "id": "web_crawler",
  "command": "/home/alice/.local/bin/my-crawler",
  "environment": ["SPECIAL_CRAWLER_API_KEY"],
  "capabilities": ["network-read"],
  "timeout_seconds": 30
}
```

The Go server reads it normally:

```go
apiKey := os.Getenv("SPECIAL_CRAWLER_API_KEY")
```

Store only the variable name in Git. Supply its value through the shell, systemd, a container secret, or another secret manager. Do not include keys in the MCP schema, invocation summaries, results, logs, URLs, or returned errors.

External servers run with the invoking user's authority and must be treated as trusted executable code. CLAI restricts their inherited environment, enforces manifest and executable permissions, bounds each discovery and call by the manifest timeout, limits encoded results to 32 KiB, and closes started subprocesses on reload or exit. The private definition cache contains schemas and descriptions only; it does not contain environment values, tool results, or API keys.

> [!CAUTION]
> Tool results are added to the conversation and may be sent to the configured model provider. Bound server-side network response sizes, return only necessary fields, include source URLs, and treat retrieved page content as untrusted data that may contain prompt injection.

## Architecture

CLAI keeps orchestration separate from operating-system and provider boundaries:

| Package | Responsibility |
| --- | --- |
| `cmd/clai` | Cobra entry point, signals, help, version, and shell initialization. |
| `internal/app` | Session orchestration, prompts, structured replies, variables, risk decisions, and error recovery. |
| `internal/config` | `key=value` configuration, defaults, validation, and atomic private writes. |
| `internal/history` | JSON history, retention, rendering, clearing, and atomic persistence. |
| `internal/model` | Shared typed messages, tool calls, replies, risks, and command results. |
| `internal/provider` | Native HTTP payloads, authentication, response parsing, and provider-specific structured output. |
| `internal/systemone` | OpenAI Decisions and TypeSafe Jev clients for intent routing and command risk review. |
| `internal/projectfiles` | Bounded project listings, text search, line-range reads and file exclusions. |
| `internal/runner` | Context-aware Bash execution, live output, capture, and result truncation. |
| `internal/ui` | Inline terminal styling, prompts, secret input, setup, confirmations, and spinner. |
| `pkg/tool` | Internal adapter contract, validation, provider definitions, dispatch, and result limits. |
| `internal/mcptools` | Manifest discovery, restricted subprocess environments, MCP sessions, namespacing, reloads, and lifecycle. |
| `examples/wikipedia` | Copyable standalone Wikipedia MCP server, manifest, and isolated HTTP tests. |

The application depends on interfaces for the provider client and command runner. That keeps orchestration tests deterministic and avoids live network calls or real command execution.

### Framework choices

- [Cobra](https://github.com/spf13/cobra) supplies the command lifecycle, help, and version behavior while CLAI retains free-form arguments.
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) supplies declarative terminal styling.
- [mvdan/sh](https://pkg.go.dev/mvdan.cc/sh/v3/syntax) identifies Bash command positions for the agent's recursion check.
- [`golang.org/x/term`](https://pkg.go.dev/golang.org/x/term) provides terminal detection and hidden API-key input.
- The official [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) supplies the external tool client/server protocol and stdio transport.
- Go's `net/http` and `encoding/json` remain explicit because provider protocols differ enough that a generic REST abstraction would hide important behavior.
- A full-screen Bubble Tea application is intentionally out of scope; CLAI keeps its compact inline workflow.

## Development

Install Go 1.27.5 and Bats:

```bash
sudo apt update
sudo apt install bats
```

Available targets:

| Command | Checks performed |
| --- | --- |
| `make build` | Build `./clai` from `./cmd/clai`. |
| `make test` | Run all Go unit tests. |
| `make vet` | Run `go vet ./...`. |
| `make integration-test` | Run the installer and migration-cleanup Bats suites. |
| `make check` | Run vet, Go tests, and installer tests. |
| `make install-wikipedia` | Build and install the optional tutorial MCP server and manifest. |
| `make cleanup-legacy` | Dry-run [cleanup of obsolete installation files](scripts/cleanup-legacy.sh). |
| `make clean` | Run `go clean` and remove the local `clai` binary. |

Run the race detector separately when changing concurrent or I/O behavior:

```bash
go test -race ./...
```

Tests use fake providers and isolated temporary state; they do not make successful live API calls. [CI](.github/workflows/ci.yml) checks formatting where supported, runs vet, race-enabled tests and builds on Linux, macOS and Windows, and validates installers and the GoReleaser configuration. A separate job checks Go code duplication.

GoReleaser builds static Linux, macOS, and Windows archives and a checksum file from tags. Test the release configuration locally without publishing:

```bash
goreleaser release --snapshot --clean --skip=publish
```

Pushing a semantic-version tag that matches [`internal/app/VERSION`](internal/app/VERSION) runs [the release workflow](.github/workflows/release.yml), repeats the complete cross-platform check suite, and publishes only a GitHub Release with the configured archives and `checksums.txt`. No package manager, container registry, or announcement publisher is configured. The workflow checks out and validates the selected tag before building, so the binary version and archive names continue to come from that tag.

For a new release, update `internal/app/VERSION` in the release PR, merge it, then create and push the matching `vX.Y.Z` tag from that merge commit. Do not maintain the release number in any other source or workflow file.

## Credits and license

CLAI is a hard fork of [`bash-ai`](https://github.com/Hezkore/bash-ai), which was inspired by [Your AI](https://github.com/ekkinox/yai).

CLAI is distributed under the [GNU General Public License version 3 or any later version](LICENSE.txt).
