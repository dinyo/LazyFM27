namespace FM27MetaScout.ReaderApp;

/// <summary>
/// Output hooks for the standalone FM27 MetaScout reader. The scan core knows nothing
/// about consoles or windows: it reports progress and problems through these delegates.
/// </summary>
internal static class ScanLog
{
    public static Action<string> Info = _ => { };
    public static Action<string> Warn = _ => { };
    public static Action<string> Error = _ => { };

    /// <summary>Always "reader" — this is the external reader, not a game mod.</summary>
    public static string Kind = "reader";
    public static string Version = "?";
}
