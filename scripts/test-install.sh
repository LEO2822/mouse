#!/bin/bash
# Run from the repository root with the native executable in the current directory.
set -euo pipefail
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export HOME="$root/home with spaces"
export SOURCE="$PWD/mouse"
RELEASE=$(./mouse --version | cut -d ' ' -f 2)
ASSET="mouse-$(go env GOOS)-$(go env GOARCH)"
export RELEASE ASSET
[[ "$ASSET" == mouse-linux-* || "$ASSET" == mouse-darwin-* ]]
mkdir -p "$HOME"
hash=$(shasum -a 256 < "$SOURCE" | cut -d ' ' -f 1)
awk -v tag="@$ASSET@" -v digest="$hash" -v version="$RELEASE" '
    {gsub(tag, digest); gsub(/@VERSION@/, version); print}' scripts/install.sh > "$root/install.sh"
cat > "$root/curl" <<'EOF'
#!/bin/sh
set -eu
while [ "$#" -gt 3 ]; do shift; done
test "$1" = "https://github.com/LEO2822/mouse/releases/download/v$RELEASE/$ASSET"
test "$2" = "-o"
cp "$SOURCE" "$3"
EOF
chmod +x "$root/curl"
export PATH="$root:$PATH"
target="$HOME/.local/bin/mouse"
sh "$root/install.sh"
sh "$root/install.sh"
cmp "$SOURCE" "$target"
printf 'corrupt' > "$root/bad"
if SOURCE="$root/bad" sh "$root/install.sh"; then exit 1; fi
cmp "$SOURCE" "$target"
printf 'unmanaged' > "$target"
if sh "$root/install.sh"; then exit 1; fi
test "$(cat "$target")" = unmanaged
