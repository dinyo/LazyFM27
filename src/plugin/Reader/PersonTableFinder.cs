namespace FM27MetaScout.ReaderApp;

/// <summary>
/// A person-pointer vector found through a code signature in game_plugin.dll.
/// <see cref="Pointers"/> holds person parts (the address whose first word is the
/// vtable), exactly like the addresses found by the old heap-vtable sweep, so the
/// existing field parsing in SnapshotCapture can be reused unchanged.
/// </summary>
internal sealed class PersonTable
{
    public ulong Match;      // address of the code signature
    public ulong Dbt;        // database-slot address reached through the signature's rip-relative operand
    public ulong Start;      // first entry of the pointer vector
    public int Count;        // number of non-null person pointers
    public int Score;        // sampled persons recognized as database objects
    public List<ulong> Pointers = new();
    public List<int> Slots = new(); // database-vector index for each corresponding pointer

    public string Summary => $"match=0x{Match:X} dbt=0x{Dbt:X} table=0x{Start:X}+{Count:N0} score={Score}";
}

/// <summary>
/// Root discovery through the game_plugin.dll code signature (the FM24 approach).
///
/// The signature "48 8D 0D ?? ?? ?? ?? 48 8D 15" is common in FM27 (about ten
/// thousand hits), so every hit is validated by following the database chain and
/// scored against the first 200 person pointers before one is accepted. Only the
/// discovery method changed: all field offsets come from MemoryLayout.Current.
/// </summary>
internal sealed class PersonTableFinder
{
    internal const string PatternSpec = "48 8D 0D ?? ?? ?? ?? 48 8D 15";

    // A real database has tens of thousands of person pointers. 500,000 rejected the
    // real table on large saves, so the cap only guards a corrupt span now.
    private const int MaxPersons = 1_000_000;
    private const int Sample = 200;
    private const int QuickSample = 32;
    private const int MinQuickScore = 4;
    private const int MinDistinctClasses = 2;   // player + staff + player/coach (at least two)
    private const int MinScore = Sample / 4;    // a real table is dense with recognized objects
    private const int TopDiagnostics = 12;

    private readonly ProcessMemory _mem;
    private readonly MemoryLayout _layout;
    private readonly bool _reportProgress;

    // Scratch buffer for one candidate's pointer vector, reused across candidates.
    private static byte[] _pointers;

    public List<string> Diagnostics { get; } = new();
    public int MatchCount { get; private set; }

    public PersonTableFinder(ProcessMemory mem, MemoryLayout layout, bool reportProgress = true)
    {
        _mem = mem;
        _layout = layout;
        _reportProgress = reportProgress;
    }

    /// <summary>Returns the best accepted table, or null when no candidate passes validation.</summary>
    public PersonTable Find()
        => FindAt(null);

