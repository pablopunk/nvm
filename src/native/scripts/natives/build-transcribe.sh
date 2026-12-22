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

symbols() {
  if [ "$goos" = darwin ]; then nm -gU "$1"; else nm -D --defined-only "$1"; fi
}

check_x86_instructions() {
  local built="$1" forbidden="$2" incompatible
  # The first opcode byte distinguishes VEX/EVEX instructions in 64-bit mode.
  incompatible="$(objdump -d --insn-width=16 "$built" | awk -v forbidden="$forbidden" '
    $1 ~ /^[[:xdigit:]]+:$/ && $2 ~ forbidden && !found { print; found = 1 }
  ')"
  if [ -n "$incompatible" ]; then
    echo "$(basename "$built") contains a forbidden instruction: $incompatible" >&2
    exit 1
  fi
}

build_library() {
  local name="$1" build="$work/build-$1" built="$work/$1"
  shift
  cmake -S "$work/src" -B "$build" -DCMAKE_BUILD_TYPE=Release -DCMAKE_POSITION_INDEPENDENT_CODE=ON \
    -DTRANSCRIBE_BUILD_SHARED=OFF -DTRANSCRIBE_BUILD_TESTS=OFF -DTRANSCRIBE_BUILD_EXAMPLES=OFF \
    "$@" >"$work/configure.log" 2>&1 || {
    tail -n 80 "$work/configure.log" >&2
    exit 1
  }
  cmake --build "$build" -j"$jobs" >"$work/build.log" 2>&1 || {
    tail -n 80 "$work/build.log" >&2
    exit 1
  }

  local archives=() archive exported symbol
  while IFS= read -r archive; do archives+=("$archive"); done < <(find "$build/src" "$build/ggml" -name '*.a' -not -path '*/CMakeFiles/*' | sort)
  if [ "${#archives[@]}" -eq 0 ]; then
    echo "transcribe.cpp: the build produced no static libraries" >&2
    exit 1
  fi

  if [ "$goos" = darwin ]; then
    c++ -dynamiclib -o "$built" -install_name "@rpath/$name" -Wl,-all_load "${archives[@]}" \
      -framework Foundation -framework Metal -framework MetalKit -framework Accelerate -lc++
  else
    c++ -shared -o "$built" -Wl,--whole-archive "${archives[@]}" -Wl,--no-whole-archive -lpthread -lm -ldl
  fi

  exported="$(symbols "$built")"
  for symbol in $REQUIRED_SYMBOLS; do
    if ! grep -q "$symbol\$" <<<"$exported"; then
      echo "$name lacks $symbol" >&2
      exit 1
    fi
  done
  echo "transcribe.cpp $TRANSCRIBE_COMMIT ($goos-$goarch): $name"
}

libraries=("$library")
if [ "$goos" = linux ] && [ "$goarch" = amd64 ]; then
  x86_options=(-DGGML_NATIVE=OFF -DTRANSCRIBE_X86_CONSERVATIVE=ON
    -DCMAKE_C_FLAGS=-march=x86-64 -DCMAKE_CXX_FLAGS=-march=x86-64)
  build_library "$library" "${x86_options[@]}"
  check_x86_instructions "$work/$library" '^(c4|c5|62)$'

  optimized=libtranscribe-avx2.so
  # Match ggml's AVX2 tier: the pinned repack kernels require its F16C path.
  build_library "$optimized" "${x86_options[@]}" -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON
  check_x86_instructions "$work/$optimized" '^62$'
  libraries+=("$optimized")
elif [ "$goos" = linux ]; then
  build_library "$library" -DGGML_NATIVE=OFF -DGGML_CPU_ARM_ARCH=armv8-a
  optimized=libtranscribe-dotprod.so
  build_library "$optimized" -DGGML_NATIVE=OFF -DGGML_CPU_ARM_ARCH=armv8-a+dotprod
  libraries+=("$optimized")
else
  build_library "$library"
fi

out="$root/resources/$goos-$goarch/lib"
mkdir -p "$out" "$root/resources/$goos-$goarch/transcribe"
for name in "${libraries[@]}"; do
  cp "$work/$name" "$out/$name"
done
cp "$work/src/LICENSE" "$root/resources/$goos-$goarch/transcribe/TRANSCRIBE-CPP-LICENSE"
