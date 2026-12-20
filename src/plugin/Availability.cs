using FM.GamePlugin;
using FM.UI;
using SI.Bindable;
using SI.Bindable.Reference.Core;
using System.IO.Pipes;
using System.Text;

namespace LazyFM27;

internal static class Availability
{
    private sealed class Request
    {
        internal int[] Indices;
        internal byte[] Flags;
        internal readonly TaskCompletionSource<byte[]> Result = new();
        internal readonly DateTime Deadline = DateTime.UtcNow.AddSeconds(6);
    }

    private static Request pending, active;
    private static GameInteropSubsystem channel;
    private static ulong key = 0x41564C0000000000;
    private static readonly Dictionary<ulong,(int Player, byte Flag, uint Generation)> open = new();
    private static readonly HashSet<ulong> answered = new();
    internal static bool Waiting => active != null;

    internal static void WriteResponse(NamedPipeServerStream pipe)
    {
        using var reader = new BinaryReader(pipe, Encoding.UTF8, true);
        using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
        byte[] flags;
        try
        {
            int count = reader.ReadUInt16();
            if (count is < 1 or > 256) throw new InvalidOperationException("Invalid squad size.");
            var ids = new uint[count];
            for (int i = 0; i < count; i++) ids[i] = reader.ReadUInt32();
            var request = new Request { Indices = PlayerScreen.ResolveIndices(ids), Flags = new byte[count] };
            Interlocked.Exchange(ref pending, request);
            try { flags = request.Result.Task.WaitAsync(TimeSpan.FromSeconds(8)).GetAwaiter().GetResult(); }
            finally { Interlocked.CompareExchange(ref pending, null, request); }
        }
        catch (Exception e)
        {
            var text = Encoding.UTF8.GetBytes(e.Message);
            writer.Write((byte)0);
            writer.Write(text.Length);
            writer.Write(text);
            return;
        }
        writer.Write((byte)1);
        writer.Write(flags);
    }

    internal static void Reply(ulong id, uint generation, SI.Core.TypedValue value)
    {
        if (!open.TryGetValue(id, out var item) || (generation != 0 && generation != item.Generation)
            || value == null || value.IsNull) return;
        string text = value.AsString();
        if (!bool.TryParse(text, out bool yes))
        {
            if (!int.TryParse(text, out int count) || count < 0) return;
            yes = count > 0;
        }
        answered.Add(id);
        if (yes) active.Flags[item.Player] |= item.Flag;
    }

    internal static void Update()
    {
        try
        {
            if (active == null)
            {
                active = Interlocked.Exchange(ref pending, null);
                if (active == null) return;
                if (!PlayingTimeHappiness.RepliesInstalled || Plugin.Active)
                    throw new InvalidOperationException("FM availability service unavailable.");
                channel = SI.Core.GameSubsystems.Get<GameInteropSubsystem>();
                var properties = new Il2CppSystem.Collections.Generic.List<PropertyID>();
                PersonReference.GetPropertiesInternal(properties);
                IPlayerReference.GetPropertiesInternal(properties);
                var registry = PropertyIdentifierSet.Instance;
                var checks = new Dictionary<byte, PropertyID>();
                for (int i = 0; i < properties.Count; i++)
                {
                    var property = properties[i];
                    if (!registry.HasID(property.ID)) continue;
                    var name = registry.GetInfo(property.ID)?.Name;
                    byte flag = name switch {
                        "IsInjured" => 1, "CurrentSuspensionsClubCount" => 2,
                        "CurrentSuspensionsCount" when !checks.ContainsKey(2) => 2,
                        "PitchShirtShowUnavailableFlag" => 4, _ => 0
                    };
                    if (flag != 0 && PersonReference.AcceptsPropertyInternal(property.ID)) checks[flag] = property;
                }
                if (checks.Count == 0) throw new InvalidOperationException("FM has no supported player availability properties.");
                for (int i = 0; i < active.Indices.Length; i++)
                {
                    var player = new PersonReference(active.Indices[i]);
                    foreach (var check in checks)
                    {
                        var generation = channel.OpenChannel(player, check.Value, new Bindings.Key(++key));
                        open.Add(key, (i, check.Key, generation));
                    }
                }
                channel.SendRequests();
                return;
            }
            if (answered.Count < open.Count && DateTime.UtcNow < active.Deadline) return;
            if (answered.Count == 0) throw new InvalidOperationException("No availability data from FM. Open Tactics and retry.");
            foreach (var id in answered) active.Flags[open[id].Player] |= (byte)(open[id].Flag << 3);
            active.Result.TrySetResult(active.Flags);
        }
        catch (Exception e) { active?.Result.TrySetException(e); }
        active = null;
        foreach (var id in open.Keys)
        {
            try { channel.CloseChannel(new Bindings.Key(id)); }
            catch (Exception e) { Plugin.ReportScoutError(e.Message); }
        }
        open.Clear();
        answered.Clear();
        channel = null;
    }
}
