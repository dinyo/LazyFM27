using System;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using BepInEx.Logging;
using BepInEx.Unity.IL2CPP.Hook;
using static System.Runtime.InteropServices.Marshal;

namespace LazyFM27;

internal static class HolidayCredit
{
    private static nint ReadIntPtr(nint address, int offset = 0) => Marshal.ReadIntPtr(address, offset);
    private const string Image = "56F41570FC37EF339E31FA95646B5247C1C3D7FE2AEA69F701A43D17783EB0E5";
    private const string Routine = "866AC0A6CA51EDE660B5E4701ACF4F2147E35BE9AE407DB76C6A7D675587DD2C";
    private const string CompStatsRoutine = "1E518ABC424D64A06721808A85803A73D13DFBCFF50F110AC78E1C87E05C33FD";
    private const string PostMatchRoutine = "70F175B49FB5EB02D6FF097B68D0E713F93B83DEDBB9C5D024E8DFDCD5DBEDE8";
    private const string EventRoutine = "62FB12D4569AE6BA2ED06CC018F511D70DAE99B0CEA2A8DEC34556BFA7947956";
    private const int RecorderOffset = 0x3720420;
    private const int CompStatsOffset = 0x236e850;
    private const int PostMatchOffset = 0x32b2e40;
    private const int EventOffset = 0xcad3d0;
    private static nint image;
    private static ManualLogSource log;
    private static INativeDetour hook;
    private static INativeDetour compStatsHook;
    private static INativeDetour postMatchHook;
    private static INativeDetour eventHook;
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate void Record(nint match, int a, int b);
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate void CompStats(nint stats, nint payload, nint match, int a, nint b, nint c, nint d, nint e, nint f);
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate int PostMatch(nint context, nint match);
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate void EventUpdate(nint a, nint match, nint payload);
    private static readonly Record Callback = Process;
    private static readonly CompStats CompStatsCallback = ProcessCompStats;
    private static readonly PostMatch PostMatchCallback = ProcessPostMatch;
    private static readonly EventUpdate EventCallback = ProcessEvent;
    private static Record original;
    private static CompStats compStatsOriginal;
    private static PostMatch postMatchOriginal;
    private static EventUpdate eventOriginal;

    internal static void Prepare(ManualLogSource logger)
    {
        if (hook != null) return;
        using var process = System.Diagnostics.Process.GetCurrentProcess();
        foreach (ProcessModule module in process.Modules)
        {
            if (!string.Equals(module.ModuleName, "game_plugin.dll", StringComparison.OrdinalIgnoreCase)) continue;
            using var file = File.OpenRead(module.FileName);
            using var sha = SHA256.Create();
            if (module.ModuleMemorySize != 0x188ff000 || Convert.ToHexString(sha.ComputeHash(file)) != Image)
                throw new InvalidOperationException("Unsupported game build.");
            image = module.BaseAddress;
            Verify(RecorderOffset, 0xb2b, Routine, "Unexpected match recorder.");
            Verify(CompStatsOffset, 0x84a, CompStatsRoutine, "Unexpected competition stats routine.");
            Verify(PostMatchOffset, 0x5a10, PostMatchRoutine, "Unexpected post-match routine.");
            Verify(EventOffset, 0x159c, EventRoutine, "Unexpected event update routine.");
            log = logger;
            hook = INativeDetour.CreateAndApply(image + RecorderOffset, Callback, out original);
            compStatsHook = INativeDetour.CreateAndApply(image + CompStatsOffset, CompStatsCallback, out compStatsOriginal);
            postMatchHook = INativeDetour.CreateAndApply(image + PostMatchOffset, PostMatchCallback, out postMatchOriginal);
            eventHook = INativeDetour.CreateAndApply(image + EventOffset, EventCallback, out eventOriginal);
            try { LineupProbe.Install(image, logger); }
            catch (Exception error) { logger.LogWarning($"Lineup probe unavailable: {error.Message}"); }
            return;
        }
        throw new InvalidOperationException("FM simulation module not loaded.");
    }

    private static void Verify(int offset, int length, string expected, string error)
    {
        var bytes = new byte[length];
        Copy(image + offset, bytes, 0, bytes.Length);
        using var sha = SHA256.Create();
        if (Convert.ToHexString(sha.ComputeHash(bytes)) != expected)
            throw new InvalidOperationException(error);
    }

