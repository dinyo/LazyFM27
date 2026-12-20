using BepInEx.Logging;
using FM.UI;
using FM.GamePlugin;
using HarmonyLib;
using SI.Interop;
using FM27MetaScout.ReaderApp;
using TypedValue = SI.Core.TypedValue;
using System.IO.Pipes;
using System.Text;

namespace LazyFM27;

internal static class BestXI
{
    private const uint Pick = 826434931, Selection = 0x54536978;
    private static readonly TimeSpan PickInterval = TimeSpan.FromMilliseconds(500);
    private static readonly TimeSpan RetryInterval = TimeSpan.FromSeconds(1);
    private const int MaxAttemptsPerPosition = 3;
    private static ManualLogSource log;
    private static FMTacticsPanel pitch;
    private static InteropReference tactic;
    private static GameInteropSubsystem channel;
    private static Request pending;

    private sealed class Request
    {
        internal int Team, Sent;
        internal readonly Dictionary<int,int> Players = new();
        internal readonly Dictionary<int,int> Attempts = new();
        internal readonly TaskCompletionSource<string> Result = new();
        internal readonly DateTime Deadline = DateTime.UtcNow.AddSeconds(30);
        internal FMTacticsPanel Pitch;
        internal InteropReference Target;
        internal int LastPosition;
        internal DateTime LastSentAt;
        internal ProcessMemory Memory;
        internal readonly byte[] Starters = new byte[11 * sizeof(int)];
        internal int PlayerAt(int slot) => BitConverter.ToInt32(Starters, slot * sizeof(int));

        // FM 27.2.1: the manager's team tree stores the selection inline at
        // node + 0x20. Its first 11 slots contain person indices (-1 if empty).
        internal void ReadStarters()
        {
            var m = Memory;
            ulong managers = m.Ptr(m.GpBase + 0x58cd8d0);
            ulong first = m.Ptr(managers + 32);
            if (first == 0 || m.Ptr(managers + 40) != first + 8)
                throw new InvalidOperationException("FM manager changed.");
            ulong manager = m.Ptr(first);
            ulong node = m.Ptr(m.Ptr(manager) + 8);
            uint id = (uint)Team & 0xffffff;
            for (int depth = 0; depth < 32 && node != 0; depth++)
            {
                if ((m.U32(node + 24) & 0xff00) != 0) break;
                uint current = m.U32(node + 32);
                if (current != id)
                {
                    node = m.Ptr(node + (id < current ? 0UL : 16UL));
                    continue;
                }
                if (!m.ReadBlock(node + 0x1060, Starters, Starters.Length)) break;
                return;
            }
            throw new InvalidOperationException("Cannot read the managed team's starting XI.");
        }
    }

    internal static void Install(ManualLogSource logger)
    {
        log = logger;
        var harmony = new Harmony("lazyfm27.bestxi");
        harmony.Patch(AccessTools.Method(typeof(GameInteropSubsystem), "OpenChannel"),
            prefix: new HarmonyMethod(typeof(BestXI), nameof(ObserveTarget)));
        harmony.Patch(AccessTools.Method(typeof(FMTacticsPanel), "OnTacticPositionsValueChanged"),
            postfix: new HarmonyMethod(typeof(BestXI), nameof(ObservePitch)));
        log.LogInfo("Best XI pitch observer ready.");
    }

    private static void ObserveTarget(GameInteropSubsystem __instance, InteropReference __0)
    {
        try
        {
            if (__0 == null || __0.ID.ID != 2003981123 || !__0.TryGetProperty(0x64726566, out var team)) return;
            if (tactic == null || !tactic.TryGetProperty(0x64726566, out var old) || old != team)
                log.LogInfo($"Best XI tactic team={team}");
            tactic = __0;
            channel = __instance;
        }
        catch (Exception e) { log.LogWarning(e.Message); }
    }

    private static void ObservePitch(FMTacticsPanel __instance)
    {
        try
        {
            if (!__instance.m_inPossession || __instance.TacticReferenceName != "tactic") return;
            pitch = __instance;
        }
        catch (Exception e) { log.LogWarning("Best XI pitch: " + e.Message); }
    }

    internal static void WriteResponse(NamedPipeServerStream pipe)
    {
        string error;
        try
        {
            using var reader = new BinaryReader(pipe, Encoding.UTF8, true);
            if (reader.ReadInt32() != Environment.ProcessId) throw new InvalidOperationException("FM session changed.");
            int team = reader.ReadInt32();
            var ids = new uint[11];
            var positions = new int[11];
            for (int i = 0; i < 11; i++)
            {
                ids[i] = reader.ReadUInt32();
                positions[i] = reader.ReadByte();
            }
            if (positions.Any(p => p < 1 || p > 24) || !positions.Contains(1) || ids.Any(id => id is 0 or uint.MaxValue))
                throw new InvalidOperationException("Invalid starting XI.");
            var indices = PlayerScreen.ResolveIndices(ids);
            using var process = System.Diagnostics.Process.GetCurrentProcess();
            using var game = TargetProcess.Open(process);
            var request = new Request { Team = team, Memory = new ProcessMemory(game, cacheImages: false) };
            for (int i = 0; i < 11; i++) request.Players.Add(positions[i], indices[i]);
            if (Interlocked.CompareExchange(ref pending, request, null) != null)
                throw new InvalidOperationException("Another selection is pending.");
            if (!request.Result.Task.Wait(31000))
            {
                Interlocked.CompareExchange(ref pending, null, request);
                throw new InvalidOperationException("FM timed out. Check the starting XI before retrying.");
            }
            error = request.Result.Task.Result;
        }
        catch (Exception e) { error = e.Message; }
        using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
        writer.Write(error == null ? (byte)1 : (byte)0);
        if (error == null) return;
        var bytes = Encoding.UTF8.GetBytes(error);
        writer.Write(bytes.Length);
        writer.Write(bytes);
    }

