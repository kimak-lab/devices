#!/usr/bin/env bash
# Menandatangani SHA256SUMS sebuah rilis menjadi SHA256SUMS.sig.
# Pemakaian: RELEASE_KEY="$(cat release.pem)" scripts/sign-release.sh v1.2.3 <folder>
#
# Yang ditandatangani adalah "devices <tag>\n" diikuti isi SHA256SUMS. Samakan
# dengan verified() di internal/update/signature.go.
set -euo pipefail

tag="$1" dir="$2"
pub="$(dirname "$0")/../internal/update/release.pub"
: "${RELEASE_KEY:?RELEASE_KEY belum diisi: simpan private key di environment release}"

umask 077
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
printf '%s\n' "$RELEASE_KEY" >"$tmp/key.pem"
{ printf 'devices %s\n' "$tag"; cat "$dir/SHA256SUMS"; } >"$tmp/message"

# Aplikasi hanya menerima key di release.pub, jadi key lain berarti tidak ada
# yang bisa memasang rilis ini.
openssl pkey -in "$tmp/key.pem" -pubout -out "$tmp/key.pub"
key="$(sed '1d;$d' "$tmp/key.pub" | tr -d '\n')"
if ! grep -qxF -- "$key" "$pub"; then
  echo "Public key dari RELEASE_KEY tidak ada di internal/update/release.pub" >&2
  exit 1
fi

openssl pkeyutl -sign -rawin -inkey "$tmp/key.pem" -in "$tmp/message" -out "$tmp/sig"
openssl pkeyutl -verify -rawin -pubin -inkey "$tmp/key.pub" -in "$tmp/message" -sigfile "$tmp/sig"
install -m 644 "$tmp/sig" "$dir/SHA256SUMS.sig"
