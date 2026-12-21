# Mouse

A terminal coding assistant written in Go. Bash is its only tool.

See the [local harness benchmark](docs/harness-benchmark.md) for isolated comparisons and offline checks.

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

## Unattended runs

Select a provider, model and effort in Mouse once. Pipe one plain prompt into each run.

```sh
printf '%s\n' 'Describe this project' | ./mouse --run --timeout 5m --max-steps 24 --max-commands 48
```

Each run starts fresh, skips file mentions, and saves no session. The default timeout is 10 minutes after input closes.
Mouse uses Auto mode and stops if a command needs approval. Without a sandbox, Bash requires approval.
Only use `--run --full-access` inside a disposable, isolated environment. It runs commands with your user permissions without asking.

After setup, stdout contains one JSON object with the model, effort, provider, reply or error, command count, reported tokens and elapsed milliseconds.
Usage can be zero if the provider omits it. Input and setup errors go to stderr. Errors exit nonzero.
A zero exit means the turn finished. Check the actual work separately.

## Working in the terminal

```text
Your prompt  ->  model  ->  reply
                   |  ^
           command |  | result
                   v  |
               permission check
                   |
                  Bash
```

While Mouse works, press Enter to redirect the current task. Press Ctrl+T to queue a separate task.
Mouse runs up to eight queued prompts in order after each saved reply.
Leave a draft in the editor to keep it unsent. During a permission check, Enter denies the command.
If a turn stops or fails, Mouse stops the queue. Check the prompt and use ↑ to recall any remaining drafts.
Mouse formats Markdown as it arrives and reveals bursts of text in small groups of words.
Code stays together when it arrives in one burst. Tables update as rows finish.
Only one model request runs at a time. Completed lines stay in terminal scrollback.

| Key or command | Action |
| --- | --- |
| Enter | Send a prompt, steer an active task, or choose a menu item |
| Ctrl+T | Queue a separate task while Mouse works |
| Alt+S or Ctrl+S | Stash a draft. With an empty prompt, open the stash. |
| Tab | Restore the latest stash from an empty prompt, or complete a file mention |
| Ctrl+G | With an empty prompt, take the last queued prompt back for editing |
| @ | Search project files. Use ↑ or ↓ to choose a file and Tab to insert it. |
| Alt+Enter | Insert a new line |
| ↑ / ↓ | Move between lines, then to the start or end of the draft. Press again to browse older or newer prompts. |
| Esc twice | Interrupt an active turn within 1.5 seconds, keeping the next draft |
| Esc | Close a menu or clear an idle draft |
| Ctrl+C | Stop a turn or exit when idle |
| / | Filter available commands |
| /provider | Switch providers, replace a key or sign in again |
| /model | Load and search the provider’s model list |
| /effort | Choose how much reasoning the active model uses |
| /mode | Change Bash permissions |
| /stash | Browse saved drafts |
| /copy | Copy the last completed reply as Markdown |
| /clear | Clear the visible terminal and keep the conversation |
| /new | Start fresh without deleting saved sessions |
| /resume | Load the latest session for this folder and provider |
| /compact | Replace active history with a summary from the selected model |
| /help | Show shortcuts |
| /quit | Exit |

From an empty prompt, ↑ recalls the last submission. Move past the newest prompt with ↓ to restore your draft.
Mouse keeps up to 100 prompts in memory, skipping consecutive duplicates. Menus and masked keys stay out of prompt history.
`/resume` restores user prompts from the loaded conversation. Starting a new session or switching providers clears the list.

## Steering

- During a reply, Mouse stops the stream and sends the correction with the conversation and any partial reply.
- Running Bash commands continue in the background. Mouse skips any commands from the old request that have not started.
- The next model request can start immediately. Mouse waits for background commands to finish before saving the turn and starting queued work.
- Esc twice or Ctrl+C stops the turn and its background commands. Changes already made remain.
- During `/compact`, your correction waits for the summary. Press ↑ in an empty prompt to edit a pending correction before Mouse takes it.

## Stashed drafts

Press Alt+S or Ctrl+S to save your draft without sending it. Mouse saves up to 20 drafts per working folder across restarts.
Drafts are plain text in the local settings folder. File mentions keep their paths. Mouse reads the files when you submit the draft.

Type `/stash` or press Alt+S on an empty prompt. Use ↑ and ↓ to choose a draft.
Enter restores it to the editor and removes it from the stash. Ctrl+D deletes it. Esc closes the list.

## File mentions

Type `Explain @main.go` or `Compare @main.go with @"old copy.go"`. Use `@@name` to avoid attaching a file.
Paths start in the folder where you opened Mouse. The picker scans up to 12,000 entries. You can type an exact path directly.

Mouse snapshots files when you send or queue a prompt. The selected provider receives the contents for that turn.
The saved prompt keeps the paths. Replies and command output can still contain file contents.

- Use up to eight UTF-8 text files, 64 KiB each and 96 KiB combined.
- Mouse skips hidden paths, symlinks, Git-ignored files, common build folders and some common secret filenames.
- Check the files before sending. Mouse cannot detect all secrets.
- If any file fails validation, Mouse keeps your draft and sends nothing.

