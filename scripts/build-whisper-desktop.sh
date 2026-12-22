#!/usr/bin/env bash
# Build the same pinned recognizer as macOS on each native desktop runner.
set -euo pipefail
target="${1:?expected target}"
work="${2:?expected fresh work directory}"
[[ ! -e "$work" ]] || { echo "Use a fresh build directory" >&2; exit 1; }
revision=371b5a7561823ab2bb32142d2751e35e7534727b
mkdir -p "$work/out"
git init -q "$work/source"
git -C "$work/source" fetch --quiet --depth 1 https://github.com/ggml-org/whisper.cpp.git "$revision"
git -C "$work/source" checkout --quiet --detach "$revision"
options=()
case "$target" in
  windows-amd64|windows-arm64)
    # The pinned ggml CPU backend rejects the MSVC compiler on ARM.
    if [[ "$target" == windows-arm64 ]]; then
      options=(-A ARM64 -T ClangCL)
    else
      options=(-A x64)
    fi
    options+=(-DCMAKE_POLICY_DEFAULT_CMP0091=NEW -DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded)
    program=bin/Release/whisper-cli.exe ;;
  linux-amd64|linux-arm64)
    options=(-DCMAKE_EXE_LINKER_FLAGS="-static-libstdc++ -static-libgcc")
    program=bin/whisper-cli ;;
  *) exit 2 ;;
esac
cmake -S "$work/source" -B "$work/build" -DCMAKE_BUILD_TYPE=Release "${options[@]}" \
  -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DGGML_BLAS=OFF \
  -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=ON -DWHISPER_BUILD_SERVER=OFF
cmake --build "$work/build" --config Release --target whisper-cli --parallel 3
cp "$work/build/$program" "$work/out/$(basename "$program")"
cp "$work/source/LICENSE" "$work/out/LICENSE"
(cd "$work/out" && "./$(basename "$program")" --help)
