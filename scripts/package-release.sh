#!/bin/bash
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."
out=${1:?Pass a new directory for the release files}
version=$(awk '/^const Version = / {gsub(/"/, "", $4); print $4}' internal/ui/app.go)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
mkdir "$out"

print_notices() {
    local root license module ver dir file
    root=$(go env GOROOT)
    license="$root/LICENSE"
    if [[ ! -f $license && ${root##*/} == libexec ]]; then license="$root/../LICENSE"; fi
    printf 'Go runtime and standard library (%s)\n\n' "$(go env GOVERSION)"
    cat "$license" "$root/PATENTS"
    while read -r module ver dir; do
        [[ -n $module ]] || continue
        printf '\n\n%s %s\n\n' "$module" "$ver"
        [[ -f $dir/LICENSE || -f $dir/LICENSE.txt ]] || { echo "Missing license for $module" >&2; return 1; }
        for file in LICENSE LICENSE.txt NOTICE PATENTS; do
            if [[ -f $dir/$file ]]; then cat "$dir/$file"; fi
        done
    done
}

for os in darwin linux windows; do
    for arch in amd64 arm64; do
        name="mouse-$os-$arch"
        if [[ $os == windows ]]; then name="$name.exe"; fi
        printf 'Building %s\n' "$name" >&2
        GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -mod=readonly -buildvcs=false \
            -trimpath -ldflags="-s -w" -o "$out/$name" .
        GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go list -mod=readonly -deps \
            -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' .
    done
done | sort -u | print_notices > "$out/THIRD-PARTY-NOTICES.txt"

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
(cd "$out" && checksum install.sh install.ps1 THIRD-PARTY-NOTICES.txt >> SHA256SUMS && checksum -c SHA256SUMS)
