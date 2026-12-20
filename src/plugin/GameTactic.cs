using FM.UI;
using System.IO.Pipes;
using System.Text;

namespace LazyFM27;

internal static class GameTactic
{
    private static TaskCompletionSource<byte[]> pending;

    // BestXI owns the panel. Read it only on Unity's thread, at import time.
    internal static void Update(FMTacticsPanel pitch, uint selection)
    {
        var request = Interlocked.Exchange(ref pending, null);
        if (request == null) return;
        try
        {
            if (Plugin.Active || pitch == null || pitch.panel == null || !pitch.visible ||
                !pitch.m_inPossession || pitch.m_positions == null)
                throw new InvalidOperationException("Open Tactics > In Possession in FM and retry.");

            var positions = pitch.m_positions;
            var ids = new byte[11];
            for (int i = 0; i < Math.Min(24, positions.Length); i++)
            {
                var item = positions[i];
                if (!item.DataIsValid || item.Data == null ||
                    !item.Data.TryGetValue(selection, out var value) || value == null ||
                    !int.TryParse(value.AsString(), out int slot) || slot < 0 || slot >= 11) continue;
                if (ids[slot] != 0) throw new InvalidOperationException("Ambiguous FM pitch. Reopen Tactics.");
                ids[slot] = (byte)(i + 1);
            }
            if (!ids.Contains((byte)1) || ids.Contains((byte)0))
                throw new InvalidOperationException("FM did not return all 11 positions. Reopen Tactics > In Possession.");
            request.SetResult(ids);
        }
        catch (Exception e) { request.SetException(e); }
    }

    internal static void WriteResponse(NamedPipeServerStream pipe)
    {
        var request = new TaskCompletionSource<byte[]>();
        Interlocked.Exchange(ref pending, request);
        using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
        byte[] ids;
        try { ids = request.Task.WaitAsync(TimeSpan.FromSeconds(5)).GetAwaiter().GetResult(); }
        catch (Exception e)
        {
            Interlocked.CompareExchange(ref pending, null, request);
            var bytes = Encoding.UTF8.GetBytes(e is TimeoutException ? "FM did not respond. Return to Tactics and retry." : e.Message);
            writer.Write((byte)0);
            writer.Write(bytes.Length);
            writer.Write(bytes);
            return;
        }
        writer.Write((byte)1);
        writer.Write((byte)ids.Length);
        writer.Write(ids);
    }
}
