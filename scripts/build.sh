#!/bin/sh
# Build the console program before MyGo signs and packages the player.
set -efu

targets="$(go env GOHOSTOS)/$(go env GOHOSTARCH)"
previous=
for arg do
    case "$previous" in -platform|--platform) targets=$arg ;; esac
    case "$arg" in -platform=*|--platform=*) targets=${arg#*=} ;; esac
    previous=$arg
done

# MyGo copies the contents of each matching platform directory. Remove
# generated files afterwards so a later bare mygo build can't ship stale code.
binaries=
trap 'for file in $binaries; do rm -f "$file"; done' EXIT
build_cli() {
    output="resources/$1-$2/myspotify-cli"
    if [ "$1" = windows ]; then output=$output.exe; fi
    case " $binaries " in *" $output "*) return ;; esac
    if [ -e "$output" ] || [ -L "$output" ]; then
        echo "Refusing to overwrite $output" >&2
        exit 1
    fi
    GOOS=$1 GOARCH=$2 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$output" ./cmd/myspotify-cli
    binaries="$binaries $output"
}

for target in $(printf '%s' "$targets" | tr ',' ' '); do
    case "$target" in
        darwin/universal) build_cli darwin arm64; build_cli darwin amd64 ;;
        darwin/arm64|darwin/amd64|windows/amd64|windows/arm64|linux/amd64|linux/arm64)
            build_cli "${target%/*}" "${target#*/}" ;;
        *) echo "Unsupported desktop target: $target" >&2; exit 1 ;;
    esac
done

go tool mygo build "$@"
