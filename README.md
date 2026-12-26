# LazyFM27

Tools for me, a Lazy Manager.
(not stable, beware AI slop)

## Requirement

BepInEx
Tested only on Windows, Steam, and FM 27.2.1

## Feature

- Go on Holiday / Vacation, but matches still credited to the manager.
- Press conferences answered by the assistant (Send Assistant, Holiday, or automatic) credited to the manager.
- Standard scouting stuff with meta scoring.
- Best XI with an on-possession tactic imported from the open game or built as a custom tactic.
- Set first XI in game from Best XI
- Load shortlist from game.
- Get interest of a player. (better just use load shortlist)
- Playing time happiness.

### On progress
- AI Minimum bid
- Set training (alpha)

## How to Use

1. Put BepInEx in FM27 game folder.
2. Run tools
3. Choose game folder
4. Install dll.
5. Play the Game.

To import a Best XI shape, open FM's Tactics screen with **In Possession** selected, then click **Import from FM** in Best XI.

---

Install [BepInEx 6 IL2CPP](https://builds.bepinex.dev/projects/bepinex_be) separately; download the latest **Unity IL2CPP, Windows x64** build. With FM closed, extract the contents of its ZIP directly into the Football Manager 27 installation folder—the folder containing `fm.exe` (for example, `...\steamapps\common\Football Manager 27`). Do not extract it inside the `BepInEx` subfolder. The result should include `BepInEx/core/` and `winhttp.dll` beside `fm.exe`.

## Build

Run `build.cmd -GamePath "<FM 27 folder>"` from the project root for a release build. Use `-Fast` for a development build. Building requires Go, Node.js/npm, and BepInEx interop assemblies for FM 27.2.1.

---

Created by AI obviously.

Football Manager 2027
