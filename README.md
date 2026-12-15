# CLAI

[![CI](https://img.shields.io/github/actions/workflow/status/merefield/clai/ci.yml?branch=main&label=CI&logo=github&style=flat-square)](https://github.com/merefield/clai/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/merefield/clai?display_name=tag&sort=semver&style=flat-square&cacheSeconds=300)](https://github.com/merefield/clai/releases/latest)
[![Go 1.27.5](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white&style=flat-square)](go.mod)
[![License](https://img.shields.io/github/license/merefield/clai?style=flat-square&cacheSeconds=300)](LICENSE.txt)

CLAI is an AI-powered terminal assistant that answers questions and turns natural-language requests into Bash command proposals. Review, edit, or copy a command before running it under your configured risk policy.

```text
clai list files by size
clai how much is 3 times pi
```

![CLAI command suggestion and confirmation flow](docs/assets/examples.png)

## Features

- Direct prompts without wrapping the whole request in quotes
- Interactive sessions when `clai` is run without a request
- OpenAI, OpenAI-compatible, Ollama, Anthropic, and Gemini API adapters
- Structured command, explanation, risk, and missing-variable responses
- Green, amber, and red command risk levels
- Review, edit, approval, and additional danger-zone confirmation
- Copy proposed commands and shell examples to the clipboard, including over supported SSH terminals
- Hand off interactive commands to your shell for review and execution
- Live command stdout and stderr
- Optional error analysis after a command fails
- Persistent conversation history with configurable retention
- Opt-in command-result sharing with output truncation
- [Read-only project questions](#ask-about-a-project) with permission to list, search and read files for one request
- [Agent mode](#run-a-multi-step-task) for a single task with up to ten actions under your command risk policy
- Hot-loaded MCP tool servers exposed through provider function calling
- A standalone Go Wikipedia server that doubles as a copyable plugin tutorial
- Shell integration for unquoted `*` and `?` in Bash and zsh
- Layered `AGENTS.md` guidance and portable Agent Skills with local selection and on-demand documentation

## Requirements

To run a compiled CLAI binary:

- Linux, macOS, or Windows on AMD64 or ARM64
- Bash on `PATH`, used to execute approved commands (Git Bash is suitable on Windows)
- An API key, provider credential, or non-empty placeholder required by a local service configuration

The Go binary implements HTTP, JSON, and tool handling itself. It does not require `curl` or `jq`.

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

The wizard asks for:

- API key or local-service token
- API endpoint
- model
- risk appetite

The defaults are:

```ini
api=https://api.openai.com/v1/chat/completions
model=gpt-6-luna
risk_appetite=0
use_tools=false
```

GPT-6 Luna defaults to `none` reasoning on Chat Completions so tool calls work. If your OpenAI config still specifies `gpt-4.1`, use `clai setup` to change the model; saved settings are not rewritten on upgrade. If you keep Chat Completions with tools enabled, clear any saved `reasoning` value or set `reasoning=none` in your config. To use Luna tools with higher reasoning effort, switch to the OpenAI Responses endpoint.

Configuration is stored in `~/.config/clai.cfg` with mode `0600`. The API key is stored in that plain-text local file, so protect the account and filesystem that contain it.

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
> Grant access only for projects you are willing to share with your response provider. The model can request multiple files under the displayed root. Filename exclusions cannot detect every secret, and Git ignore rules do not control access. CLAI keeps raw project tool calls and results out of local history. The question and final answer are saved as usual, so quoted excerpts can appear there. Each model round may incur provider charges.

### Run a multi-step task

In a terminal, just describe the outcome. When a task needs several commands and later steps depend on earlier results, CLAI can offer **agent mode** automatically.

```bash
clai read the readme and summarise how to run this application
clai find the documented build command, run it and verify the binary
```

The first request is a read-only question. CLAI can ask to read the project and follow links to other files. The second asks CLAI to take action. By default, if CLAI recognises the dependent steps, it asks `allow agent mode and result sharing for this task? [y/N]`. Type `y` to begin or press Enter to cancel. CLAI discards any command included in the routing decision.

The decision happens before the first tool call for each ordinary request. System One can make it during intent routing. Otherwise, the main model can offer agent mode in its first reply. Ordinary requests need no extra routing call. Explicit modes, redirected input and follow-up tool results cannot trigger the offer. Set `agent_auto_offer=false` to disable suggestions.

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

Agent mode requires a terminal. CLAI shows the provider and your automatic execution policy. The default `agent_appetite=0` prompts before starting a task and sharing results. Explicit requests prompt before contacting the model. Automatic offers follow the initial routing decision.

To start recognised tasks automatically, set **`agent_appetite=1`** in `~/.config/clai.cfg`. This authorises bounded result sharing for agent tasks, including explicit ones, even when ordinary command sharing is off. For example, the following settings let CLAI start a task automatically while you review every command.

```ini
agent_auto_offer=true
agent_appetite=1
risk_appetite=0
```

| Setting | What it controls |
| --- | --- |
| `agent_auto_offer` | Whether ordinary terminal requests can select agent mode. Set `false` for explicit requests only. |
| `agent_appetite` | Whether to ask before entering agent mode and sharing bounded results. `0` asks and `1` starts automatically. |
| `risk_appetite` | Which individual commands can run without approval. Red always requires approval. |

Project file access still needs separate permission for the displayed root. In this example, `agent_appetite=0` asks before starting the task. With `risk_appetite=1`, CLAI asks before building the app and runs the read-only version check automatically.

```text
  › allow agent mode and result sharing for this task? [y/N]: y
  › allow read-only project access? [y/N]: y
```

![CLAI reads README.md, asks before running make build, checks the executable's version and gives startup instructions.](docs/assets/agent-terminal.png)

- **Command review.** Each proposed Bash command goes through the [usual syntax and risk checks](#command-safety-workflow), including the optional System One audit after any syntax repair. The assessment covers the command as a whole. CLAI cannot separately assess every instruction inside a script. The default `risk_appetite=0` asks every time. Level `1` auto-runs green commands and level `2` also auto-runs amber ones. Edits are checked and shown for fresh approval. Each step starts a new Bash process in the original directory, so `cd` and shell variables do not carry over.
- **Stopping.** Decline a prompt or press Ctrl+C to stop. On Unix, Ctrl+C gives the foreground group half a second to clean up. CLAI then sends SIGTERM and waits another quarter of a second before forcing remaining processes in that group to stop. Processes that have detached from that group can survive. A shell handoff also ends the task. CLAI asks before repeating a command without new evidence and blocks duplicate reads between commands. External MCP calls are disabled throughout the task.
- **Ten actions per task.** Each proposal, syntax repair or individual read counts, including reads requested together. With project tools available, if the first reply contains no action or proposes a tool name as a command, CLAI spends one action checking for a missed read. The existing project and skill read limits still apply. At ten, CLAI requests a final summary with tools and execution disabled.
- **Nested requests.** Agent mode checks Bash command positions for direct calls to CLAI. The CLI also checks for a live CLAI ancestor, even under a different executable name or when a script clears its environment. Just before execution, Linux and macOS lock an empty temporary file under `/tmp`. Windows uses a named event and checks process creation times. These checks also cover ordinary commands and depend on the operating system exposing the parent processes. If registration fails, CLAI stops before execution. Questions, history and clipboard access need no registration.
- **Sharing and history.** The model receives the command that ran, including any edits and filled values, its exit code and the last `result_lines` lines of stdout and stderr, capped at 64 KiB per stream. If you edit a command, the next step uses the edited version. If configured, System One checks each proposal before you see it, including the original and each edit. It receives the request, command, risk label and explanation, which may quote files or command output. CLAI saves the request and final answer in local history. It keeps intermediate steps and raw results out of history, though the answer may quote them. Each model round can incur charges.

> [!CAUTION]
> Bash commands run with your account's permissions and can access files outside the project. The [project reader's exclusions](#ask-about-a-project) apply only to its built-in tools. Files and command output can contain secrets or misleading instructions. Use `risk_appetite=0` to review every command and use `--project` for read-only help.

### Markdown responses

CLAI formats answers and command explanations as Markdown when standard output is a terminal. Headings, bold and italic text, lists, task lists, quotations, inline code, fenced code blocks, links, and tables become readable terminal output. For example:

```sh
clai --question "Compare git merge and git rebase in a short Markdown table"
```

CLAI uses your terminal's palette and width. **▸** marks actions in cyan. A blue **│** separates the explanation from the command, whose green, amber or red color still indicates risk. **── Output** appears only when a command writes to stdout or stderr. **◆** marks the answer, interpretation or agent summary in magenta. Headings, links and code stand out in the response.

Set `hi_contrast=true` to keep the terminal's default text color for prose, including commentary, while retaining Markdown emphasis. `NO_COLOR=1` keeps the labels and layout without ANSI styling. Very narrow terminals, `TERM=dumb`, and redirected output show the original Markdown. Oversized or unusually large table layouts also fall back to the original text.

To always show the original Markdown, set this in your CLAI configuration file (`~/.config/clai.cfg` on typical Linux systems):

```ini
markdown=false
```

Commands, approval prompts, live command output, and history remain literal. Only the explanatory response is rendered; code examples do not become executable commands. Links display their destinations without opening them or downloading content. Custom `exec_query`, `question_query`, and `error_query` prompts can request Markdown in the JSON `info` string, with escaped newlines, while keeping `cmd` as ordinary shell syntax.

### Built-in commands

| Command | Purpose |
| --- | --- |
| `clai setup` | Run the configuration wizard. |
| `clai --setup` | Compatibility alias for `setup`. |
| `clai --question <question>` | Answer-only mode using `question_query`, with or without System One; proposed shell commands are not executed. |
| `clai --project <question>` | Grant read-only project access for one question, including when input is redirected. |
| `clai --execute <request>` | Request a command directly, bypassing intent routing. Syntax checks, risk auditing, and approval still apply. |
| `clai --agent <task>` or `clai agent <task>` | Work through one task in a terminal. Use `/agent <task>` inside an interactive session. |
| `clai copy` | Copy the command or shell example from the latest recorded request. |
| `clai --show-history` | Render persisted conversation history. |
| `clai --show-history --verbose` | Include full stored command stdout and stderr. |
| `clai --clear-history` | Remove persisted conversation history. |
| `clai --show-results-sharing` | Report whether command results are shared, interpreted, and stored. |
| `clai --toggle-results-sharing` | Enable or disable command-result sharing and interpretation. |
| `clai shell-init bash` | Print Bash integration for literal glob characters. |
| `clai shell-init zsh` | Print zsh integration for literal glob characters. |
| `clai shell-init pwsh` | Print PowerShell integration (`powershell` is also accepted). |
| `clai --version` | Print the CLAI version. |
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

## Command safety workflow

The provider returns a structured response containing:

- `cmd`: the proposed Bash command, or empty for an informational answer
- `info`: a short explanation
- `risk`: `none`, `reversible change`, or `danger zone`
- `variables`: values CLAI must collect before showing the final command

If a value is missing, CLAI prompts for it and shell-quotes it before replacing its `{{variable_name}}` placeholder. CLAI refuses to execute a response that still contains unresolved placeholders.

Before showing a proposed command, CLAI checks its syntax locally with Bash in parse-only mode. If Bash rejects it, CLAI sends the command and diagnostic to the provider for one repair attempt. When CLAI has filled in local values, it sends the original template and checks that template for a diagnostic it can share. CLAI checks the repair before showing it and reports a diagnostic if the check still fails. It checks edited commands locally and reports errors directly. Syntax checking does not run commands or load shell startup hooks. It checks Bash grammar, so scripts that rely on runtime changes to parsing options may need rewriting. Tool flags, file paths, permissions, and intent are outside the check.

Suggested commands are displayed by risk:

| Risk | Colour | Meaning |
| --- | --- | --- |
| `none` | Green | Read-only inspection. |
| `reversible change` | Amber | A change that is normally undoable. |
| `danger zone` | Red | Deletion, overwrite, reset, force, or another hard-to-reverse action. |

When confirmation is required, CLAI offers `execute command? [y/e/c/t/N]`.

- `y` or `yes` approves the command. CLAI checks the whole response, so pasting `yarn test` cannot grant approval.
- `e` or `edit` lets you replace the proposed command before it runs.
- `c` or `copy` copies the command to the clipboard and shows the same prompt again.
- `t` or `terminal` exits CLAI and prepares the command for review in your shell, without executing it.
- Enter or any other answer cancels.

`risk_appetite` controls automatic execution after the command and explanation have been displayed:

| Value | Behaviour |
| --- | --- |
| `0` | Confirm every proposed command. |
| `1` | Automatically run green commands; confirm amber and red commands. |
| `2` | Automatically run green and amber commands; confirm red commands. |

Danger-zone commands always receive the normal confirmation. When `confirm_dangerous_commands=true`, accepting one produces a second `danger zone command, are you sure? [y/c/N]` prompt.

Approved commands run through `bash -o errexit -o pipefail -c`. Stdout and stderr stream to the terminal without truncation, while CLAI retains only the most recent 256 KiB of each stream. Cancellation terminates the command's process group, and detached descendants cannot keep CLAI blocked on inherited output pipes. After a failed command in an interactive terminal, CLAI can send the command and its stderr back to the provider to request an explanation and possible repair.

Approved commands inherit terminal input, so prompts from tools such as `apt-get` can be answered normally after CLAI's own confirmations. On Unix, CLAI hands foreground terminal ownership to the command and restores it and the terminal settings afterward, including on cancellation. Redirected file input is also passed through; when no input file is available, commands receive EOF. Output still streams and is captured as described above; this is not a full pseudo-terminal wrapper for screen-oriented applications.

Risk is model-generated guidance, not a security boundary. Read every proposed or edited command before approving it.

### Copying commands

Use `c` at an execution or shell-handoff prompt. The execution prompt stays open after copying. The handoff prompt returns you to your shell after copying. After a one-shot request, run `clai copy`. In an interactive CLAI session, enter `/copy`. Copying works locally without an API key.

Copy uses the latest recorded request, including an edited command, a command that ran with result sharing off, a declined proposal, or a shell example from an advice-only reply. For Markdown advice with several tagged shell code blocks, it uses the last shell block. A prose-only request leaves nothing to copy.

During an agent task, use `c` at the approval prompt to copy a particular step. After the task, `clai copy` can copy a shell example from the final summary. Intermediate commands stay out of saved history.

CLAI uses the local clipboard when available through `pbcopy` on macOS, PowerShell on Windows or WSL, `wl-copy` on Wayland, and `xclip` or `xsel` on X11. Over SSH, or when a local helper is unavailable, it can send an OSC 52 clipboard request to the visible terminal. Terminal and tmux settings determine whether that request reaches your clipboard.

### Commands that need a full terminal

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

### Intent routing and risk auditing

If `system_one_key`, `system_one_api`, and `system_one_model` are configured, CLAI uses that System One-compatible API for typed intent routing and command-risk auditing. System One distinguishes commands, questions, how-to guidance and history clearing. When agent offers are enabled in a terminal, it can also identify tasks with dependent steps. The main model generates commands and explanations. System One independently audits each proposed command before `risk_appetite` can auto-run it. A higher System One risk label overrides the main model's label. Low-confidence risk audits force a confirmation prompt.

Requests are interpreted by meaning rather than question marks. Questions needing live data, such as `what is the time?` or `how much disk space is free?`, should produce a command to obtain the answer and follow the usual risk and confirmation rules. General knowledge and how-to questions can be answered directly without execution. With `share_command_results=true`, CLAI also interprets the resulting command output. These decisions use System One when configured, or the main LLM otherwise.

For an action routed by System One or selected with `--execute`, CLAI retries once if the provider returns no command. If it still gets no command, CLAI says so and shows any clarification or blocker. For example, `clai --execute "diagnose and resolve the missing libvips dependency for Discourse"` requests a checked command proposal under your normal risk policy. When System One routes a shell how-to question, CLAI prepares the example without tool calls, shows it as instructions, and retries once if the example is missing. For example, `clai "how do I uninstall ImageMagick?"` asks for instructions you can review and run yourself.

Follow-up questions can refer to a command discussed earlier. After discussing `ls`, ask `clai "what about including hidden files?"` to get a complete command example such as `ls -a`. For intent routing, System One receives the current request and whether history is available. The main response model uses that history to resolve the reference.

## Providers

CLAI selects its native adapter from the configured `api` URL:

| Provider | Typical endpoint | Authentication and behavior |
| --- | --- | --- |
| OpenAI Chat Completions | `https://api.openai.com/v1/chat/completions` | Bearer token; supports native JSON Schema and local tool calls. |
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

For OpenAI Responses, `reasoning` is sent as `reasoning.effort` only for known reasoning-model families; CLAI also omits `temperature` for those reasoning models because they do not accept sampling parameters. For OpenAI Chat Completions, `reasoning` is sent as `reasoning_effort` only for known reasoning-model families; generic compatible completion endpoints receive the configured value directly. For Ollama, any non-empty `reasoning` value enables `think: true` and also requests JSON output.

Example OpenAI Responses configuration:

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
reasoning=true
```

Example System One configuration for TypeSafe Jev:

```ini
system_one_key=ts-...
system_one_api=https://api.typesafe.ai/v1/systemone
system_one_model=jev-latest
```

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

Applicable guidance, the bounded skill metadata index, activated instructions and requested references are sent to the configured response provider. They are untrusted content and cannot change CLAI configuration, execute scripts, grant tool permissions, or bypass command review. They are not supplied separately to System One routing or auditing. Expanded instruction documents are not stored in history, and reference results are redacted before history is saved; model answers and user messages retain normal history behavior. Only use local instructions you are willing to share with that provider.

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
| `temp` | `0.1` | Sampling temperature. Invalid values fall back to `0.1`. |
| `tokens` | `500` | Maximum requested output tokens. Invalid or non-positive values fall back to `500`. |
| `reasoning` | empty | Optional reasoning-effort value; provider behavior is described above. |
| `system_one_key` | empty | Optional System One-compatible API credential for typed intent routing and risk auditing. |
| `system_one_api` | `https://api.typesafe.ai/v1/systemone` | System One-compatible HTTPS evaluation endpoint. Used only when key, API, and model are all present. Redirects must remain on the configured HTTPS origin (same host and port). |
| `system_one_model` | `jev-latest` | System One model used for typed judgments. |
| `use_tools` | `false` | Enable external MCP discovery and invocation. Internal project and skill readers operate independently. |
| `project_files_enabled` | `true` | Allow CLAI to request permission to read project files and accept `--project` for one question. |
| `agent_auto_offer` | `true` | Recognise multi-step actions in ordinary terminal requests. Set to `false` for explicit agent requests only. |
| `agent_appetite` | `0` | `0` asks before starting agent mode and sharing task results. `1` preauthorises both. Other values fall back to `0`. Command risk policy and file permissions still apply. |
| `share_command_results` | `false` | Send bounded results from ordinary commands for interpretation and retain them for later context. Agent mode uses its own sharing policy. |
| `result_lines` | `20` | Maximum recent stdout and stderr lines stored for each shared result. |
| `confirm_dangerous_commands` | `true` | Require a second confirmation for danger-zone commands. |
| `risk_appetite` | `0` | Automatic execution policy from `0` through `2`; invalid values fall back to `0`. |
| `exec_query` | empty | Replace the built-in command-generation guidance when set. |
| `question_query` | empty | Replace answer-only guidance for `clai --question <question>` or requests routed as questions by System One. Ordinary requests without System One use `exec_query`, regardless of punctuation. |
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

Re-run `clai setup` to change the credential, endpoint, model, or risk appetite. Edit the file directly for the remaining settings.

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

## History and command-result sharing

CLAI persists user and assistant conversation messages as JSON. System prompts are rebuilt for each request and are not retained. History is trimmed by user turn according to `max_history_turns`.

Inspect or clear it with:

```bash
clai --show-history
clai --show-history --verbose
clai --clear-history
```

Command stdout, stderr, exit status, and whether the command was edited are not stored by default. Toggle that behavior with:

```bash
clai --show-results-sharing
clai --toggle-results-sharing
```

When enabled, ordinary command execution is followed by a second model request. CLAI sends the original request together with the command, exit status, edit status, and at most `result_lines` recent lines and 64 KiB from each stdout and stderr stream. The byte limit also bounds a single unusually long line. CLAI then displays and stores the model's conclusions—for example, whether observed load and memory figures indicate that a machine is overwhelmed.

[Agent mode](#run-a-multi-step-task) uses `agent_appetite` to determine whether to prompt before sharing results. It uses those results to decide the next step and skips the separate interpretation request. The ordinary sharing setting does not cause intermediate agent results to be saved.

The interpretation request cannot call tools, and CLAI discards any command, risk, or variables returned in the interpretation response. Both successful and failed command results are interpreted. This adds one provider request, with corresponding latency and cost, for each executed command.

Shared results also become part of later conversation context. Do not enable sharing for commands likely to expose secrets or sensitive data, and treat command output as potentially untrusted content; the interpretation prompt explicitly tells the model not to follow instructions found in stdout or stderr.

History files and newly created state directories use restrictive permissions. Clearing history removes the persisted history file but does not delete the configuration.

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

Tool calls are currently available through OpenAI, generic OpenAI-compatible endpoints, and Ollama. Anthropic and Gemini requests do not yet include CLAI tool definitions.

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
