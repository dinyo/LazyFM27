using System;
using System.Collections.Generic;
using BepInEx.Logging;
using HarmonyLib;
using FM.GamePlugin;
using FM.UI;
using SI.Bindable;
using SI.Bindable.Reference.Core;

namespace LazyFM27;

internal static class PlayingTimeHappiness
{
    private sealed class Channel
    {
        public int PlayerIndex;
        public string Property;
    }

    private sealed class Reading
    {
        public string Level;
        public string Status;
    }

    private static readonly object Gate = new();
    private static readonly Dictionary<Bindings.Key, Channel> Channels = new();
    private static readonly Dictionary<int, Reading> Readings = new();
    private static ManualLogSource log;
    private static bool loggedValue;
    private sealed class Capture
    {
        internal int[] Indices;
        internal Func<int, int?> Level;
        internal int Position;
        internal volatile bool Cancelled;
        internal DateTime Deadline = DateTime.UtcNow.AddSeconds(20);
        internal readonly System.Threading.Tasks.TaskCompletionSource<bool> Done = new();
    }
    private static Capture pending;
    private static Capture active;
    private static GameInteropSubsystem subsystem;
    internal static bool RepliesInstalled { get; private set; }
    private static readonly List<Bindings.Key> ownedKeys = new();
    private static ulong nextKey = 0x4C464D2800000000;
    private static DateTime batchDeadline;
    private static readonly HashSet<Bindings.Key> awaiting = new();
    private static readonly Dictionary<Bindings.Key, uint> generations = new();
    private static int replyCount;
    private static int emptyCount;
    private static int batches, uiBatches, subsystemBatches, matchedKeys, mismatches;
    private static int requestsSent, processCalls;

    internal static bool InScope(string managerClub, int? managerSquadGender, string club, string owner, int gender) =>
        !string.IsNullOrWhiteSpace(managerClub) && (managerClub == club || managerClub == owner) &&
        managerSquadGender == gender;

    // Called by the scan worker; all game API calls run in Update on Unity's thread.
    internal static void CaptureForScan(IEnumerable<int> indices, Func<int, int?> level = null)
    {
        lock (Gate) Readings.Clear();
        var request = new Capture { Level = level, Indices = System.Linq.Enumerable.ToArray(
            System.Linq.Enumerable.Distinct(System.Linq.Enumerable.Where(indices, i => i >= 0))) };
        log?.LogInfo($"Playing-time happiness: my club only, {request.Indices.Length} valid player indices.");
        if (request.Indices.Length == 0) return;
        if (System.Threading.Interlocked.CompareExchange(ref pending, request, null) != null) return;
        if (!request.Done.Task.Wait(TimeSpan.FromSeconds(22)))
        {
            request.Cancelled = true;
            System.Threading.Interlocked.CompareExchange(ref pending, null, request);
            log?.LogWarning("Playing-time happiness capture timed out; unavailable values remain empty.");
        }
    }

