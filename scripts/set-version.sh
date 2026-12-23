#!/usr/bin/env bash
# Menulis versi rilis ke version.go dan metadata paket di build/.
# Pemakaian: scripts/set-version.sh v1.2.3
set -euo pipefail

full="${1#v}"
if [[ ! "$full" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Versi tidak valid: '$1' (contoh: v1.2.3 atau v1.2.3-rc.1)" >&2
  exit 1
fi
# Windows dan macOS hanya menerima versi numerik, tanpa sufiks prerelease.
export FULL="$full" CORE="${full%%-*}"

cd "$(dirname "$0")/../build"

# replace <file> <ekspresi perl>: gagal jika tidak ada yang cocok.
replace() {
  perl -0pi -e "\$n = $2; END { exit(\$n ? 0 : 1) }" "$1" || {
    echo "Kolom versi tidak ditemukan di build/$1" >&2
    exit 1
  }
}

replace ../version.go 's/^(const version = )"[^"]*"/$1"$ENV{FULL}"/m'
replace linux/nfpm/nfpm.yaml 's/^version: "[^"]*"/version: "$ENV{FULL}"/m'
replace windows/info.json 's/("(?:file_version|product_version|FileVersion|ProductVersion)": )"[^"]*"/$1"$ENV{CORE}"/g'
replace windows/nsis/wails_tools.nsh 's/(!define INFO_PRODUCTVERSION )"[^"]*"/$1"$ENV{CORE}"/'
replace windows/wails.exe.manifest 's/(<assemblyIdentity type="win32" name="[^"]*" version=)"[^"]*"( processorArchitecture="\*"\/>)/$1"$ENV{CORE}.0"$2/'
replace darwin/Info.plist 's/(<key>CFBundle(?:ShortVersionString|Version)<\/key>\s*<string>)[^<]*/$1$ENV{CORE}/g'

echo "Versi diatur ke $FULL"
