namespace FM27MetaScout.ReaderApp;

/// <summary>What a discovered object represents in FM's database.</summary>
internal enum ObjectKind : byte { None, Player, Staff, HumanManager, Club }

/// <summary>
/// A recognized object class and where its field blocks sit, measured from the address
/// <c>p</c> where the scan found the vtable. On Windows <c>p</c> is the person part
/// (MSVC offset trick; see ProcessMemory.Windows.cs). The offsets in
/// <see cref="MemoryLayout"/> apply from that point onward.
/// </summary>
internal sealed class ObjectClass
{
    public ObjectKind Kind;
    public long BlockOff;    // player or staff block (PLAO_*/NPLO_*) = p + BlockOff
    public long PersonOff;   // person block (PERO_*) = p + PersonOff
    public long DbOff;       // database base (OBJ_DUNI, PERO_GENDER) = p + DbOff
    public int Hist;         // key in the class histogram (diagnostics)
    public bool Exact;       // recognized by class name: no shape check needed
}

/// <summary>
/// Read-only access to the FM process. The Windows part (ProcessMemory.Windows.cs)
/// supplies the regions, the module map, <c>ReadRaw</c> and class recognition; this
/// part holds the typed reads and the FM string helpers shared by both.
///
/// Every read goes through the operating system (ReadProcessMemory) and returns
/// 0/false for an invalid address. A raw pointer dereference (*(ulong*)p) could
/// crash the game on a single bad address.
/// </summary>
internal sealed partial class ProcessMemory
{
    // Regions to scan for database objects (FM's heap).
    public readonly List<(ulong start, ulong size)> ScanRegions = new();
    // UI/list objects may live in mapped or read-only memory. Shortlist discovery uses
    // this broader set while the expensive database scan stays on ScanRegions.
    public readonly List<(ulong start, ulong size)> ReadableRegions = new();

    public ulong GaBase { get; private set; }   // GameAssembly (Unity/C# layer)
    public ulong GaEnd { get; private set; }
    public ulong GpBase { get; private set; }   // game_plugin (native C++ database, where person objects live)
    public ulong GpEnd { get; private set; }
    public string GpPath { get; private set; }  // game_plugin file path (for version detection)

    // Fast lower/upper bounds spanning exactly the two modules whose vtables DB
    // objects use. Most 8-byte words on the heap are small numbers (zeros, counters)
    // far below _loMod, so the scan hot loop rejects them with one comparison before
    // the precise InGp/InGa check.
    private ulong _loMod, _hiMod;

    private void SetModuleBounds()
    {
        ulong lo = ulong.MaxValue, hi = 0;
        if (GpBase != 0) { lo = System.Math.Min(lo, GpBase); hi = System.Math.Max(hi, GpEnd); }
        if (GaBase != 0) { lo = System.Math.Min(lo, GaBase); hi = System.Math.Max(hi, GaEnd); }
        _loMod = lo == ulong.MaxValue ? 0 : lo;
        _hiMod = hi;
    }

    public bool InGa(ulong addr) => addr >= GaBase && addr < GaEnd;
    public bool InGp(ulong addr) => GpBase != 0 && addr >= GpBase && addr < GpEnd;
    public ulong ModLo => _loMod;
    public ulong ModHi => _hiMod;

    /// <summary>Reads a whole block. Returns false for an invalid address (never crashes).</summary>
    public unsafe bool ReadBlock(ulong addr, byte[] buf, int len)
    {
        if (len < 0 || len > buf.Length) throw new System.ArgumentOutOfRangeException(nameof(len));
        fixed (byte* b = buf) return ReadRaw(addr, b, len);
    }

    // Typed reads into a local variable: no FM memory stays on our heap.
    public unsafe ulong Ptr(ulong a) { ulong v; return ReadRaw(a, &v, 8) ? v : 0UL; }
    public unsafe uint U32(ulong a) { uint v; return ReadRaw(a, &v, 4) ? v : 0U; }
    public unsafe int I32(ulong a) { int v; return ReadRaw(a, &v, 4) ? v : 0; }
    public unsafe ushort U16(ulong a) { ushort v; return ReadRaw(a, &v, 2) ? v : (ushort)0; }
    public unsafe byte U8(ulong a, byte fallback = 0) { byte v; return ReadRaw(a, &v, 1) ? v : fallback; }

    /// <summary>Nested FM string pattern: [addr] -> outer, [outer] -> inner, UTF-8 string at inner+4.</summary>
    public string NestedString(ulong addr, int maxLen = 128)
    {
        ulong outer = Ptr(addr);
        if (outer == 0) return null;
        ulong inner = Ptr(outer);
        if (inner == 0) return null;
        return CStr(inner + 4, maxLen);
    }

    /// <summary>Indirect FM string: [addr] -> pointer, UTF-8 string at pointer+4.</summary>
    public string IndirectString(ulong addr, int maxLen = 128)
    {
        ulong p = Ptr(addr);
        if (p == 0) return null;
        return CStr(p + 4, maxLen);
    }

    public unsafe string CStr(ulong addr, int maxLen)
    {
        maxLen = System.Math.Clamp(maxLen, 32, 256);
        byte* buf = stackalloc byte[maxLen];
        if (!ReadRaw(addr, buf, maxLen))
        {
            // Fallback: read a shorter window (the address may sit near a region end).
            maxLen = 32;
            if (!ReadRaw(addr, buf, maxLen)) return null;
        }
        int n = 0;
        while (n < maxLen && buf[n] != 0) n++;
        var s = n == 0 ? "" : System.Text.Encoding.UTF8.GetString(buf, n).Trim();
        new Span<byte>(buf, maxLen).Clear();   // do not leave a copy of FM memory on the stack
        return s.Length == 0 ? null : s;
    }
}
