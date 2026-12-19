using System;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using BepInEx.Logging;
using BepInEx.Unity.IL2CPP.Hook;

namespace LazyFM27;

// FM 27.2.1 only. Observe the candidate list, never replace its entries.
internal static class LineupProbe
{
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate void Select(nint context, nint staff, nint players, nint side);
    private static readonly Select Callback = Observe;
    private static Select original;
    private static INativeDetour hook;
    private static ManualLogSource log;
    private static nint image;
    private static int calls, matches;

    internal static void Reset() { calls = matches = 0; }
    internal static string Summary => $"Lineup probe: calls={calls}, human team calls={matches}, installed={hook != null}";

    internal static void Install(nint module, ManualLogSource logger)
    {
        if (hook != null) return;
        var entry = module + 0x4594e70;
        var bytes = new byte[0x33d];
        Marshal.Copy(entry, bytes, 0, bytes.Length);
        using var sha = SHA256.Create();
        if (Convert.ToHexString(sha.ComputeHash(bytes)) !=
            "2FD7F8E4C33BDCA16715FAF9E61DE666BC6ECBBC396E3529F524EEE3DF144902")
            throw new InvalidOperationException("Unexpected selection routine.");
        image = module;
        log = logger;
        hook = INativeDetour.CreateAndApply(entry, Callback, out original);
        log.LogInfo("Lineup probe installed: candidate lists only.");
    }

    [DllImport("kernel32.dll")]
    private static extern unsafe bool ReadProcessMemory(nint process, nint address,
        void* destination, nuint length, out nuint copied);

    private static unsafe T Read<T>(nint address) where T : struct
    {
        var size = Marshal.SizeOf<T>();
        byte* buffer = stackalloc byte[size];
        if (!ReadProcessMemory(-1, address, buffer, (nuint)size, out var copied)
            || copied != (nuint)size) throw new InvalidOperationException("Unreadable field");
        return MemoryMarshal.Read<T>(new ReadOnlySpan<byte>(buffer, size));
    }

    private static string Team(nint side, out bool human)
    {
        human = false;
        // Caller supplies side base + 0x70; team is at base + 0xb0.
        var team = Read<nint>(side + 0x40);
        if (team == 0) return "missing";
        if (Read<nint>(team) != image + 0x4e9e6b8) return "unexpected team type";
        var id = Read<int>(team + 8);
        var owner = Read<nint>(team + 0x80);
        if (owner == 0) return $"{id} no manager";
        if (Read<nint>(owner) != image + 0x4e7cf7c) return $"{id} non-human manager";
        human = Read<byte>(owner + 0x423) != 0;
        return $"{id} human holiday={human}";
    }

    private static string Candidates(nint vector)
    {
        var start = Read<nint>(vector);
        var size = Read<nint>(vector + 8) - start;
        if (size < 0 || size > 200 * 8 || size % 8 != 0) return "invalid range";
        var ids = new string[(int)size / 8];
        for (int i = 0; i < ids.Length; i++)
        {
            var player = Read<nint>(start + i * 8);
            if (player == 0) { ids[i] = "-"; continue; }
            // Same virtual base adjustment as 4594F05 and 459517B.
            var offset = Read<int>(Read<nint>(player + 8) + 4);
            if ((uint)offset > 4096) return "invalid player offset";
            var person = player + offset + 8;
            ids[i] = $"{Read<int>(person + 8)}:{Read<uint>(person + 12)}";
        }
        return $"{ids.Length} [{string.Join(",", ids)}]";
    }

    private static void Observe(nint context, nint staff, nint players, nint side)
    {
        string team = "unreadable";
        int sequence = 0;
        string before = null;
        try
        {
            if (Plugin.Active && side != 0)
            {
                sequence = Interlocked.Increment(ref calls);
                if (sequence <= 32) before = Candidates(players);
                team = Team(side, out var human);
                if (human && Interlocked.Increment(ref matches) <= 32 && before == null)
                    before = Candidates(players);
            }
        }
        catch (Exception e) { log.LogWarning($"Lineup probe input: {e.Message}"); }

        original(context, staff, players, side);
        if (before == null) return;
        try
        {
            var after = Candidates(players);
            log.LogInfo($"Lineup probe #{sequence} team={team} index:UID before={before} after={(before == after ? "unchanged" : after)}");
        }
        catch (Exception e) { log.LogWarning($"Lineup probe output: {e.Message}"); }
    }
}
