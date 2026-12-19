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

Live runs charge the OpenRouter account. Use a dedicated key with a provider-side spending limit.
Set `OPENROUTER_API_KEY` in the host environment. Select one fixed model that supports tools, medium effort and the Responses format.

Run a three-attempt pilot first. Use the same model ID for the full run. The example model is illustrative.

```sh
./dist/mousebench --live --model openai/gpt-5.2
./dist/mousebench --live --full --model openai/gpt-5.2
```

A pilot runs only the ledger task. Check the logs for protocol errors before paying for a full run.
All three clients use one Responses endpoint. The guest adapts the Messages client’s local tool calls and results.
That client’s [gateway documentation](https://code.claude.com/docs/en/llm-gateway) does not support other model families. Treat its results as experimental.
Avoid drawing conclusions if any harness cannot use the model correctly.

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
- The controller forwards text requests to fixed model endpoints. It removes server tools and sends the credential from the Mac.
- Only the source goes to grading. The grader starts one Python process per input. The expected answers and random seed stay on the Mac.
- The reference code lives in this repository. Keep the suite private if testing for memorization. Each round generates fresh inputs.

## Scoring rules

A pass requires a completed harness run and exact integer answers on all eight boundary cases and 24 generated cases.
Each candidate gets up to 64 KiB of source. A crash, wrong answer, missing submission or exceeded attempt budget fails the attempt.
The grader allows one CPU second, five elapsed seconds and 128 MiB of address space per case.

Each attempt allows five minutes of active time, 16 model requests and 4,096 output tokens per request.
The controller rejects responses that push reported usage above 200,000 total tokens. The provider can still bill that last request.
A model request times out after 90 seconds. Missing usage, service errors or VM setup errors stop the comparison without a final score.
There is no automatic retry or resume. Keep incomplete logs separate.

The runner writes one private JSON record per attempt under `dist/`. Use `--out` for a new path. Existing files are never overwritten.
Records include the prompt, seed, binary and source hashes, submitted source when available, bounded diagnostics and usage. Treat logs as sensitive.

The final JSON contains totals per harness. Compare passes first. Use elapsed time and token usage to understand the cost of those passes.

| Field | Meaning |
| --- | --- |
| Passed / Attempts | Solved tasks out of all scheduled attempts |
| DurationMS | Elapsed milliseconds after guest setup |
| ActiveMS | Elapsed milliseconds excluding the model relay |
| Tokens | Reported input plus output, including cached input |
| CostUSD | Reported charges, or null if any price is missing |

Do not include the pilot or scripted tests in the scores. Review failures before publishing a comparison.
If you started Apple Container for this run, stop it with `container system stop` when no other work uses it.
