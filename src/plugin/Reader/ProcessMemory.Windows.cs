using System.Collections.Concurrent;
using System.Diagnostics;
using System.Runtime.InteropServices;

namespace FM27MetaScout.ReaderApp;

/// <summary>Shared native declarations: one CloseHandle for the whole file.</summary>
internal static class NativeMethods
{
    [DllImport("kernel32.dll", SetLastError = true)]
    internal static extern bool CloseHandle(nint h);
}

/// <summary>
/// The target process: a running fm.exe opened from our own standalone reader.
/// Read-only access (PROCESS_VM_READ); nothing is ever written into the game.
/// </summary>
internal sealed class TargetProcess : IDisposable
{
    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern nint OpenProcess(uint access, bool inherit, int pid);

    private const uint PROCESS_VM_READ = 0x0010;
    private const uint PROCESS_VM_OPERATION = 0x0008;
    private const uint PROCESS_QUERY_INFORMATION = 0x0400;
    private const uint PROCESS_DUP_HANDLE = 0x0040;

    public nint Handle { get; }
    public Process Process { get; }

    private TargetProcess(nint h, Process p) { Handle = h; Process = p; }

    /// <summary>Open an external FM process with read rights only (least privilege).</summary>
    public static TargetProcess Open(Process p)
    {
        nint h = OpenProcess(PROCESS_VM_READ | PROCESS_QUERY_INFORMATION, false, p.Id);
        if (h == 0) throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error(), $"fm.exe (pid {p.Id}) could not be opened");
        return new(h, p);
    }

    /// <summary>
    /// Handle with the rights PssCaptureSnapshot documents for a VA clone:
    /// PROCESS_VM_READ, PROCESS_VM_OPERATION and PROCESS_DUP_HANDLE. Requested only
    /// for the snapshot retry; 0 means it was not granted. The caller closes it with
    /// ReleaseCloneHandle once the capture is done.
    /// </summary>
    public nint OpenCloneHandle() =>
        OpenProcess(PROCESS_VM_READ | PROCESS_VM_OPERATION | PROCESS_DUP_HANDLE, false, Process.Id);
    public void ReleaseCloneHandle(nint h) { if (h != 0) NativeMethods.CloseHandle(h); }

    public void Dispose() => NativeMethods.CloseHandle(Handle);
}

/// <summary>
/// Windows part: ReadProcessMemory on the FM process (see TargetProcess).
/// ReadProcessMemory performs the read in kernel mode and returns false for a bad
/// address, so it is completely crash-safe. This is the approach external FM
/// editors deliberately use as well.
/// </summary>
internal sealed partial class ProcessMemory
{
    [StructLayout(LayoutKind.Sequential)]
    private struct MEMORY_BASIC_INFORMATION
    {
        public ulong BaseAddress;
        public ulong AllocationBase;
        public uint AllocationProtect;
        public uint __alignment1;
        public ulong RegionSize;
        public uint State;
        public uint Protect;
        public uint Type;
        public uint __alignment2;
    }

    [DllImport("kernel32.dll")]
    private static extern ulong VirtualQueryEx(nint hProcess, ulong lpAddress, out MEMORY_BASIC_INFORMATION lpBuffer, ulong dwLength);

    [DllImport("kernel32.dll")]
    private static extern nint GetCurrentProcess();

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern unsafe bool ReadProcessMemory(nint hProcess, ulong lpBaseAddress,
        void* lpBuffer, nuint nSize, out nuint lpNumberOfBytesRead);

    [StructLayout(LayoutKind.Sequential)]
    private struct MEMORYSTATUSEX
    {
        public uint dwLength;
        public uint dwMemoryLoad;
        public ulong ullTotalPhys, ullAvailPhys, ullTotalPageFile, ullAvailPageFile,
                     ullTotalVirtual, ullAvailVirtual, ullAvailExtendedVirtual;
    }
    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern bool GlobalMemoryStatusEx(ref MEMORYSTATUSEX lpBuffer);

