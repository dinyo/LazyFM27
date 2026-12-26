using System;
using System.IO;
using System.Reflection;
using FM.UI;
using HarmonyLib;
using SI.Core;

namespace FM27MetaScout.ReaderApp;

// Capture the active save filename when FM loads or saves a career.
internal static class SaveTracking
{
    private static volatile string current;

    internal static string CurrentName => current;

    internal static void Install(Harmony harmony)
    {
        Patch(harmony, typeof(LoadGameHandlerModule), "StartLoadingSave", nameof(BeforeLoad));
        Patch(harmony, typeof(SaveGameHandlerModule), "DoSaveGame", nameof(BeforeSave));
        Patch(harmony, typeof(MapFileBrowserEntryToSaveReferenceEventContext), "FillEvent", nameof(OnMapped));
    }

    private static void Patch(Harmony harmony, Type type, string method, string prefix)
    {
        try
        {
            var target = AccessTools.Method(type, method);
            if (target == null)
            {
                LazyFM27.Plugin.ReportSaveTracking($"missing {type.Name}.{method}");
                return;
            }
            var patch = new HarmonyMethod(typeof(SaveTracking).GetMethod(prefix, BindingFlags.Static | BindingFlags.NonPublic));
            harmony.Patch(target, prefix: patch);
        }
        catch (Exception error)
        {
            LazyFM27.Plugin.ReportSaveTracking($"patch failed {type.Name}.{method}: {error.GetType().Name}");
        }
    }

    private static void BeforeLoad(SI.Core.Record record) => Capture("load", record);

    private static void BeforeSave(SI.Core.Record record) => Capture("save", record);

    private static void OnMapped(MapFileBrowserEntryToSaveReferenceEventContext __instance)
    {
        try { CapturePath("select", __instance?.m_filePath); }
        catch { }
    }

    private static void Capture(string source, SI.Core.Record record)
    {
        string name = FindFileName(record, 0);
        if (!string.IsNullOrWhiteSpace(name))
            Set(source, name);
    }

    private static string FindFileName(SI.Core.Record record, int depth)
    {
        if (record == null || depth > 3) return null;
        try
        {
            foreach (var pair in record)
            {
                try
                {
                    string value = pair.Value?.AsString();
                    string found = FileName(value);
                    if (found != null) return found;
                }
                catch { }
            }
        }
        catch { }
        return null;
    }

    private static void CapturePath(string source, string path)
    {
        string name = FileName(path);
        if (name != null) Set(source, name);
    }

    private static string FileName(string value)
    {
        if (string.IsNullOrWhiteSpace(value) ||
            !string.Equals(Path.GetExtension(value), ".fm", StringComparison.OrdinalIgnoreCase))
            return null;
        try { return Path.GetFileName(value); }
        catch { return null; }
    }

    private static void Set(string source, string name)
    {
        if (string.Equals(current, name, StringComparison.OrdinalIgnoreCase)) return;
        current = name;
        LazyFM27.Plugin.ReportSaveTracking($"{source}: {name}");
    }
}
