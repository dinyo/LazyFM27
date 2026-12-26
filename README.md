# LazyFM27

Tools for a lazy manager.\
(Not stable. Beware AI slop.)

![LazyFM27 My Player squad view with Best XI and Backup XI highlighting](docs/screenshot-my-player.webp)

## Requirements

BepInEx.\
Tested only on Windows, Steam, and FM 27.2.1.

## Features

- Go on holiday/vacation, but matches are still credited to the manager.
- Press conferences answered by the assistant (Send Assistant, Holiday, or automatic) are credited to the manager.
- Standard scouting stuff with meta scoring.
- Best XI with an on-possession tactic imported from the open game or built as a custom tactic.
- Set the first XI in game from Best XI.
- Load the shortlist from the game.
- Get a player's interest. (Better to just use Load Shortlist.)
- Playing-time happiness.

### In progress

- Detect the minimum bid the AI will accept.
- Set training (alpha).

## How to Use

1. Put BepInEx in the FM27 game folder.
2. Run the tools.
3. Choose the game folder.
4. Install the DLL.
5. Play the game.

---

Install [BepInEx 6 IL2CPP](https://builds.bepinex.dev/projects/bepinex_be) separately; download the latest **Unity IL2CPP, Windows x64** build. With FM closed, extract the contents of its ZIP directly into the Football Manager 27 installation folder—the folder containing `fm.exe` (for example, `...\steamapps\common\Football Manager 27`). Do not extract it inside the `BepInEx` subfolder. The result should include `BepInEx/core/` and `winhttp.dll` beside `fm.exe`.

## Build

Run `build.cmd -GamePath "<FM 27 folder>"` from the project root for a release build. Use `-Fast` for a development build. Building requires Go, Node.js/npm, and BepInEx interop assemblies for FM 27.2.1.

---

Created by AI.

Football Manager 2027.
