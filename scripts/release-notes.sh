#!/usr/bin/env bash
# Mencetak bagian sebuah versi dari CHANGELOG.md, untuk isi rilis GitHub.
# Pemakaian: scripts/release-notes.sh v1.2.3
#
# Prerelease (v1.2.3-rc.1) tanpa bagian sendiri memakai bagian "Unreleased".
set -euo pipefail

: "${1:?Pemakaian: scripts/release-notes.sh v1.2.3}"
version="${1#v}"
changelog="$(dirname "$0")/../CHANGELOG.md"

# section <judul>: isi di bawah "## <judul>", tanpa baris kosong di awal.
section() {
  awk -v title="$1" '
    /^## / { found = ($2 == title); next }
    found && (started || NF) { started = 1; print }
  ' "$changelog"
}

notes="$(section "$version")"
if [[ -z "$notes" && "$version" == *-* ]]; then
  notes="$(section Unreleased)"
fi
if [[ -z "$notes" ]]; then
  echo "CHANGELOG.md belum punya isi untuk '## $version'" >&2
  exit 1
fi
printf '%s\n' "$notes"
