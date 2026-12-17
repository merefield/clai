# Forgot the Bash command? Ask CLAI

I’ve been working on [CLAI](https://github.com/merefield/clai), an open-source AI assistant for your terminal. Describe the job and CLAI suggests a Bash command, right down to the flags.

```text
$ clai find .log files modified in the last 30 minutes

  ▸ Command
    find . -type f -name '*.log' -mmin -30
  │ The minus sign in -30 means less than 30 minutes ago.

  › execute command? [y/e/c/t/N] (c: copy, t: return to shell):
```

CLAI explains the command, checks its syntax and assesses the risk. **By default, it asks before running each command.** You can edit it, copy it or hit Enter to cancel.

Prefer Spanish? Try `clai --question "¿Qué hace git rebase?"`. A multilingual model can answer in your own language.

## Just cloned a project?

```bash
clai read the README and tell me how to run the tests
```

With your permission, CLAI can [look up the answer in the project docs](https://github.com/merefield/clai#ask-about-a-project) and share excerpts with a compatible model. Want to run the tests too?

```bash
clai agent run the documented tests and explain any failures
```

In **agent mode**, CLAI uses the test output to decide what to check next. Your approval rules apply to every command.

[Install CLAI](https://github.com/merefield/clai#quickstart) on Linux, macOS or Windows (with Git Bash). Run `clai setup` to configure OpenAI, Anthropic, Gemini or a local model via Ollama.

On v3.0.1 or earlier? [Run the installer once](https://github.com/merefield/clai#update-an-existing-installation) to get the new `clai update` command in v3.1.0.

**Which command do you always have to look up?**
