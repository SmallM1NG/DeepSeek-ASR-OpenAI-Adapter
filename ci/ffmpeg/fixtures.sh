#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-only
# Only the runner's full FFmpeg creates test inputs. Never ship that executable.
set -euo pipefail
mkdir -- "${1:?pass a new fixture directory}"
cd "$1"
audio=(-f lavfi -i 'anoisesrc=d=1:r=48000:a=0.1:seed=42')
video=(-f lavfi -i 'color=black:s=64x64:r=5:d=1')
encode() { ffmpeg -nostdin -v error "${audio[@]}" "$@"; }
encode -ac 2 -c:a pcm_s24le stereo.wav
encode -c:a libmp3lame input.mp3
encode -c:a aac input.aac
encode -c:a alac lossless.m4a
encode -c:a flac input.flac
encode -c:a libvorbis vorbis.ogg
encode -c:a libopus opus.ogg
encode "${video[@]}" -c:v libx264 -c:a aac video.mp4
encode "${video[@]}" -c:v libvpx-vp9 -c:a libopus video.webm
encode -f lavfi -i 'anullsrc=r=48000:cl=mono:d=1' -map 1:a -map 0:a -c:a flac tracks.mkv
encode -c:a ac3 ac3.mkv
encode -c:a eac3 eac3.mkv
encode -c:a eac3 eac3.mp4
