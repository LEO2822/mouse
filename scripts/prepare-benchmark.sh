#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ $(uname -sm) != "Darwin arm64" ]]; then
    echo "This benchmark needs Apple silicon and Apple Container." >&2
    exit 1
fi

unset OPENROUTER_API_KEY OPENAI_API_KEY ANTHROPIC_API_KEY ANTHROPIC_AUTH_TOKEN
container system status
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

(
    cd "$tmp"
    printf '{}\n' > package.json
    bun add --ignore-scripts --os=linux --cpu=arm64 --libc=glibc --exact \
        @openai/codex@0.172.0 @anthropic-ai/claude-code@2.1.346
    cp node_modules/@openai/codex-linux-arm64/vendor/aarch64-unknown-linux-musl/bin/codex codex
    cp node_modules/@anthropic-ai/claude-code-linux-arm64/claude claude
    shasum -a 256 -c <<'SUMS'
28c24ad7fb3bf29c95cd66a12e72d2219f06170efefae8b02002ceb50e2866b9  codex
da5e5a2b886c5d1322ceaeb7f187007f7fb43bed5420e570d8de7f136d2f9efb  claude
SUMS
)

mkdir -p dist/bench
install -m 755 "$tmp/codex" "$tmp/claude" dist/bench/
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w -X mouse/internal/agent.routerBase=http://127.0.0.1:8123/v1" -o dist/bench/mouse .
go build -trimpath -o dist/mousebench ./cmd/mousebench
MOUSE_VM_TEST=1 go test -count=1 -race -v ./internal/bench
