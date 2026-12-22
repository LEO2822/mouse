#!/bin/bash
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."
out=${1:?Pass a new directory for the release files}
version=$(awk '/^const Version = / {gsub(/"/, "", $4); print $4}' internal/ui/app.go)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
mkdir "$out"

for os in darwin linux windows; do
    for arch in amd64 arm64; do
        name="mouse-$os-$arch"
        if [[ $os == windows ]]; then name="$name.exe"; fi
        printf 'Building %s\n' "$name"
        GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -mod=readonly -buildvcs=false \
            -trimpath -ldflags="-s -w" -o "$out/$name" .
    done
done

checksum() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$@"
    else
        shasum -a 256 "$@"
    fi
}
(cd "$out" && checksum mouse-*) > "$out/SHA256SUMS"
for script in install.sh install.ps1; do
    awk -v version="$version" '
        NR == FNR {hash["@" $2 "@"] = $1; next}
        {
            gsub(/@VERSION@/, version)
            for (tag in hash) gsub(tag, hash[tag])
            if ($0 ~ /@(mouse-[^@]+|VERSION)@/) exit 1
            print
        }' "$out/SHA256SUMS" "scripts/$script" > "$out/$script"
done
chmod +x "$out/install.sh"
(cd "$out" && checksum install.sh install.ps1 >> SHA256SUMS && checksum -c SHA256SUMS)
