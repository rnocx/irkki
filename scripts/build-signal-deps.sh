#!/bin/sh
# Build the pinned libsignal C library into an explicitly chosen private prefix.
# Requires git, a Rust toolchain from rustup (the repository pins its own and
# rustup fetches it), protoc, cmake and a C/C++ compiler. The result is AGPL-3.0
# code: a binary linked against it with -tags libsignal is AGPL-3.0 too.
# Set LIBSIGNAL_SRC to reuse a checkout and CARGO_TARGET_DIR to keep build output.
set -eu
if [ "$#" -ne 1 ]; then
    echo "usage: $0 <installation-prefix>" >&2
    exit 2
fi
tag=v0.109.1
commit=10415b1cce9e96880e6c0161d0380ec133790efc
mkdir -p "$1"
prefix=$(cd "$1" && pwd -P)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
command -v protoc >/dev/null || { echo "protoc is required" >&2; exit 1; }
PROTOC=$(command -v protoc)
export PROTOC

src=${LIBSIGNAL_SRC:-}
if [ -z "$src" ]; then
    src="$work/libsignal"
    git clone --quiet --depth 1 --branch "$tag" https://github.com/signalapp/libsignal.git "$src"
fi
if [ "$(git -C "$src" rev-parse HEAD)" != "$commit" ]; then
    echo "libsignal checkout is not $tag ($commit)" >&2
    exit 1
fi
export CARGO_TARGET_DIR=${CARGO_TARGET_DIR:-$work/target}
(cd "$src" && cargo build -p libsignal-ffi --release)
mkdir -p "$prefix/lib" "$prefix/include" "$prefix/share"
cp "$CARGO_TARGET_DIR/release/libsignal_ffi.a" "$prefix/lib/"
cp "$src/swift/Sources/SignalFfi/signal_ffi.h" "$prefix/include/"
# Binaries that link this library are AGPL-3.0 and must carry its license.
cp "$src/LICENSE" "$prefix/share/libsignal-LICENSE"
echo "libsignal $tag installed in $prefix"
