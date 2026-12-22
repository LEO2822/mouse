#!/bin/sh
# Release builds replace the version and checksums before upload.
(
    set -eu
    umask 077
    die() { printf 'Mouse: %s\n' "$1" >&2; exit 1; }
    version='@VERSION@'
    case "$(uname -s)" in
        Darwin) os=darwin ;;
        Linux) os=linux ;;
        *) die "This installer supports macOS and Linux." ;;
    esac
    case "$(uname -m)" in
        arm64|aarch64) arch=arm64 ;;
        amd64|x86_64) arch=amd64 ;;
        *) die "Use an x64 or ARM64 computer." ;;
    esac
    asset="mouse-$os-$arch"
    case "$asset" in
        mouse-darwin-amd64) digest='@mouse-darwin-amd64@' ;;
        mouse-darwin-arm64) digest='@mouse-darwin-arm64@' ;;
        mouse-linux-amd64) digest='@mouse-linux-amd64@' ;;
        mouse-linux-arm64) digest='@mouse-linux-arm64@' ;;
    esac
    [ -x /bin/bash ] || die "Mouse needs /bin/bash."
    case "$HOME" in /*) ;; *) die "HOME must be an absolute path." ;; esac
    [ "$(printf %s "$digest" | wc -c)" -eq 64 ] || die "Download install.sh from a published release."
    if command -v sha256sum >/dev/null 2>&1; then
        hash() { sha256sum < "$1" | cut -d ' ' -f 1; }
    elif command -v shasum >/dev/null 2>&1; then
        hash() { shasum -a 256 < "$1" | cut -d ' ' -f 1; }
    else
        die "Install sha256sum or shasum first."
    fi

    dir="$HOME/.local/bin"
    target="$dir/mouse"
    marker="$dir/.mouse.sha256"
    mkdir -p "$dir"
    if [ -L "$target" ] || [ -L "$marker" ] || [ -d "$marker" ]; then
        die "Refusing to overwrite a link or directory in $dir."
    fi
    if [ -e "$target" ]; then
        [ -f "$target" ] && [ -f "$marker" ] && [ "$(hash "$target")" = "$(cat "$marker")" ] ||
            die "Move the existing $target aside before installing."
    fi
    tmp=$(mktemp -d "$dir/.mouse.XXXXXXXX")
    trap 'rm -f "$tmp/mouse" "$tmp/digest"; rmdir "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 2 \
        "https://github.com/LEO2822/mouse/releases/download/v$version/$asset" -o "$tmp/mouse"
    [ "$(hash "$tmp/mouse")" = "$digest" ] || die "Checksum mismatch. No changes made."
    chmod 755 "$tmp/mouse"
    [ "$("$tmp/mouse" --version)" = "mouse $version" ] || die "Version check failed."
    printf '%s\n' "$digest" > "$tmp/digest"
    mv -f "$tmp/mouse" "$target"
    mv -f "$tmp/digest" "$marker"
    printf 'Installed Mouse %s. Start it with %s\n' "$version" "$target"
)
