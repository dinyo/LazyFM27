using System.Diagnostics;
using System.IO.Pipes;
using System.Runtime.InteropServices;
using System.Text;
using FM27MetaScout.ReaderApp;

namespace LazyFM27;

internal static class Interest
{
    private sealed class Request
    {
        internal uint Club;
        internal uint[] Ids;
        internal int[] Indices;
        internal readonly TaskCompletionSource<byte[]> Result = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly DateTime Deadline = DateTime.UtcNow.AddSeconds(6);
    }

    private static Request pending;

    internal static void WriteResponse(NamedPipeServerStream pipe)
    {
        using var reader = new BinaryReader(pipe, Encoding.UTF8, true);
        using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
        byte[] result;
        try
        {
            uint club = reader.ReadUInt32();
            int count = reader.ReadByte();
            if (club == 0 || count is < 1 or > 4) throw new InvalidOperationException("Invalid interest request.");
            var ids = new uint[count];
            for (int i = 0; i < count; i++) ids[i] = reader.ReadUInt32();
            var indices = PlayerScreen.ResolveIndices(ids);
            var request = new Request { Club = club, Ids = ids, Indices = indices };
            Interlocked.Exchange(ref pending, request);
            try { result = request.Result.Task.WaitAsync(TimeSpan.FromSeconds(8)).GetAwaiter().GetResult(); }
            finally { Interlocked.CompareExchange(ref pending, null, request); }
        }
        catch (Exception e) when (e is not IOException)
        {
            var message = Encoding.UTF8.GetBytes(e.Message);
            writer.Write((byte)0);
            writer.Write(message.Length);
            writer.Write(message);
            return;
        }
        writer.Write((byte)1);
        writer.Write(result);
    }

    internal static void Update()
    {
        var request = Interlocked.Exchange(ref pending, null);
        if (request == null) return;
        try
        {
            if (Plugin.Active || DateTime.UtcNow > request.Deadline)
                throw new InvalidOperationException("Pause FM and retry the interest check.");
            using var process = Process.GetCurrentProcess();
            using var game = TargetProcess.Open(process);
            request.Result.TrySetResult(Evaluate(new ProcessMemory(game, cacheImages: false), request));
        }
        catch (Exception e) { request.Result.TrySetException(e); }
    }

    // FM 27.2.1 x64, PERSON_INTERESTED[_LOAN]_FILTER_RULE virtual slot 33.
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate byte Filter(nint rule, nint candidate, nint context);

    private static Filter Bind(ProcessMemory m, ulong vtable, ulong expected)
    {
        ulong entry = m.Ptr(vtable + 33 * 8);
        if (entry != expected || m.Ptr(entry) != 0x5441554156415741)
            throw new InvalidOperationException("Unsupported FM interest filter.");
        return Marshal.GetDelegateForFunctionPointer<Filter>((nint)entry);
    }

    private static byte[] Evaluate(ProcessMemory m, Request request)
    {
        ulong b = m.GpBase;
        ulong managers = m.Ptr(b + 0x58cd8d0), first = m.Ptr(managers + 32);
        ulong owner = m.Ptr(m.Ptr(first) + 0x78), manager = owner + 0x440;
        ulong team = m.Ptr(m.Ptr(manager + 0xa8) + 16), club = m.Ptr(team + 48);
        ulong type = m.Ptr(b + 0x58d6b88) + 40;
        ulong table = m.Ptr(m.Ptr(b + 0x58d9630) + 128);
        ulong start = m.Ptr(table), end = m.Ptr(table + 8);
        if (IntPtr.Size != 8 || b == 0 || first == 0 || m.Ptr(managers + 40) != first + 8 ||
            m.Ptr(owner) != b + 0x4e7cf7c || m.Ptr(manager) != b + 0x4e7cfe8 ||
            m.Ptr(team) != b + 0x4e9e6b8 || m.Ptr(team + 128) != owner || m.U8(team + 47) != 0 ||
            m.Ptr(club) != b + 0x4e97948 || m.U32(club + 12) != request.Club ||
            m.Ptr(type) != b + 0x4e3d6e8 || m.Ptr(m.Ptr(b + 0x58d8178)) != b + 0x4e69f68 ||
            m.U8(b + 0x58d6f81) != 0 || start == 0 || end <= start || end-start > 8_000_000 || (end-start)%8 != 0)
            throw new InvalidOperationException("Unsupported manager or career. Pause FM and scan the active club again.");

        ulong transferTable = b + 0x4feb458, loanTable = b + 0x4feb5f8;
        var transfer = Bind(m, transferTable, b + 0x31c2b70);
        var loan = Bind(m, loanTable, b + 0x31c22e0);
        var result = new byte[request.Ids.Length * 2];
        for (int i = 0; i < request.Ids.Length; i++)
        {
            ulong index = (uint)request.Indices[i];
            if (index >= (end-start)/8 || m.Ptr(table) != start || m.Ptr(team + 128) != owner)
                throw new InvalidOperationException("Career changed. Scan again.");
            ulong person = m.Ptr(start + index * 8);
            if (m.Ptr(person) != b + 0x4ee6b68 || m.U32(person + 8) != index ||
                m.U32(person + 12) != request.Ids[i]) continue;
            ulong contract = m.Ptr(person + 0xa8);
            if (contract != 0 && m.Ptr(m.Ptr(contract + 16) + 48) == club)
            {
                result[2*i] = result[2*i+1] = 5;
                continue;
            }
            result[2*i] = Level(transfer, transferTable, type, person, owner, team);
            result[2*i+1] = Level(loan, loanTable, type, person, owner, team);
        }
        return result;
    }

    private static unsafe byte Level(Filter check, ulong vtable, ulong type, ulong person, ulong owner, ulong team)
    {
        // Local filter, one lvlf property, person reference and manager context.
        // No pointer to this scratch space is kept after the synchronous call.
        ulong* data = stackalloc ulong[512];
        new Span<ulong>(data, 512).Clear();
        data[0] = vtable;
        data[2] = (ulong)(data + 32);
        data[3] = data[4] = (ulong)(data + 34);
        data[7] = 1;
        data[32] = 0x666c766c;
        data[33] = (ulong)(data + 64);
        data[64] = type;
        data[97] = person;
        data[129] = owner;
        data[130] = team;
        data[131] = data[132] = owner + 0x440;
        data[65] = 5000;
        byte middle = check((nint)data, (nint)(data + 96), (nint)(data + 128));
        if (middle > 1) return 0;
        data[65] = middle == 1 ? 10000U : unchecked((uint)-10000);
        byte passed = check((nint)data, (nint)(data + 96), (nint)(data + 128));
        return passed > 1 ? (byte)0 : (byte)(1 + 2 * middle + passed);
    }
}
