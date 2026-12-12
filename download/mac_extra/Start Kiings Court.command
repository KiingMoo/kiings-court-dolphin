#!/bin/bash
# Run this once. It clears the "downloaded from the internet" lock that macOS puts on new apps, then opens Kiing's Court.
cd "$(dirname "$0")"
xattr -cr "Kiings Court GC.app"
open "Kiings Court GC.app"