    /// <summary>
    /// Free physical memory, free commit (RAM + pagefile) and load percentage. Drives
    /// the adaptive choices (worker count, image cache) and goes into the log and
    /// diagnostics, so read failures on low-memory machines can be traced.
    /// </summary>
    public static (ulong availPhys, ulong availCommit, uint loadPct) MemoryStatus()
    {
        try
        {
            var ms = new MEMORYSTATUSEX { dwLength = (uint)Marshal.SizeOf<MEMORYSTATUSEX>() };
            if (GlobalMemoryStatusEx(ref ms)) return (ms.ullAvailPhys, ms.ullAvailPageFile, ms.dwMemoryLoad);
        }
        catch { }
        return (0, 0, 0);
    }

    // Process Snapshotting API (Win 8.1+): copy-on-write clone of the address space.
    [DllImport("kernel32.dll")]
    private static extern uint PssCaptureSnapshot(nint processHandle, uint captureFlags, uint threadContextFlags, out nint snapshotHandle);
    [DllImport("kernel32.dll")]
    private static extern uint PssQuerySnapshot(nint snapshotHandle, uint informationClass, out nint buffer, uint bufferLength);
    [DllImport("kernel32.dll")]
    private static extern uint PssFreeSnapshot(nint processHandle, nint snapshotHandle);
    private const uint PSS_CAPTURE_VA_CLONE = 0x00000001;
    private const uint PSS_QUERY_VA_CLONE_INFORMATION = 1;

    private const uint MEM_COMMIT = 0x1000;
    private const uint MEM_PRIVATE = 0x20000;
    private const uint PAGE_READWRITE = 0x04;
    private const uint PAGE_WRITECOPY = 0x08;
    private const uint PAGE_GUARD = 0x100;
    private const uint PAGE_NOACCESS = 0x01;

    // Read source: the live process by default (fast, no extra memory pressure). On
    // request a VA clone: a frozen copy-on-write snapshot of the whole address space.
    // Anything FM releases or rewrites afterwards stays readable in the clone, giving
    // a consistent point-in-time view. The clone does cost commit memory and slows FM
    // down (every write becomes a page copy), so it is a retry path, not the default.
    private readonly TargetProcess _game;
    private nint _proc;
    private nint _snap, _vaClone;
    public bool Snapshotted { get; private set; }

    // Cached module images for fast vtable/meta resolution without a syscall per candidate.
    private byte[] _gp;   // game_plugin.dll
    private byte[] _ga;   // GameAssembly.dll

    /// <summary>
    /// The cached game_plugin.dll image (null when the cache was skipped on a low-memory
    /// machine). Shared with the signature-based person-table finder so the module is
    /// read only once and the buffer is reused between scans.
    /// </summary>
    public byte[] GpImage => _gp;

    // Reusable image buffers across scans. Allocating fresh arrays for every scan
    // (~550 MB together) grew and fragmented the Large Object Heap, raised the FM
    // process commit charge, and on tight machines led to Win32 1450 during snapshot
    // capture or unreadable pages during live reads. Module sizes are fixed per session,
    // so the arrays can be reused.
    private static byte[] _gpPool, _gaPool;

    /// <summary>Set when the image cache was deliberately skipped (little free memory) — for the log.</summary>
    public string ImageNote { get; private set; }

    /// <summary>Duration of the snapshot capture in ms (only relevant when requested).</summary>
    public long SnapshotMs { get; private set; }

    /// <summary>Upper bound on the number of parallel read threads.</summary>
    public const int MaxWorkers = 8;
    /// <summary>Read block per worker: ReadProcessMemory is expensive per call, so use large blocks.</summary>
    public const int ChunkBytes = 32 * 1024 * 1024;

