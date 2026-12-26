using System;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Threading;
using BepInEx.Logging;
using BepInEx.Unity.IL2CPP.Hook;

namespace LazyFM27;

// FM 27.2.1 only. Redirect assistant press conference outcomes/records to the human manager.
internal static class PressConferenceCredit
{
    private const int ModuleMemorySize = 0x188ff000;
    private const string ResolveRoutine = "B137B3AA266C119F3BA41606CE210B7A24EAB51EE47B7DB2B4B40BE1E1D88543";
    private const string HistoryRoutine = "267CA9B32523BD1A8C4119F3038E20DED4FF479E932B000D0823618C01D6316A";
    private const int ResolveOffset = 0x29c8fd0;
    private const int ResolveLength = 0x44c;
    private const int HistoryOffset = 0x29ac3a0;
    private const int HistoryLength = 0x582;
    private const int PersonKindOffset = 0x4e7cfe8;
    private const int HumanOwnerKindOffset = 0x4e7cf7c;
    private const int OwnerToPerson = 0x440;
    private const int HistoryManagerField = 0x80;
    private const int HistoryAttendeeField = 0x88;
    private const int StaffKindOffset = 0x4f49e38;
    [ThreadStatic] private static (nint Team, nint Owner, nint Staff) pending;
    private const int TeamKindOffset = 0x4e9e6b8;

    private static nint image;
    private static ManualLogSource log;
    private static INativeDetour resolveHook;
    private static INativeDetour historyHook;
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate nint ResolveAttendee(nint referenceId, nint history, nint outA, nint outB, nint context);
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate nint CreateHistory(nint context, nint manager, nint referenceA, nint flagA,
        nint referenceB, nint valueB, nint valueC, nint flagB, nint flagC);
    private static readonly ResolveAttendee ResolveCallback = Resolve;
    private static readonly CreateHistory HistoryCallback = History;
    private static ResolveAttendee resolveOriginal;
    private static CreateHistory historyOriginal;
    private static bool retryWarned;
    private static int retryFrames;
    private static int diagnosticCalls;

    internal static void Prepare(ManualLogSource logger)
    {
        log = logger;
        if (resolveHook != null) return;
        using var process = Process.GetCurrentProcess();
        foreach (ProcessModule module in process.Modules)
        {
            if (!string.Equals(module.ModuleName, "game_plugin.dll", StringComparison.OrdinalIgnoreCase)) continue;
            if (module.ModuleMemorySize != ModuleMemorySize)
                throw new InvalidOperationException("Unsupported game build.");
            image = module.BaseAddress;
            Verify(ResolveOffset, ResolveLength, ResolveRoutine, "Unexpected press conference speaker resolver.");
            Verify(HistoryOffset, HistoryLength, HistoryRoutine, "Unexpected press conference history routine.");
            resolveHook = INativeDetour.CreateAndApply(image + ResolveOffset, ResolveCallback, out resolveOriginal);
            historyHook = INativeDetour.CreateAndApply(image + HistoryOffset, HistoryCallback, out historyOriginal);
            log.LogInfo("Press conference credit hooks installed.");
            return;
        }
        throw new InvalidOperationException("FM simulation module not loaded.");
    }

    // Plugin.Load runs before the FM simulation module is guaranteed to be mapped; retry from Update.
    internal static void Poll()
    {
        if (resolveHook != null || log == null || ++retryFrames < 120) return;
        retryFrames = 0;
        try { Prepare(log); }
        catch (Exception error)
        {
            if (retryWarned) return;
            retryWarned = true;
            log.LogWarning($"Press conference credit waiting: {error.Message}");
        }
    }

    private static void Verify(int offset, int length, string expected, string error)
    {
        var bytes = new byte[length];
        Marshal.Copy(image + offset, bytes, 0, bytes.Length);
        using var sha = SHA256.Create();
        if (Convert.ToHexString(sha.ComputeHash(bytes)) != expected)
            throw new InvalidOperationException(error);
    }

    // The global speaker resolver is intentionally not overridden: returning the
    // manager there changes who answers and breaks follow-up news. Only the history
    // creator below performs attribution, after the assistant has answered.
    private static nint Resolve(nint referenceId, nint history, nint outA, nint outB, nint context)
    {
        var result = resolveOriginal(referenceId, history, outA, outB, context);
        pending = default;
        try
        {
            if (!Plugin.PressConferenceEnabled()) return result;
            var owner = ManagerOwnerFromTeam(referenceId);
            if (owner != 0 && history == owner + OwnerToPerson &&
                TryReadPtr(result, out var kind) && kind == image + StaffKindOffset)
                pending = (referenceId, owner, result);
            LogDiagnostic(referenceId, history, outA, outB, context, result, owner);
        }
        catch (Exception error) { log?.LogWarning(error.Message); }
        return result;
    }