    internal static void Update()
    {
        try
        {
            if (active == null)
            {
                active = System.Threading.Interlocked.Exchange(ref pending, null);
                if (active == null) return;
                batches = uiBatches = subsystemBatches = matchedKeys = mismatches = 0;
                requestsSent = processCalls = 0;
                lock (Gate) { Readings.Clear(); Channels.Clear(); awaiting.Clear(); generations.Clear(); replyCount = emptyCount = 0; }
                if (active.Level != null)
                {
                    foreach (int index in active.Indices)
                    {
                        if (active.Cancelled || DateTime.UtcNow > active.Deadline) break;
                        int? level = active.Level(index);
                        active.Position++;
                        if (level.HasValue)
                            lock (Gate) Readings[index] = new Reading { Level = level.Value.ToString() };
                    }
                    log?.LogInfo($"FM native playing-time levels: {Readings.Count}/{active.Position}.");
                    FinishCapture();
                    return;
                }
                subsystem = SI.Core.GameSubsystems.Get<GameInteropSubsystem>();
                if (subsystem == null) throw new InvalidOperationException("Game interop is not initialized.");
                if (!RepliesInstalled && !subsystemInstalled) { FinishCapture(); return; }
            }
            if (active.Cancelled || DateTime.UtcNow > active.Deadline) { FinishCapture(); return; }
            if (ownedKeys.Count > 0)
            {
                subsystem.ProcessReplies();
                processCalls++;
                bool waiting;
                lock (Gate) waiting = awaiting.Count > 0;
                if (waiting && DateTime.UtcNow < batchDeadline) return;
                if (waiting) log?.LogWarning($"Happiness before close: pending={awaiting.Count}, FM unanswered={subsystem.HasUnansweredOpens}.");
                CloseOwnedChannels();
            }
            if (active.Position == active.Indices.Length) { FinishCapture(); return; }
            int end = Math.Min(active.Position + 256, active.Indices.Length);
            for (; active.Position < end; active.Position++)
            {
                var person = new PersonReference(active.Indices[active.Position]);
                foreach (uint property in new uint[] { 1886677102, 842151210 })
                {
                    var key = new Bindings.Key(++nextKey);
                    // Record explicitly: IL2CPP may expose reference arguments as base wrappers.
                    lock (Gate)
                    {
                        Channels[key] = new Channel {
                            PlayerIndex = person.Index,
                            Property = property == 1886677102 ? "level" : "status"
                        };
                        awaiting.Add(key);
                    }
                    ownedKeys.Add(key);
                    uint generation = subsystem.OpenChannel(person, new PropertyID(property), key);
                    lock (Gate) generations[key] = generation;
                }
            }
            subsystem.SendRequests();
            requestsSent++;
            batchDeadline = DateTime.UtcNow.AddSeconds(2);
        }
        catch (Exception error)
        {
            log?.LogWarning("Playing-time happiness read failed: " + error.Message);
            FinishCapture();
        }
    }

    private static void CloseOwnedChannels()
    {
        if (ownedKeys.Count == 0) return;
        foreach (var key in ownedKeys)
        {
            try { subsystem?.CloseChannel(key); }
            catch (Exception error) { log?.LogWarning("Happiness channel cleanup: " + error.Message); }
            lock (Gate) { Channels.Remove(key); awaiting.Remove(key); generations.Remove(key); }
        }
        ownedKeys.Clear();
        subsystem?.SendRequests();
        if (subsystem != null) requestsSent++;
    }

    private static void FinishCapture()
    {
        var request = active;
        bool unanswered = false;
        try { unanswered = subsystem?.HasUnansweredOpens ?? false; }
        catch { }
        try { CloseOwnedChannels(); }
        catch (Exception error) { log?.LogWarning("Happiness cleanup failed: " + error.Message); }
        if (request != null)
        {
            int received;
            lock (Gate) received = Readings.Count;
            log?.LogInfo($"Playing-time happiness scan: requested {request.Position}/{request.Indices.Length} players; received {received}; replies={replyCount}, empty={emptyCount}, batches={batches} (subsystem={subsystemBatches}, UI={uiBatches}), matchedKeys={matchedKeys}, generationMismatch={mismatches}, sends={requestsSent}, ProcessReplies={processCalls}, unanswered={unanswered}.");
        }
        active = null;
        subsystem = null;
        request?.Done.TrySetResult(true);
    }

    internal static void Install(ManualLogSource logger)
    {
        log = logger;
        try
        {
            // Observe FM's existing handler before it filters out keys not owned by the UI.
            var handler = AccessTools.Method(typeof(InteropDataHandler), "OnChannelDataChanged")
                ?? throw new MissingMethodException("InteropDataHandler.OnChannelDataChanged");
            new Harmony("lazyfm27.channel-replies").Patch(handler,
                prefix: new HarmonyMethod(typeof(PlayingTimeHappiness), nameof(ObserveReplies)));
            RepliesInstalled = true;
            log.LogInfo("Observing FM.UI.InteropDataHandler channel replies.");
        }
        catch (Exception e) { log.LogWarning("FM channel reply observer unavailable: " + e); }
        try
        {
            var handler = AccessTools.Method(typeof(GameInteropSubsystem), "OnChannelDataChanged")
                ?? throw new MissingMethodException("GameInteropSubsystem.OnChannelDataChanged");
            new Harmony("lazyfm27.happiness-replies").Patch(handler,
                prefix: new HarmonyMethod(typeof(PlayingTimeHappiness), nameof(ObserveSubsystem)));
            subsystemInstalled = true;
            log.LogInfo("Observing GameInteropSubsystem channel replies.");
        }
        catch (Exception e) { log.LogWarning("Happiness using UI replies only: " + e.Message); }
    }