    internal static void Update()
    {
        GameTactic.Update(pitch, Selection);
        var r = Volatile.Read(ref pending);
        if (r == null) return;
        string error = null;
        try
        {
            if (DateTime.UtcNow > r.Deadline)
                throw new InvalidOperationException($"FM did not confirm pitch position {r.LastPosition}.");
            if (Plugin.Active || tactic == null || !tactic.TryGetProperty(0x64726566, out var team) || team != r.Team ||
                pitch == null || pitch.panel == null || !pitch.visible || !pitch.m_inPossession || pitch.m_positions == null)
                throw new InvalidOperationException("Open your first team's Tactics screen in FM.");
            r.Pitch ??= pitch;
            r.Target ??= tactic;
            if (r.Pitch != pitch) throw new InvalidOperationException("FM tactics screen changed.");
            // FM pitch array is indexed by PositionID - 1. The actual selection
            // index is independent of the pitch order (e.g. AML 10, ST 9).
            var slots = new Dictionary<int,int>();
            var positions = pitch.m_positions;
            foreach (int id in r.Players.Keys)
            {
                if (id > positions.Length) continue;
                var item = positions[id - 1];
                if (!item.DataIsValid) continue;
                var row = item.Data;
                if (row == null || !row.TryGetValue(Selection, out var slot) ||
                    !int.TryParse(slot.AsString(), out int index) || index < 0 || index >= 11) continue;
                slots.Add(id, index);
            }
            if (slots.Count != 11 || slots.Values.Distinct().Count() != 11)
                throw new InvalidOperationException("FM pitch slots unavailable or formation differs from Best XI.");
            r.ReadStarters();
            if (r.LastPosition != 0)
            {
                int slot = slots[r.LastPosition];
                int actual = r.PlayerAt(slot);
                int expected = r.Players[r.LastPosition];
                if (actual != expected)
                {
                    if (DateTime.UtcNow - r.LastSentAt < RetryInterval) return;
                    int attempts = r.Attempts[r.LastPosition];
                    if (attempts >= MaxAttemptsPerPosition)
                        throw new InvalidOperationException(
                            $"FM did not confirm pitch position {r.LastPosition} " +
                            $"(slot {slot}: expected person {expected}, found {actual} after {attempts} attempts).");
                    SendPick(r, r.LastPosition, slot, expected);
                    return;
                }
                if (DateTime.UtcNow - r.LastSentAt < PickInterval) return;
                log.LogInfo($"Best XI confirmed: position={r.LastPosition}, slot={slot}, person={expected}");
                r.LastPosition = 0;
            }
            foreach (var pair in r.Players)
            {
                var slot = slots[pair.Key];
                if (r.PlayerAt(slot) == pair.Value) continue;
                SendPick(r, pair.Key, slot, pair.Value);
                return;
            }
            log.LogInfo($"Best XI verified all 11 starters after {r.Sent} picks.");
        }
        catch (Exception e)
        {
            error = e.Message + (r.Sent > 0 ? $" Check FM: {r.Sent} pick requests sent." : "");
            log.LogWarning("Best XI: " + error);
        }
        Interlocked.CompareExchange(ref pending, null, r);
        r.Result.TrySetResult(error);
    }

    private static void SendPick(Request r, int position, int slot, int person)
    {
        var row = new SI.Core.Record();
        // Mirror the complete record emitted by FM's Pick Player UI.
        row.Add(0x706C7972, TypedValue.Create(new PersonReference(person)));
        row.Add(0x61766742, TypedValue.Create(-1));
        row.Add(0x70496479, TypedValue.Create(person));
        row.Add(0x57487955, TypedValue.Create(slot));
        row.Add(Selection, TypedValue.Create(slot));
        var data = new SI.Core.Record();
        data.Add(0x7074766C, TypedValue.Create(2));
        data.Add(0x71764A36, TypedValue.Create(row));

        r.LastPosition = position;
        r.LastSentAt = DateTime.UtcNow;
        r.Attempts.TryGetValue(position, out int attempts);
        r.Attempts[position] = attempts + 1;
        r.Sent++;
        log.LogInfo($"Best XI pick: position={position}, slot={slot}, person={person}, attempt={attempts + 1}");
        channel.SendEvent(Pick, r.Target, TypedValue.Create(data));
        channel.SendRequests();
    }
}
