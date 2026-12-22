#!/usr/bin/env bash
# Builds transcribe.cpp, the engine the on-device dictation model runs on, into one shared library in
# resources/<os>-<arch>/lib, where mygo build ships it beside the app's other natives and mygo signs it. It is the v0.6.0
# release, the first with Cohere Transcribe 2, checked out by hash. The static libraries (transcribe and ggml, with Metal on Apple Silicon) are linked into one
# library so the app loads a single file. Needs git, cmake and a C++ compiler.
set -euo pipefail

TRANSCRIBE_REPO=https://github.com/handy-computer/transcribe.cpp
TRANSCRIBE_COMMIT=fcdf11ce393741db1bf7a84c9d3b6d74c6684866
REQUIRED_SYMBOLS="transcribe_open transcribe_run transcribe_run_params_init transcribe_full_text transcribe_close transcribe_status_string"

root="$(cd "$(dirname "$0")/../.." && pwd)"
goos="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$(uname -m)" in
  x86_64|amd64) goarch=amd64 ;;
  arm64|aarch64) goarch=arm64 ;;
  *) echo "unsupported machine: $(uname -m)" >&2; exit 1 ;;
esac
case "$goos" in
  darwin) library=libtranscribe.dylib ;;
  linux) library=libtranscribe.so ;;
  *) echo "unsupported system: $goos" >&2; exit 1 ;;
esac
jobs="$(getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu)"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

git init -q "$work/src"
git -C "$work/src" fetch -q --depth 1 "$TRANSCRIBE_REPO" "$TRANSCRIBE_COMMIT"
git -C "$work/src" checkout -q FETCH_HEAD
if [ "$(git -C "$work/src" rev-parse HEAD)" != "$TRANSCRIBE_COMMIT" ]; then
  echo "transcribe.cpp: the checkout is not the pinned commit $TRANSCRIBE_COMMIT" >&2
  exit 1
fi

cpu_options=()
if [ "$goos" = linux ]; then
  # The packaged library runs on CPUs other than the CI runner's CPU.
  cpu_options+=(-DGGML_NATIVE=OFF)
  if [ "$goarch" = amd64 ]; then
    cpu_options+=(-DTRANSCRIBE_X86_CONSERVATIVE=ON)
  fi
fi

cmake -S "$work/src" -B "$work/build" -DCMAKE_BUILD_TYPE=Release -DCMAKE_POSITION_INDEPENDENT_CODE=ON \
  ${cpu_options[@]+"${cpu_options[@]}"} \
  -DTRANSCRIBE_BUILD_SHARED=OFF -DTRANSCRIBE_BUILD_TESTS=OFF -DTRANSCRIBE_BUILD_EXAMPLES=OFF >"$work/configure.log" 2>&1 || {
  tail -n 80 "$work/configure.log" >&2
  exit 1
}
cmake --build "$work/build" -j"$jobs" >"$work/build.log" 2>&1 || {
  tail -n 80 "$work/build.log" >&2
  exit 1
}

archives=()
while IFS= read -r archive; do archives+=("$archive"); done < <(find "$work/build/src" "$work/build/ggml" -name '*.a' -not -path '*/CMakeFiles/*' | sort)
if [ "${#archives[@]}" -eq 0 ]; then
  echo "transcribe.cpp: the build produced no static libraries" >&2
  exit 1
fi

built="$work/$library"
if [ "$goos" = darwin ]; then
  c++ -dynamiclib -o "$built" -install_name "@rpath/$library" -Wl,-all_load "${archives[@]}" \
    -framework Foundation -framework Metal -framework MetalKit -framework Accelerate -lc++
else
  c++ -shared -o "$built" -Wl,--whole-archive "${archives[@]}" -Wl,--no-whole-archive -lpthread -lm -ldl
fi

symbols() {
  if [ "$goos" = darwin ]; then nm -gU "$1"; else nm -D --defined-only "$1"; fi
}
for symbol in $REQUIRED_SYMBOLS; do
  if ! symbols "$built" | grep -q "$symbol\$"; then
    echo "transcribe.cpp library lacks $symbol" >&2
    exit 1
  fi
done

if [ "$goos" = linux ] && [ "$goarch" = amd64 ]; then
  # VEX and EVEX instructions require CPU features beyond baseline x86-64.
  # Print the first match and consume the full disassembly to avoid SIGPIPE.
  incompatible="$(objdump -d --insn-width=16 "$built" | awk '
    $1 ~ /^[[:xdigit:]]+:$/ && $2 ~ /^(c4|c5|62)$/ && !found { print; found = 1 }
  ')"
  if [ -n "$incompatible" ]; then
    echo "transcribe.cpp contains an instruction outside the x86-64 baseline: $incompatible" >&2
    exit 1
  fi
fi

out="$root/resources/$goos-$goarch/lib"
mkdir -p "$out" "$root/resources/$goos-$goarch/transcribe"
cp "$built" "$out/$library"
cp "$work/src/LICENSE" "$root/resources/$goos-$goarch/transcribe/TRANSCRIBE-CPP-LICENSE"
echo "transcribe.cpp $TRANSCRIBE_COMMIT ($goos-$goarch): $out/$library"
