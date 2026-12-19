using System.Diagnostics;
using System.IO.Pipes;
using System.Text;
using FM27MetaScout.ReaderApp;

namespace LazyFM27;

internal static class GameShortlist
{
    private const int MaxPlayers = 500_000;
    // FM27 MetaScout's session vector, with the RTTI location for FM 27.2.1.
    private const ulong SessionRva = 0x5093F78;
    private static readonly MemoryLayout Layout = MemoryLayout.Current;

    internal static void WriteResponse(NamedPipeServerStream pipe)
    {
        try
        {
            var result = Read();
            using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
            writer.Write((byte)1);
            writer.Write((uint)result.ids.Length);
            writer.Write(System.Runtime.InteropServices.MemoryMarshal.AsBytes(result.ids.AsSpan()));
            WriteText(writer, result.gameVersion);
            writer.Flush();
        }
        catch (Exception error) when (error is not IOException)
        {
            ScanLog.Warn("Game shortlist read failed: " + error.GetType().Name);
            using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
            writer.Write((byte)0);
            WriteText(writer, error.Message);
            writer.Flush();
        }
    }

    private static (uint[] ids, string gameVersion) Read()
    {
        int signature = SnapshotCapture.PersonSignatureRva ??
            throw new InvalidOperationException("Run Scan game in this FM session first.");
        using var process = Process.GetCurrentProcess();
        using var game = TargetProcess.Open(process);
        var m = new ProcessMemory(game, cacheImages: false);
        ulong vt = m.GpBase + SessionRva;
        ulong locator = m.Ptr(vt - 8);
        ulong type = m.GpBase + m.U32(locator + 12);
        if (!m.InGp(vt) || !m.InGp(locator) || !m.InGp(type) ||
            m.CStr(type + 16, 96) != ".?AVPERSON_SEARCH_EDIT_SESSION@@")
            throw new InvalidOperationException("Unsupported FM shortlist layout.");

        var table = new PersonTableFinder(m, Layout, reportProgress: false).FindAt(signature)
            ?? throw new InvalidOperationException("Player database changed. Run Scan game again.");
        var players = new Dictionary<ulong,uint>(table.Count * 2);
        var indices = new Dictionary<uint,uint>(table.Count);
        foreach (ulong person in table.Pointers)
        {
            var cls = m.Classify(m.Ptr(person), person, Layout);
            if (cls?.Kind != ObjectKind.Player) continue;
            ulong block = person - (ulong)cls.Hist;
            uint uid = m.U32(person + Layout.OBJ_DUNI);
            if (uid is 0 or uint.MaxValue || m.U16(block + Layout.PLAO_CA) is < 1 or > 200 ||
                m.U16(block + Layout.PLAO_PA) is < 1 or > 200) continue;
            players[person] = players[block] = uid;
        }
        for (int i = 0; i < table.Pointers.Count; i++)
            if (players.TryGetValue(table.Pointers[i], out uint uid))
                indices[(uint)table.Slots[i]] = uid;
        return (FindSession(m, vt, players, indices), m.GameVersionInfo().version);
    }

    private static uint[] FindSession(ProcessMemory m, ulong vt, Dictionary<ulong,uint> players, Dictionary<uint,uint> indices)
    {
        byte[] buffer = new byte[8 << 20];
        byte[] needle = BitConverter.GetBytes(vt);
        ulong session = 0, first = 0, last = 0;
        uint[] ids = null;
        foreach (var (region, size) in m.ReadableRegions)
        for (ulong pos = 0; pos < size; pos += (ulong)buffer.Length)
        {
            int length = (int)Math.Min(size - pos, (ulong)buffer.Length);
            if (!m.ReadBlock(region + pos, buffer, length)) continue;
            for (int i = 0; i < length;)
            {
                int hit = buffer.AsSpan(i, length - i).IndexOf(needle);
                if (hit < 0) break;
                ulong obj = region + pos + (ulong)(i + hit);
                i += hit + 1;
                if ((obj & 7) != 0 || m.Ptr(obj) != vt) continue;
                ulong start = m.Ptr(obj + 16), end = m.Ptr(obj + 24);
                if (start == 0 || end <= start || (end - start) % 8 != 0 ||
                    end - start > MaxPlayers * 8 || (start == first && end == last)) continue;
                var rows = Resolve(m, players, indices, start, end);
                if (rows == null) continue;
                if (ids != null) throw new InvalidOperationException("Multiple player lists found. Reopen Scouting > Shortlist and retry.");
                (session, first, last, ids) = (obj, start, end, rows);
            }
        }
        if (ids == null) throw new InvalidOperationException("Keep a non-empty Scouting > Shortlist open in FM and retry.");
        var check = Resolve(m, players, indices, first, last);
        if (check == null || !ids.SequenceEqual(check) || m.Ptr(session) != vt ||
            m.Ptr(session + 16) != first || m.Ptr(session + 24) != last)
            throw new InvalidOperationException("Player list changed during import. Retry.");
        return ids;
    }

    private static uint[] Resolve(ProcessMemory m, Dictionary<ulong,uint> players, Dictionary<uint,uint> indices, ulong start, ulong end)
    {
        var bytes = new byte[(int)(end - start)];
        if (!m.ReadBlock(start, bytes, bytes.Length)) return null;
        var ids = new HashSet<uint>();
        for (int i = 0; i < bytes.Length; i += 8)
        {
            ulong entry = BitConverter.ToUInt64(bytes, i);
            if (entry == 0) return null;
            if (!players.TryGetValue(entry, out uint id))
            {
                // FM 27.2.1 shortlist records: database index at +0x20,
                // UID at +0x24. Require both to identify the same live player.
                uint index = m.U32(entry + 0x20), uid = m.U32(entry + 0x24);
                if (uid != 0 && uid != uint.MaxValue &&
                    indices.TryGetValue(index, out uint expected) && expected == uid)
                {
                    ids.Add(uid);
                    continue;
                }
                for (ulong offset = 0; offset <= 0x100; offset += 8)
                    if (players.TryGetValue(m.Ptr(entry + offset), out id)) break;
                if (id == 0)
                    for (ulong offset = 8; offset <= 0x100; offset += 8)
                        if (players.TryGetValue(entry - offset, out id)) break;
            }
            if (id == 0) return null;
            ids.Add(id);
        }
        return ids.ToArray();
    }

    private static void WriteText(BinaryWriter writer, string text)
    {
        byte[] bytes = Encoding.UTF8.GetBytes(text ?? "");
        writer.Write((uint)bytes.Length);
        writer.Write(bytes);
    }
}
