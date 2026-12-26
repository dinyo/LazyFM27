using System.Diagnostics;
using FM.UI;

namespace FM27MetaScout.ReaderApp;

internal static class SnapshotCapture
{

    private static readonly string OutDir =
        Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "FM27MetaScout", "scout");

    // Diagnostic data (histogram of all class offsets seen during the scan).
    internal static Dictionary<int, long> AllOffHist = new();
    internal static long VtGp;
    internal static int LinkedViaSquad;
    internal static int ClubCount;
    internal static string MyClub;       // club of the human manager
    internal static string ManagerName;  // name of the human manager
    internal static string SaveName;     // filename of the active FM career save
    internal static int MyClubRep;       // reputation of your club (~0..10000)
    internal static int? MyClubGender;
    // All human managers (network/multiplayer save): the app then lets the user choose.
    internal static List<(string name, string club, int rep)> HumanManagers = new();
    internal static int GameYear;        // derived current season year
    internal static DateTime? GameDate;  // exact in-game date from memory (null = not found)
    internal static string GameVersion;  // version of game_plugin.dll (e.g. "27.1.0.0")
    internal static bool VersionOk = true; // major.minor == pinned offsets version
    // Memory layout of the loaded game (FM27), selected by the game_plugin.dll version.
    private static MemoryLayout F = MemoryLayout.Current;
    // Team object of the human manager, from which the in-game date is read (team schedule).
    internal static ulong DiagMyTeam;
    // Date votes from all teams ([team+0xA0]+0x94), cross-checking the team-schedule reading.
    internal static Dictionary<uint, int> DateVotes = new();
    // Phase timing (ms per step) — to see where scan time is spent.
    internal static List<string> PhaseLog = new();
    // Root discovery: signature scan (primary) or heap-vtable sweep (fallback).
    // Recorded so diagnostics.txt always states which method produced the data.
    internal static string RootMethod = "heap-vtable sweep (fallback)";
    internal static string SignatureTableLine;
    internal static int? PersonSignatureRva;
    internal static List<string> PersonTableDiag = new();
    // Player/staff deduplication: raw staff count and how many of them also appeared as players.
    internal static int DiagStaffRaw;
    internal static int DiagStaffAlsoPlayer;
    // Players listed in more than one club's squad (= loan, see PickSquad).
    internal static HashSet<uint> MultiClub = new();
    internal static List<string> MultiClubSample = new();

    private const int ChunkSize = ProcessMemory.ChunkBytes; // read block per worker (32 MB on Windows)

    // Reusable read buffers across scans (up to 8 workers × 32 MB). Allocating fresh
    // buffers per scan let the LOH grow — see the note on ProcessMemory._gpPool.
    private static readonly byte[][] BufPool = new byte[8][];

    // Read source of the last scan ("live" / "snapshot…") — included in diagnostics.
    internal static string ScanMode = "live";
    private static string CurrentPhase = "Preparing game memory";

    // Thread-local collections for the parallel scan: each worker fills its own
    // buffer and collections without locks; the results are merged at the end.
    private sealed class ScanLocal
    {
        public readonly byte[] Contract = new byte[(int)F.CON_EMPLOYMENT_TYPE + 1];
        public readonly byte[] Player = new byte[0x268];
        public readonly Dictionary<uint, PersonRecord> Players = new();
        public readonly Dictionary<uint, PersonRecord> Staff = new();
        public readonly Dictionary<int, int> OffsetHist = new();
        public readonly Dictionary<int, long> AllOffHist = new();
        // obj = where the scan found the object (Windows: person part; object start =
        // what TEAM+0x80 points to), PersonRecord = PERO base.
        public readonly List<(ulong obj, ulong PersonRecord, string name, string club, int rep)> Managers = new();
        public readonly Dictionary<ulong, uint> PersonToUid = new();
        public readonly List<ulong> ClubObjs = new();
        // Transfer-deal records harvested from the sweep's own read buffers, so the deal
        // search does not need a second pass over the whole private heap. Filtered
        // against personToUid/teamClub after the merge (those are not known yet).
        public readonly List<(ulong addr, ulong person, ulong to, ulong from, byte status, uint date)> Deals = new();
        public long Candidates, VtGp, Women;
    }

    // Status file polled by the web app (progress and error messages, even without a console).
    // progress (0..1) is real scan progress: bytes scanned / total; the app shows a
    // progress bar with it. Invariant culture: JSON requires a dot as decimal separator.
    private static void WriteStatus(string state, int players, int staff, string error = null, double progress = -1)
    {
        try
        {
            Directory.CreateDirectory(OutDir);
            string errField = error == null ? "" : $",\"error\":\"{JsonEscape(error)}\"";
            string progField = progress < 0 ? "" :
                ",\"progress\":" + System.Math.Clamp(progress, 0, 1).ToString("0.###", System.Globalization.CultureInfo.InvariantCulture);
            string phaseField = $",\"phase\":\"{JsonEscape(CurrentPhase)}\"";
            // tmp + move: WriteAllText truncates in place, which let the app read a half-
            // written status file (one missed poll tick). Move on one volume is atomic.
            // Per-PID name: two readers must not fight over one temp file while Electron
            // is polling status.json.
            string sf = Path.Combine(OutDir, "status.json");
            string tmp = Path.Combine(OutDir, $"status.{Environment.ProcessId}.tmp");
            File.WriteAllText(tmp,
                $"{{\"state\":\"{state}\",\"players\":{players},\"staff\":{staff},\"at\":\"{DateTime.Now:s}\"{phaseField}{progField}{errField}}}");
            File.Move(tmp, sf, true);
        }
        catch { }
    }

    internal static void ReportProgress(string phase, double progress)
    {
        CurrentPhase = phase;
        WriteStatus("scanning", 0, 0, null, progress);
    }

    private static void SetPhase(string phase, double progress = -1)
    {
        CurrentPhase = phase;
        WriteStatus("scanning", 0, 0, null, progress);
    }

    // Write an error status so the web app does not hang on "scanning" forever.
    public static void WriteError(string message) => WriteStatus("error", 0, 0, message);

    // Database choice: 0 = men, 1 = women, 2 = both (Settings -> scan-config.json).
    private static int ScanDb;

    // The running scan; TryStartDump releases the memory snapshot via ReleaseScan()
    // once the dump is complete or has failed. One at a time, guarded by _dumpBusy.
    private static ProcessMemory CurrentScan;
    internal static void ReleaseScan()
    {
        var m = CurrentScan; CurrentScan = null;
        m?.ReleaseSnapshot();
    }

    // Neutralize other control characters (< 0x20) too: an exception message with such
    // a character would otherwise make status.json invalid exactly when an error was due.
    private static string JsonEscape(string s)
    {
        s = (s ?? "").Replace("\\", "\\\\").Replace("\"", "\\\"");
        return new string(s.Select(c => c < ' ' ? ' ' : c).ToArray());
    }

    // 0xFFFFFFFF is FM's "not set" sentinel -> unknown (-1). Otherwise the value.
    private static long Money(uint v) => v == 0xFFFFFFFF ? -1 : v;
    // Market-value field (pl+0x234): besides 0xFFFFFFFF, FM uses 300,000,000 as "unset".
    private static long MoneyVal(uint v) => (v == 0xFFFFFFFF || v == 300_000_000u) ? -1 : v;
    // JSON: negative (unknown) -> null, otherwise a number.
    private static void Money(JsonBuffer j, string key, long v) { if (v < 0) j.Null4(key); else j.Prop(key, v); }

    private static long MinimumFeeReleaseClause(ProcessMemory m, ulong contract)
    {
        if (contract == 0) return -1;
        ulong start = m.Ptr(contract + F.CON_CLAUSES);
        ulong end = m.Ptr(contract + F.CON_CLAUSES + 8);
        if (start == 0 || end < start) return -1;

        ulong bytes = end - start;
        if (bytes % 8 != 0 || bytes > 8 * 64) return -1;

        long amount = long.MaxValue;
        for (ulong entry = start; entry < end; entry += 8)
        {
            // Standard and club/competition-specific Minimum Fee Release Clauses.
            ushort kind = m.U16(entry + 6);
            if (kind is not (0 or 16 or 17 or 18 or 27 or 31)) continue;
            uint value = m.U32(entry);
            if (value != 0xFFFFFFFF && value < amount) amount = value;
        }
        return amount == long.MaxValue ? -1 : amount;
    }

    // Done: a fresh dump was written. Failed: no usable dump was written (an earlier
    // dump, if any, was left in place). RetryWithSnapshot: internal live-scan retry.
    private enum DumpResult { Done, Failed, RetryWithSnapshot }

    /// <summary>Outcome of a scan request, so the process exit code can report the truth.</summary>
    public enum DumpOutcome { Done, Failed, Busy }
    /// <summary>A signature result below this is not trusted and the heap sweep runs instead.</summary>
    private const int MinSignaturePlayers = 100;
    /// <summary>Below this, a result is treated as broken and must not replace a good dump.</summary>
    private const int MinTrustedPlayers = 100;

    /// <summary>
    /// One scan at a time, even if the web app presses "Refresh" twice in a row.
    /// Whoever does not get the lock skips the request (Busy); a scan is already running.
    /// </summary>
    private static readonly object LocalGate = new();

    public static DumpOutcome TryDump(TargetProcess game)
    {
        Mutex gate;
        try { gate = new Mutex(false, @"Local\FM27MetaScout-ScanLock"); }
        catch (UnauthorizedAccessException) { return DumpOutcome.Busy; }   // created by an elevated dump that is running
        catch (PlatformNotSupportedException)
        {
            // NativeAOT has no named mutexes, so this path is not used on that platform;
            // a per-process slot would be sufficient there.
            if (!Monitor.TryEnter(LocalGate)) return DumpOutcome.Busy;
            try { return DumpAll(game); }
            finally { Monitor.Exit(LocalGate); }
        }
        using var _ = gate;
        bool owned;
        try { owned = gate.WaitOne(0); }
        catch (AbandonedMutexException) { owned = true; }   // previous holder crashed: we take over
        if (!owned) return DumpOutcome.Busy;
        try { return DumpAll(game); }
        finally { gate.ReleaseMutex(); }
    }

    // Scan strategy: live first (fast, no extra memory pressure). Only when the live
    // scan cannot read more than 10% of the regions does one retry with a frozen
    // memory snapshot (VA clone) follow automatically. That way nobody pays the
    // snapshot cost (commit memory, slower game during the scan) unless it is needed.
    // Note: "unusable" includes 0 players/staff and fewer than MinTrustedPlayers.
    public static DumpOutcome DumpAll(TargetProcess game)
    {
        DumpResult r = DumpCore(game, useSnapshot: false);
        if (r == DumpResult.RetryWithSnapshot)
        {
            WriteError("Live scan incomplete. Retry after loading finishes.");
            return DumpOutcome.Failed;
        }
        return r == DumpResult.Done ? DumpOutcome.Done : DumpOutcome.Failed;
    }

    private static DumpResult DumpCore(TargetProcess game, bool useSnapshot)
    {
        var sw = Stopwatch.StartNew();
        ScanLog.Info("FM27 MetaScout: scanning memory…");
        Directory.CreateDirectory(OutDir);
        ScanDb = 2; // Include both databases.
        CurrentPhase = "Preparing game memory";
        WriteStatus("scanning", 0, 0);
        // Reset all dump-specific static state: if detection fails in this save,
        // the badge, "My club" filter and history must not silently carry over from
        // the previous career.
        GameDate = null;   // do not let a previous dump/save date carry over into AgeFrom
        MyClub = null; ManagerName = null; SaveName = ActiveSaveName(); MyClubRep = 0; MyClubGender = null; HumanManagers = new();
        GameYear = 0; ClubCount = 0; LinkedViaSquad = 0; VtGp = 0;
        DiagMyTeam = 0; DateVotes = new(); AllOffHist = new();
        DiagStaffRaw = 0; DiagStaffAlsoPlayer = 0;
        MultiClub = new HashSet<uint>(); MultiClubSample = new List<string>();
        RootMethod = "heap-vtable sweep (fallback)"; SignatureTableLine = null; PersonTableDiag = new();
        // Phase timing: where does the time go? Each Phase() logs the time since the last.
        PhaseLog = new List<string>();
        long tPrev = 0;
        void Phase(string name) {
            long now = sw.ElapsedMilliseconds;
            string timing = $"{name}: {now - tPrev} ms";
            PhaseLog.Add(timing);
            ScanLog.Info("Phase " + timing);
            tPrev = now;
        }

        // Memory state before the scan: drives the adaptive choices below and makes
        // field reports ("fails randomly") traceable to memory pressure or not.
        var (availPhys, availCommit, memLoad) = ProcessMemory.MemoryStatus();
        const ulong MB = 1024 * 1024;
        if (availPhys != 0)
            ScanLog.Info($"Memory: {availPhys / MB:N0} MB physical free · {availCommit / MB:N0} MB commit free · load {memLoad}%");

        // Cap at ProcessMemory.MaxWorkers (8): each worker holds a 32 MB read buffer, so
        // cores-1 used 480 MB-1 GB extra RAM on 16/32-core machines — exactly the
        // machines where huge saves already struggle with OOM. Above ~8 workers,
        // ReadProcessMemory is the bottleneck anyway, not the CPU.
        int maxDop = System.Math.Clamp(Environment.ProcessorCount - 1, 1, ProcessMemory.MaxWorkers);
        // Little free physical memory? Use fewer workers: fewer buffers and less paging
        // pressure at once. Slower, but it does not fail — more important on a normal PC.
        if (availPhys != 0 && availPhys < 2048 * MB && maxDop > 2)
        {
            maxDop = 2;
            ScanLog.Info($"Little physical memory free ({availPhys / MB:N0} MB) — scan limited to 2 workers.");
        }
        // Read buffers are allocated only where they are used: the heap sweep (or its
        // deal harvest). Allocating 8 × 32 MB before the memory check defeated the
        // low-memory path; not pinned either — the sweep never walks our own address
        // space, so pinning bought nothing.
        SetPhase(useSnapshot ? "Capturing a consistent memory view" : "Mapping Football Manager memory", 0);
        var mem = new ProcessMemory(game, useSnapshot);
        // Kept so that TryStartDump's finally releases the VA clone on every path
        // (including a mid-scan exception) — while it lives, every page FM
        // changes costs a copy-on-write copy.
        CurrentScan = mem;
        if (useSnapshot)
        {
            PhaseLog.Add($"snapshot creation: {mem.SnapshotMs} ms");
            ScanLog.Info(mem.Snapshotted
                ? $"Scan reads from a frozen memory snapshot (VA clone, capture {mem.SnapshotMs} ms)."
                : $"Snapshot unavailable ({mem.SnapshotError ?? "unknown"}) — retry reads live memory again.");
        }
        ScanMode = !useSnapshot ? "live"
            : mem.Snapshotted ? "snapshot (VA clone), retry"
            : $"live, retry (snapshot failed: {mem.SnapshotError ?? "unknown"})";
        if (mem.ImageNote != null) ScanLog.Warn(mem.ImageNote);
        Phase("ProcessMemory-ctor (image-reads)");
        if (mem.GaBase == 0)
        {
            ScanLog.Error("GameAssembly.dll not found — cannot dump.");
            WriteError("FM27 MetaScout could not find the Football Manager game assembly. Open your save and run the scan again.");
            return DumpResult.Failed;
        }
        ScanLog.Info($"Scan regions: {mem.ScanRegions.Count}, GameAssembly {mem.GaBase:X}-{mem.GaEnd:X}, " +
                           $"game_plugin {mem.GpBase:X}-{mem.GpEnd:X}");
        DetectGameVersion(mem);
        if (mem.GpBase == 0)
        {
            // game_plugin.dll (the native database) only loads during FM startup.
            // A dump in that window is guaranteed empty — it used to overwrite a
            // good dump.json with an empty one (issue #7). Now: stop and leave the
            // existing dump untouched.
            ScanLog.Error("game_plugin.dll not loaded — dump stopped, existing dump.json kept.");
            WriteError("Football Manager has not loaded its database yet. Open a saved game, then scan again from FM27 MetaScout.");
            return DumpResult.Failed;
        }

        // ---- Root discovery: code signature (primary) or heap sweep (fallback) ----
        // The FM24-style signature scan reads a db-slot chain from game_plugin.dll and
        // returns the person-pointer vector directly. The old whole-heap vtable sweep
        // below stays only as a safety net when no candidate passes validation (game
        // at a menu / no save loaded, or a future build changes the code signature).
        SetPhase("Locating the player database", 0.06);
        var finder = new PersonTableFinder(mem, F);
        PersonTable signatureTable = null;
        try
        {
            if (PersonSignatureRva.HasValue)
                signatureTable = finder.FindAt(PersonSignatureRva);
        }
        catch (System.Exception e)
        {
            ScanLog.Warn("Previous person-table signature unavailable: " + e.Message);
        }
        try { signatureTable ??= finder.Find(); }
        catch (System.Exception e)
        {
            ScanLog.Warn("Signature-based person-table discovery failed: " + e.Message);
            finder.Diagnostics.Add("Exception during signature discovery: " + e.Message);
        }
        PersonTableDiag = finder.Diagnostics.ToList();
        RootMethod = signatureTable != null ? "code signature (game_plugin.dll)" : "heap-vtable sweep (fallback)";
        if (signatureTable != null)
        {
            SignatureTableLine = signatureTable.Summary;
            ScanLog.Info($"Root discovery: code signature — {SignatureTableLine} ({signatureTable.Count:N0} person pointers).");
        }
        else
        {
            SignatureTableLine = null;
            ScanLog.Warn("Root discovery: signature rejected every candidate — using the heap-vtable sweep as fallback.");
        }
        foreach (string line in finder.Diagnostics) ScanLog.Info("  " + line);
        Phase("root discovery");
        SetPhase(signatureTable == null ? "Scanning game memory" : "Reading player and staff records", 0.12);

        var players = new Dictionary<uint, PersonRecord>();
        var staff = new Dictionary<uint, PersonRecord>();
        var offsetHist = new Dictionary<int, int>();     // matches (player/staff)
        var allOffHist = new Dictionary<int, long>();     // ALL class offsets (diagnostics)
        var managers = new List<(ulong obj, ulong PersonRecord, string name, string club, int rep)>(); // human-managers
        var personToUid = new Dictionary<ulong, uint>(1 << 17); // PersonRecord/object start address -> uid
        var clubObjs = new List<ulong>();                        // detected club objects
        long candidates = 0, vtGp = 0, women = 0;

        // Progress + parallelization. Both work sources are independent units (signature
        // pointers or private heap regions), so both are sharded over the same maxDop
        // workers: each thread owns a read buffer and a ScanLocal, and the results are
        // merged once at the end. The scan is the longest phase -> 0.12..0.85 of the bar.
        ulong totalBytes = 0;
        foreach (var r in mem.ScanRegions) totalBytes += r.size;
        long doneBytes = 0, lastProgMs = 0, unreadBytes = 0;
        ulong modLo = mem.ModLo, modHi = mem.ModHi;   // fast inline rejection in the hot loop
        object progLock = new();
        var locals = new ScanLocal[maxDop];
        for (int t = 0; t < maxDop; t++) locals[t] = new ScanLocal();
        // Safety counters: one region with unexpected content (such as the corrupt
        // meta pointer of issue #16) must never kill the whole dump again. Such a
        // region now counts as unreadable and the scan continues; we log what was missed.
        long regionErrors = 0;
        string firstRegionError = null;

        // ---- Person table from the signature: sharded over the same workers ----
        // The vector can hold tens of thousands of pointers and every parse costs a few
        // syscalls, which is far too slow on a single thread within the 60 s budget.
        if (signatureTable != null)
        {
            List<ulong> vector = signatureTable.Pointers;
            long parseDone = 0;
            int parseTotal = vector.Count;
            var parseTasks = new System.Threading.Tasks.Task[maxDop];
            for (int t = 0; t < maxDop; t++)
            {
                int worker = t;
                var L = locals[worker];
                parseTasks[worker] = System.Threading.Tasks.Task.Run(() =>
                {
                    const int Block = 256;   // small blocks keep the workers balanced
                    for (int i = worker * Block; i < vector.Count; i += maxDop * Block)
                    {
                        int end = System.Math.Min(i + Block, vector.Count);
                        for (int k = i; k < end; k++)
                        {
                            ulong person = vector[k];
                            ulong vt = mem.Ptr(person);
                            if (vt < modLo || vt >= modHi) continue;
                            if (!mem.InGp(vt) && !mem.InGa(vt)) continue;
                            L.Candidates++;
                            if (mem.InGp(vt)) L.VtGp++;
                            try { AnalyzePersonObject(mem, person, vt, L, null, 0, 0); }
                            catch (System.Exception ex)
                            {
                                // Same rule as the sweep: one odd object must not kill the table.
                                Interlocked.Increment(ref regionErrors);
                                Interlocked.CompareExchange(ref firstRegionError, ex.Message, null);
                            }
                        }
                        long done = Interlocked.Add(ref parseDone, end - i);
                        long now = sw.ElapsedMilliseconds;
                        if (now - Interlocked.Read(ref lastProgMs) >= 500 && parseTotal > 0 && Monitor.TryEnter(progLock))
                        {
                            try { lastProgMs = now; WriteStatus("scanning", 0, 0, null, 0.12 + 0.73 * done / parseTotal); }
                            finally { Monitor.Exit(progLock); }
                        }
                    }
                });
            }
            System.Threading.Tasks.Task.WaitAll(parseTasks);
            Phase("person table (signature discovery, parallel)");
        }

        // A signature result with almost no players is unusable (menu, half-loaded save or
        // a shifted table), so the heap sweep runs instead of treating it as success.
        int signaturePlayers = 0;
        foreach (var L in locals) signaturePlayers += L.Players.Count;
        bool heapSweep = signatureTable == null || signaturePlayers < MinSignaturePlayers;
        if (heapSweep)
        {
            if (signatureTable != null)
            {
                ScanLog.Warn($"Signature path produced only {signaturePlayers:N0} players (< {MinSignaturePlayers}) — " +
                             "using the heap-vtable sweep instead.");
                RootMethod = "heap-vtable sweep (fallback after a thin signature result)";
                // The signature line would otherwise read as if it produced the dump.
                SignatureTableLine = $"{signatureTable.Summary} — rejected: only {signaturePlayers:N0} players parsed";
                // Do not let a table that was judged unusable add objects to the sweep's
                // results: start the fallback from empty worker collections.
                foreach (var L in locals)
                {
                    L.Players.Clear(); L.Staff.Clear(); L.PersonToUid.Clear();
                    L.OffsetHist.Clear(); L.AllOffHist.Clear(); L.Managers.Clear();
                    L.ClubObjs.Clear(); L.Deals.Clear();
                    L.Candidates = L.VtGp = L.Women = 0;
                }
            }
            else RootMethod = "heap-vtable sweep (fallback)";

            // N workers, each with a round-robin share of the regions (sizes vary widely,
            // so interleaving balances the load). Task.Run instead of Parallel.ForEach:
            // the Il2Cpp references carry a stripped-down NullableAttribute that makes the
            // compiler stumble over Parallel's annotated delegate; a parameterless Task
            // lambda avoids that entirely.
            var regions = mem.ScanRegions.Where(r => r.size >= 0x40).ToList();
            // Buffers for the workers actually used, and only now — after the memory
            // check and ProcessMemory's image-cache decision (a pre-check allocation
            // defeated the low-memory path). Not pinned: the sweep never walks our own
            // address space, so pinned copies bought nothing.
            for (int t = 0; t < maxDop; t++) BufPool[t] ??= GC.AllocateUninitializedArray<byte>(ChunkSize);
            var tasks = new System.Threading.Tasks.Task[maxDop];
            int dealNeed = (int)F.DEAL_STATUS + 1, dealDate = (int)F.DEAL_DATE;
            for (int t = 0; t < maxDop; t++)
            {
                int worker = t;
                var L = locals[worker];
                tasks[worker] = System.Threading.Tasks.Task.Run(() =>
                {
                    var buf = BufPool[worker];
                    for (int ri = worker; ri < regions.Count; ri += maxDop)
                    {
                        var (start, size) = regions[ri];
                        ulong scanned = 0;
                        try
                        {
                            while (scanned < size)
                            {
                                int want = (int)System.Math.Min((ulong)ChunkSize, size - scanned);
                                ulong chunkBase = start + scanned;
                                if (!mem.ReadBlock(chunkBase, buf, want))
                                {
                                    // One unreadable page must not cost 32 MB of data: try a
                                    // smaller window (1 MB). If even that fails, count it as
                                    // unreadable — that counter decides later whether this result
                                    // may replace an existing dump (a scan during save-unload
                                    // reads half memory and would otherwise silently produce a
                                    // thinned-out dump).
                                    int fine = (int)System.Math.Min((ulong)(1 << 20), size - scanned);
                                    if (want <= fine || !mem.ReadBlock(chunkBase, buf, fine))
                                    {
                                        // Count the window that was actually skipped: when
                                        // want <= fine the retry size is the whole window, and
                                        // adding "fine" on top of that over-counted "scanned".
                                        int miss = System.Math.Min(want, fine);
                                        scanned += (ulong)miss;
                                        Interlocked.Add(ref doneBytes, miss);
                                        Interlocked.Add(ref unreadBytes, miss);
                                        continue;
                                    }
                                    want = fine;
                                }
                                for (int i = 0; i + 0x10 <= want; i += 8)
                                {
                                    ulong vt = BitConverter.ToUInt64(buf, i);
                                    if (vt < modLo || vt >= modHi) continue;      // fast rejection
                                    bool inGp = mem.InGp(vt);
                                    if (!inGp && !mem.InGa(vt)) continue;         // DB/managed vtables only
                                    L.Candidates++;
                                    if (inGp) L.VtGp++;

                                    ulong p = chunkBase + (ulong)i;
                                    try { AnalyzePersonObject(mem, p, vt, L, buf, i, want); }
                                    catch (System.Exception ex)
                                    {
                                        // One unreadable object (a stale pointer inside the
                                        // window) skips that object, not the whole region.
                                        Interlocked.Increment(ref regionErrors);
                                        Interlocked.CompareExchange(ref firstRegionError, ex.Message, null);
                                    }
                                }
                                // 16 bytes overlap with the next window: an object starting exactly
                                // at the chunk boundary would otherwise be in neither window (the loop
                                // requires i+0x10 <= want). Seeing it twice is harmless; UID checks dedupe.
                                int step = (ulong)want < size - scanned ? want - 16 : want;
                                // Transfer deals come from this same window, so the deal search is
                                // not a second pass over the heap. Only the fixed shape fields are
                                // checked here; person/team pointers resolve after the merge.
                                // The 16-byte overlap can yield a record twice — harmless, same value.
                                if (dealNeed > 0)
                                    for (int di = 0; di + dealNeed <= want; di += 8)
                                    {
                                        if (BitConverter.ToUInt32(buf, di + (int)F.DEAL_SENT2) != 0x076C0001u
                                            || BitConverter.ToUInt32(buf, di + (int)F.DEAL_SENT1) != 0xFFFFFFFFu) continue;
                                        L.Deals.Add((chunkBase + (ulong)di, BitConverter.ToUInt64(buf, di),
                                                     BitConverter.ToUInt64(buf, di + (int)F.DEAL_TO_TEAM),
                                                     BitConverter.ToUInt64(buf, di + (int)F.DEAL_FROM_TEAM),
                                                     buf[di + (int)F.DEAL_STATUS],
                                                     BitConverter.ToUInt32(buf, di + dealDate)));
                                    }
                                scanned += (ulong)step;
                                long done = Interlocked.Add(ref doneBytes, step);
                                long now = sw.ElapsedMilliseconds;
                                if (now - Interlocked.Read(ref lastProgMs) >= 500 && totalBytes > 0 && Monitor.TryEnter(progLock))
                                {
                                    try { lastProgMs = now; WriteStatus("scanning", 0, 0, null, 0.12 + 0.73 * done / totalBytes); }
                                    finally { Monitor.Exit(progLock); }
                                }
                            }
                        }
                        catch (System.Exception ex)
                        {
                            long rest = (long)(size - scanned);
                            Interlocked.Add(ref doneBytes, rest);
                            Interlocked.Add(ref unreadBytes, rest);
                            Interlocked.Increment(ref regionErrors);
                            Interlocked.CompareExchange(ref firstRegionError, ex.Message, null);
                        }
                    }
                });
            }
            System.Threading.Tasks.Task.WaitAll(tasks);
        }
        if (regionErrors > 0)
            ScanLog.Warn($"{regionErrors} scan region(s)/object(s) skipped after an internal error (first: {firstRegionError}) — the rest of the scan continued.");

        // Merge all worker results into the shared collections (single-threaded, no lock needed).
        foreach (var L in locals)
        {
            foreach (var kv in L.Players) players.TryAdd(kv.Key, kv.Value);
            foreach (var kv in L.Staff) staff.TryAdd(kv.Key, kv.Value);
            foreach (var kv in L.PersonToUid) personToUid[kv.Key] = kv.Value;
            foreach (var kv in L.OffsetHist) offsetHist[kv.Key] = offsetHist.GetValueOrDefault(kv.Key) + kv.Value;
            foreach (var kv in L.AllOffHist) allOffHist[kv.Key] = allOffHist.GetValueOrDefault(kv.Key) + kv.Value;
            clubObjs.AddRange(L.ClubObjs);
            managers.AddRange(L.Managers);
            candidates += L.Candidates; vtGp += L.VtGp; women += L.Women;
        }
        if (signatureTable != null)
        {
            int count = System.Math.Min(signatureTable.Pointers.Count, signatureTable.Slots.Count);
            for (int i = 0; i < count; i++)
            {
                if (personToUid.TryGetValue(signatureTable.Pointers[i], out uint uid) &&
                    players.TryGetValue(uid, out var player))
                    player.DatabaseIndex = signatureTable.Slots[i];
            }
        }
        Phase(heapSweep ? "main scan (parallel, walking memory)" : "main scan (skipped in signature mode)");
        // Workers can report the same club address (and one player object can be seen in
        // two windows), so dedupe before the walks and the reported club count.
        if (clubObjs.Count > 1) clubObjs = clubObjs.Distinct().ToList();
        // Always measure and log the unreadable fraction — the key indicator in
        // field reports, even when the scan otherwise succeeds.
        double unreadFrac = totalBytes > 0 ? (double)Interlocked.Read(ref unreadBytes) / totalBytes : 0;
        if (unreadFrac > 0)
            ScanLog.Info($"Unreadable during scan: {unreadFrac:P1} of {totalBytes / MB:N0} MB.");
        // Did the live attempt miss too much? Retry immediately with a frozen snapshot,
        // before spending time on linking and writing. The snapshot also reads pages FM
        // has since released or rewritten, so this catches scans during simulation/loading.
        if (!useSnapshot && unreadFrac > 0.10)
        {
            ScanLog.Warn($"{((int)System.Math.Round(unreadFrac * 100))}% of scan regions were unreadable live — snapshot retry follows.");
            return DumpResult.RetryWithSnapshot;
        }
        ScanLog.Info($"vtables in game_plugin: {vtGp:N0} of {candidates:N0} candidates · database: " +
            (ScanDb == 2 ? "both (nothing skipped)" : ScanDb == 1 ? $"women ({women:N0} men skipped)" : $"men ({women:N0} women skipped)"));
        SnapshotCapture.AllOffHist = allOffHist;
        SnapshotCapture.VtGp = vtGp;
        WriteStatus("scanning", players.Count, staff.Count, null, 0.87);

        // ---- Squad-based club linking (authoritative) ----
        SetPhase("Linking squads and clubs", 0.87);
        // Walk clubs -> teams -> player list. Each player gets the club of his squad.
        // Also: which club has the human manager as team manager -> your club.
        var mgrAddrs = new HashSet<ulong>();
        foreach (var mg in managers) { mgrAddrs.Add(mg.obj); mgrAddrs.Add(mg.PersonRecord); }
        var squadClub = new Dictionary<uint, (string club, int tt, int rep, string div)>();
        MultiClub = new HashSet<uint>();
        MultiClubSample = new List<string>();
        DiagMyTeam = 0;

        // ---- Club discovery for squad-walk 1 ----
        // ObjectKind.Club is never assigned by the classifier, so in signature mode
        // ClubObjs stayed empty and walk 1 below never ran (MyClub/MyClubRep degraded).
        // Route: collect the clubs every person already points at through its contract
        // chain (person -> contract -> team -> club), then resolve each address into a
        // ClubObjs entry with the same club-shape check walk 2 relies on (readable name +
        // a bounded team vector). Bounded by the number of distinct clubs and a hard cap.
        var clubAddrs = new HashSet<ulong>();
        foreach (var p in players.Values)
        {
            if (p.PersonAddr == 0) continue;
            ulong pcon = mem.Ptr(p.PersonAddr + (ulong)F.PERO_FULL_CONTRACT);
            if (pcon == 0) continue;
            ulong pteam = mem.Ptr(pcon + F.CON_TEAM);
            if (pteam == 0) continue;
            ulong pclub = mem.Ptr(pteam + F.TEAM_CLUB);
            if (pclub != 0) clubAddrs.Add(pclub);
        }
        const int MaxChainClubs = 20_000;
        int clubsBefore = clubObjs.Count, clubsAdded = 0;
        var knownClubs = new HashSet<ulong>(clubObjs);
        foreach (ulong c in clubAddrs)
        {
            if (clubsAdded >= MaxChainClubs) break;
            if (!knownClubs.Add(c)) continue;
            if (!IsClub(mem, c)) continue;
            clubObjs.Add(c);
            clubsAdded++;
        }
        if (clubAddrs.Count > 0)
            ScanLog.Info($"Club discovery: {clubsBefore:N0} club(s) from the class scan, {clubsAdded:N0} resolved from the " +
                         $"{clubAddrs.Count:N0} distinct contract-chain club address(es) (route: person -> contract -> team -> club).");
        else if (clubsBefore > 0)
            ScanLog.Info($"Club discovery: {clubsBefore:N0} club(s) from the class scan (route: class scan only).");
        else
            ScanLog.Info("Club discovery: no club objects found (no class-scan clubs, no contract-chain clubs) — " +
                         "squad-walk 1 is skipped; MyClub falls back to the contract chain.");

        foreach (ulong club in clubObjs)
        {
            string cname = ClubNameOf(mem, club);
            if (cname == null) continue;
            ulong tb = mem.Ptr(club + F.CLUB_TEAMS_BEGIN), te = mem.Ptr(club + F.CLUB_TEAMS_END);
            if (tb == 0 || te <= tb) continue;
            ulong teamCount = (te - tb) / 8;
            if (teamCount > 64) continue;
            for (ulong ti = 0; ti < teamCount; ti++)
            {
                ulong team = mem.Ptr(tb + ti * 8);
                if (team == 0) continue;
                int tt = mem.U8(team + F.TEAM_TYPE);            // team type (0 = first team)
                int trep = mem.U16(team + F.TEAM_REP);
                if (trep is < 0 or > 12000) trep = 0;
                // manager of this team -> is this your human manager?
                ulong mgr = mem.Ptr(team + F.TEAM_MANAGER);
                if (mgr != 0 && mgrAddrs.Contains(mgr) && (MyClub == null || tt == 0))
                { MyClub = cname; MyClubRep = trep; DiagMyTeam = team; }
                // player list
                ulong pb = mem.Ptr(team + F.TEAM_PLAYERS_BEGIN), pe = mem.Ptr(team + F.TEAM_PLAYERS_END);
                if (pb == 0 || pe <= pb) continue;
                ulong pcount = (pe - pb) / 8;
                if (pcount > 200) continue;
                for (ulong pi = 0; pi < pcount; pi++)
                {
                    ulong pp = mem.Ptr(pb + pi * 8);
                    if (pp == 0 || !personToUid.TryGetValue(pp, out uint puid)) continue;
                    PickSquad(squadClub, players, puid, cname, tt, trep, CompNameOf(mem, team));
                }
            }
        }
        Phase("squad-walk 1 (detected clubs)");
        // ---- Squad-walk v2 (15-07): clubs from the proven contract chain, with list
        // entries resolved by PROBING against the known PersonRecord addresses (the
        // entries are not person pointers; name resolution gave noise, but a pointer
        // field inside them points to the player). Yields the real team per player
        // (tt: 0=first, 3=reserves, 10=U21, 11=U19, 12=U18/U17) and the team division.
        // The person flag is separate from squad membership. All teams also vote
        // on the in-game date via [team+0xA0]+0x94.
        DateVotes = new Dictionary<uint, int>();
        foreach (ulong club in clubAddrs)
        {
            string cname = ClubNameOf(mem, club);
            if (cname == null) continue;
            ulong tb2 = mem.Ptr(club + F.CLUB_TEAMS_BEGIN), te2 = mem.Ptr(club + F.CLUB_TEAMS_END);
            if (tb2 == 0 || te2 <= tb2 || (te2 - tb2) % 8 != 0) continue;
            long tcnt2 = (long)((te2 - tb2) / 8);
            if (tcnt2 > 24) continue;
            for (long ti = 0; ti < tcnt2; ti++)
            {
                ulong team = mem.Ptr(tb2 + (ulong)ti * 8);
                if (team == 0) continue;
                int tt = mem.U8(team + F.TEAM_TYPE);
                int trep = mem.U16(team + F.TEAM_REP);
                if (trep is < 0 or > 12000) trep = 0;
                // Date vote: [team+0xA0]+0x94 = this team's next match. Normalize on
                // the decoded date (the raw field can carry flag bits in 9-15; voting on
                // the raw value fragmented one day -> v0.1.11 bug: everything filtered out).
                ulong dobj = mem.Ptr(team + (ulong)F.TEAM_SCHEDULE);
                if (dobj != 0)
                {
                    var (dy, ddoy) = DecodeFmDate(mem.U32(dobj + (ulong)F.SCHED_NEXT_MATCH));
                    if (dy is >= 2020 and <= 2060)
                    {
                        uint norm = ((uint)dy << 16) | (uint)ddoy;
                        DateVotes[norm] = DateVotes.GetValueOrDefault(norm) + 1;
                    }
                }
                string tdiv = CompNameOf(mem, team);
                ulong pb2 = mem.Ptr(team + F.TEAM_PLAYERS_BEGIN), pe2 = mem.Ptr(team + F.TEAM_PLAYERS_END);
                if (pb2 == 0 || pe2 <= pb2 || (pe2 - pb2) % 8 != 0) continue;
                long pcnt2 = (long)((pe2 - pb2) / 8);
                if (pcnt2 > 60) continue;
                for (long pi = 0; pi < pcnt2; pi++)
                {
                    ulong pp = mem.Ptr(pb2 + (ulong)pi * 8);
                    if (pp == 0) continue;
                    uint puid = 0;
                    int hitOff = -1;
                    if (personToUid.TryGetValue(pp, out puid)) hitOff = -2;   // the entry IS the player
                    else
                        for (int off = 0x00; off <= 0x80; off += 8)
                        {
                            ulong q = mem.Ptr(pp + (ulong)off);
                            if (q != 0 && personToUid.TryGetValue(q, out puid)) { hitOff = off; break; }
                        }
                    if (hitOff == -1) continue;
                    PickSquad(squadClub, players, puid, cname, tt, trep, tdiv);
                }
            }
        }
        Phase("squad-walk 2 (contract-chain clubs)");
        ScanLog.Info($"Squad-walk v2: {squadClub.Count} players linked across {clubAddrs.Count} chain clubs.");

        // Link clubs to players (squad wins; otherwise keep the contract-chain fallback).
        foreach (var p in players.Values)
            if (squadClub.TryGetValue(p.Uid, out var sc))
            { p.Club = sc.club; if (sc.rep > 0) p.ClubRep = sc.rep; if (sc.div != null) p.Div = sc.div; p.TeamType = sc.tt; }

        SnapshotCapture.LinkedViaSquad = squadClub.Count;

        // Scope of the deal search. Heap sweep: the records were already harvested from
        // the sweep's buffers, so no second full pass is needed. Signature mode: only the
        // private regions that overlap a known club/team address are searched (the deal
        // records live beside those objects), capped so a huge region cannot make this
        // slower than the old full sweep.
        var clubs = clubObjs.Concat(clubAddrs).Distinct().ToList();
        var teamAddrs = new HashSet<ulong>(clubs);
        foreach (ulong club in clubs)
        {
            ulong tb3 = mem.Ptr(club + F.CLUB_TEAMS_BEGIN), te3 = mem.Ptr(club + F.CLUB_TEAMS_END);
            if (tb3 == 0 || te3 <= tb3 || (te3 - tb3) % 8 != 0 || (te3 - tb3) / 8 > 64) continue;
            for (ulong ti = 0; ti < (te3 - tb3) / 8; ti++)
            {
                ulong t = mem.Ptr(tb3 + ti * 8);
                if (t != 0) teamAddrs.Add(t);
            }
        }
        if (heapSweep)
        {
            // The 16-byte window overlap can report a record twice: keep one per address,
            // so DiagDeals stays honest.
            var harvested = new List<(ulong addr, ulong person, ulong to, ulong from, byte status, uint date)>();
            var seenAddr = new HashSet<ulong>();
            foreach (var L in locals)
                foreach (var d in L.Deals)
                    if (seenAddr.Add(d.addr)) harvested.Add(d);
            ScanAgreedTransfers(mem, players, personToUid, clubs, null, harvested);
            ScanLog.Info($"Agreed transfers: scanned the sweep's own buffers ({harvested.Count:N0} candidate records) — no second heap pass.");
        }
        else
        {
            // Bounded scope: regions with at least one known club/team address inside,
            // at most 256 of them and at most 1 GB of bytes in total dropped in address
            // order, so this never turns into a full second heap pass.
            var clubSorted = teamAddrs.OrderBy(a => a).ToList();
            var scope = new List<(ulong start, ulong size)>();
            ulong scopeBytes = 0;
            foreach (var r in mem.ScanRegions.OrderByDescending(r => r.size))
            {
                if (scope.Count >= 256 || scopeBytes >= 1UL * 1024 * 1024 * 1024) break;
                if (r.size < 0x60) continue;
                ulong rEnd = r.start + r.size;
                // Binary search: first known address >= r.start.
                int lo = 0, hi = clubSorted.Count;
                while (lo < hi)
                {
                    int mid = (lo + hi) / 2;
                    if (clubSorted[mid] < r.start) lo = mid + 1; else hi = mid;
                }
                if (lo >= clubSorted.Count || clubSorted[lo] >= rEnd) continue;
                scope.Add(r);
                scopeBytes += r.size;
            }
            ScanLog.Info($"Agreed transfers: signature mode — deal search restricted to {scope.Count} region(s), " +
                         $"{scopeBytes / MB:N0} MB, overlapping {teamAddrs.Count:N0} known club/team address(es).");
            ScanAgreedTransfers(mem, players, personToUid, clubs, scope, null);
        }
        Phase("agreed transfers");
        // In signature mode no shape-based heap sweep ran, so the contract-chain clubs
        // (used by squad-walk 2 and the transfer scan) are the ones we report.
        SnapshotCapture.ClubCount = clubObjs.Count > 0 ? clubObjs.Count : clubAddrs.Count;

        // My team via the manager chain (PersonRecord->contract->team) — FindGameDate
        // reads the in-game date from here (team schedule). More robust than the walk above.
        foreach (var mg in managers)
        {
            ulong mcon = mem.Ptr(mg.PersonRecord + (ulong)F.PERO_FULL_CONTRACT);
            if (mcon == 0) continue;
            ulong mteam = mem.Ptr(mcon + F.CON_TEAM);
            if (mteam == 0) continue;
            DiagMyTeam = mteam;
            break;
        }

        // Human managers with name and club, deduplicated (one person can appear as
        // several objects). Name and club belong to the same manager: first the one from
        // the club found by the team walk, otherwise the first with a club. Previously
        // name and club were resolved separately and could belong to two people in a network save.
        HumanManagers = managers.Where(x => !string.IsNullOrEmpty(x.name) && !string.IsNullOrEmpty(x.club))
            .GroupBy(x => (x.name, x.club)).Select(g => (g.Key.name, g.Key.club, g.Max(x => x.rep)))
            .OrderBy(x => x.name, StringComparer.Ordinal).ThenBy(x => x.club, StringComparer.Ordinal).ToList();
        // Network save: which manager the team walk hits first depends on memory order
        // and can differ per dump (splitting history). Pick the first in name order;
        // the app lets the user choose explicitly.
        if (HumanManagers.Count > 1) { MyClub = HumanManagers[0].club; MyClubRep = HumanManagers[0].rep; }
        var me = managers.FirstOrDefault(x => MyClub != null && x.club == MyClub && !string.IsNullOrEmpty(x.name));
        if (me.obj == 0) me = managers.FirstOrDefault(x => !string.IsNullOrEmpty(x.club));
        if (me.obj == 0 && managers.Count > 0) me = managers[0];
        ManagerName = me.name;
        if (MyClub == null) { MyClub = me.club; MyClubRep = me.rep; }
        // Manager gender does not identify the squad's gender. Use players whose
        // current contract points to the exact human-managed team instead.
        if (DiagMyTeam != 0 && HumanManagers.Count <= 1)
        {
            var genders = players.Values.Where(p => p.PersonAddr != 0 &&
                mem.Ptr(mem.Ptr(p.PersonAddr + F.PERO_FULL_CONTRACT) + F.CON_TEAM) == DiagMyTeam)
                .Select(p => p.Gender).Distinct().ToArray();
            if (genders.Length == 1) MyClubGender = genders[0];
        }
        if (HumanManagers.Count > 1)
            ScanLog.Info($"Network save: {HumanManagers.Count} human managers ({string.Join(", ", HumanManagers.Select(h => $"{h.name}/{h.club}"))}) — the app lets you choose.");
        ScanLog.Info($"Manager: {ManagerName ?? "?"} · club: {MyClub ?? "?"} (rep {MyClubRep}) · " +
                           $"{clubObjs.Count} clubs, {squadClub.Count} players linked via squads");

        // The club objects were already discovered for squad linking. Materialize their
        // native details and finance fields now so the dump contains a real club catalog
        // instead of forcing the web app to synthesize clubs from player names.
        var nationNamesByAddress = new Dictionary<ulong, string>();
        foreach (var person in players.Values.Concat(staff.Values))
        {
            if (person.PersonAddr == 0) continue;
            ulong nation = mem.Ptr(person.PersonAddr + F.PERO_NATION);
            if (nation == 0 || nationNamesByAddress.ContainsKey(nation)) continue;
            string nationName = mem.IndirectString(nation + F.NATION_SHORT_NAME)
                             ?? mem.IndirectString(nation + F.NATION_NAME);
            if (!string.IsNullOrWhiteSpace(nationName))
                nationNamesByAddress[nation] = nationName;
        }
        var clubCatalog = ReadClubCatalog(mem, clubs, nationNamesByAddress);
        SnapshotCapture.ClubCount = clubCatalog.Count;
        ScanLog.Info($"Club catalog: {clubCatalog.Count:N0} clubs with native records, " +
                     $"{clubCatalog.Count(c => !string.IsNullOrWhiteSpace(c.Nation)):N0} with nation.");

        // Derive the current season year from the data: each year's youth intake creates
        // a large cohort of ~16-year-olds. The highest birth year with a large +16 cohort
        // approximates the current in-game year. Robust and patch-resistant (no offsets).
        var byHist = new Dictionary<int, int>();
        foreach (var pl in players.Values)
            if (pl.BirthYear is >= 1990 and <= 2100)
                byHist[pl.BirthYear] = byHist.GetValueOrDefault(pl.BirthYear) + 1;
        int youngestCohort = byHist.Where(kv => kv.Value >= 30).Select(kv => kv.Key).DefaultIfEmpty(0).Max();
        GameYear = youngestCohort > 0 ? youngestCohort + 16 : DateTime.Now.Year;
        ScanLog.Info($"Derived season year: {GameYear} (youngest cohort {youngestCohort})");

        // ---- Exact in-game date (best effort) ----
        // Search the statics/code of game_plugin for u32 values encoding an FM date
        // around the derived season year. The real "today" usually appears in several
        // globals at once; a coincidental constant almost never does. Require >=2 hits
        // on the exact same value and prefer the cohort year. If nothing reliable is
        // found, keep the old fallback (system month/day).
        FindGameDate(mem, players.Values, staff.Values);
        SetPhase("Finalizing player and staff records", 0.90);
        Phase("linking + date + season year");

        // ---- Player/staff deduplication ----
        // Every PersonRecord carries a non-player/coaching facet (class offset 0x100)
        // alongside player data. That made almost every player also show up as "staff"
        // and be double counted: total ~= 2× the database. Real staff (coaches, scouts,
        // physios) have no player facet and remain. Measure the overlap (diagnostics)
        // first, then remove every UID from the staff list that is already a player.
        // Player-coaches (offset 0x380) already count as players, so they stay visible.
        DiagStaffRaw = staff.Count;
        var staffAlsoPlayer = staff.Keys.Where(uid => players.ContainsKey(uid)).ToList();
        DiagStaffAlsoPlayer = staffAlsoPlayer.Count;
        foreach (var uid in staffAlsoPlayer) staff.Remove(uid);
        ScanLog.Info($"Player/staff deduplication: raw staff {DiagStaffRaw}, also players {DiagStaffAlsoPlayer}, net staff {staff.Count}.");

        ScanLog.Info($"Found: {players.Count} players, {staff.Count} staff " +
                           $"({candidates:N0} candidates, {sw.ElapsedMilliseconds} ms). Writing JSON…");

        if (players.Count < MinTrustedPlayers || staff.Count == 0 || clubCatalog.Count == 0)
        {
            WriteError("Insufficient scouting records. Previous snapshot kept.");
            return DumpResult.Failed;
        }
        WriteStatus("scanning", players.Count, staff.Count, null, 0.90);

        SetPhase("Reading playing-time happiness for my club", 0.90);
        var squad = players.Values
            .Where(p => LazyFM27.PlayingTimeHappiness.InScope(MyClub, MyClubGender, p.Club, p.OwnerClub, p.Gender))
            .ToArray();
        var levelReader = LazyFM27.HappinessReceiver.Create(mem, DiagMyTeam, squad);
        LazyFM27.PlayingTimeHappiness.CaptureForScan(squad.Select(p => p.DatabaseIndex), levelReader);
        foreach (var p in squad) p.NativePlayingTime = levelReader != null;
        SetPhase("Writing scouting snapshot", 0.90);
        WriteJson(players.Values, staff.Values, clubCatalog);
        PersonSignatureRva = heapSweep ? null : checked((int)(signatureTable.Match - mem.GpBase));
        Phase("Writing JSON");
        ScanLog.Info($"Done in {sw.ElapsedMilliseconds} ms. Files in {OutDir}. " +
                           "Open the FM27 MetaScout web app and click Refresh.");
        CurrentPhase = "Complete";
        WriteStatus("done", players.Count, staff.Count, null, 1);   // read by the web app banner
        return DumpResult.Done;
    }

    private static string ActiveSaveName()
    {
        string tracked = SaveTracking.CurrentName;
        if (!string.IsNullOrWhiteSpace(tracked)) return tracked;
        try
        {
            string path = FileBrowserHandler.Instance?.LastSavePath;
            if (!string.IsNullOrWhiteSpace(path) &&
                string.Equals(Path.GetExtension(path), ".fm", StringComparison.OrdinalIgnoreCase))
                return Path.GetFileName(path);
            LazyFM27.Plugin.ReportSaveTracking($"scan fallback LastSavePath='{path}'");
        }
        catch { return null; }
        return null;
    }

    /// <summary>
    /// Classify one vtable-bearing person address and add it to a worker's collections.
    /// Shared by the signature path and the heap-vtable fallback so both feed the exact
    /// same field parsing. buf/i/want are the fallback's read window (the UID can be
    /// taken from it without another syscall); pass null in the signature path.
    /// No field offset is defined here — all offsets come from MemoryLayout.Current.
    /// </summary>
    private static void AnalyzePersonObject(ProcessMemory mem, ulong p, ulong vt, ScanLocal L,
                                            byte[] buf, int i, int want)
    {
        var cls = mem.Classify(vt, p, F);             // cached -> no syscall per candidate
        if (cls == null) return;
        if (cls.Kind == ObjectKind.Club)
        {
            if (IsClub(mem, p)) L.ClubObjs.Add(p);
            return;
        }
        // UID from the buffer when it falls inside (Windows: always in the fallback).
        long uidAt = buf == null ? -1 : i + cls.DbOff + F.OBJ_DUNI;
        uint uid = uidAt >= 0 && uidAt + 4 <= want
            ? BitConverter.ToUInt32(buf, (int)uidAt)
            : mem.U32(p + (ulong)(cls.DbOff + F.OBJ_DUNI));
        if (uid == 0 || uid == 0xFFFFFFFF) return;
        if (cls.Hist != 0)
            L.AllOffHist[cls.Hist] = L.AllOffHist.GetValueOrDefault(cls.Hist) + 1;
        if (cls.Kind == ObjectKind.None)
        {
            // Clubs are recognized by shape (ObjectKind.Club is never assigned).
            if (IsClub(mem, p)) L.ClubObjs.Add(p);
            return;
        }

        ulong basePtr = p + (ulong)cls.BlockOff;     // player or staff block
        ulong PersonRecord = p + (ulong)cls.PersonOff;
        ulong db = p + (ulong)cls.DbOff;
        if (cls.Kind == ObjectKind.Player)
        {
            ushort ca = mem.U16(basePtr + F.PLAO_CA);
            ushort pa = mem.U16(basePtr + F.PLAO_PA);
            if (ca < 1 || ca > 200 || pa < 1 || pa > 200) return;
            // Database choice: skip the gender that was not selected
            // (db+0x19 bit 0x10 = female). ScanDb 2 = both -> skip nothing.
            bool female = (mem.U8(db + (ulong)F.PERO_GENDER) & F.GENDER_FEMALE_BIT) != 0;
            if (female ? ScanDb == 0 : ScanDb == 1) { L.Women++; return; }
            L.OffsetHist[cls.Hist] = L.OffsetHist.GetValueOrDefault(cls.Hist) + 1;
            if (!L.Players.ContainsKey(uid))
            {
                L.Players[uid] = ReadPlayer(mem, PersonRecord, basePtr, db, uid, ca, pa, L.Contract, L.Player);
                L.PersonToUid[p] = uid;
                L.PersonToUid[basePtr] = uid;
                L.PersonToUid[PersonRecord] = uid;
                // When the DB base is separate from the object start,
                // also map the person facet and the DB base.
                if (cls.DbOff != 0) { L.PersonToUid[PersonRecord + 0x30] = uid; L.PersonToUid[db] = uid; }
            }
        }
        else
        {
            ushort ca = mem.U16(basePtr + F.NPLO_CA);
            ushort pa = mem.U16(basePtr + F.NPLO_PA);
            bool human = cls.Kind == ObjectKind.HumanManager;
            if (ca < 1 || ca > 200 || pa < 1 || pa > 200)
            {
                // A manager recognized by name counts toward "my club"
                // even without a readable staff block; as staff, only with CA/PA.
                if (human && cls.Exact)
                {
                    var (hc, hrep, _) = ResolveClub(mem, PersonRecord);
                    L.Managers.Add((p, PersonRecord, ReadName(mem, PersonRecord), hc, hrep));
                }
                return;
            }
            L.OffsetHist[cls.Hist] = L.OffsetHist.GetValueOrDefault(cls.Hist) + 1;
            if (!L.Staff.ContainsKey(uid))
            {
                var st = ReadStaff(mem, PersonRecord, basePtr, db, uid, ca, pa);
                L.Staff[uid] = st;
                if (human)
                {
                    var (mc, mrep, _) = ResolveClub(mem, PersonRecord);
                    L.Managers.Add((p, PersonRecord, st.Name, mc ?? st.Club, mrep));
                }
            }
        }
    }

    // ---------- player ----------
    private static PersonRecord ReadPlayer(ProcessMemory m, ulong PersonRecord, ulong pl, ulong db, uint uid, ushort ca, ushort pa, byte[] contract, byte[] player)
    {
        bool buffered = m.ReadBlock(pl, player, player.Length);
        byte Byte(uint off) => buffered && off < player.Length ? player[(int)off] : m.U8(pl + off);
        ushort Word(uint off) => buffered && off + 2 <= player.Length ? BitConverter.ToUInt16(player, (int)off) : m.U16(pl + off);
        uint Dword(uint off) => buffered && off + 4 <= player.Length ? BitConverter.ToUInt32(player, (int)off) : m.U32(pl + off);
        int Attribute(int off) => System.Math.Clamp((Byte(F.PLAO_ATTRS + (uint)off) + 2) / 5, 0, 20);
        var e = new PersonRecord { Uid = uid, Ca = ca, Pa = pa, IsPlayer = true };
        e.Name = ReadName(m, PersonRecord);
        (e.BirthYear, e.BirthDoy) = DecodeFmDate(m.U32(PersonRecord + F.PERO_DOB));
        e.Age = AgeFrom(e.BirthYear, e.BirthDoy);
        e.Nat = ReadNation(m, PersonRecord);
        e.NatId = ReadNationId(m, PersonRecord);
        e.IsYouth = (m.U8(PersonRecord + F.PERO_YOUTH_FLAGS) & F.YOUTH_PLAYER_BIT) != 0;
        e.Height = Word(F.PLAO_HEIGHT);
        if (e.Height is < 140 or > 220) e.Height = 0;

        // attributes (÷5)
        foreach (var (key, off) in MemoryLayout.PlayerAttrs)
            e.Attrs[key] = Attribute(off);
        foreach (var (key, off) in MemoryLayout.PlayerHiddenAttrs)
            e.Attrs[key] = Attribute(off);

        int lf = Attribute(MemoryLayout.FOOT_LEFT);
        int rf = Attribute(MemoryLayout.FOOT_RIGHT);
        e.Foot = (rf >= 14 && lf >= 14) ? "Both" : (rf >= lf ? "Right" : "Left");

        // positions
        var pos = new List<(string k, int v)>();
        foreach (var (key, off) in MemoryLayout.Positions)
        {
            int v = Byte(F.PLAO_POSITIONS + (uint)off);
            if (v >= 1) pos.Add((key, v));
        }
        // Keep the raw 1..20 proficiency values so the UI can apply an exact
        // minimum proficiency and score a selected position correctly. PosArr
        // remains the display/filter list of Natural + Practiced positions.
        foreach (var (key, value) in pos) e.PosProficiency[key] = value;
        // Two lists (issue #23): PosArr = natural + practiced (15+, like FM's own
        // position column), highest first — for the column, the position filter and roles. PosNat =
        // only (nearly) natural (>= top-2) — for what a player's main role should be:
        // goalkeeper weighting, potential projection and squad analysis.
        int top = pos.Count > 0 ? pos.Max(x => x.v) : 0;
        var ranked = pos.OrderByDescending(x => x.v).ToList();
        e.PosNat = ranked.Where(x => x.v >= System.Math.Max(15, top - 2)).Select(x => x.k).ToList();
        if (e.PosNat.Count == 0 && ranked.Count > 0) e.PosNat = ranked.Take(1).Select(x => x.k).ToList();
        e.PosArr = ranked.Where(x => x.v >= 15).Select(x => x.k).ToList();
        if (e.PosArr.Count == 0) e.PosArr = e.PosNat;

        // Market value: 0x234 is FM's real transfer value (verified by offset discovery
        // against in-game amounts); 0x238 is the asking price (usually not set).
        e.Value = MoneyVal(Dword(F.PLAO_GUIDE_VALUE));   // 0x234
        e.AskingPrice = Money(Dword(F.PLAO_TRANSFER_VALUE)); // 0x238
        ulong con = m.Ptr(PersonRecord + F.PERO_FULL_CONTRACT);
        if (con != 0)
        {
            if (m.ReadBlock(con, contract, contract.Length))
            {
                e.Wage = Money(BitConverter.ToUInt32(contract, (int)F.CON_WEEKLY_WAGE));
                uint expiry = BitConverter.ToUInt32(contract, (int)F.CON_EXPIRY);
                e.Expires = FmDateIso(expiry);
                e.ContractType = ContractTypes.Label(contract[(int)F.CON_EMPLOYMENT_TYPE]);
                byte flags = contract[(int)F.CON_STATUS_FLAGS];
                e.Listed = (flags & (1 << 0)) != 0 || (flags & (1 << 3)) != 0; // Listed / by request
                // Bit 1 = loan-list candidate (besides 0=Listed, 3=by request, 4=NFS, 5=Release).
                // Not yet verified in-game; diagnostics.txt shows a bit histogram and a
                // sample so the pin can be confirmed with one real dump.
                e.LoanListed = (flags & (1 << 1)) != 0;
                e.StatusFlags = flags;
                e.NotForSale = (flags & (1 << 4)) != 0;
                e.SetForRelease = (flags & (1 << 5)) != 0;
            }
            e.MinimumFeeReleaseClause = MinimumFeeReleaseClause(m, con);
        }
        e.CurRep = Word(F.PLAO_CUR_REP);
        e.WorldRep = Word(F.PLAO_WORLD_REP);
        e.Ambition = ClampAttr(m.U8(PersonRecord + F.PERO_AMBITION));
        e.Loyalty = ClampAttr(m.U8(PersonRecord + F.PERO_LOYALTY));
        e.Professionalism = ClampAttr(m.U8(PersonRecord + F.PERO_PROFESSIONALISM));
        e.Adaptability = ClampAttr(m.U8(PersonRecord + F.PERO_ADAPTABILITY));
        e.Pressure = ClampAttr(m.U8(PersonRecord + F.PERO_PRESSURE));
        e.Sportsmanship = ClampAttr(m.U8(PersonRecord + F.PERO_SPORTSMANSHIP));
        e.Temperament = ClampAttr(m.U8(PersonRecord + F.PERO_TEMPERAMENT));
        e.Controversy = ClampAttr(m.U8(PersonRecord + F.PERO_CONTROVERSY));
        e.PersonAddr = PersonRecord;
        e.PlAddr = pl;
        e.Gender = (m.U8(db + (ulong)F.PERO_GENDER) & F.GENDER_FEMALE_BIT) != 0 ? 1 : 0;
        var (cname, crep, cdiv) = ResolveClub(m, PersonRecord);
        e.Club = cname; e.ClubRep = crep; e.Div = cdiv;
        // Parent club = club from the full contract (PersonRecord+0xA8->team->club). For loaned
        // players this differs from the squad club (where they play now); the app uses it
        // to detect loans: owner == my club & playing elsewhere = loaned out; playing for me
        // & owner elsewhere = loaned in. The squad walk overwrites e.Club with the current club.
        e.OwnerClub = cname;
        return e;
    }

    // ---------- staff ----------
    private static PersonRecord ReadStaff(ProcessMemory m, ulong PersonRecord, ulong st, ulong db, uint uid, ushort ca, ushort pa)
    {
        var e = new PersonRecord { Uid = uid, Ca = ca, Pa = pa, IsPlayer = false };
        e.Name = ReadName(m, PersonRecord);
        (e.BirthYear, e.BirthDoy) = DecodeFmDate(m.U32(PersonRecord + F.PERO_DOB));
        e.Age = AgeFrom(e.BirthYear, e.BirthDoy);
        e.Nat = ReadNation(m, PersonRecord);
        e.NatId = ReadNationId(m, PersonRecord);

        foreach (var (key, off) in MemoryLayout.StaffAttrs)
            e.StaffAttrs[key] = MemoryLayout.StaffAttrsRaw.Contains(key)
                ? ClampAttr(m.U8(st + (ulong)F.NPLO_ATTRS + (ulong)off))
                : Attr(m, st + (ulong)F.NPLO_ATTRS + (ulong)off);
        // FM27 shows adaptability under Mental for staff; it is the personality value
        // (pero, raw 1-20) — Oscar Moens has 20 = "Elite" in FM.
        int adapt = ClampAttr(m.U8(PersonRecord + F.PERO_ADAPTABILITY));
        if (adapt > 0) e.StaffAttrs["Aanpassingsvermogen"] = adapt;

        ulong con = m.Ptr(PersonRecord + F.PERO_FULL_CONTRACT);
        if (con != 0)
        {
            e.Wage = Money(m.U32(con + F.CON_WEEKLY_WAGE));
            e.Expires = FmDateIso(m.U32(con + F.CON_EXPIRY));
            e.JobId = m.U8(con + F.CON_JOB);          // pero.Pcjo — job byte; app translates by language
            e.Job = JobName(e.JobId);
        }
        if (string.IsNullOrEmpty(e.Job)) e.Job = "Staflid";
        e.Gender = (m.U8(db + (ulong)F.PERO_GENDER) & F.GENDER_FEMALE_BIT) != 0 ? 1 : 0;
        var (sclub, srep, sdiv) = ResolveClub(m, PersonRecord);
        e.Club = sclub; e.Div = sdiv; e.ClubRep = srep;
        e.CurRep = Rep(m.U16(st + F.NPLO_CUR_REP));
        e.WorldRep = Rep(m.U16(st + F.NPLO_WORLD_REP));
        (e.PrefJobs, e.JobPrefs) = ReadJobPrefs(m, PersonRecord);
        // Personality (pero, raw 1-20) sits in the same place for staff as for players.
        e.Ambition = ClampAttr(m.U8(PersonRecord + F.PERO_AMBITION));
        e.Loyalty = ClampAttr(m.U8(PersonRecord + F.PERO_LOYALTY));
        e.Professionalism = ClampAttr(m.U8(PersonRecord + F.PERO_PROFESSIONALISM));
        e.Adaptability = ClampAttr(m.U8(PersonRecord + F.PERO_ADAPTABILITY));
        e.Pressure = ClampAttr(m.U8(PersonRecord + F.PERO_PRESSURE));
        e.Sportsmanship = ClampAttr(m.U8(PersonRecord + F.PERO_SPORTSMANSHIP));
        e.Temperament = ClampAttr(m.U8(PersonRecord + F.PERO_TEMPERAMENT));
        e.Controversy = ClampAttr(m.U8(PersonRecord + F.PERO_CONTROVERSY));
        return e;
    }

    private static int Rep(int v) => v is >= 1 and <= 10000 ? v : 0;

    // Preferred role: [PersonRecord+PERO_JOB_PREFS] points to 15 bytes (1..20), one score
    // per job family (MemoryLayout.JobPrefGroups). The highest score is what FM shows as
    // the "preferred role" — even for free staff with no contract and thus no job byte.
    // Verified 04-11-2026 (FM27): 23/23 staff from FM's staff search screen, and across
    // 26k staff the highest family matches the current job. On a tie, all highest
    // families are included; no clear preference (max < 10) = empty.
    // Second value: all 15 scores (the app filters on "preference >= 15" per family);
    // null if the table is missing or unreadable.
    private static (List<int> top, byte[] all) ReadJobPrefs(ProcessMemory m, ulong PersonRecord)
    {
        var res = new List<int>();
        ulong arr = m.Ptr(PersonRecord + F.PERO_JOB_PREFS);
        if (arr == 0) return (res, null);
        var b = new byte[MemoryLayout.JobPrefGroups];
        if (!m.ReadBlock(arr, b, b.Length)) return (res, null);
        int max = 0;
        foreach (byte v in b) { if (v > 20) return (res, null); if (v > max) max = v; }
        if (max == 0) return (res, null);
        if (max < 10) return (res, b);
        for (int i = 0; i < b.Length; i++) if (b[i] == max) res.Add(i);
        if (res.Count > 3) res.Clear();
        return (res, b);
    }

    private static int Attr(ProcessMemory m, ulong addr)
    {
        // Winners use floor(attr/5 + 0.5) = (attr + 2) / 5 in integer arithmetic.
        int raw = m.U8(addr);
        int v = (raw + 2) / 5;
        return System.Math.Clamp(v, 0, 20);
    }

    // Personality is stored as a raw byte 1..20 (not ×5).
    private static int ClampAttr(int raw) => raw is >= 1 and <= 20 ? raw : 0;

    private static string ReadName(ProcessMemory m, ulong PersonRecord)
    {
        string common = m.NestedString(PersonRecord + F.PERO_COMMON_NAME);
        if (!string.IsNullOrEmpty(common)) return common;
        string first = m.NestedString(PersonRecord + F.PERO_FIRST_NAME);
        string second = m.NestedString(PersonRecord + F.PERO_SECOND_NAME);
        string name = string.Join(" ", new[] { first, second }.Where(s => !string.IsNullOrEmpty(s)));
        return string.IsNullOrEmpty(name) ? null : name;
    }

    private static List<string> ReadNation(ProcessMemory m, ulong PersonRecord)
    {
        ulong nat = m.Ptr(PersonRecord + F.PERO_NATION);
        if (nat == 0) return new List<string>();
        string s = m.IndirectString(nat + F.NATION_SHORT_NAME)
                 ?? m.IndirectString(nat + F.NATION_NAME);
        return s == null ? new List<string>() : new List<string> { s };
    }

    // Language-independent nation ID: the DB UID in the nation object header
    // (same OBJ_DUNI slot as persons). Nation names arrive in the game language; the
    // renderer uses this ID to make EU detection language-independent.
    private static uint ReadNationId(ProcessMemory m, ulong PersonRecord)
    {
        ulong nat = m.Ptr(PersonRecord + F.PERO_NATION);
        if (nat == 0) return 0;
        uint id = m.U32(nat + (ulong)F.OBJ_DUNI);
        return id == 0xFFFFFFFF ? 0 : id;
    }

    // Current club via the source-data chain (authoritative, from a decompiled CE table):
    //   contract = [PersonRecord + 0xA8]   (pero.Pflc, full contract)
    //   team     = [contract + 0x10]       (pero.Pcti)
    //   club     = [team + 0x30]           (teao.Tclu)
    //   name     = indirect string at club + 0xC0 (cluo.Cnam) / +0xC8 (Csnm)

    // Fallback club via the contract chain: contract(0xA8)->team(0x10)->club(0x30). For
    // players outside loaded competitions (not in a squad object). The squad walk
    // overwrites this with the authoritative club. Also used for staff/managers.
    // Which squad hit wins for this player?
    //
    // Within one club: the highest team (lowest team type), as always.
    // With two different clubs the player is on loan elsewhere. We already know the
    // parent club from the contract chain (OwnerClub), so the other club is where he plays.
    // This deliberately no longer compares team types: the old rule "lowest team type
    // wins" picked the parent club at random for a loaned first-team player, making
    // club and parent club equal and the loan invisible (26-07: 167 loans among 51,753 players,
    // all team type 0 — youth and reserve loans were systematically missed).
    private static void PickSquad(Dictionary<uint, (string club, int tt, int rep, string div)> squad,
                                  Dictionary<uint, PersonRecord> players,
                                  uint uid, string cname, int tt, int trep, string div)
    {
        // Loaned players also appear in a squad of the parent club. Remember that
        // team separately: TeamType is the team at the loan club (usually 0), but
        // "My club -> first team" needs to know whether he was loaned from the A squad,
        // the U21/U23 or the U18. (The contract team is no help: it is nearly always the
        // main team, even for youth players — measured 05-11.)
        players.TryGetValue(uid, out var pe);
        string parent = pe?.OwnerClub;
        if (pe != null && parent != null && cname == parent && (pe.OwnerTeamType < 0 || tt < pe.OwnerTeamType))
            pe.OwnerTeamType = tt;

        if (!squad.TryGetValue(uid, out var cur)) { squad[uid] = (cname, tt, trep, div); return; }

        bool take;
        if (cur.club == cname)
        {
            take = tt < cur.tt;
        }
        else
        {
            bool curIsParent = parent != null && cur.club == parent;
            bool newIsParent = parent != null && cname == parent;
            if (curIsParent == newIsParent) take = tt < cur.tt;   // neither (or both) is the parent club
            else take = curIsParent;                              // the non-parent club is where he plays

            if (MultiClub.Add(uid) && MultiClubSample.Count < 25)
            {
                string name = pe?.Name ?? "?";
                string won = take ? cname : cur.club, lost = take ? cur.club : cname;
                MultiClubSample.Add($"{name,-24} plays: {won}  ·  also in squad: {lost}  ·  parent: {parent ?? "-"}");
            }
        }
        if (take) squad[uid] = (cname, tt, trep, div);
    }

    private static (string name, int rep, string div) ResolveClub(ProcessMemory m, ulong PersonRecord)
    {
        ulong con = m.Ptr(PersonRecord + (ulong)F.PERO_FULL_CONTRACT);
        if (con == 0) return (null, 0, null);
        ulong team = m.Ptr(con + F.CON_TEAM);
        if (team == 0) return (null, 0, null);
        int rep = m.U16(team + F.TEAM_REP);
        if (rep is < 0 or > 12000) rep = 0;
        ulong club = m.Ptr(team + F.TEAM_CLUB);
        return (club == 0 ? null : ClubNameOf(m, club), rep, CompNameOf(m, team));
    }

    // Competition name of a team: [team+0x50/0x60] -> FULL name at comp+0x40, otherwise
    // the short name at comp+0x48. Order is deliberate: for unlicensed competitions
    // the short name omits the country qualifier (all of Spain became "Eerste Divisie");
    // the full name has it (verified 15-07 via the competition map).
    private static readonly uint[] CompOffsets = { F.TEAM_COMP, F.TEAM_COMP_ALT };
    private static string CompNameOf(ProcessMemory m, ulong team)
    {
        foreach (uint toff in CompOffsets)
        {
            ulong comp = m.Ptr(team + toff);
            if (comp == 0) continue;
            string s = m.IndirectString(comp + F.COMP_NAME);
            if (!PlausibleClub(s)) s = m.IndirectString(comp + F.COMP_SHORT_NAME);
            if (PlausibleClub(s)) return s;
        }
        return null;
    }

    // Club object: a team vector [club+0x18, club+0x20) with 1..64 teams and a readable name.
    private static bool IsClub(ProcessMemory m, ulong p)
    {
        if (p < 0x10000) return false;
        ulong tb = m.Ptr(p + F.CLUB_TEAMS_BEGIN), te = m.Ptr(p + F.CLUB_TEAMS_END);
        return tb != 0 && te > tb && (te - tb) % 8 == 0 && (te - tb) / 8 is >= 1 and <= 64
            && ClubNameOf(m, p) != null;
    }

    private static string ClubNameOf(ProcessMemory m, ulong club)
    {
        string name = m.IndirectString(club + F.CLUB_NAME) ?? m.IndirectString(club + F.CLUB_SHORT_NAME);
        return PlausibleClub(name) ? name : null;
    }

    // Real names only: mostly Latin letters, no Cyrillic/rare bytes.
    // Accepts the whole Latin Unicode block (through Latin Extended-A/B + Additional),
    // otherwise Polish (Lech Poznań, ł/ń/ś) and Turkish (ğ/ş/ı) club names would be
    // dropped and the app would show "unknown club" even though the reputation was read.
    private static bool PlausibleClub(string s)
    {
        if (string.IsNullOrEmpty(s) || s.Length is < 2 or > 48) return false;
        int latin = 0, weird = 0;
        foreach (char c in s)
        {
            if ((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) latin++;
            else if (c > 0x7F && !(char.IsLetter(c) && (c <= 0x24F || (c >= 0x1E00 && c <= 0x1EFF)))) weird++;
        }
        return latin >= 2 && weird == 0;
    }

    // Real job from the personJobTypes enum (byte at contract+0x26).
    private static readonly Dictionary<int, string> Jobs = new()
    {
        [1] = "Player", [2] = "Coach", [3] = "Player/Coach", [4] = "Chairman",
        [6] = "Directeur", [8] = "Algemeen directeur", [10] = "Directeur voetbalzaken",
        [12] = "Physio", [14] = "Scout", [16] = "Manager", [17] = "Player/Manager",
        [20] = "Assistant Manager", [21] = "Player/Assistant Manager", [22] = "Media Analyst",
        [24] = "General Manager", [26] = "Fitness Coach", [27] = "Player/Fitness Coach",
        [34] = "Goalkeeper Coach", [35] = "Player/Goalkeeper Coach", [36] = "Head of Data Analysis",
        [38] = "Clubarts", [40] = "Hoofd sportwetenschap", [42] = "Data-analist",
        [44] = "Chief Scout", [45] = "Player/Chief Scout", [46] = "Doctor", [48] = "Sports Scientist",
        [49] = "Player/Youth Coach", [50] = "Head of Physiotherapy", [52] = "U19 Manager",
        [54] = "First Team Coach", [64] = "Head of Youth Development", [65] = "Player/Head of Youth",
        [66] = "Eigenaar", [70] = "President", [86] = "(Ver)huurmanager", [88] = "Technisch directeur",
        [144] = "Interim-manager",
        // Analyst roles (FM27; earlier guesses 36/42 did not occur there).
        // Established 02-11-2026 via the attribute profile (data analysis ~12-13), the count
        // per club, and confirmed in FM: 58 Govert Soeters, 60 Michel Valke (Feyenoord), 62 Kevin Balvers (PSV).
        [58] = "Analist rekrutering", [60] = "Prestatie analist", [62] = "Hoofd performance analyse",
    };
    private static string JobName(int v) => Jobs.TryGetValue(v, out var s) ? s : null;

    // FM date: u32, year = raw>>16, day-of-year = raw & 0x1ff
    // Agreed transfers: players who have already agreed with another club but have not
    // moved yet (e.g. on 1 July). They are not linked to the person object; FM keeps
    // them in a deal table. Records are recognized by shape (see MemoryLayout.DEAL_*) and
    // per player we keep the agreement with the earliest effective date. A "deal" to
    // the same club (contract renewal, youth promotion) does not count.
    internal static int DiagDeals, DiagDealsAgreed;
    private static void ScanAgreedTransfers(ProcessMemory mem, Dictionary<uint, PersonRecord> players, Dictionary<ulong, uint> personToUid,
                                            IEnumerable<ulong> clubAddrs, List<(ulong start, ulong size)> regions,
                                            List<(ulong addr, ulong person, ulong to, ulong from, byte status, uint date)> harvested)
    {
        DiagDeals = 0; DiagDealsAgreed = 0;
        var teamClub = new Dictionary<ulong, string>();
        foreach (ulong c in clubAddrs.Distinct())
        {
            string n = ClubNameOf(mem, c);
            if (n == null) continue;
            ulong tb = mem.Ptr(c + F.CLUB_TEAMS_BEGIN), te = mem.Ptr(c + F.CLUB_TEAMS_END);
            if (tb == 0 || te <= tb || (te - tb) % 8 != 0 || (te - tb) / 8 > 64) continue;
            for (ulong i = 0; i < (te - tb) / 8; i++) { ulong t = mem.Ptr(tb + i * 8); if (t != 0) teamClub[t] = n; }
        }
        if (teamClub.Count == 0) return;

        int need = (int)F.DEAL_STATUS + 1, dateOff = (int)F.DEAL_DATE;
        var records = harvested;
        if (records == null)
        {
            // Signature mode: a bounded second read of the selected regions only. The
            // heap sweep already harvested its records inline, so this path is not used there.
            records = new List<(ulong addr, ulong person, ulong to, ulong from, byte status, uint date)>();
            int maxDop = System.Math.Clamp(Environment.ProcessorCount - 1, 1, ProcessMemory.MaxWorkers);
            var parts = new List<(ulong addr, ulong person, ulong to, ulong from, byte status, uint date)>[maxDop];
            var tasks = new System.Threading.Tasks.Task[maxDop];
            int blockLen = System.Math.Min(ProcessMemory.ChunkBytes, 8 * 1024 * 1024);
            for (int t = 0; t < maxDop; t++)
            {
                int worker = t;
                parts[worker] = new();
                tasks[worker] = System.Threading.Tasks.Task.Run(() =>
                {
                    var buf = new byte[blockLen];
                    var hits = parts[worker];
                    for (int ri = worker; ri < regions.Count; ri += maxDop)
                    {
                        var (start, size) = regions[ri];
                        // Overlap of one record between blocks, so no record falls on a boundary.
                        for (ulong o = 0; o < size; o += (ulong)(buf.Length - need))
                        {
                            int len = (int)System.Math.Min((ulong)buf.Length, size - o);
                            if (len < need || !mem.ReadBlock(start + o, buf, len)) continue;
                            for (int i = 0; i + need <= len; i += 8)
                            {
                                // Cheap fixed fields first; dictionary lookups only afterwards.
                                if (BitConverter.ToUInt32(buf, i + (int)F.DEAL_SENT2) != 0x076C0001u
                                    || BitConverter.ToUInt32(buf, i + (int)F.DEAL_SENT1) != 0xFFFFFFFFu) continue;
                                hits.Add((0, BitConverter.ToUInt64(buf, i),
                                          BitConverter.ToUInt64(buf, i + (int)F.DEAL_TO_TEAM),
                                          BitConverter.ToUInt64(buf, i + (int)F.DEAL_FROM_TEAM),
                                          buf[i + (int)F.DEAL_STATUS],
                                          BitConverter.ToUInt32(buf, i + dateOff)));
                            }
                            if (o + (ulong)len >= size) break;
                        }
                    }
                });
            }
            System.Threading.Tasks.Task.WaitAll(tasks);
            foreach (var part in parts) records.AddRange(part);
        }

        int seen = 0;
        var agreed = new List<(uint uid, string to, string from, uint date)>();
        foreach (var rec in records)
        {
            if (!personToUid.TryGetValue(rec.person, out uint uid)
                || !teamClub.TryGetValue(rec.to, out var to)
                || !teamClub.TryGetValue(rec.from, out var from)) continue;
            seen++;
            if (rec.status != F.DEAL_STATUS_AGREED || to == from) continue;
            agreed.Add((uid, to, from, rec.date));
        }
        DiagDeals = seen;

        foreach (var (uid, to, from, date) in agreed)
        {
            if (!players.TryGetValue(uid, out var p)) continue;
            // Already executed (player is at the buyer and not on loan there): no agreement left.
            // Loan with obligation to buy (already at the buyer, owned elsewhere) is kept.
            if (p.Club == to && (p.OwnerClub == null || p.OwnerClub == to)) continue;
            string iso = FmDateIso(date);
            if (p.TransferTo != null && string.CompareOrdinal(iso ?? "9999", p.TransferDate ?? "9999") >= 0) continue;
            p.TransferTo = to; p.TransferFrom = from; p.TransferDate = iso;
        }
        DiagDealsAgreed = players.Values.Count(p => p.TransferTo != null);
        ScanLog.Info($"Agreed transfers: {DiagDealsAgreed:N0} players (of {DiagDeals:N0} deal records).");
    }

    private static (int year, int doy) DecodeFmDate(uint raw)
    {
        int year = (int)(raw >> 16);
        int doy = (int)(raw & 0x1ff);
        if (year is < 1900 or > 2100 || doy is < 1 or > 366) return (0, 0);
        return (year, doy);
    }

    private static string FmDateIso(uint raw)
    {
        var (year, doy) = DecodeFmDate(raw);
        if (year < 2000) return null; // contract dates are 2025+; <2000 = sentinel/no contract
        if (doy > (DateTime.IsLeapYear(year) ? 366 : 365)) return null; // 366 in a non-leap year rolled into Jan 1 of the next year
        try { return new DateTime(year, 1, 1).AddDays(doy - 1).ToString("yyyy-MM-dd"); }
        catch { return null; }
    }

    private static int AgeFrom(int year, int doy)
    {
        if (year == 0) return 0;
        // First estimate from the system date; recalculated with the real in-game
        // date after FindGameDate if one was found.
        return AgeAt(year, doy, GameDate ?? DateTime.Now);
    }

    private static int AgeAt(int year, int doy, DateTime now)
    {
        int age = now.Year - year - (doy <= now.DayOfYear ? 0 : 1);
        return age is >= 0 and <= 80 ? age : 0;
    }

    // Version of game_plugin.dll, the module every offset is pinned against. If the
    // major.minor pair differs from the verified version, the web app warns that the
    // data may be unreliable. This reader supports one layout only, FM27; an unknown
    // major version still uses it as the best available guess, with a version warning.
    // The class-offset scan itself is patch-resistant.
    private static void DetectGameVersion(ProcessMemory mem)
    {
        GameVersion = null; VersionOk = true; F = MemoryLayout.Current;
        try
        {
            var (version, major, minor) = mem.GameVersionInfo();
            GameVersion = version;
            if (string.IsNullOrEmpty(GameVersion)) return;   // no version data: no verdict
            VersionOk = major == F.SupportedMajor && F.IsVerified(minor);
            ScanLog.Info($"game_plugin.dll version {GameVersion} -> layout {F.Game} (pinned for {F.SupportedVersion}.x -> {(VersionOk ? "ok" : "MISMATCH")})");
        }
        catch (Exception e) { ScanLog.Warn("Version detection failed: " + e.Message); }
    }

    // In-game date: read from MY team's schedule object ([team+0xA0]+0x94, or +0x18) =
    // the next match date. On match days that is exactly "today"; between matches
    // (winter/summer break) it can lag ~2 weeks. KNOWN LIMITATION (15-07): the real
    // world clock is not stored as a readable FM-date u32 on team/schedule/competition/
    // club objects (a discovery over 9,800 teams found no shared "today"); it probably
    // lives as a C# DateTime in GameAssembly or on a global world object. We
    // deliberately stopped chasing it — the impact is cosmetic (age changes on birthdays only).
    // Read directly (team via manager chain); team votes (DateVotes) as cross-check.
    // If that fails, the derived date (season year + system month/day) stays in place.
    private static void FindGameDate(ProcessMemory mem, IEnumerable<PersonRecord> players, IEnumerable<PersonRecord> staff)
    {
        GameDate = null;
        try
        {
            uint pin = 0;
            if (DiagMyTeam != 0)
            {
                ulong sch = mem.Ptr(DiagMyTeam + (ulong)F.TEAM_SCHEDULE);
                if (sch != 0)
                    foreach (int so in new[] { F.SCHED_NEXT_MATCH, F.SCHED_NEXT_MATCH_ALT })
                    {
                        var (y, d) = DecodeFmDate(mem.U32(sch + (ulong)so));
                        if (y >= GameYear - 1 && y <= GameYear + 1) { pin = ((uint)y << 16) | (uint)d; break; }
                    }
            }
            if (pin != 0)
            {
                var (year, doy) = DecodeFmDate(pin);
                GameDate = new DateTime(year, 1, 1).AddDays(doy - 1);
                GameYear = year;
                foreach (var p in players.Concat(staff))
                    if (p.BirthYear > 0) p.Age = AgeAt(p.BirthYear, p.BirthDoy, GameDate.Value);
                ScanLog.Info($"In-game date via team schedule: {GameDate.Value:yyyy-MM-dd} (cross-check {DateVotes.GetValueOrDefault(pin)} team votes)");
            }
            else ScanLog.Info("In-game date: team schedule unreadable — source stays 'derived'.");
        }
        catch (Exception e) { ScanLog.Warn("Date determination failed: " + e.Message); }
    }

    // ---------- clubs ----------
    // Club discovery is shared with the squad linker above. The native club record
    // points to a details object (+0x100) and a finance object (+0x150); those
    // objects are where the values shown on the FM club screen live.
    private static List<ClubRecord> ReadClubCatalog(
        ProcessMemory m,
        IEnumerable<ulong> addresses,
        IReadOnlyDictionary<ulong, string> nationNamesByAddress)
    {
        var result = new List<ClubRecord>();
        var seenIds = new HashSet<uint>();
        var clubPointers = new byte[0xE0];
        var detailsPointers = new byte[0x100];
        int financePointers = 0, financeRecords = 0;
        foreach (ulong club in addresses.Distinct())
        {
            string name = ClubNameOf(m, club);
            if (name == null) continue;

            uint id = m.U32(club + (ulong)F.OBJ_DUNI);
            if (id == 0 || id == 0xFFFFFFFF) continue;
            if (!seenIds.Add(id)) continue;

            ulong firstTeam = FirstTeamOf(m, club);
            string division = firstTeam == 0 ? null : CompNameOf(m, firstTeam);
            string nation = ClubNationOf(m, club, nationNamesByAddress, clubPointers, detailsPointers);
            int teamRep = firstTeam == 0 ? 0 : m.U16(firstTeam + (ulong)F.TEAM_REP);
            if (teamRep is < 1 or > 10000) teamRep = 0;
            int worldRep = m.U16(club + (ulong)F.CLUB_WORLD_REP);
            if (worldRep is < 1 or > 10000) worldRep = 0;

            ulong details = m.Ptr(club + (ulong)F.CLUB_DETAILS);
            if (details < 0x10000) details = 0;
            ulong finance = m.Ptr(club + (ulong)F.CLUB_FINANCE);
            if (finance >= 0x10000) financePointers++;
            if (!FinanceLooksReal(m, finance)) finance = 0;
            else financeRecords++;

            var entry = new ClubRecord
            {
                Id = id,
                Name = name,
                ShortName = m.IndirectString(club + (ulong)F.CLUB_SHORT_NAME),
                Nation = nation,
                Division = division,
                Reputation = teamRep > 0 ? teamRep : null,
                WorldReputation = worldRep > 0 ? worldRep : null,
                Balance = finance == 0 ? null : m.I32(finance + (ulong)F.FINANCE_BALANCE),
                TransferBudget = finance == 0 ? null : m.I32(finance + (ulong)F.FINANCE_TRANSFER_BUDGET),
                WageBudget = finance == 0 ? null : m.I32(finance + (ulong)F.FINANCE_WAGE_BUDGET),
                WageUsed = finance == 0 ? null : m.I32(finance + (ulong)F.FINANCE_WAGE_USED),
                TrainingFacilities = Facility(m, details, F.DETAILS_TRAINING),
                YouthTrainingFacilities = Facility(m, details, F.DETAILS_YOUTH),
                JuniorCoaching = Facility(m, details, F.DETAILS_JUNIOR_COACHING),
                YouthRecruitment = Facility(m, details, F.DETAILS_YOUTH_RECRUITMENT),
                CorporateFacilities = CorporateFacility(m, finance),
            };
            result.Add(entry);
        }
        ScanLog.Info($"Club finance records: {financeRecords:N0}/{financePointers:N0} finance pointers passed the FM27 value checks.");
        return result;
    }

    // Find an exact pointer to a Nation object already verified through player records.
    // This reads the native relationship without inventing a club-field offset.
    private static string ClubNationOf(
        ProcessMemory m,
        ulong club,
        IReadOnlyDictionary<ulong, string> nationNamesByAddress,
        byte[] clubPointers,
        byte[] detailsPointers)
    {
        if (m.ReadBlock(club + 0x20, clubPointers, clubPointers.Length))
        {
            string name = FindNationPointer(clubPointers, nationNamesByAddress);
            if (name != null) return name;
        }

        ulong details = m.Ptr(club + F.CLUB_DETAILS);
        if (details >= 0x10000 && m.ReadBlock(details, detailsPointers, detailsPointers.Length))
            return FindNationPointer(detailsPointers, nationNamesByAddress);
        return null;
    }

    private static string FindNationPointer(
        byte[] pointers,
        IReadOnlyDictionary<ulong, string> nationNamesByAddress)
    {
        for (int offset = 0; offset + sizeof(ulong) <= pointers.Length; offset += sizeof(ulong))
        {
            ulong nation = BitConverter.ToUInt64(pointers, offset);
            if (nationNamesByAddress.TryGetValue(nation, out string name)) return name;
        }
        return null;
    }

    private static bool FinanceLooksReal(ProcessMemory m, ulong finance)
    {
        if (finance < 0x10000 || !m.InGp(m.Ptr(finance))) return false;
        long balance = m.I32(finance + (ulong)F.FINANCE_BALANCE);
        long transfer = m.I32(finance + (ulong)F.FINANCE_TRANSFER_BUDGET);
        long wageUsed = m.I32(finance + (ulong)F.FINANCE_WAGE_USED);
        long wageBudget = m.I32(finance + (ulong)F.FINANCE_WAGE_BUDGET);
        return balance is >= -100_000_000_000 and <= 100_000_000_000
            && transfer is >= 0 and <= 1_000_000_000
            && wageBudget is >= 0 and <= 100_000_000
            && wageUsed is >= 0 and <= 100_000_000
            && CorporateFacility(m, finance) != null;
    }

    private static long? CorporateFacility(ProcessMemory m, ulong finance)
    {
        if (finance == 0) return null;
        // 27.0 used +0x8A9; 27.1 moved the same field to +0x8AD.
        foreach (uint offset in new[] { F.FINANCE_CORPORATE_FACILITIES, 0x8A9u })
        {
            int value = m.U8(finance + (ulong)offset);
            if (value is >= 1 and <= 20) return value;
        }
        return null;
    }

    private static ulong FirstTeamOf(ProcessMemory m, ulong club)
    {
        ulong begin = m.Ptr(club + (ulong)F.CLUB_TEAMS_BEGIN);
        ulong end = m.Ptr(club + (ulong)F.CLUB_TEAMS_END);
        if (begin == 0 || end <= begin || (end - begin) % 8 != 0 || (end - begin) / 8 > 64)
            return 0;
        ulong team = m.Ptr(begin);
        return team != 0 && m.Ptr(team + (ulong)F.TEAM_CLUB) == club ? team : 0;
    }

    private static long? Facility(ProcessMemory m, ulong basePtr, uint offset)
    {
        if (basePtr == 0) return null;
        int value = m.U8(basePtr + (ulong)offset);
        return value is >= 1 and <= 20 ? value : null;
    }

    // ---------- output ----------
    private static void WriteJson(
        IEnumerable<PersonRecord> players,
        IEnumerable<PersonRecord> staff,
        IEnumerable<ClubRecord> clubs)
    {
        // Atomic: write to dump.json.tmp first, then move it over dump.json only after
        // a successful Close. The web app may read dump.json at any moment;
        // without this, a half-written file could silently load as a partial player list
        // (or the read could race with the write).
        string path = Path.Combine(OutDir, "dump.json");
        string tmp = path + ".tmp";
        using var j = new JsonBuffer(tmp);   // 'using': the tmp handle closes even on a write error
        j.BeginObj();
        j.Key("meta"); j.BeginObj();
        j.Prop("generated", DateTime.Now.ToString("s"));
        int gy = GameYear > 0 ? GameYear : DateTime.Now.Year;
        if (GameDate is DateTime gd)
        {
            // Exact in-game date found in memory.
            j.Prop("gameDate", gd.ToString("yyyy-MM-dd"));
            j.Prop("gameDateSource", "memory");
        }
        else
        {
            // Fallback: derived season year with system month/day (the year is the reliable part).
            j.Prop("gameDate", $"{gy:D4}-{DateTime.Now:MM-dd}");
            j.Prop("gameDateSource", "derived");
        }
        j.Prop("gameYear", gy);
        j.Prop("pluginVersion", ScanLog.Version);
        j.Prop("host", ScanLog.Kind);   // always "reader": the FM27 MetaScout standalone reader
        j.Prop("game", F.Game);
        j.Prop("gameVersion", GameVersion);
        j.Prop("supportedVersion", F.SupportedVersion);
        j.Prop("versionOk", VersionOk);
        j.Prop("manager", ManagerName);
        if (!string.IsNullOrWhiteSpace(SaveName)) j.Prop("saveName", SaveName);
        j.Prop("myClub", MyClub);
        j.Prop("myClubRep", MyClubRep);
        if (MyClubGender.HasValue) j.Prop("myClubGender", MyClubGender.Value);
        if (HumanManagers.Count > 1)
        {
            j.Key("managers"); j.BeginArr();
            foreach (var (name, club, rep) in HumanManagers)
            { j.BeginObj(); j.Prop("name", name); j.Prop("club", club); j.Prop("clubRep", rep); j.EndObj(); }
            j.EndArr();
        }
        j.Prop("currency", "GBP");
        j.Prop("source", $"FM27 MetaScout {ScanLog.Kind} v{ScanLog.Version}");
        j.EndObj();

        // Progress 0.90->1.0 while writing (last ~10% of the run time).
        int total = 0, written = 0;
        if (players is ICollection<PersonRecord> pc) total += pc.Count;
        if (staff is ICollection<PersonRecord> sc) total += sc.Count;

        int pcnt = players is ICollection<PersonRecord> pc2 ? pc2.Count : 0;
        int scnt = staff is ICollection<PersonRecord> sc2 ? sc2.Count : 0;
        j.Key("players"); j.BeginArr();
        foreach (var p in players) { WritePerson(j, p, true); WriteJsonProgress(++written, total, pcnt, scnt); }
        j.EndArr();

        j.Key("staff"); j.BeginArr();
        foreach (var p in staff) { WritePerson(j, p, false); WriteJsonProgress(++written, total, pcnt, scnt); }
        j.EndArr();

        j.Key("clubs"); j.BeginArr();
        foreach (var club in clubs) WriteClub(j, club);
        j.EndArr();
        j.Prop("complete", true);
        j.EndObj();
        j.Close();
        ReplaceWithRetry(tmp, path);
    }

    // File.Move over an existing dump.json fails on Windows with "Access to the path is
    // denied." while another process holds the target open: the app still streaming the
    // previous dump (100+ MB) to the browser, or an antivirus checking the fresh tmp
    // file (issue #38). Both are temporary: retry for about 15 s with growing pauses.
    // Then report what is wrong instead of only the Windows text.
    // Windows text.
    private static void ReplaceWithRetry(string src, string dst)
    {
        const int attempts = 12;
        for (int i = 1; ; i++)
        {
            try { File.Move(src, dst, true); return; }
            catch (Exception e) when ((e is UnauthorizedAccessException || e is IOException) && i < attempts)
            {
                if (i == 1) ScanLog.Warn($"{Path.GetFileName(dst)} is in use ({e.Message}); retrying…");
                Thread.Sleep(Math.Min(250 * i, 2000));
            }
            catch (Exception e) when (e is UnauthorizedAccessException || e is IOException)
            {
                try { File.Delete(src); } catch { }
                throw new IOException(
                    $"Could not replace {Path.GetFileName(dst)} in {Path.GetDirectoryName(dst)}: {e.Message} " +
                    "Another program is still holding this file open (for example an antivirus check or another FM27 MetaScout window). " +
                    "Close that program or exclude this folder, then try again.", e);
            }
        }
    }

    // Use the real counts: the earlier 0,0 made the counters in status.json flip back
    // to zero during the write phase.
    private static void WriteJsonProgress(int written, int total, int players, int staff)
    {
        if (total > 0 && written % 8192 == 0)
            WriteStatus("scanning", players, staff, null, 0.90 + 0.10 * written / total);
    }

    private static void WritePerson(JsonBuffer j, PersonRecord p, bool isPlayer)
    {
        j.BeginObj();
        j.Prop("id", p.Uid);
        j.Prop("name", p.Name ?? "?");
        j.Prop("age", p.Age);
        if (p.BirthYear > 0) { j.Prop("dob", $"{p.BirthYear:D4}"); j.Prop("birthYear", p.BirthYear); j.Prop("birthDoy", p.BirthDoy); }
        j.Key("nat"); j.BeginArr(); foreach (var n in p.Nat) j.Val(n); j.EndArr();
        if (p.NatId != 0) j.Prop("natId", p.NatId);
        j.Prop("club", p.Club);
        // Emit the parent club only when it differs from the current club (= loan); less noise.
        if (isPlayer && p.OwnerClub != null && p.OwnerClub != p.Club)
        {
            j.Prop("ownerClub", p.OwnerClub);
            if (p.OwnerTeamType >= 0) j.Prop("ownerTeamType", p.OwnerTeamType);   // team at the parent club
        }
        j.Prop("div", p.Div);
        // Emit gender only when female (with "include women"); men stay field-less.
        if (p.Gender == 1) j.Prop("gender", 1);
        j.Prop("ca", p.Ca);
        j.Prop("pa", p.Pa);
        Money(j, "wage", p.Wage);
        j.Prop("expires", p.Expires);
        if (p.ContractType != null) j.Prop("contractType", p.ContractType);
        if (isPlayer)
        {
            j.Prop("pos", string.Join(", ", p.PosArr));
            j.Key("posArr"); j.BeginArr(); foreach (var x in p.PosArr) j.Val(x); j.EndArr();
            if (p.PosProficiency.Count > 0)
            {
                j.Key("posProficiency"); j.BeginObj();
                foreach (var kv in p.PosProficiency.OrderByDescending(kv => kv.Value))
                    j.Prop(kv.Key, (long)kv.Value);
                j.EndObj();
            }
            // Only when it differs: most players have no practiced secondary position.
            if (p.PosNat.Count != p.PosArr.Count)
            { j.Key("posNat"); j.BeginArr(); foreach (var x in p.PosNat) j.Val(x); j.EndArr(); }
            if (p.TeamType >= 0) j.Prop("teamType", p.TeamType);
            if (p.IsYouth) j.Prop("isYouth", true);
            j.Prop("foot", p.Foot);
            if (p.Height > 0) j.Prop("height", p.Height);
            Money(j, "value", p.Value);
            // The asking price is separate from market value and only applies when listed.
            Money(j, "askingPrice", p.Listed && p.AskingPrice > 0 ? p.AskingPrice : -1);
            Money(j, "minimumFeeReleaseClause", p.MinimumFeeReleaseClause);
            if (LazyFM27.PlayingTimeHappiness.TryGet(p.DatabaseIndex, out var playingTime, out var playingTimeStatus))
            {
                j.Prop("playingTimeHappiness", playingTime);
                j.Prop("playingTimeHappinessStatus", playingTimeStatus);
                j.Prop("playingTimeHappinessSource", p.NativePlayingTime ? "fm-native-level" : "bepinex-ui-channel");
            }
            else
            {
                j.Null4("playingTimeHappiness");
                j.Prop("playingTimeHappinessStatus", "unavailable");
                j.Null4("playingTimeHappinessSource");
            }
            j.Null4("wageDemand");
            j.Prop("listed", p.Listed);
            j.Prop("loanListed", p.LoanListed);
            if (p.TransferTo != null) { j.Prop("transferTo", p.TransferTo); if (p.TransferDate != null) j.Prop("transferDate", p.TransferDate); }
            j.Prop("notForSale", p.NotForSale);
            j.Prop("setForRelease", p.SetForRelease);
            j.Prop("clubRep", p.ClubRep);
            j.Prop("worldRep", p.WorldRep);
            j.Prop("ambition", p.Ambition);
            j.Prop("loyalty", p.Loyalty);
            j.Prop("professionalism", p.Professionalism);
            j.Prop("adaptability", p.Adaptability);
            j.Prop("pressure", p.Pressure);
            j.Prop("sportsmanship", p.Sportsmanship);
            j.Prop("temperament", p.Temperament);
            j.Prop("controversy", p.Controversy);
            j.Key("attrs"); j.BeginObj();
            foreach (var kv in p.Attrs) { j.Key(kv.Key); j.Val((long)kv.Value); }
            j.EndObj();
        }
        else
        {
            j.Prop("job", p.Job);
            if (p.JobId > 0) j.Prop("jobId", p.JobId);   // language-independent; the app translates it
            if (p.PrefJobs.Count > 0)                     // preferred role: job-family index(es) 0..14
            {
                j.Key("preferredJobFamily"); j.BeginArr(); foreach (var x in p.PrefJobs) j.Val((long)x); j.EndArr();
                // Keep the original reader key for older app builds and external tools.
                j.Key("prefJob"); j.BeginArr(); foreach (var x in p.PrefJobs) j.Val((long)x); j.EndArr();
            }
            if (p.JobPrefs != null)                       // all preference scores per family (1..20)
            { j.Key("jobPrefs"); j.BeginArr(); foreach (var x in p.JobPrefs) j.Val((long)x); j.EndArr(); }
            if (p.ClubRep > 0) j.Prop("clubRep", p.ClubRep);
            if (p.CurRep > 0) j.Prop("curRep", p.CurRep);
            if (p.WorldRep > 0) j.Prop("worldRep", p.WorldRep);
            if (p.Ambition > 0)                            // personality (raw 1-20)
            {
                j.Prop("ambition", p.Ambition); j.Prop("loyalty", p.Loyalty);
                j.Prop("professionalism", p.Professionalism); j.Prop("adaptability", p.Adaptability);
                j.Prop("pressure", p.Pressure); j.Prop("sportsmanship", p.Sportsmanship);
                j.Prop("temperament", p.Temperament); j.Prop("controversy", p.Controversy);
            }
            j.Key("staffAttrs"); j.BeginObj();
            foreach (var kv in p.StaffAttrs) { j.Key(kv.Key); j.Val((long)kv.Value); }
            j.EndObj();
        }
        j.EndObj();
    }

    private static void WriteClub(JsonBuffer j, ClubRecord club)
    {
        j.BeginObj();
        j.Prop("id", (long)club.Id);
        j.Prop("name", club.Name);
        j.Prop("shortName", club.ShortName);
        j.Prop("nation", club.Nation);
        j.Prop("div", club.Division);
        j.PropOpt("reputation", club.Reputation);
        j.PropOpt("worldReputation", club.WorldReputation);
        j.PropOpt("balance", club.Balance);
        j.PropOpt("transferBudget", club.TransferBudget);
        j.PropOpt("wageBudget", club.WageBudget);
        j.PropOpt("wageUsed", club.WageUsed);
        j.PropOpt("trainingFacilities", club.TrainingFacilities);
        j.PropOpt("youthTrainingFacilities", club.YouthTrainingFacilities);
        j.PropOpt("juniorCoaching", club.JuniorCoaching);
        j.PropOpt("youthRecruitment", club.YouthRecruitment);
        j.PropOpt("corporateFacilities", club.CorporateFacilities);
        j.EndObj();
    }

    private static void WriteDiag(ProcessMemory m, Dictionary<uint, PersonRecord> players, Dictionary<uint, PersonRecord> staff,
        Dictionary<int, int> hist, long candidates, long ms)
    {
        try
        {
            string path = Path.Combine(OutDir, "diagnostics.txt");
            using var w = new StreamWriter(path, false);
            w.WriteLine($"FM27 MetaScout diagnostics — {DateTime.Now}");
            var (dAvailPhys, dAvailCommit, dLoad) = ProcessMemory.MemoryStatus();
            w.WriteLine($"Reader: {ScanLog.Kind} v{ScanLog.Version}  ·  game: {F.Game} (game_plugin {GameVersion ?? "?"}, pinned for {F.SupportedVersion}.x)");
            w.WriteLine($"Scan regions: {m.ScanRegions.Count}  ·  read source: {ScanMode}");
            w.WriteLine($"Root discovery: {RootMethod}");
            if (SignatureTableLine != null) w.WriteLine($"Person table: {SignatureTableLine}");
            w.WriteLine("=== Person-table signature scan (primary root discovery) ===");
            foreach (string line in PersonTableDiag) w.WriteLine("  " + line);
            w.WriteLine();
            if (dAvailPhys != 0)   // 0 = unknown
                w.WriteLine($"Memory (after scan): {dAvailPhys / (1024 * 1024):N0} MB physical free · {dAvailCommit / (1024 * 1024):N0} MB commit free · load {dLoad}%");
            if (m.ImageNote != null) w.WriteLine($"Note: {m.ImageNote}");
            w.WriteLine($"GameAssembly.dll: {m.GaBase:X}-{m.GaEnd:X}");
            w.WriteLine($"game_plugin.dll:  {m.GpBase:X}-{m.GpEnd:X}");
            w.WriteLine($"Candidates: {candidates:N0}  (vtable in game_plugin: {VtGp:N0})");
            w.WriteLine($"Players: {players.Count}  Staff: {staff.Count}  Time: {ms} ms");
            w.WriteLine($"Raw staff: {DiagStaffRaw}  ·  also players (removed as duplicates): {DiagStaffAlsoPlayer}  ·  net staff: {staff.Count}");
            w.WriteLine("Phases: " + string.Join(" · ", PhaseLog));
            w.WriteLine();
            // Repinning hints for a mismatched game version: which pins exist, where the
            // peaks are now — together with the repin guide this is half the repair work.
            if (!VersionOk)
            {
                w.WriteLine("=== REPIN HINTS (game version differs from pinned " + F.SupportedVersion + ".x) ===");
                w.WriteLine($"Pinned: player=0x{F.PLAYER_OFFSET:X} player+staff=0x{F.PLAYER_STAFF_OFFSET:X} " +
                            $"staff=0x{F.STAFF_OFFSET:X} manager=0x{F.HUMAN_MANAGER_OFFSET:X}");
                w.WriteLine("Current candidates (largest class peaks below). Rules of thumb: each class shows");
                w.WriteLine("as two peaks 0x28 apart (take the lower of the pair); the staff peak is");
                w.WriteLine("larger than the player peak; manager is a mini peak (~2). Full procedure:");
                w.WriteLine("see the repin guide in the repo. After repinning: update VerifiedMinors in MemoryLayout.cs.");
                w.WriteLine();
            }
            // Health check: the big peaks should be player=0x288 and staff=0x100. If this
            // changes after an FM patch, class offsets have shifted and must be repinned.
            w.WriteLine("=== Classes (Windows: class offset meta+4) with plausible UID, top 15 ===");
            foreach (var kv in AllOffHist.OrderByDescending(x => x.Value).Take(15))
                w.WriteLine($"  {m.HistLabel(kv.Key)} : {kv.Value:N0}");
            w.WriteLine();
            w.WriteLine("Matches per class (player/staff filter passed):");
            foreach (var kv in hist.OrderByDescending(x => x.Value))
                w.WriteLine($"  {m.HistLabel(kv.Key)} : {kv.Value}");
            w.WriteLine();
            w.WriteLine($"My club: {ManagerName} · {MyClub} · reputation={MyClubRep}");
            w.WriteLine($"Clubs detected: {ClubCount} · players linked via squad: {LinkedViaSquad}");
            // Note: the "memory" date comes from the team's fixture schedule (next match day),
            // so it can run a few days ahead of the real in-game calendar day.
            w.WriteLine($"In-game date: {(GameDate is DateTime g2 ? g2.ToString("yyyy-MM-dd") + " (team schedule, ≈ match day)" : "derived")} · game version: {GameVersion ?? "?"}");
            w.WriteLine();

            w.WriteLine("Player sample (first 12):");
            foreach (var p in players.Values.Take(12))
                w.WriteLine($"  {p.Name} age={p.Age} CA={p.Ca} PA={p.Pa} pos={string.Join("/", p.PosArr)} club={p.Club} div={p.Div} val={p.Value} exp={p.Expires}");
            w.WriteLine();
            w.WriteLine("Staff sample (first 8):");
            foreach (var p in staff.Values.Take(8))
                w.WriteLine($"  {p.Name} age={p.Age} CA={p.Ca} PA={p.Pa} role={p.Job} club={p.Club}");
            w.WriteLine();

            // Contract status flags: bit histogram + loan-list sample, to verify the
            // loan-listed pin (bit 1) against what FM itself shows for these players.
            w.WriteLine("=== Contract status flags (bit histogram across players) ===");
            var bitHist = new int[8];
            foreach (var p in players.Values)
                for (int b = 0; b < 8; b++)
                    if ((p.StatusFlags & (1 << b)) != 0) bitHist[b]++;
            w.WriteLine("  bit0=Listed bit1=LoanListed? bit3=ByRequest bit4=NotForSale bit5=Release");
            for (int b = 0; b < 8; b++)
                if (bitHist[b] > 0) w.WriteLine($"  bit{b}: {bitHist[b]:N0}");
            w.WriteLine("Loan-list sample (bit 1, first 8) — check these in FM (transfer status: loan list?):");
            foreach (var p in players.Values.Where(x => x.LoanListed).Take(8))
                w.WriteLine($"  {p.Name} age={p.Age} club={p.Club}");
            w.WriteLine();

            // Agreed transfers (status 0x13 in the deal table): check a few names in FM.
            w.WriteLine($"=== Agreed transfers: {DiagDealsAgreed:N0} players (of {DiagDeals:N0} deal records) ===");
            var agreed = players.Values.Where(p => p.TransferTo != null).ToList();
            foreach (var p in agreed.Where(p => p.Club == MyClub || p.OwnerClub == MyClub || p.TransferTo == MyClub).Concat(agreed).Distinct().Take(25))
                w.WriteLine($"  {p.Name,-24} {p.TransferFrom} -> {p.TransferTo} on {p.TransferDate ?? "?"}  (plays now: {p.Club})");
            w.WriteLine();

            // Loan overview: parent club (full contract) != current squad club.
            var loans = players.Values.Where(x => x.OwnerClub != null && x.OwnerClub != x.Club).ToList();
            w.WriteLine($"=== Loan overview: {loans.Count:N0} loans (parent club != current club) ===");
            w.WriteLine($"  players in more than one club squad: {MultiClub.Count:N0}");
            var ttHist = loans.GroupBy(x => x.TeamType).OrderBy(g => g.Key);
            w.WriteLine("  per team type: " + string.Join(" · ", ttHist.Select(g => $"tt{g.Key}={g.Count():N0}")));
            if (MyClub != null)
            {
                int inMine = loans.Count(x => x.Club == MyClub), outMine = loans.Count(x => x.OwnerClub == MyClub);
                w.WriteLine($"  at my club: {inMine} loaned in · {outMine} loaned out");
            }
            w.WriteLine("  First 40:");
            foreach (var p in loans.Take(40))
                w.WriteLine($"    {p.Name,-24} plays: {p.Club ?? "-"} (tt{p.TeamType})  ·  parent: {p.OwnerClub} (tt{p.OwnerTeamType})");
            w.WriteLine();
            // Double squad hits: here PickSquad chose the non-parent club. False positives
            // would show up here (e.g. a B team counted as a separate club).
            w.WriteLine("=== Player in two club squads (sample, check in FM) ===");
            foreach (var s in MultiClubSample) w.WriteLine("  " + s);
        }
        catch (Exception e) { ScanLog.Warn("Writing diagnostics failed: " + e.Message); }
    }
}

