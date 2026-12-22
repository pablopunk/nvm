#!/usr/bin/env bash
# Exercise each packaged Linux CPU target against the same pinned model and public speech sample.
set -euo pipefail

arch="${1:?usage: verify-linux-speech.sh ARCH ARCHIVE}"
archive="${2:?missing Linux archive}"
case "$arch" in
  amd64) optimized=libtranscribe-avx2.so ;;
  arm64) optimized=libtranscribe-dotprod.so ;;
  *) echo "unsupported architecture: $arch" >&2; exit 1 ;;
esac
test "$#" -eq 2

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
tar -xzf "$archive" -C "$work"
manifest=internal/dictation/devicemodel/cohere-transcribe-2-nano.json
model_dir="$work/models/$(jq -er '.name' "$manifest")"
mkdir -p "$model_dir"
model="$(jq -er '.files[0].name' "$manifest")"
base_url="$(jq -er '.baseURL' "$manifest")"
model_sha="$(jq -er '.files[0].sha256' "$manifest")"
curl -fsSL --retry 3 "$base_url/$model" -o "$model_dir/$model"
printf '%s  %s\n' "$model_sha" "$model_dir/$model" | sha256sum --check
curl -fsSL --retry 3 'https://raw.githubusercontent.com/ggml-org/whisper.cpp/c331e9ca30b539cb5104150cabd654b6d6cd011c/samples/jfk.wav' -o "$work/jfk.wav"

go build -o "$work/dictbench" ./cmd/dictbench
for name in libtranscribe.so "$optimized"; do
  library="$(find "$work" -type f -path "*/lib/$name" -print -quit)"
  if [ -z "$library" ]; then
    echo "$name is missing from the Linux package" >&2
    exit 1
  fi
  echo "Transcribing with $name"
  LD_LIBRARY_PATH="$(dirname "$library")" timeout 3m "$work/dictbench" \
    -device "$work/models" -lib "$library" -language en "$work/jfk.wav" | tee "$work/$name.log"
  grep -Ei '^  text: .*ask not' "$work/$name.log" >/dev/null
done