    private static void LogDiagnostic(nint rcx, nint rdx, nint r8, nint r9, nint arg5,
        nint result, nint manager)
    {
        var sequence = Interlocked.Increment(ref diagnosticCalls);
        if (sequence > 50) return;
        TryReadPtr(rcx, out var contextKind);
        var team = rcx;
        var owner = team != 0 && TryReadPtr(team + 0x80, out var candidateOwner) ? candidateOwner : (nint)0;
        var resultKind = result != 0 && TryReadPtr(result, out var candidateKind) ? candidateKind : (nint)0;
        log?.LogInfo(
            $"Press conference diagnostic #{sequence}: " +
            $"rcx=0x{rcx:X} rcxKind=0x{contextKind - image:X} rdx=0x{rdx:X} " +
            $"r8=0x{r8:X} r9=0x{r9:X} arg5=0x{arg5:X} " +
            $"team=0x{team:X} owner=0x{owner:X} " +
            $"result=0x{result:X} resultKind=0x{resultKind - image:X} manager=0x{manager:X}");
    }

    // 29cafc3 converts the selected speaker to PERSON before 29cb0ad.
    // Match that exact view before registration. Never modify a registered record.
    private static nint History(nint context, nint manager, nint referenceA, nint flagA,
        nint referenceB, nint valueB, nint valueC, nint flagB, nint flagC)
    {
        var match = pending;
        pending = default;
        var speaker = manager;
        try
        {
            if (match.Team != 0 && Plugin.PressConferenceEnabled())
            {
                var team = GetTeam(referenceB);
                if (team == match.Team && ManagerOwnerFromTeam(team) == match.Owner &&
                    TryReadPtr(match.Staff, out var kind) && kind == image + StaffKindOffset &&
                    TryReadInt32(kind + 4, out var offset) && manager == match.Staff + offset)
                    speaker = match.Owner + OwnerToPerson;
                log?.LogInfo($"Press history team=0x{team:X} expected=0x{match.Team:X} staff=0x{match.Staff:X} input=0x{manager:X} selected=0x{speaker:X}");
            }
        }
        catch (Exception error)
        {
            log?.LogWarning($"Press conference credit history ignored: {error.Message}");
        }
        var record = historyOriginal(context, speaker, referenceA, flagA, referenceB, valueB, valueC, flagB, flagC);
        if (speaker != manager && record != 0)
        {
            TryReadPtr(record + HistoryManagerField, out var stored);
            TryReadPtr(record + HistoryAttendeeField, out var other);
            log?.LogInfo($"Press history stored80=0x{stored:X} stored88=0x{other:X} managerMatch={stored == speaker}");
        }
        return record;
    }

    // Diagnostic log proves the resolver's first argument is the team object itself
    // (kind 0x4e9e6b8). Other callers/history paths pass a context whose +0x30 is the
    // team, so accept that only as a fallback.
    private static nint GetTeam(nint context)
    {
        if (context == 0) return 0;
        if (TryReadPtr(context, out var kind) && kind == image + TeamKindOffset) return context;
        return TryReadPtr(context + 0x30, out var team) ? team : 0;
    }

    private static nint ManagerOwnerFromTeam(nint team)
    {
        if (!TryReadPtr(team, out var kind) || kind != image + TeamKindOffset) return 0;
        if (team == 0 || !TryReadPtr(team + 0x80, out var owner) || owner == 0) return 0;
        return ValidateHumanOwner(owner) ? owner : 0;
    }

    private static bool ValidateHumanOwner(nint owner)
    {
        // Identity, not holiday state: manual Send Assistant happens while the manager
        // is not on holiday, so the +0x423 byte must not gate validation.
        if (!TryReadPtr(owner, out var ownerKind) || ownerKind != image + HumanOwnerKindOffset) return false;
        var person = owner + OwnerToPerson;
        return TryReadPtr(person, out var personKind) && personKind == image + PersonKindOffset &&
            TryReadInt32(person - 4, out var adjustment) && adjustment == 0;
    }

    [DllImport("kernel32.dll")]
    private static extern unsafe bool ReadProcessMemory(nint process, nint address,
        void* buffer, nuint size, out nuint copied);

    private static unsafe bool TryReadPtr(nint address, out nint value)
    {
        value = 0;
        if (address == 0) return false;
        byte* buffer = stackalloc byte[sizeof(nint)];
        if (!ReadProcessMemory((nint)(-1), address, buffer, (nuint)sizeof(nint), out var copied) ||
            copied != (nuint)sizeof(nint))
            return false;
        value = *(nint*)buffer;
        return true;
    }

    private static unsafe bool TryReadInt32(nint address, out int value)
    {
        value = 0;
        if (address == 0) return false;
        byte* buffer = stackalloc byte[sizeof(int)];
        if (!ReadProcessMemory((nint)(-1), address, buffer, (nuint)sizeof(int), out var copied) ||
            copied != (nuint)sizeof(int))
            return false;
        value = *(int*)buffer;
        return true;
    }

}
