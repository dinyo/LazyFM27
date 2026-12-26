using System;
using System.IO;
using System.Security.Cryptography;
using BepInEx;
using BepInEx.Unity.IL2CPP;
using FM.UI;
using HarmonyLib;

namespace LazyFM27;

[BepInPlugin("lazyfm27", "LazyFM27", "1.6.0")]
[HarmonyPatch]
public sealed class Plugin : BasePlugin
{
    private const string SupportedGameHash = "56F41570FC37EF339E31FA95646B5247C1C3D7FE2AEA69F701A43D17783EB0E5";
    private static Plugin current;
    internal static volatile bool Active;
    internal static void ReportScoutError(string kind) => current.Log.LogWarning($"Scout: {kind}");
    internal static void ReportCalendar(int team, string property) =>
        current.Log.LogInfo($"Training calendar reply team={team} property={property}");
    internal static void ReportTraining(int team, DateTime date, int slot, int old, int next) =>
        current.Log.LogInfo($"Training request team={team} date={date:yyyy-MM-dd} slot={slot} session={old}->{next}");
    internal static void ReportNavigation(uint id, int index) =>
        current.Log.LogInfo($"Player profile requested: UID={id}, person index={index}");
    internal static void ReportSaveTracking(string message) =>
        current?.Log.LogInfo($"Save tracking: {message}");

    public override void Load()
    {
        var module = Path.Combine(Paths.GameRootPath, "fm_Data", "Plugins", "x86_64", "game_plugin.dll");
        if (!IsSupportedGame(module))
        {
            Log.LogWarning("Unsupported game build. LazyFM27 requires the verified FM 27.2.1 plugin binary.");
            return;
        }
        current = this;
        AddComponent<PlayerScreen>();
        Scout.Start();
        var harmony = new Harmony("lazyfm27");
        try
        {
            harmony.PatchAll(typeof(Plugin));
            FM27MetaScout.ReaderApp.SaveTracking.Install(harmony);
            SelectionProbe.Install(Log);
            PlayingTimeHappiness.Install(Log);
            BestXI.Install(Log);
            Log.LogInfo($"LazyFM27 loaded: Holiday credit 27.2.1. Live toggle enabled; {Training.BuildMarker}.");
        }
        catch (Exception error)
        {
            harmony.UnpatchSelf();
            Log.LogError(error);
        }
        try { PressConferenceCredit.Prepare(Log); }
        catch (Exception error)
        {
            if (error.Message != "FM simulation module not loaded.")
                Log.LogWarning($"Press conference credit inactive: {error.Message}");
        }
    }

    private static bool IsSupportedGame(string module)
    {
        try
        {
            if (!File.Exists(module) ||
                System.Diagnostics.FileVersionInfo.GetVersionInfo(module).FileVersion != "27.2.1")
                return false;

            using var file = File.OpenRead(module);
            using var sha = SHA256.Create();
            return Convert.ToHexString(sha.ComputeHash(file)) == SupportedGameHash;
        }
        catch (IOException) { return false; }
        catch (UnauthorizedAccessException) { return false; }
    }

    // Only eligible results reach this check. Allow Go to replace the file during a read.
    internal static bool Enabled()
    {
        try
        {
            var section = "";
            var enabled = false;
            using var file = new FileStream(Path.Combine(Paths.ConfigPath, "fm27holidaycredit.cfg"),
                FileMode.Open, FileAccess.Read, FileShare.ReadWrite | FileShare.Delete);
            using var reader = new StreamReader(file);
            while (reader.ReadLine() is string raw)
            {
                var line = raw.Trim();
                if (line.StartsWith("[") && line.EndsWith("]"))
                    section = line.ToLowerInvariant();
                var pair = line.Split('=', 2);
                if (pair.Length != 2) continue;
                var key = section + pair[0].Trim().ToLowerInvariant();
                var active = pair[1].Trim().Equals("true", StringComparison.OrdinalIgnoreCase);
                if (key == "[experimental]testholidaycredit") enabled = active;
                if (active && (key == "[general]enabled" || key == "[experimental]blockhumanteamcontrolchanged"))
                    return false;
            }
            return enabled;
        }
        catch (IOException) { return false; }
        catch (UnauthorizedAccessException) { return false; }
    }

    internal static bool PressConferenceEnabled()
    {
        try
        {
            var section = "";
            var enabled = false;
            using var file = new FileStream(Path.Combine(Paths.ConfigPath, "fm27holidaycredit.cfg"),
                FileMode.Open, FileAccess.Read, FileShare.ReadWrite | FileShare.Delete);
            using var reader = new StreamReader(file);
            while (reader.ReadLine() is string raw)
            {
                var line = raw.Trim();
                if (line.StartsWith("[") && line.EndsWith("]"))
                    section = line.ToLowerInvariant();
                var pair = line.Split('=', 2);
                if (pair.Length != 2) continue;
                if (section + pair[0].Trim().ToLowerInvariant() != "[experimental]creditpressconference") continue;
                enabled = pair[1].Trim().Equals("true", StringComparison.OrdinalIgnoreCase);
            }
            return enabled;
        }
        catch (IOException) { return false; }
        catch (UnauthorizedAccessException) { return false; }
    }

    [HarmonyPrefix, HarmonyPatch(typeof(ContinueManagerModule), nameof(ContinueManagerModule.GoingOrReturningFromHolidayEvent))]
    private static void Transition(GoOnHolidayEvent __0)
    {
        if (Active && __0 != null && __0.ReturnFromHoliday) SelectionProbe.EndHoliday();
        Active = false;
        if (__0 == null || __0.ReturnFromHoliday || __0.HolidayReference == null) return;
        try {
            HolidayCredit.Prepare(current.Log);
            Active = true;
            SelectionProbe.BeginHoliday();
            current.Log.LogInfo("Holiday started. Credit will follow the live setting.");
        }
        catch (Exception error) { current.Log.LogWarning($"Holiday credit inactive: {error.Message}"); }
    }
}
