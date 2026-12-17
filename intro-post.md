# CLAI lets you ask for Bash commands in your own language

If you know what you want to do in the terminal but can't remember the command, describe the task to [CLAI](https://github.com/merefield/clai). With a multilingual model, CLAI can suggest a Bash command and explain it in the language you used.

For example, here's how to ask for the last five lines of a file in Japanese.

```bash
clai "「日次 レポート.txt」というファイルの末尾5行を表示して。"
```

```text
  ▸ Command
    tail -n 5 -- '日次 レポート.txt'
  │ 日次 レポート.txt の末尾5行を表示します。
```

The single quotes around `日次 レポート.txt` tell Bash to treat the filename as one argument, space included. By default, CLAI asks before running the command. You can edit it, copy it or decline.

For advice without running a command, try `--question`. Here's a Spanish example.

```bash
clai --question "¿Cómo puedo ver los archivos ocultos?"
```

We tried requests in 15 languages with GPT-6.2 Sol. The explanations matched the request language in all 15. Language support depends on your model, and CLAI's menus and approval prompts are in English.

The terminal shows the original command output. If you enable [result sharing](https://github.com/merefield/clai#history-and-command-result-sharing), CLAI also sends the model a limited excerpt to interpret. When we asked for a line count in Spanish, the model replied “El archivo `sample.txt` tiene 7 líneas.” Sharing is off by default for ordinary commands.

[Install CLAI](https://github.com/merefield/clai#quickstart), run `clai setup` to choose a model, then try a request in your language. There's no separate language setting.

Already using CLAI? Run `clai --version` first. On v3.0.1 or earlier, rerun the [release installer](https://github.com/merefield/clai#quickstart) once. From v3.1.0, use `clai update --check` to look for a newer stable release and `clai update` to install it. Neither command calls a model or uses tokens. [Update guide](https://github.com/merefield/clai#update-an-existing-installation)
