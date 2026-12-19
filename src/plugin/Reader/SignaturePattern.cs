using System.Globalization;

namespace FM27MetaScout.ReaderApp;

/// <summary>
/// Pure, side-effect-free byte-pattern helpers used by the reader's signature scan.
/// A token is a two-digit hex byte; "??" (or "?"/"*") is a wildcard. Keeping the
/// compile/match logic here (with no process or file access) makes it directly
/// testable — see <see cref="SelfTest"/> and the "selftest" reader mode.
/// </summary>
internal static class SignaturePattern
{
    /// <summary>Parses a signature such as "48 8D 0D ?? ?? ?? ?? 48 8D 15".</summary>
    internal static byte?[] Compile(string spec)
    {
        if (spec == null) throw new ArgumentNullException(nameof(spec));
        string[] parts = spec.Split(new[] { ' ', '\t', '\r', '\n' }, StringSplitOptions.RemoveEmptyEntries);
        var result = new byte?[parts.Length];
        for (int i = 0; i < parts.Length; i++)
        {
            string token = parts[i];
            if (token is "?" or "??" or "*") { result[i] = null; continue; }
            if (token.Length != 2 ||
                !byte.TryParse(token, NumberStyles.HexNumber, CultureInfo.InvariantCulture, out byte value))
                throw new FormatException($"Invalid pattern token '{token}' at index {i}.");
            result[i] = value;
        }
        return result;
    }

    /// <summary>True when every fixed byte of <paramref name="pattern"/> matches at <paramref name="offset"/>.</summary>
    internal static bool MatchesAt(byte[] data, int offset, byte?[] pattern)
    {
        if (data == null || pattern == null || pattern.Length == 0) return false;
        if (offset < 0 || offset + pattern.Length > data.Length) return false;
        for (int j = 0; j < pattern.Length; j++)
            if (pattern[j].HasValue && data[offset + j] != pattern[j]!.Value) return false;
        return true;
    }

    /// <summary>
    /// All offsets in <paramref name="data"/> where the pattern matches. The scan is
    /// anchored on the longest run of fixed bytes (vectorised Span.IndexOf) and only
    /// then checks the full pattern — important for signatures that occur thousands
    /// of times in a large module image.
    /// </summary>
    internal static List<int> FindAll(byte[] data, byte?[] pattern)
    {
        var result = new List<int>();
        if (data == null || pattern == null || pattern.Length == 0) return result;

        int bestStart = 0, bestLen = 0, runStart = -1, runLen = 0;
        for (int j = 0; j < pattern.Length; j++)
        {
            if (pattern[j].HasValue)
            {
                if (runLen == 0) runStart = j;
                runLen++;
                if (runLen > bestLen) { bestLen = runLen; bestStart = runStart; }
            }
            else runLen = 0;
        }
        if (bestLen == 0) return result;   // all-wildcard pattern: nothing to anchor on

        var anchor = new byte[bestLen];
        for (int j = 0; j < bestLen; j++) anchor[j] = pattern[bestStart + j]!.Value;

        int pos = 0;
        int last = data.Length - pattern.Length;
        while (pos <= last)
        {
            // Search the anchor from pos + bestStart: a match starting at pos needs its
            // anchor there, so nothing before it can match.
            int searchFrom = pos + bestStart;
            if (searchFrom > data.Length - bestLen) break;
            int idx = data.AsSpan(searchFrom).IndexOf(anchor);
            if (idx < 0) break;
            int at = searchFrom + idx - bestStart;
            if (at >= 0 && MatchesAt(data, at, pattern)) result.Add(at);
            // Advance at least one byte and never re-check the window just handled: with
            // a wildcard prefix (bestStart > 0) the old "pos += idx + 1" re-derived the
            // same match and returned duplicate offsets.
            pos = System.Math.Max(pos + 1, at + 1);
        }
        return result;
    }

    /// <summary>Small deterministic check of compile, wildcard match and multi-hit scan.</summary>
    internal static bool SelfTest()
    {
        byte?[] p = Compile("48 8D 0D ?? ?? ?? ?? 48 8D 15");
        if (p.Length != 10 || p[0] != 0x48 || p[3] != null || p[6] != null || p[7] != 0x48 || p[9] != 0x15)
            return false;
        byte[] one = { 0x48, 0x8D, 0x0D, 0x01, 0x02, 0x03, 0x04, 0x48, 0x8D, 0x15 };
        if (!MatchesAt(one, 0, p) || MatchesAt(one, 1, p)) return false;
        byte[] two = new byte[20];
        Array.Copy(one, 0, two, 0, one.Length);
        Array.Copy(one, 0, two, 10, one.Length);
        two[13] = 0xAA; two[16] = 0xBB;   // wildcard positions (3..6) may differ
        List<int> hits = FindAll(two, p);
        // Leading wildcard: the anchor starts at index 1, so "pos += idx + 1" used to
        // re-derive the same offset and emit duplicates. Exactly one hit at 0 now.
        List<int> lead = FindAll(new byte[] { 0x00, 0x48, 0x8D }, Compile("?? 48 8D"));
        return hits.Count == 2 && hits[0] == 0 && hits[1] == 10
            && lead.Count == 1 && lead[0] == 0;
    }
}
