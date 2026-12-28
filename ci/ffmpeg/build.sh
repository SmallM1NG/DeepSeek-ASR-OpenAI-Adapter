#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-only
# Cross-compile on Ubuntu. The same script can rebuild from the source bundle.
set -euo pipefail
export LC_ALL=C
here=$(cd -- "$(dirname -- "$0")" && pwd)
mkdir -- "${1:?pass a new output directory}"
out=$(cd -- "$1" && pwd)
mkdir "$out"/{bin,licenses,source}
work=$(mktemp -d)
cd "$work"

ffmpeg=ffmpeg-9.1
opus=opus-1.6.1
fetch() {
    local url=$1 hash=$2 file=${1##*/}
    if [[ -f "$here/$file" ]]; then
        cp "$here/$file" "$out/source/$file"
    else
        curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 --max-time 180 \
            -o "$out/source/$file" "$url"
    fi
    (cd "$out/source" && printf '%s  %s\n' "$hash" "$file" | sha256sum -c -)
    tar --no-same-owner -xf "$out/source/$file"
}
fetch "https://ffmpeg.org/releases/$ffmpeg.tar.xz" \
    1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433
fetch "https://downloads.xiph.org/releases/opus/$opus.tar.gz" \
    6ffcb593207be92584df15b32466ed64bbec99109f007c82205f0194572411a1

target=x86_64-w64-mingw32
cc=$target-gcc-win32
jobs=$(nproc)
prefix=$work/prefix
export PKG_CONFIG_LIBDIR=$prefix/lib/pkgconfig
unset PKG_CONFIG_PATH
(
    cd "$opus"
    CC="$cc" CFLAGS='-Os -ffunction-sections -fdata-sections' ./configure \
        --host="$target" --prefix="$prefix" --enable-static --disable-shared \
        --disable-doc --disable-extra-programs
    make -j"$jobs"
    make install
)
(
    cd "$ffmpeg"
    ./configure --enable-cross-compile --arch=x86_64 --target-os=mingw32 \
        --cross-prefix="$target-" --cc="$cc" --pkg-config=pkg-config --pkg-config-flags=--static \
        --extra-cflags='-ffunction-sections -fdata-sections' --extra-ldflags='-static -fstack-protector-strong -Wl,--gc-sections' \
        --disable-autodetect --disable-everything --disable-network --disable-avdevice \
        --disable-swscale --disable-ffplay --disable-ffprobe --disable-doc --disable-debug \
        --disable-gpl --disable-nonfree --disable-shared --enable-static --enable-small \
        --enable-w32threads --enable-swresample --enable-libopus \
        --enable-protocol=file,pipe \
        --enable-demuxer=wav,mp3,mov,matroska,ogg,flac,aac,amr,pcm_s16le \
        --enable-parser=aac,aac_latm,ac3,amr,flac,mpegaudio,opus,vorbis \
        --enable-decoder=aac,aac_latm,alac,mp1float,mp2float,mp3float,flac,opus,vorbis,amrnb,amrwb,ac3,eac3 \
        --enable-decoder='pcm_*,adpcm_ima_wav,adpcm_ms' \
        --enable-filter=aresample,aformat,atrim,anull \
        --enable-encoder=pcm_s16le,libopus --enable-muxer=pcm_s16le,ogg \
        | tee "$out/configure.txt"
    grep -Fx 'License: LGPL version 2.1 or later' "$out/configure.txt"
    make -j"$jobs" ffmpeg.exe
    cp ffmpeg.exe "$out/bin/"
    cp COPYING.LGPLv2.1 COPYING.GPLv3 LICENSE.md "$out/licenses/"
)

# No MinGW, libopus or FFmpeg DLLs may be required on the target computer.
"$target-objdump" -p "$out/bin/ffmpeg.exe" | awk '/DLL Name:/ { print $3 }' > "$out/imports.txt"
test -s "$out/imports.txt"
if grep -Ei '^(lib|avcodec|avformat|avutil|avfilter|swresample|opus|zlib|vcruntime)' "$out/imports.txt"; then
    echo 'Unexpected DLL dependency' >&2
    exit 1
fi
cp "$opus/COPYING" "$out/licenses/Opus-COPYING.txt"
cp "$opus/AUTHORS" "$out/licenses/Opus-AUTHORS.txt"
for pkg in mingw-w64-x86-64-dev gcc-mingw-w64-x86-64-win32-runtime; do
    cp "/usr/share/doc/$pkg/copyright" "$out/licenses/$pkg-copyright.txt"
done
cp "$here/build.sh" "$out/source/"
cat > "$out/BUILD.txt" <<EOF
Windows x64 audio CLI, custom build for DeepSeek ASR OpenAI Adapter.
Neither upstream source archive was modified.
FFmpeg ($ffmpeg): https://ffmpeg.org/ (LGPL-2.1-or-later, see licenses/)
Copyright (c) 2000-2026 the FFmpeg developers.
Opus ($opus): https://opus-codec.org/ (see licenses/Opus-COPYING.txt)
Build script: Copyright (c) 2026 DeepSeek ASR OpenAI Adapter contributors.
GPL-3.0-only for the script, see licenses/COPYING.GPLv3. No warranty.
Build revision: ${GITHUB_SHA:-local}

Keep source/, licenses/ and build details with the binary. To rebuild on
Ubuntu 24.04 with the packages below, run: bash source/build.sh new-output
The script uses the adjacent verified source archives before trying HTTPS.
For the compiled options, run bin/ffmpeg.exe -buildconf on Windows.

$(dpkg-query -W build-essential gcc-mingw-w64-x86-64-win32 mingw-w64-x86-64-dev binutils-mingw-w64-x86-64 nasm pkg-config make xz-utils curl)
EOF
cd "$out"
sha256sum bin/* source/* licenses/* BUILD.txt configure.txt imports.txt > SHA256SUMS
stat -c 'Windows x64 executable: %s bytes' bin/ffmpeg.exe
