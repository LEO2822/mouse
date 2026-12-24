# Mouse

## Git

```text
branch from main -> small commits -> pull request -> checks and review -> merge
```

### Branches and commits

- Fetch `origin` and start each independent change on a short-lived branch from `origin/main`.
- Never push directly to `main`. Push only the branch for the current task.
- Commit as soon as one logical change builds and passes its tests. Do not wait until the whole task is done.
- Include tests with the behavior they cover. Commit any prerequisite refactor separately first.
- Run `gitleaks protect --staged` before every commit. Fix any findings before committing.

### Pull requests and merges

- Open a small pull request (PR) for each independently useful change. Keep each PR easy to review and revert.
- If a change exceeds about 200 lines or covers multiple goals, split it at a working boundary where possible.
- Check the full diff against the target branch. Remove unrelated changes before opening the PR.
- Describe what changed, why it matters and which checks passed. Report any skipped or failed checks.
- Follow the PR through review. Address feedback, fix failures and rerun checks after each update.
- Merge the task's PR once required checks and approvals pass and review comments are resolved. Never bypass branch protections.
- Confirm the merge on `origin/main` before starting dependent work. Delete only the merged task branch.

## Local checks

Run these checks before each commit. Fix formatting issues in files you changed. `gofmt -l .` should print nothing.

```sh
gofmt -l .
go vet ./...
go test -race ./...
go build ./...
```

For changes in `src` or `playground`, also run these. `blood lint` should show no errors.

```sh
blood check
blood lint
blood test
blood build mouse.main -o ./mouse --release
```