## Reasoning effort

Type `/effort`, or press → on a model marked **→ effort** in the model picker.
Use ↑ and ↓ to choose a level. Enter saves your choice. Esc goes back without applying it.

Mouse shows the levels the provider lists for that model. **Default** sends no override.
Higher settings can take longer and use more tokens. The footer shows your choice.
Mouse remembers a separate choice for each provider and model across restarts. Choose **Default** to forget that choice.

## Markdown

Replies support nested formatting, checklists, tables, and code blocks fenced with backticks or tildes.
Mouse highlights common syntax in Go, Python, Rust, JavaScript, TypeScript, shell, JSON, and diffs.
Other code stays plain. Streaming and resumed sessions use the same renderer.

## Activity indicator

The timer runs from the start of the turn, including approval waits and retries.
The dot blinks while Mouse works and stays still when you need to answer.

| State | When it appears |
| --- | --- |
| Thinking | Waiting for the model, including after a Bash result |
| Generating | The model is streaming reply text |
| Asking | Bash needs your permission |
| Running | Mouse is executing a command |
| Compacting | The model is summarizing the session after `/compact` |
| Retrying | A countdown before Mouse retries a temporary provider error |

`↑` counts input tokens and `↓` counts output tokens. A `~` marks estimates based on four bytes per token.
Estimates start with the prompt and update as text and tool results arrive.
Provider totals can include history, instructions and reasoning, so they can differ from estimates.

The footer estimates how much of the model’s context window the conversation uses. It changes color at 80%.
Mouse uses the latest request’s token counts and estimates new text as it streams.
If the limit is unknown, the footer shows an estimated token count instead. Select the model again with `/model` to refresh its limit.

Mouse retries temporary HTTP errors and timeouts up to twice before a stream opens.
It waits one second, then two seconds. It honors longer provider delays up to 30 seconds and stops if asked to wait longer.
Retries do not repeat Bash commands.

Mouse summarizes earlier work automatically at about 80% of the model window or 192 KiB of message content.
It waits for background commands and reserves one request for the next reply. Use `/compact` to summarize sooner.
Each automatic summary uses one model request from the turn limit and counts toward usage. Tools stay disabled during summaries.
After a successful summary, future turns and `/resume` use that summary. The original turns remain in the local session file.
Stopping compaction leaves the current history intact.

## Bash permissions

| Mode | Behavior |
| --- | --- |
| Restricted (default) | Review every command. Ctrl+Y runs it once with your user permissions. N or Enter denies it. |
| Auto | On macOS, try a read-only sandbox first. If unavailable, ask for approval. |
| Full access | Run commands as your user without asking. This resets on restart. |

Auto uses macOS `sandbox-exec`. It permits reading the workspace, the current turn's logs and system resources. It limits writes and network access.
A permission error can trigger a request to retry the entire command outside the sandbox.
Use Restricted in sensitive folders. Approving a command permits access beyond the project folder.

## Bash execution

Mouse asks the model to group related file reads in one command and filter large results locally.
In Auto with the macOS sandbox or Full access, Mouse runs up to four independent reads at once.
The model marks reads as independent. In Full access this is a scheduling hint. It does not prevent writes.
Commands without that hint and commands requiring approval run one at a time.
Each call keeps its own shell, exit status and output. Results return in request order.

Bash runs noninteractively with a two-minute timeout and `pipefail` enabled.
A failed pipeline stage can fail the command even if the final stage succeeds.
A turn defaults to 16 model requests and 32 executed commands. When either limit blocks more work, Mouse stops the turn.
Set positive limits for this launch with `./mouse --max-steps 64 --max-commands 128`.

### Saved command output

Mouse combines standard output and errors. It chooses a preview by size, without a model call.

| Output size | What the model sees |
| --- | --- |
| Up to 32 KiB | The full output |
| Above 32 KiB through 1 MiB | The first and last 1 KiB and a path to the full log |
| Above 1 MiB or if saving fails | The first 8 KiB and last 4 KiB, with no saved copy |

Mouse can search a log with Bash during the same turn instead of repeating the original command.
Reading the result can take another model call. Normal permissions and command limits apply.
Only the preview and any requested excerpts enter the conversation.

Logs can contain secrets. Mouse writes them to a private temporary directory and removes it when the turn finishes, fails or is cancelled.
A crash or forced shutdown can leave files behind. Resuming a session does not restore access to its logs.

## Local data

On macOS, Mouse uses `~/Library/Application Support/mouse`.
On Linux, it uses the user configuration directory under `mouse`. Linux support requires Bash, a desktop keyring and a browser. It has no Auto sandbox.

- The system keyring holds the API key and the encryption key for the ChatGPT session.
- The encrypted session is stored in `account.enc`. Settings live in `config.json`.
- Local JSONL history in `sessions/` contains prompts, replies, commands and command output in plain text. It can contain secrets.
- Mouse keeps the newest complete turns that fit within 256 KiB. An oversized turn stays on disk and drops out of model context.
- Switching providers starts a fresh session. Switching models within a provider keeps the conversation.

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
