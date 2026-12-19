# Mouse harness benchmark

Compare Mouse, Codex and Claude Code on the same ten small Python tasks. One round gives each harness the same inputs for each task.
A full run rotates the order over three rounds. That gives each harness 30 attempts.

This measures the whole harness, including its instructions and tool choices. It cannot isolate the effect of Bash alone.
The tasks cover single functions. They say little about debugging large projects.

## Verify without a model account

Use an Apple silicon Mac with macOS 26 or later, Apple Container, Go and Bun.
From the repository root, start Apple Container if it is stopped. Then run the setup script.

```sh
container system start --enable-kernel-install
scripts/prepare-benchmark.sh
```

Setup downloads the Linux binaries and the Python image on first use. It checks the two external executables against pinned hashes.
It builds Mouse with its model endpoint fixed to the guest's loopback address. The normal Mouse build stays unchanged.

The tests drive real executables with scripted replies. They check all ten reference solutions, wrong answers, resource limits, isolation and turn order.
Run the adapter unit tests independently with `uv run internal/bench/guest_test.py`.
They make no paid calls. Repeat the checks without reinstalling anything with the following command.

```sh
MOUSE_VM_TEST=1 go test -count=1 -race -v ./internal/bench
```

For a longer offline rehearsal, run the entire schedule with scripted submissions.

```sh
MOUSE_FULL_REHEARSAL=1 go test -timeout 20m -count=1 -race -v ./internal/bench -run '^TestFullRehearsalVM$'
```

The first submission in each group deliberately returns zero. The other two use reference solutions.
The test expects 60 passes and 30 failures in the specified order. These are test fixtures, never model scores.
The shorter checks also try each solution against a different task and verify distinct token totals for each harness.
The scripted sequence uses two model requests. It cannot establish how real providers handle longer conversations, reasoning or billing.
The reference solutions and the grading rules can share mistakes. Review the task definitions before relying on the results.

## Live comparison

All three harnesses use one model, one plan and medium reasoning effort. Only the Mac authenticates.
The runner uses [ChatGPT plan access](https://developers.openai.com/siwc/token-sharing-open-source) through Mouse. It never falls back to a paid API key.

1. In Mouse, use `/provider` to sign in with ChatGPT. Enable plan usage for Mouse if prompted.
2. Pick a fixed model ID from `/model` that supports medium effort.
3. Run the pilot first. The controller reads your selected model once and keeps it fixed for every harness.

```sh
./dist/mousebench --live
./dist/mousebench --live --full
```

To repeat a run after changing your settings, add `--model` with the exact plan model ID from the log.
The pilot runs only the ledger task. Both commands consume plan usage. The full run allows up to 1,440 model requests.
Check your account limits and any automatic extra usage settings first.

Mouse and Codex use the Responses format. The third client uses a Messages adapter inside its VM.
It sends its own instructions and local tools, then gets the same model's replies in its native format.
This is an experimental harness comparison. [The gateway documentation](https://code.claude.com/docs/en/llm-gateway) does not support routing that client to other model families.
Record the adapter when sharing results. This does not measure the client's usual model or subscription.

## What stays private

```text
Mac controller -> fresh work VM -> solution.py -> fresh grading VM
    |                   |                               |
    |<-- model requests-+                               |
    |<---------------------- actual answers only -------+
    +-- compare with expected answers and write the log
```

- The work VM gets one read-only executable, a starter file and the prompt. It has no project mount, Git history or real API key.
- Both VMs run as a non-root user with a read-only system, four CPUs, 4 GiB of RAM and only loopback networking.
- The controller forwards text requests to one fixed model endpoint. It removes server tools and sends the credential from the Mac.
- Only the source goes to grading. The grader starts one Python process per input. The expected answers and random seed stay on the Mac.
- The reference code lives in this repository. Keep the suite private if testing for memorization. Each round generates fresh inputs.

## Scoring rules

A pass requires a completed harness run and exact integer answers on all eight boundary cases and 24 generated cases.
Each candidate gets up to 64 KiB of source. A crash, wrong answer, missing submission or exceeded attempt budget fails the attempt.
The grader allows one CPU second, five elapsed seconds and 128 MiB of address space per case.

Each attempt allows five minutes of active time, 16 model requests and 4,096 output tokens per request.
The controller checks the output limit and the 200,000 total token limit after generation. A rejected reply still uses plan allowance.
All input counts, including cached instructions, tool definitions and extra requests. Larger prompts can reach the same budget earlier.
Report budget failures and timeouts next to the pass rate. A result measures performance within these limits.
Unsupported input, including non-text content, invalidates the comparison for every client.
A model request times out after 90 seconds. Missing usage, a changed model, service errors or VM setup errors stop the comparison without a final score.
There is no automatic retry or resume. Keep incomplete logs separate.

The runner writes one private JSON record per attempt under `dist/`. Use `--out` for a new path. Existing files are never overwritten.
Records include the requested and served model, prompt, seed, binary and source hashes, submitted source when available, bounded diagnostics and usage. Treat logs as sensitive.
`PeakTools` counts the most local tools offered in one request. `FilteredTools` counts blocked declarations across requests, including repeats.
Check these fields when diagnosing a missing tool. The clients keep their own tool schemas and validation rules.

Check a completed log locally with `./dist/mousebench --audit dist/results-EXAMPLE.jsonl`.
The audit checks the schedule, inputs, executables, model, submitted source hashes and usage. It makes no model calls.
Its output uses a fresh set of numeric labels for the harnesses. A three-record log is always treated as a pilot.
This checks consistency within a trusted log. It cannot authenticate a log someone rewrote or prove the grader was correct.

The final JSON contains totals per harness. Compare passes first. Use elapsed time and token usage to understand the cost of those passes.

| Field | Meaning |
| --- | --- |
| Passed / Attempts | Solved tasks out of all scheduled attempts |
| BudgetFailures / Timeouts | Counts of attempts lost to the shared budgets or time limit |
| DurationMS | Elapsed milliseconds after guest setup |
| ActiveMS | Elapsed milliseconds excluding the model relay |
| Tokens | Reported input plus output, including cached input |

## Optional subscription review

Use the existing Claude Code sign-in on the Mac for a second opinion. Pass an exact model ID.

```sh
./dist/mousebench --audit dist/results-EXAMPLE.jsonl --review-with claude-fable-5-2
```

This runs the local checks first. The official client receives the limits, the number of trials with filtering and grouped outcomes.
The pilot combines everyone. A full run groups outcomes by first, second and third position. Each group contains all three harnesses.
Individual times, tool counts, token use, prompts, code, names and logs stay out of the review request.
The reviewer runs with tools disabled in an empty directory. Its advice cannot change a grade.
The client must report an active subscription and confirm the requested model. The command does not read its credentials.

Review consumes your plan allowance. [Some models use extra credits even in a script](https://code.claude.com/docs/en/model-config#fable-and-usage-credits).
Omit `--review-with` to keep the entire audit local.

Do not include the pilot or scripted tests in the scores. Review failures before publishing a comparison.
If you started Apple Container for this run, stop it with `container system stop` when no other work uses it.