    private static bool subsystemInstalled;
    private static void ObserveSubsystem(
        [HarmonyArgument(0)] Il2CppSystem.ReadOnlySpan<ulong> keys,
        [HarmonyArgument(1)] Il2CppSystem.ReadOnlySpan<uint> generations,
        [HarmonyArgument(2)] Il2CppSystem.Collections.Generic.List<SI.Core.TypedValue> values)
    {
        if (active != null) ReadBatch(keys, generations, values, false);
    }

    internal static bool TryGet(int playerIndex, out string value, out string status)
    {
        lock (Gate)
        {
            if (Readings.TryGetValue(playerIndex, out var reading))
            {
                value = NonEmpty(reading.Level) ?? NonEmpty(reading.Status);
                status = NonEmpty(reading.Status) ?? value;
                return value != null;
            }
        }

        value = null;
        status = null;
        return false;
    }

    private static void ObserveUpdate(Bindings.Key key, SI.Core.TypedValue data)
    {
        Channel channel;
        lock (Gate)
            if (!Channels.TryGetValue(key, out channel))
                return;

        var text = ReadValue(data);

        lock (Gate)
        {
            if (awaiting.Remove(key))
            {
                replyCount++;
                if (text == null) emptyCount++;
            }
            if (!Readings.TryGetValue(channel.PlayerIndex, out var reading))
                Readings[channel.PlayerIndex] = reading = new Reading();
            if (channel.Property == "level")
                reading.Level = text;
            else
                reading.Status = text;
            if (reading.Level == null && reading.Status == null)
                Readings.Remove(channel.PlayerIndex);
        }

        if (text != null && !loggedValue)
        {
            loggedValue = true;
            log.LogInfo($"FM playing-time sample: index={channel.PlayerIndex}, {channel.Property}={text}");
        }
    }

    // Native replies arrive in batches. UpdateChannelData is an outgoing operation.
    private static void ObserveReplies(
        [HarmonyArgument(0)] Il2CppSystem.ReadOnlySpan<ulong> keys,
        [HarmonyArgument(1)] Il2CppSystem.ReadOnlySpan<uint> replyGenerations,
        [HarmonyArgument(2)] Il2CppSystem.Collections.Generic.List<SI.Core.TypedValue> values)
        => ReadBatch(keys, replyGenerations, values, true);

    private static void ReadBatch(Il2CppSystem.ReadOnlySpan<ulong> keys,
        Il2CppSystem.ReadOnlySpan<uint> replyGenerations,
        Il2CppSystem.Collections.Generic.List<SI.Core.TypedValue> values, bool ui)
    {
        try
        {
            if (active == null && !Training.WaitingForReply && !Availability.Waiting) return;
            if (active != null)
            {
                batches++;
                if (ui) uiBatches++;
                else subsystemBatches++;
            }
            var ids = keys.ToArray();
            var received = replyGenerations.ToArray();
            if (ids.Length != received.Length || ids.Length != values.Count) return;
            for (int i = 0; i < ids.Length; i++)
            {
                if (ui && Availability.Waiting) Availability.Reply(ids[i], received[i], values[i]);
                if (ui && Training.WaitingForReply)
                    Training.ObserveReply(ids[i], received[i], values[i]);
                if (active != null) Decode(ids[i], received[i], values, i);
            }
        }
        catch (Exception error)
        {
            log?.LogWarning("FM channel reply decoding failed: " + error.Message);
        }
    }

    private static void Decode(ulong id, uint generation,
        Il2CppSystem.Collections.Generic.List<SI.Core.TypedValue> values, int index)
    {
        var key = new Bindings.Key(id);
        lock (Gate)
        {
            if (!awaiting.Contains(key) || !generations.TryGetValue(key, out uint expected)) return;
            matchedKeys++;
            if (expected != generation && generation != 0)
            {
                mismatches++;
                return;
            }
        }
        ObserveUpdate(key, values[index]);
    }

    private static string ReadValue(SI.Core.TypedValue data)
    {
        if (data == null) return null;
        try
        {
            return data.IsNull ? null : NonEmpty(data.AsString());
        }
        catch { return null; }
    }

    private static string NonEmpty(string value) =>
        string.IsNullOrWhiteSpace(value) ? null : value;
}