    public ProcessMemory(TargetProcess game, bool useSnapshot = false, bool cacheImages = true)
    {
        _game = game;
        _proc = game.Handle;
        if (useSnapshot) TrySnapshot();   // points _proc at the clone; regions and reads then use the snapshot
        BuildRegions();
        FindModules();      // module addresses are identical in the clone
        if (!cacheImages) return;
        _gp = CacheImage(ref _gpPool, GpBase, GpEnd, "game_plugin.dll");
        _ga = CacheImage(ref _gaPool, GaBase, GaEnd, "GameAssembly.dll");
    }

    /// <summary>Why the snapshot failed (empty means it worked). Included in log and diagnostics.</summary>
    public string SnapshotError { get; private set; }

    private void TrySnapshot()
    {
        var sw = Stopwatch.StartNew();
        try
        {
            nint cloneRights = _game.OpenCloneHandle();
            if (cloneRights == 0)
            {
                SnapshotError = $"no clone rights on fm.exe (Win32 {Marshal.GetLastWin32Error()})";
                return;
            }
            uint rc;
            try { rc = PssCaptureSnapshot(cloneRights, PSS_CAPTURE_VA_CLONE, 0, out _snap); }
            finally { _game.ReleaseCloneHandle(cloneRights); }   // the clone lives independently of this handle
            if (rc != 0)
            {
                // Include the Win32 code: 8 = NOT_ENOUGH_MEMORY, 1455 = COMMITMENT_LIMIT, 5 = ACCESS_DENIED.
                // Without it a failed snapshot cannot be diagnosed in the field.
                SnapshotError = $"PssCaptureSnapshot failed (Win32 {rc}: {new System.ComponentModel.Win32Exception((int)rc).Message})";
                _snap = 0;
                return;
            }
            if (PssQuerySnapshot(_snap, PSS_QUERY_VA_CLONE_INFORMATION, out nint clone, (uint)IntPtr.Size) is uint qrc && (qrc != 0 || clone == 0))
            {
                SnapshotError = $"PssQuerySnapshot failed (Win32 {qrc})";
                PssFreeSnapshot(GetCurrentProcess(), _snap); _snap = 0;
                return;
            }
            _vaClone = clone;
            _proc = clone;
            Snapshotted = true;
        }
        catch (System.Exception e)
        {
            SnapshotError = "exception: " + e.Message;   // fallback: read live memory
        }
        finally { SnapshotMs = sw.ElapsedMilliseconds; }
    }

    /// <summary>
    /// Release the clone as soon as the scan ends: while it lives, every page FM
    /// changes costs a copy-on-write copy. Reads then fall back to the live process,
    /// so a later reader never hits a closed handle.
    /// </summary>
    // Note on PssFreeSnapshot: the first argument is the process holding the snapshot
    // handle — that is our reader process, not fm.exe.
    public void ReleaseSnapshot()
    {
        if (!Snapshotted) return;
        Snapshotted = false;
        _proc = _game.Handle;
        // PssFreeSnapshot first: the clone handle must outlive the snapshot object, or
        // the free cannot tear the VA clone down properly (docs: free the snapshot, then
        // close the process handle it was captured with). Neither call throws, so the
        // returned codes are logged instead of being caught.
        uint freeRc = PssFreeSnapshot(GetCurrentProcess(), _snap);
        if (freeRc != 0)
            ScanLog.Warn($"PssFreeSnapshot returned Win32 {freeRc} — the VA clone may linger until this process exits.");
        if (!NativeMethods.CloseHandle(_vaClone))
            ScanLog.Warn($"CloseHandle(VA clone) failed (Win32 {Marshal.GetLastWin32Error()}).");
        _vaClone = 0; _snap = 0;
    }

    internal void CacheNavigationImage() =>
        _gp = CacheImage(ref _gpPool, GpBase, GpEnd, "game_plugin.dll", false);

