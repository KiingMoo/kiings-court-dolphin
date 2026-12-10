# Kiing's Court Dolphin

Dolphin Emulator (tag `2609b`) with one small change: when the Kiing's Court launcher starts it with
`KC_NETPLAY=host|join`, Dolphin hosts or joins NetPlay by itself, writes the host code and player count to a
status file, and starts the game once enough players are in. Nobody has to click through Dolphin's windows.

- `patches/kiings-court-netplay.patch`: the whole change (3 files in `Source/Core/DolphinQt`).
- `.github/workflows/build.yml`: builds it on GitHub for Windows (x64) and macOS (Apple Silicon).

Environment variables (set by the launcher): `KC_NETPLAY`, `KC_GAME_ID`, `KC_NICK`, `KC_HOST_CODE`,
`KC_NETPLAY_STATUS`, `KC_AUTOSTART_PLAYERS`.

Dolphin is licensed GPL-2.0-or-later. This repository contains the modifications to its source.