    // Only after the transfer probe has verified the DLL hash. Reuse the
    // same scoring and bounds checks without caching both module images.
    public PersonTable FindAt(int? signatureRva)
    {
        byte?[] pattern = SignaturePattern.Compile(PatternSpec);
        byte[] image = signatureRva.HasValue ? new byte[pattern.Length] : GetImage();
        if (signatureRva.HasValue && !_mem.ReadBlock(_mem.GpBase + (ulong)signatureRva.Value, image, image.Length))
            throw new InvalidOperationException("Could not read the FM27 person-table signature.");
        if (image == null)
        {
            Diagnostics.Add("game_plugin.dll image is not cached (low memory) — no signature scan was possible; " +
                            "the heap-vtable sweep runs instead.");
            return null;
        }

        List<int> offsets = SignaturePattern.FindAll(image, pattern);
        MatchCount = offsets.Count;
        Diagnostics.Add($"Pattern \"{PatternSpec}\": {MatchCount:N0} matches in the game_plugin.dll image " +
                        $"(0x{_mem.GpBase:X}-0x{_mem.GpEnd:X}, {image.Length / (1024 * 1024)} MB).");

        // Rejection accounting: every hit that is not accepted gets a reason, so a field
        // log always shows where a future build's chain changed. Reasons are fixed
        // strings (no addresses) so the counter has a handful of keys, not thousands.
        var rejected = new Dictionary<string, int>();
        var examples = new List<string>();
        void Reject(ulong match, string why)
        {
            rejected[why] = rejected.GetValueOrDefault(why) + 1;
            if (examples.Count < 20) examples.Add($"  0x{match:X}: {why}");
        }

        PersonTable best = null;
        var checkedVectors = new HashSet<(ulong start, ulong end)>();
        // Top-N diagnostics by score; sorted at the end, never during the scan.
        var top = new List<(int score, string summary)>(TopDiagnostics + 1);
        int accepted = 0;

        long lastProgressMs = 0;
        for (int matchIndex = 0; matchIndex < offsets.Count; matchIndex++)
        {
            int at = offsets[matchIndex];
            long now = Environment.TickCount64;
            if (_reportProgress && now - lastProgressMs >= 500)
            {
                lastProgressMs = now;
                SnapshotCapture.ReportProgress("Locating the player database",
                    0.06 + 0.06 * matchIndex / System.Math.Max(1, offsets.Count));
            }
            ulong m = _mem.GpBase + (ulong)(signatureRva ?? at);
            int rel = BitConverter.ToInt32(image, at + 3);
            ulong dbt = unchecked((ulong)((long)m + 7 + rel));
            // The rip-relative operand points into the module's own data segment. A hit
            // whose target lies outside game_plugin.dll is noise from a different code pattern.
            if (!_mem.InGp(dbt) || dbt + 8 > _mem.GpEnd)
            {
                Reject(m, "dbt outside the game_plugin.dll image");
                continue;
            }
            ulong personDb = _mem.Ptr(dbt + 0x68);
            if (personDb == 0) { Reject(m, "dbt+0x68 is null"); continue; }
            ulong table = _mem.Ptr(personDb + 0x80);
            if (table == 0) { Reject(m, "personDb+0x80 is null"); continue; }
            ulong start = _mem.Ptr(table), end = _mem.Ptr(table + 8);
            if (start == 0 || end <= start) { Reject(m, "empty person vector"); continue; }
            ulong span = end - start;
            if ((span & 7) != 0) { Reject(m, "vector span is not a multiple of 8"); continue; }
            if (span / 8 > MaxPersons)
            {
                Reject(m, $"vector larger than the {MaxPersons:N0}-entry cap");
                continue;
            }
            if (!checkedVectors.Add((start, end)))
            {
                Reject(m, "duplicate person vector");
                continue;
            }

            int count = (int)(span / 8);
            // Reject unrelated signature hits with a small sample before paying for the
            // full validation. The accepted table still uses the original 200-pointer check.
            if (count > QuickSample)
            {
                List<ulong> quick = ReadDistributedSample(start, count, QuickSample);
                int quickScore = ScoreSample(quick, out _);
                if (quickScore < MinQuickScore)
                {
                    Reject(m, $"quick sample score below {MinQuickScore}/{QuickSample}");
                    continue;
                }
            }
            // Score on the sample only: a full vector read per hit (tens of thousands of
            // entries, up to 4 MB) wasted the budget on candidates that were rejected anyway.
            int sampleCount = System.Math.Min(count, Sample);
            List<ulong> sample = ReadDistributedSample(start, count, sampleCount);
            if (sample.Count < System.Math.Min(sampleCount, 50))
            {
                Reject(m, "vector mostly unreadable");
                continue;
            }

            // Score inline: Classify (the same semantics the scan uses) must recognize the
            // object as a person (player / staff / human manager), with a real UID at OBJ_DUNI.
            int score = ScoreSample(sample, out var classes);
            if (score < MinScore)
            {
                Reject(m, $"sample score below {MinScore}/{Sample}");
                continue;
            }
            // Only dense candidates pay for a full vector read.
            var slots = new List<int>();
            List<ulong> pointers = ReadPointers(start, count, slots);
            if (pointers.Count < System.Math.Min(count, 50))
            {
                Reject(m, "vector mostly unreadable");
                continue;
            }
            int count2 = pointers.Count;
            // Some careers start with hundreds of staff. Keep the same score and
            // class requirements, sampling across the vector if the prefix is uniform.
            if (classes.Count < MinDistinctClasses && count2 > Sample)
            {
                sample.Clear();
                for (int i = 0; i < Sample; i++)
                    sample.Add(pointers[i * count2 / Sample]);
                score = ScoreSample(sample, out classes);
            }
            if (score < MinScore || classes.Count < MinDistinctClasses)
            {
                Reject(m, "insufficient recognized persons or distinct classes across the vector");
                continue;
            }
            accepted++;
            // The diagnostic list is sorted once at the end and cut to the top 12.
            top.Add((score, $"score={score}/{Sample} classes={classes.Count} match=0x{m:X} dbt=0x{dbt:X} " +
                            $"table=0x{start:X}+{count2:N0}"));
            // Winner: highest score; on a tie the larger table wins (a real one has
            // tens of thousands of entries; a coincidence has a handful). A candidate
            // that does not win drops its pointer vector right here.
            if (best == null || score > best.Score || (score == best.Score && count2 > best.Count))
                best = new PersonTable
                {
                    Match = m, Dbt = dbt, Start = start, Count = count2, Score = score,
                    Pointers = pointers, Slots = slots,
                };
        }

        int totalRejected = rejected.Values.Sum();
        Diagnostics.Add($"{offsets.Count:N0} hit(s): {accepted:N0} accepted, {totalRejected:N0} rejected.");
        foreach (var kv in rejected.OrderByDescending(kv => kv.Value))
            Diagnostics.Add($"  {kv.Value:N0} × {kv.Key}");
        foreach (string line in examples) Diagnostics.Add(line);
        top.Sort((a, b) => b.score.CompareTo(a.score));
        foreach (var t in top.Take(TopDiagnostics)) Diagnostics.Add("  candidate " + t.summary);

        if (best != null)
        {
            Diagnostics.Add($"Winner: {best.Summary} — highest sampled score >= {MinScore}/{Sample} with " +
                            $">= {MinDistinctClasses} person classes; ties go to the larger table.");
            return best;
        }
        Diagnostics.Add("No signature candidate was accepted (the game may be at a menu / no save loaded, or the " +
                        "code signature changed) — the heap-vtable fallback will be used.");
        return null;
    }