    private static nint Lookup(nint table, int id)
    {
        if ((uint)id >= 5000000) return 0;
        var vector = ReadIntPtr(table, 0x80);
        if (vector == 0) return 0;
        var start = ReadIntPtr(vector);
        var length = ReadIntPtr(vector, 8) - start;
        return start != 0 && length >= (id+1)*8 && length <= 40000000
            ? ReadIntPtr(start, id*8) : 0;
    }

    // Require both identities to round-trip through this save's active tables.
    private static (nint input, int staff, int human) Side(nint match, nint payload, int side, nint teams, nint people)
    {
        var team = ReadIntPtr(payload, 8 + side*8);
        if (team == 0 || ReadIntPtr(team) != image + 0x4e9e6b8 || Lookup(teams, ReadInt32(team, 8)) != team) return default;
        var owner = ReadIntPtr(team, 0x80);
        if (owner == 0 || ReadIntPtr(owner) != image + 0x4e7cf7c || ReadByte(owner, 0x423) == 0) return default;
        var person = owner + 0x440;
        var human = ReadInt32(person, 8);
        if (ReadIntPtr(person) != image + 0x4e7cfe8 || ReadInt32(person, -4) != 0 || Lookup(people, human) != person) return default;
        var child = ReadIntPtr(match, 0x70 + side*8);
        if (child == 0) return default;
        var staff = ReadInt32(child, 0xd0);
        var assistant = Lookup(people, staff);
        if (staff == human || assistant == 0 || ReadIntPtr(assistant) != image + 0x4f49ea8 || ReadInt32(assistant, 8) != staff) return default;
        return (child + 0xd0, staff, human);
    }

    private static (nint input, int staff, int human) Resolve(nint match)
    {
        if (!Plugin.Active || match == 0) return default;
        var kind = ReadIntPtr(match);
        if (kind != image + 0x4cb7d18 && kind != image + 0x4fddb08) return default;
        var payload = ReadIntPtr(match, 0x18);
        if (payload == 0 || ReadByte(image + 0x58d9cd8) == 0) return default;
        var teams = ReadIntPtr(image + 0x58d9660);
        var people = ReadIntPtr(image + 0x58d9630);
        if (teams == 0 || ReadIntPtr(teams) != image + 0x4e443b8 ||
            people == 0 || ReadIntPtr(people) != image + 0x4e44118) return default;
        var home = Side(match, payload, 0, teams, people);
        var away = Side(match, payload, 1, teams, people);
        if (home.input != 0 && away.input != 0) return default;
        return home.input != 0 ? home : away;
    }

    private static bool Begin(nint match, out (nint input, int staff, int human) change)
    {
        change = default;
        try { change = Resolve(match); }
        catch (Exception error) { log.LogWarning(error.Message); }
        if (change.input == 0 || !Plugin.Enabled() || ReadInt32(change.input) != change.staff) return false;
        // Only FM's record call sees the substitution. Never edit career counters.
        WriteInt32(change.input, change.human);
        return true;
    }

    private static void End((nint input, int staff, int human) change) =>
        WriteInt32(change.input, change.staff);

    private static void Process(nint match, int a, int b)
    {
        if (!Begin(match, out var change)) { original(match, a, b); return; }
        try { original(match, a, b); }
        finally { End(change); }
        log.LogInfo($"Holiday credit: staff={change.staff}, manager={change.human}; original input restored.");
    }

    private static void ProcessCompStats(nint stats, nint payload, nint match, int a, nint b, nint c, nint d, nint e, nint f)
    {
        if (!Begin(match, out var change)) { compStatsOriginal(stats, payload, match, a, b, c, d, e, f); return; }
        try { compStatsOriginal(stats, payload, match, a, b, c, d, e, f); }
        finally { End(change); }
        log.LogInfo($"Holiday credit (competition stats): staff={change.staff}, manager={change.human}; original input restored.");
    }

    private static int ProcessPostMatch(nint context, nint match)
    {
        if (!Begin(match, out var change)) return postMatchOriginal(context, match);
        int result;
        try { result = postMatchOriginal(context, match); }
        finally { End(change); }
        log.LogInfo($"Holiday credit (post-match): staff={change.staff}, manager={change.human}; original input restored.");
        return result;
    }

    private static void ProcessEvent(nint a, nint match, nint payload)
    {
        if (!Begin(match, out var change)) { eventOriginal(a, match, payload); return; }
        try { eventOriginal(a, match, payload); }
        finally { End(change); }
        log.LogInfo($"Holiday credit (event update): staff={change.staff}, manager={change.human}; original input restored.");
    }
}
