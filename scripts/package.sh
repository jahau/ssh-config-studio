#!/usr/bin/env bash
# Builds a release archive for the system it runs on:
#   scripts/package.sh [outdir]
# Needs Go, Node.js, the Wails CLI in the version of go.mod, and on Linux the packages libgtk-3-dev
# and libwebkit2gtk-4.1-dev. On Windows it runs in Git Bash.
set -euo pipefail
cd "$(dirname "$0")/.."
out="${1:-dist}"
name=ssh-config-studio
version="$(node -p 'require("./wails.json").info.productVersion')"
[ "$version" = "$(node -p 'require("./frontend/package.json").version')" ] ||
	{ echo "wails.json and frontend/package.json have different versions" >&2; exit 1; }
wanted="$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)"
wails version 2>&1 | grep -qF "$wanted" || { echo "the Wails CLI must be $wanted" >&2; exit 1; }

os="$(go env GOOS)" arch="$(go env GOARCH)" exe=$name tags=()
[ "$os" = linux ] && tags=(-tags webkit2_41)
[ "$os" = windows ] && exe=$name.exe
# "-webview2 error" shows a message when the runtime is missing, instead of offering a download.
wails build -clean -trimpath -skipbindings -m -nosyncgomod -webview2 error ${tags[@]+"${tags[@]}"} \
	-ldflags "-X main.version=$version"

archive="${name}_${version}_${os}_${arch}"
mkdir -p "$out"
rm -rf "${out:?}/$archive" "$out/$archive.tar.gz" "$out/$archive.zip"
mkdir "$out/$archive"
cp "build/bin/$exe" README.md CHANGELOG.md LICENSE SECURITY.md THIRD-PARTY-NOTICES.txt "$out/$archive/"
if [ "$os" = linux ]; then
	cp packaging/ssh-config-studio.desktop "$out/$archive/"
	cp build/appicon.png "$out/$archive/ssh-config-studio.png"
fi
if [ "$os" = windows ]; then
	(cd "$out" && powershell -NoProfile -Command "Compress-Archive -Path '$archive' -DestinationPath '$archive.zip'")
else
	tar --sort=name --owner=0 --group=0 --numeric-owner -C "$out" -czf "$out/$archive.tar.gz" "$archive"
fi
rm -rf "${out:?}/$archive"
(cd "$out" && for f in "$archive".*; do sha256sum "$f"; done | tee "$archive.sha256")