    private int ScoreSample(List<ulong> sample, out HashSet<int> classes)
    {
        int score = 0;
        classes = new HashSet<int>();
        foreach (ulong person in sample)
        {
            ulong vt = _mem.Ptr(person);
            if (vt == 0) continue;
            var cls = _mem.Classify(vt, person, _layout);
            if (cls == null || cls.Kind == ObjectKind.None) continue;
            if (_mem.U32(person + (ulong)_layout.OBJ_DUNI) == 0) continue;
            score++;
            classes.Add(cls.Hist);
        }
        return score;
    }

    private List<ulong> ReadPointers(ulong start, int count) => ReadPointers(start, count, null);

    // Database vectors are ordered by object kind and may begin with empty slots.
    // Sample the entire span before deciding whether a full vector read is worthwhile.
    private List<ulong> ReadDistributedSample(ulong start, int count, int samples)
    {
        var result = new List<ulong>(samples);
        for (int i = 0; i < samples; i++)
        {
            ulong person = _mem.Ptr(start + (ulong)((long)i * count / samples) * 8);
            if (person != 0) result.Add(person);
        }
        return result;
    }

    private List<ulong> ReadPointers(ulong start, int count, List<int> slots)
    {
        int bytes = checked(count * 8);
        if (_pointers == null || _pointers.Length < bytes)
        {
            try { _pointers = new byte[bytes]; }
            catch (OutOfMemoryException) { return new List<ulong>(); }
        }
        if (!_mem.ReadBlock(start, _pointers, bytes)) return new List<ulong>();
        var result = new List<ulong>(count);
        for (int i = 0; i < count; i++)
        {
            ulong p = BitConverter.ToUInt64(_pointers, i * 8);
            if (p != 0)
            {
                result.Add(p);
                slots?.Add(i);
            }
        }
        return result;
    }

    /// <summary>
    /// ProcessMemory's cached image, or null when the cache was skipped for low memory.
    /// No private copy is made here any more: that copy defeated the low-memory path,
    /// so the caller then uses the heap sweep with individual reads instead.
    /// </summary>
    private byte[] GetImage()
    {
        ulong start = _mem.GpBase, end = _mem.GpEnd;
        if (start == 0 || end <= start || end - start > int.MaxValue) return null;
        int len = (int)(end - start);
        byte[] cached = _mem.GpImage;
        return cached != null && cached.Length == len ? cached : null;
    }
}