    private byte[] CacheImage(ref byte[] pool, ulong start, ulong end, string name, bool reportProgress = true)
    {
        if (start == 0 || end <= start) return null;
        ulong len64 = end - start;
        if (len64 > int.MaxValue) return null;
        int len = (int)len64;
        if (pool == null || pool.Length != len)
        {
            // Low on free physical memory? Skip the cache: ImgPtr/ImgI32 then fall back
            // to individual reads — slower, but the allocation itself does not worsen
            // memory pressure and the scan still works on any Windows PC.
            var (availPhys, _, _) = MemoryStatus();
            if (availPhys != 0 && (ulong)len * 2 > availPhys)
            {
                ImageNote = $"image-cache {name} ({len / (1024 * 1024)} MB) skipped: only {availPhys / (1024 * 1024)} MB physical memory free — scan uses individual reads (slower)";
                return null;
            }
            try { pool = new byte[len]; }
            catch (System.OutOfMemoryException)
            {
                ImageNote = $"image-cache {name} ({len / (1024 * 1024)} MB) not allocated (OutOfMemory) — scan uses individual reads (slower)";
                return null;
            }
        }
        const int chunk = 8 * 1024 * 1024;
        var tmp = new byte[chunk];
        int done = 0;
        long lastStatusMs = 0;
        double progressStart = name == "game_plugin.dll" ? 0 : 0.03;
        while (done < len)
        {
            int want = System.Math.Min(chunk, len - done);
            if (ReadBlock(start + (ulong)done, tmp, want))
                System.Array.Copy(tmp, 0, pool, done, want);
            else
                System.Array.Clear(pool, done, want);   // reused buffer: zero the gap explicitly
            done += want;
            long now = Environment.TickCount64;
            if (reportProgress && (now - lastStatusMs >= 500 || done == len))
            {
                lastStatusMs = now;
                SnapshotCapture.ReportProgress($"Caching {name}",
                    progressStart + 0.03 * done / len);
            }
        }
        return pool;
    }

    // Fast image reads (out of range -> 0).
    // Bounds use (addr - base) instead of (addr + 8 <= end): with a corrupt meta pointer
    // near ulong.MaxValue, addr+8 wrapped around, the check wrongly passed and the
    // (int) cast produced a negative index -> a BitConverter "startIndex" crash that
    // killed the whole dump (issue #16). addr >= base guarantees no wrap, and the
    // comparison against the array length cannot overflow afterwards.
    private ulong ImgPtr(ulong addr)
    {
        if (_gp != null && addr >= GpBase && addr - GpBase + 8 <= (ulong)_gp.Length) return BitConverter.ToUInt64(_gp, (int)(addr - GpBase));
        if (_ga != null && addr >= GaBase && addr - GaBase + 8 <= (ulong)_ga.Length) return BitConverter.ToUInt64(_ga, (int)(addr - GaBase));
        return Ptr(addr); // fallback via RPM
    }
    private int ImgI32(ulong addr)
    {
        if (_gp != null && addr >= GpBase && addr - GpBase + 4 <= (ulong)_gp.Length) return BitConverter.ToInt32(_gp, (int)(addr - GpBase));
        if (_ga != null && addr >= GaBase && addr - GaBase + 4 <= (ulong)_ga.Length) return BitConverter.ToInt32(_ga, (int)(addr - GaBase));
        return I32(addr);
    }

    private static bool IsScannable(in MEMORY_BASIC_INFORMATION m)
    {
        if (m.State != MEM_COMMIT) return false;
        if ((m.Protect & PAGE_GUARD) != 0 || (m.Protect & PAGE_NOACCESS) != 0) return false;
        // Person objects live in the private read/write GC heap. Restrict to those:
        // this avoids image, mapped and code regions that are slow or unsafe.
        if (m.Type != MEM_PRIVATE) return false;
        return (m.Protect & (PAGE_READWRITE | PAGE_WRITECOPY)) != 0;
    }

