# Mouse

Mouse is a terminal coding agent written in Go. The model gets **one tool, Bash**. It uses shell commands to find files, edit code, and run tests.

[Install](#install) · [Try the demo](#try-the-demo) · [Documentation](https://leo2822.github.io/mouse/) · [Benchmarks](https://leo2822.github.io/mouse/benchmarks.html)

## Install

Choose one command for your system. Both installers detect x64 or ARM64 and verify the downloads. You can [review the scripts and checksums](https://github.com/LEO2822/mouse/releases/latest) first.

**macOS and Linux**

```sh
curl -fsSL https://github.com/LEO2822/mouse/releases/latest/download/install.sh | sh
```

Run `~/.local/bin/mouse` in your project folder. You need `/bin/bash`. The installer leaves your shell profile unchanged.

**Windows PowerShell**

```powershell
irm https://github.com/LEO2822/mouse/releases/latest/download/install.ps1 | iex
```

Run `mouse` in your project folder. Setup adds Mouse to your user PATH and installs its own copy of Bash and Git. You do not need WSL.

[Run your first task](#start) · [Read the guide](https://leo2822.github.io/mouse/guide.html) · [Update or remove Mouse](docs/usage.md#update-or-remove-mouse)

## Can one tool match twelve?

A shorter tool list could save tokens on each request. Would the model need more calls to finish the job?

All three agents scored 30/30 across three rounds of ten small Python tasks.
**Mouse made the fewest model calls.** It used 91% fewer tokens than Codex and 92% fewer than Claude Code.

| Agent | Tools offered | Passed | Model calls | Total tokens | Median time |
| --- | ---: | ---: | ---: | ---: | ---: |
| **Mouse** | **1** | **30/30** | **101** | **106,691** | **13.45 s** |
| Codex | 12 | 30/30 | 150 | 1,208,944 | 30.22 s |
| Claude Code | 12 | 30/30 | 131 | 1,300,978 | 16.52 s |

Most of the difference came from the input. Mouse averaged **941 input tokens per call**, compared with 7,928 for Codex and 9,857 for Claude Code. These counts include cached input.

All three used `gpt-6.3-astra` at medium effort. Claude Code used an experimental adapter.
Each agent managed its own instructions and conversation history. The test cannot isolate the effect of tool count.

<details>
<summary>How the December 22, 2026 rerun worked</summary>

- Each agent ran each task three times. The order rotated so every agent went first once per task.
- Apple Container started a fresh virtual machine for each attempt. A separate virtual machine checked the solution against 32 hidden inputs. All 90 solutions also passed 32 extra cases each.
- The timer includes model requests and excludes setup and grading.
- Two earlier runs stopped on service errors. A temporary recovery rule restarted three interrupted attempts with the same inputs. Every graded result counted.
- The table covers scored attempts. The CSV lists extra calls and known tokens from interruptions separately. Three calls lacked usage data. The standard runner stops on a service error.

This run used Mouse [`c24b704`](https://github.com/LEO2822/mouse/tree/c24b7049c9f9b69c1bed8aab81b011d0a0d70fcf). The interactive article covers the earlier December 20 run.

</details>

[Inspect the 90 results](docs/benchmark-2026-12-22.csv) · [Run the benchmark](docs/harness-benchmark.md) · [Read the original experiment](https://leo2822.github.io/mouse-benchmark/)

## Try the demo

The demo uses scripted replies and needs no account. Run it from the repository root with Go 1.27.5 or newer.

```sh
go test -c -o ./dist/mouse-demo ./internal/ui
MOUSE_TEST_TERMINAL=1 ./dist/mouse-demo -test.run '^TestLive$'
```

1. Choose **OpenRouter**, then **sample/beta**.
2. Type `tool` and press Enter. Mouse asks for permission.

   ```text
   Run outside the sandbox?
   "sleep 2"
   ctrl+y allow once    n deny    esc twice to stop
   ```

3. Press **n** to deny the command. Mouse shows `Denied sleep 2`.
4. Try `markdown` for a streamed reply or `retry` for a simulated outage. Type `/quit` to exit.

Send `burst` to see a longer reply. For syntax highlighting, choose a level with `/effort` and send `highlight`.

## Start

After [installation](#install), open Mouse from the project you want to work on. Each Bash command starts in that folder.

<details>
<summary>Build from source instead</summary>

From the repository root, use Go 1.27.5 or newer. On macOS or Linux, run

```sh
go build -trimpath -ldflags="-s -w" -o mouse .
./mouse
```

On Windows, a source build needs Git for Windows installed in its usual folder. The release installer sets up Bash automatically.

```powershell
go build -trimpath -ldflags="-s -w" -o mouse.exe .
.\mouse.exe
```

</details>

<details>
<summary>Try the Blood version</summary>

`src` holds a complete rewrite in [Blood](https://blood-lang.org/), a language in early development. The releases above still use Go.
Both versions read the same settings, sessions and drafts.

[Install Blood](https://github.com/anomalyco/blood#get-started), then run

```sh
blood build mouse.main -o mouse --release
./mouse
```

It needs `curl`, and on Linux also `secret-tool` to save keys. To try it with scripted replies and no account, run `blood run playground.main`.

| System | Blood version |
| --- | --- |
| macOS 15 or newer on Apple silicon | Works |
| Linux on ARM64 | Works. Built and tested on Debian 13 |
| Linux on x64 | Built and tested only in CI. Needs a CPU from 2013 or newer |
| Mac with Intel, Windows | Not supported. Use the Go version |

Blood's own TLS code has no security audit yet, so Mouse sends requests through the system's `curl`.
Signature checks and the encrypted account file do use Blood's cryptography.

</details>

1. Choose **OpenRouter** and enter an API key, or select **Continue with ChatGPT** and sign in.
2. Choose a model. Type to filter the list and press Enter to select it.
3. Try `Explain how this project handles errors. Read the code without changing it.`

On first launch, Mouse uses **Restricted** mode and asks you to review each command. Approved commands run with your permissions and can access files outside the project.

OpenRouter checks `OPENROUTER_API_KEY` before the saved key. ChatGPT requires an [eligible plan with access enabled](https://developers.openai.com/siwc/token-sharing-open-source).

[Permissions](docs/usage.md#bash-permissions) · [Unattended runs](docs/usage.md#unattended-runs) · [Local data](docs/usage.md#local-data)

## How a turn works

```text
            +--------------- output and exit status ---------------+
            v                                                      |
Prompt -> Mouse -> Model -- command --> Permission check -> Bash --+
                     |
                     +--> Reply
```

The [agent loop](internal/agent/loop.go) sends one model request at a time.
The [command scheduler](internal/agent/batch.go) can run up to four independent reads together and returns results in request order.

### When a command can run only once

In a separate test, a command printed a 49,000-byte shipping manifest and deleted its input.
The preview left out the row for parcel `PK-0523`. Mouse searched the saved log with Bash and found the route without repeating the command.

For output larger than 32 KiB and up to 1 MiB, Mouse [saves a copy](internal/agent/logs.go) until the turn ends.
The model sees the first and last 1 KiB and can search the rest with Bash. None of the ten benchmark tasks triggered this feature.

[Saved output and limits](docs/usage.md#saved-command-output) · [Redirect a running task](docs/usage.md#steering) · [Keyboard shortcuts](docs/usage.md#working-in-the-terminal)

## Verify

```sh
gofmt -l .
go vet ./...
go test -race ./...
go build ./...
```

The sign-in test uses a local callback and simulated credentials. The isolation test uses temporary files.
The [saved log test](internal/agent/logs_test.go) checks that Bash can retrieve an error missing from the preview.

[Startup, memory, and parallel read measurements](docs/benchmarks.md)
