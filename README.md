# Mouse

A terminal coding assistant written in Go. Bash is its only tool.

[User guide](docs/usage.md) · [Unattended runs](docs/usage.md#unattended-runs) · [Local benchmark](docs/harness-benchmark.md)

## Start

From the Mouse folder on macOS, run `./mouse`. To build from source, use Go 1.27.5 or newer.

```sh
go build -trimpath -ldflags="-s -w" -o mouse .
./mouse
```

Run the executable from the project you want to work on. Each Bash command starts in that directory.

1. Select **OpenRouter** or **Continue with ChatGPT**.
2. Paste a key into the masked field or complete the browser sign-in.
3. Type to filter models. Press ↑ or ↓ to select one, then Enter.
4. Try “Use Bash to show the working directory.”

OpenRouter also reads `OPENROUTER_API_KEY`. This takes priority over the saved key.
ChatGPT requires an eligible account with plan usage enabled. [Check availability](https://developers.openai.com/siwc/token-sharing-open-source).

## How a turn works

```text
Your prompt  ->  model  ->  reply
                   |  ^
           command |  | result
                   v  |
               permission check
                   |
                  Bash
```

In Restricted mode, the default, Mouse asks before each command. An approved command runs with your user permissions.
Check the [permission modes](docs/usage.md#bash-permissions) before you give Mouse access to sensitive files.

The [user guide](docs/usage.md) covers keyboard shortcuts, [saved command output](docs/usage.md#saved-command-output), and [local data](docs/usage.md#local-data).

## Verify

```sh
gofmt -l .
go vet ./...
go test -race ./...
```

The sign-in test uses a local callback and simulated credentials. The isolation test uses temporary files.
For an interactive test with simulated replies, run the test binary in your terminal.

```sh
go test -c -o ./dist/mouse-ui.test ./internal/ui
MOUSE_TEST_TERMINAL=1 ./dist/mouse-ui.test -test.run '^TestLive$'
```

Choose `sample/beta`, set an effort, then send `highlight` to check code colors and the submitted effort.
Try `tool` to request a two-second sleep, `retry` to simulate a temporary outage, `markdown` for a slow table, or `burst` for one large chunk of Markdown.
