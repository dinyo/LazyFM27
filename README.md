# LazyFM27

Tools for me, a Lazy Manager.
(not stable, beware AI slop)

## Requirement

BepInEx
Tested only on Windows, Steam, and FM 27.2.1

## Feature

- Go on Holiday / Vacation, but matches still credited to the manager.
- Meta Scoring defaults to FM27 Match Lab. Saved selections take precedence. Choose **Meta preset → FM27 Match Lab → Load** to switch.

  Based on [Fm-Match-Lab studies](https://github.com/caiograco289/Fm-Match-Lab/tree/main/docs/studies) 12, 13b, 17 and 21. Scores are relative to attributes of 8 at natural proficiency; negative values are possible. Unknown attributes (0) are skipped. The maximum is 100. AMC and WB use published Catenaccio coefficients with AM and FB proxies for missing attributes. MC averages DM and AMC; WM averages DM and wide AM. Jumping Reach uses a convex curve. Raising both Pace and Acceleration from 8 to 13 adds 7% over their separate gains for outfield players. Curve scaling, conversion, pressure and proficiency adjustments are estimates. These studies predate 27.2.1.
- Best XI with an on-possession tactic imported from the open game or built as a custom tactic.
- Set first XI in game from Best XI
- Get interest of a player. (beta, crash potential)
- Load shortlist from game.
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