    private void BuildRegions()
    {
        ulong addr = 0x10000;
        ulong max = 0x7FFFFFFFFFFF;
        int guard = 0;
        while (addr < max && guard++ < 2_000_000)
        {
            if (VirtualQueryEx(_proc, addr, out var mbi, (ulong)Marshal.SizeOf<MEMORY_BASIC_INFORMATION>()) == 0)
            {
                // One bad query (a race with FM unmapping a region) must not abandon the
                // rest of the address space: skip this 64 KB and keep walking.
                ulong next = addr + 0x10000;
                if (next <= addr) break;
                addr = next;
                continue;
            }
            if (mbi.RegionSize == 0) break;
            if (mbi.State == MEM_COMMIT &&
                (mbi.Protect & (PAGE_GUARD | PAGE_NOACCESS)) == 0)
            {
                ReadableRegions.Add((mbi.BaseAddress, mbi.RegionSize));
                if (IsScannable(mbi) && mbi.RegionSize <= 512UL * 1024 * 1024)
                    ScanRegions.Add((mbi.BaseAddress, mbi.RegionSize));
            }
            addr = mbi.BaseAddress + mbi.RegionSize;
        }
    }

    private void FindModules()
    {
        _game.Process.Refresh();   // the module list may have changed since the last scan (game_plugin loads late)
        foreach (ProcessModule m in _game.Process.Modules)
        {
            ulong b = (ulong)m.BaseAddress.ToInt64();
            ulong e = b + (ulong)m.ModuleMemorySize;
            if (string.Equals(m.ModuleName, "GameAssembly.dll", StringComparison.OrdinalIgnoreCase))
            { GaBase = b; GaEnd = e; }
            else if (string.Equals(m.ModuleName, "game_plugin.dll", StringComparison.OrdinalIgnoreCase))
            { GpBase = b; GpEnd = e; GpPath = m.FileName; }
        }
        SetModuleBounds();
    }

    private unsafe bool ReadRaw(ulong addr, void* dst, int len)
    {
        if (addr == 0) return false;
        return ReadProcessMemory(_proc, addr, dst, (nuint)len, out var read) && (int)read == len;
    }

    /// <summary>
    /// Meta-offset trick: meta=[vtable-8]; return the int32 at meta+4. The vtable is
    /// already known (from the scan buffer), so [person] does not need reading again.
    /// Everything comes from the cached module images — no syscall.
    /// </summary>
    public int DynamicOffsetFromVtable(ulong vtable)
    {
        ulong meta = ImgPtr(vtable - 8);
        if (meta == 0) return 0;
        return ImgI32(meta + 4);
    }

    // One ObjectClass per class offset; scan threads share the cache.
    private readonly ConcurrentDictionary<int, ObjectClass> _classes = new();

    /// <summary>
    /// Class of the object with this vtable, via MSVC RTTI meta: the int at meta+4 is
    /// the distance from this (person) part to the object start, and it is fixed per
    /// class. null means no database object. Kind None with a Hist value means another
    /// database object (possibly a club).
    /// </summary>
    public ObjectClass Classify(ulong vt, ulong p, MemoryLayout f)
    {
        int off = DynamicOffsetFromVtable(vt);
        if (off == 0) return null;
        if (_classes.TryGetValue(off, out var c)) return c;
        var kind = off == f.PLAYER_OFFSET || off == f.PLAYER_STAFF_OFFSET ? ObjectKind.Player
                 : off == f.STAFF_OFFSET ? ObjectKind.Staff
                 : off == f.HUMAN_MANAGER_OFFSET ? ObjectKind.HumanManager
                 : ObjectKind.None;
        return _classes.GetOrAdd(off, new ObjectClass
        {
            Kind = kind, BlockOff = -off, PersonOff = 0, DbOff = 0, Exact = false,
            Hist = off is > 0 and < 0x2000 ? off : 0,
        });
    }

    /// <summary>Label for a histogram key in diagnostics.</summary>
    public string HistLabel(int key) => $"0x{key:X} ({key,5})";

    /// <summary>Version of game_plugin.dll (for example 27.1.x).</summary>
    public (string version, int major, int minor) GameVersionInfo()
    {
        if (string.IsNullOrEmpty(GpPath)) return (null, 0, 0);
        var fvi = FileVersionInfo.GetVersionInfo(GpPath);
        return (fvi.FileVersion, fvi.FileMajorPart, fvi.FileMinorPart);
    }
}