internal sealed class PersonRecord
{
    public uint Uid;
    public int DatabaseIndex = -1;
    public bool NativePlayingTime;
    public string Name;
    public int Age;
    public int BirthYear;
    public int BirthDoy;
    public List<string> Nat = new();
    public uint NatId;          // DB UID of the (first) nation — language-independent (issue #15)
    public int JobId;           // job byte from the contract — language-independent
    public string Club;
    public string OwnerClub;    // parent club (full contract); != Club when on loan
    public string Div;
    public int Gender;          // 0 = male, 1 = female
    public int TeamType = -1;   // -1 = unknown
    public bool IsYouth;
    public int OwnerTeamType = -1;   // team at the parent club (squad walk); only relevant for loans
    public bool IsPlayer;
    public ushort Ca;
    public ushort Pa;
    public int Height;
    public string Foot;
    public List<string> PosArr = new();   // natural + practiced (15+), highest first
    public List<string> PosNat = new();   // only (nearly) natural
    public Dictionary<string, int> PosProficiency = new(); // all trained positions, 1..20
    public long Value;
    public long AskingPrice;
    public long MinimumFeeReleaseClause = -1;
    public long Wage;
    public string Expires;
    public string ContractType;
    public bool Listed;
    public bool LoanListed;
    public string TransferTo;     // agreement with this club, not yet executed
    public string TransferFrom;
    public string TransferDate;   // effective date (ISO) of that agreement
    public byte StatusFlags;
    public bool NotForSale;
    public bool SetForRelease;
    public int CurRep;
    public int WorldRep;
    public int ClubRep;
    public int Ambition;
    public int Loyalty;
    public int Professionalism;
    public int Adaptability;
    public int Pressure;
    public int Sportsmanship;
    public int Temperament;
    public int Controversy;
    public ulong PersonAddr;
    public ulong PlAddr;      // player-data object (basePtr), for value-offset diagnostics
    public string Job;
    public Dictionary<string, int> Attrs = new();
    public Dictionary<string, int> StaffAttrs = new();
    public List<int> PrefJobs = new();   // staff: preferred-role family index(es), see MemoryLayout.JobPrefGroups
    public byte[] JobPrefs;              // staff: all 15 preference scores (null = unknown)
}

internal sealed class ClubRecord
{
    public uint Id;
    public string Name;
    public string ShortName;
    public string Nation;
    public string Division;
    public long? Reputation;
    public long? WorldReputation;
    public long? Balance;
    public long? TransferBudget;
    public long? WageBudget;
    public long? WageUsed;
    public long? TrainingFacilities;
    public long? YouthTrainingFacilities;
    public long? JuniorCoaching;
    public long? YouthRecruitment;
    public long? CorporateFacilities;
}
