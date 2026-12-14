#!/bin/sh
cd "$(dirname "$0")"
exec ./Dolphin.app/Contents/MacOS/Dolphin -u "$PWD/User"
