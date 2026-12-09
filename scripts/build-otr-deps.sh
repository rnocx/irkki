#!/bin/sh
# Build pinned OTRv4 dependencies into an explicitly chosen private prefix.
# Requires autoconf, autoconf-archive, automake, libtool, pkg-config, a C/C++
# compiler, libotr, libgcrypt, libsodium and glib development files.
set -eu
if [ "$#" -ne 1 ]; then
    echo "usage: $0 <installation-prefix>" >&2
    exit 2
fi
mkdir -p "$1"
prefix=$(cd "$1" && pwd -P)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
export PKG_CONFIG_PATH="$prefix/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
pkg-config --exists libotr libgcrypt libsodium glib-2.0
cppflags="$(pkg-config --cflags libotr libgcrypt) ${CPPFLAGS:-}"
ldflags="$(pkg-config --libs-only-L libotr libgcrypt) ${LDFLAGS:-}"
cflags=${CFLAGS:--O2 -std=gnu99 -Wno-error}
# Current autoconf/libtool can leave this empty on macOS, producing partial
# links that lose internal symbols. Set a conservative portable command size.
export lt_cv_sys_max_cmd_len=32768

git clone --quiet https://github.com/otrv4/libgoldilocks.git "$work/goldilocks"
git -C "$work/goldilocks" checkout --quiet --detach d07cb5b423995bae1155702aa949846c95d855c1
(
    cd "$work/goldilocks"
    # The x86_64 field code crashes with a general-protection fault in
    # point_mul_by_ratio_and_encode_like_eddsa on current Linux toolchains and
    # runners. The 64-bit reference arithmetic is portable and what aarch64 uses.
    if [ "$(uname -s)" = Linux ] && [ "$(uname -m)" = x86_64 ]; then
        sed -i.bak 's/\[ARCH_DIR=arch_x86_64\]/[ARCH_DIR=arch_ref64]/' configure.ac
        grep -q 'ARCH_DIR=arch_ref64' configure.ac
    fi
    autoreconf -fi
    set --
    if [ "$(uname -s)" = Darwin ] && [ "$(uname -m)" = arm64 ]; then
        set -- --host=aarch64-apple-darwin
    fi
    ./configure --prefix="$prefix" "$@"
    make -j2 CFLAGS="$cflags" WARNFLAGS='-Wall -Wextra -Wno-error'
    make check CFLAGS="$cflags" WARNFLAGS='-Wall -Wextra -Wno-error'
    ./test/test
    make install CFLAGS="$cflags" WARNFLAGS='-Wall -Wextra -Wno-error'
)
git clone --quiet https://github.com/otrv4/libotr-ng.git "$work/otrng"
git -C "$work/otrng" checkout --quiet --detach c307676a858fe9f85d9638f7a1ad8fa99999c045
(
    cd "$work/otrng"
    autoreconf -fi
    CPPFLAGS="$cppflags" LDFLAGS="$ldflags" ./configure --prefix="$prefix" --disable-debug
    make -j2 CFLAGS="$cflags"
    ./src/test/all
    make install CFLAGS="$cflags"
)
printf '\nOTRv4 dependencies installed in %s\nBuild Irkki with CGO_ENABLED=1, -tags libotrng, and PKG_CONFIG_PATH including %s/lib/pkgconfig.\n' "$prefix" "$prefix"
