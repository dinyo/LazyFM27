using System;
using System.Collections.Generic;
using System.Globalization;
using System.Reflection;
using BepInEx.Logging;
using HarmonyLib;

namespace LazyFM27;

internal static class SelectionProbe
{
    private const uint PickPlayer = 826434931;
    private const uint ClearPlayer = 843400759;
    private const uint SelectTeamSelection = 1349539155;
    private const int MaxHolidayEventIds = 64;
    private static readonly object gate = new();
    private static readonly Dictionary<uint, int> holidayEvents = new();
    private static bool holidayEventsTruncated;
    private static ManualLogSource log;

    internal static void Install(ManualLogSource logger)
    {
        log = logger;
        var harmony = new Harmony("lazyfm27.selection-probe");
        Patch(harmony, "FM.GamePlugin.GameInteropSubsystem", false);
        Patch(harmony, "FM.GamePlugin.GameReceiver", true);
    }

    internal static void BeginHoliday()
    {
        LineupProbe.Reset();
        lock (gate)
        {
            holidayEvents.Clear();
            holidayEventsTruncated = false;
        }
    }

    internal static void EndHoliday()
    {
        log.LogInfo(LineupProbe.Summary);
        List<KeyValuePair<uint, int>> events;
        bool truncated;
        lock (gate)
        {
            events = new List<KeyValuePair<uint, int>>(holidayEvents);
            truncated = holidayEventsTruncated;
            holidayEvents.Clear();
            holidayEventsTruncated = false;
        }
        events.Sort((left, right) => left.Key.CompareTo(right.Key));
        var summary = new List<string>(events.Count);
        foreach (var item in events) summary.Add($"{item.Key}={item.Value}");
        log.LogInfo(
            $"Holiday managed event IDs ({events.Count}, truncated={truncated}): " +
            (summary.Count == 0 ? "none" : string.Join(", ", summary)));
    }

    private static void Patch(Harmony harmony, string typeName, bool inbound)
    {
        try
        {
            var original = FindMethod(typeName, inbound, out var detail);
            if (original == null)
            {
                log.LogWarning($"Selection probe unavailable: {typeName}.SendEvent not found ({detail}).");
                return;
            }

            var payloadType = inbound ? original.GetParameters()[1].ParameterType : null;
            var prefixName = !inbound
                ? nameof(ObserveOutbound)
                : payloadType == typeof(Span<byte>)
                    ? nameof(ObserveInbound)
                    : payloadType == typeof(ReadOnlySpan<byte>)
                        ? nameof(ObserveInboundReadOnly)
                        : nameof(ObserveInboundObject);
            var prefix = typeof(SelectionProbe).GetMethod(
                prefixName,
                BindingFlags.NonPublic | BindingFlags.Static);
            harmony.Patch(original, prefix: new HarmonyMethod(prefix));
            log.LogInfo($"Selection probe observing {typeName}.SendEvent.");
        }
        catch (Exception error)
        {
            log.LogWarning($"Selection probe unavailable for {typeName}: {error.GetType().Name}");
        }
    }

    private static MethodBase FindMethod(string typeName, bool inbound, out string detail)
    {
        var type = AccessTools.TypeByName(typeName);
        if (type == null)
        {
            detail = "type not loaded";
            return null;
        }

        var candidates = new List<string>();
        foreach (var method in type.GetMethods(BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic))
        {
            if (method.Name != "SendEvent") continue;
            var parameters = method.GetParameters();
            candidates.Add(Signature(method));
            if (parameters.Length != (inbound ? 2 : 3) ||
                parameters[0].ParameterType != typeof(uint)) continue;
            if (inbound)
            {
                if (!parameters[1].ParameterType.IsByRefLike ||
                    parameters[1].ParameterType == typeof(Span<byte>) ||
                    parameters[1].ParameterType == typeof(ReadOnlySpan<byte>))
                {
                    detail = Signature(method);
                    return method;
                }
            }
            else if (parameters[1].ParameterType.Name == "InteropReference" &&
                     parameters[2].ParameterType.Name == "TypedValue")
            {
                detail = Signature(method);
                return method;
            }
        }
        detail = candidates.Count == 0 ? "type has no SendEvent method" : string.Join(" | ", candidates);
        return null;
    }

    private static string Signature(MethodBase method)
    {
        var parameters = new List<string>();
        foreach (var parameter in method.GetParameters())
            parameters.Add(parameter.ParameterType.FullName ?? parameter.ParameterType.Name);
        return $"{method.Name}({string.Join(", ", parameters)})";
    }

    private static void ObserveOutbound(
        FM.GamePlugin.GameInteropSubsystem __instance,
        [HarmonyArgument(0)] uint eventID,
        [HarmonyArgument(1)] object objectTo,
        [HarmonyArgument(2)] object data)
    {
        RecordHolidayEvent(eventID);
        Training.Channel = __instance;
        if (eventID is 1222759635 or 1483633258 or 1869444196 or 846022770 or
            3824478846 or 4108082463 or 4108082471 or 1632595570)
        {
            try
            {
                var target = objectTo as SI.Interop.InteropReference;
                Training.Observe(eventID);
                var keys = new List<string>();
                var ids = target?.m_id;
                if (ids != null)
                    for (int i = 0; i < Math.Min(ids.Count, 16); i++)
                        keys.Add($"{ids[i].ID:X8}={ids[i].Value}");
                var value = data as SI.Core.TypedValue;
                log.LogInfo($"Training event {eventID}: target={DescribeTarget(target)}; " +
                    $"keys={string.Join(",", keys)}; data={TrainingData(value, 0)}");
            }
            catch (Exception e)
            {
                log.LogWarning($"Training event {eventID} unavailable: {e.GetType().Name}");
            }
            return;
        }
        if (!IsSelectionEvent(eventID)) return;
        try
        {
            var target = objectTo as SI.Interop.InteropReference;
            var keys = new List<string>();
            if (target?.m_id != null)
                for (int i = 0; i < Math.Min(target.m_id.Count, 32); i++)
                    keys.Add($"{target.m_id[i].ID:X8}={target.m_id[i].Value}");
            log.LogInfo(
                $"Selection input: {EventName(eventID)}; holidayActive={Plugin.Active}; " +
                $"target={DescribeTarget(objectTo)}; keys={string.Join(",", keys)}; " +
                $"data={TrainingData(data as SI.Core.TypedValue, 0)}");
        }
        catch (Exception error)
        {
            log.LogWarning($"Selection probe could not read event {eventID}: {error.GetType().Name}");
        }
    }

    private static string TrainingData(SI.Core.TypedValue value, int depth)
    {
        if (value == null || value.IsNull) return "null";
        var raw = value.Get();
        var person = raw?.TryCast<FM.UI.PersonReference>();
        if (person != null) return $"PersonReference(index={person.Index})";
        var record = raw?.TryCast<SI.Core.Record>();
        if (record != null && depth < 2)
        {
            var fields = new List<string>();
            foreach (uint key in new uint[] { 0x43714D41, 0x526B3755, 0x4F516A6E, 0x37724B6E })
            {
                if (record.TryGetValue(key, out var field))
                    fields.Add($"{key:X8}={TrainingData(field, depth + 1)}");
            }
            if (depth > 0 || fields.Count != record.Count)
            {
                var entries = record.GetEnumerator();
                while (fields.Count < 16 && entries.MoveNext())
                {
                    var entry = entries.Current;
                    if (!fields.Exists(s => s.StartsWith($"{entry.Key:X8}=")))
                        fields.Add($"{entry.Key:X8}={TrainingData(entry.Value, depth + 1)}");
                }
            }
            return "{" + string.Join(",", fields) + "}";
        }
        string text;
        try { text = value.AsString(); }
        catch { text = raw?.ToString() ?? "null"; }
        return $"{value.DataType?.FullName}:{text.Substring(0, Math.Min(text.Length, 100))}";
    }

    private static void ObserveInboundObject(
        [HarmonyArgument(0)] uint eventID,
        [HarmonyArgument(1)] object valueBytes)
    {
        if (!Plugin.Active || !IsSelectionEvent(eventID)) return;
        try
        {
            var length = ReadProperty(valueBytes, "Length");
            log.LogInfo(
                $"Selection response: {EventName(eventID)}; holidayActive=True; " +
                $"payloadType={valueBytes?.GetType().FullName ?? "null"}; payloadLength={DescribeValue(length)}");
        }
        catch (Exception error)
        {
            log.LogWarning($"Selection probe could not read event {eventID}: {error.GetType().Name}");
        }
    }

    private static void ObserveInbound(
        [HarmonyArgument(0)] uint eventID,
        [HarmonyArgument(1)] Span<byte> valueBytes)
    {
        if (!IsSelectionEvent(eventID)) return;
        try
        {
            log.LogInfo(
                $"Selection response: {EventName(eventID)}; holidayActive={Plugin.Active}; " +
                $"payloadLength={valueBytes.Length}; payloadHex={Hex(valueBytes)}");
        }
        catch (Exception error)
        {
            log.LogWarning($"Selection probe could not read event {eventID}: {error.GetType().Name}");
        }
    }

    private static void ObserveInboundReadOnly(
        [HarmonyArgument(0)] uint eventID,
        [HarmonyArgument(1)] ReadOnlySpan<byte> valueBytes)
    {
        if (!Plugin.Active || !IsSelectionEvent(eventID)) return;
        try
        {
            log.LogInfo(
                $"Selection response: {EventName(eventID)}; holidayActive=True; " +
                $"payloadLength={valueBytes.Length}; payloadHex={Hex(valueBytes)}");
        }
        catch (Exception error)
        {
            log.LogWarning($"Selection probe could not read event {eventID}: {error.GetType().Name}");
        }
    }

    private static bool IsSelectionEvent(uint eventID) =>
        eventID == PickPlayer || eventID == ClearPlayer || eventID == SelectTeamSelection;

    private static void RecordHolidayEvent(uint eventID)
    {
        if (!Plugin.Active) return;
        lock (gate)
        {
            if (holidayEvents.TryGetValue(eventID, out var count))
            {
                holidayEvents[eventID] = count + 1;
            }
            else if (holidayEvents.Count < MaxHolidayEventIds)
            {
                holidayEvents.Add(eventID, 1);
            }
            else
            {
                holidayEventsTruncated = true;
            }
        }
    }

    private static string EventName(uint eventID) => eventID switch
    {
        PickPlayer => "TeamSelectionPickPlayer",
        ClearPlayer => "TeamSelectionClearPlayer",
        SelectTeamSelection => "SelectTeamSelection",
        _ => eventID.ToString(CultureInfo.InvariantCulture),
    };

    private static string DescribeTarget(object target)
    {
        if (target == null) return "null";
        try
        {
            var id = target.GetType().GetProperty("ID")?.GetValue(target);
            return $"{target.GetType().Name}(ID={DescribeValue(id)})";
        }
        catch
        {
            return target.GetType().Name;
        }
    }

    private static string Describe(object value)
    {
        if (value == null) return "null";
        var type = value.GetType();
        var dataType = ReadProperty(value, "DataType");
        var raw = ReadMethod(value, "Get");
        return $"{type.Name}(type={DescribeValue(dataType)}, value={DescribeValue(raw)})";
    }

    private static object ReadProperty(object value, string name)
    {
        try { return value.GetType().GetProperty(name)?.GetValue(value); }
        catch { return null; }
    }

    private static object ReadMethod(object value, string name)
    {
        try
        {
            var method = value.GetType().GetMethod(name, Type.EmptyTypes);
            return method?.Invoke(value, null);
        }
        catch { return null; }
    }

    private static string DescribeValue(object value)
    {
        if (value == null) return "null";
        if (value is Type representedType) return representedType.FullName;
        if (value is string text) return text.Replace('\r', ' ').Replace('\n', ' ');
        if (value.GetType().Name == "ReferenceID")
        {
            var id = ReadProperty(value, "ID");
            if (id != null) return $"ReferenceID({DescribeValue(id)})";
        }
        if (value.GetType().Name == "Type") return value.ToString();
        if (value is IFormattable formatted)
            return formatted.ToString(null, CultureInfo.InvariantCulture);
        return value.GetType().Name;
    }

    private static string Hex(Span<byte> bytes)
    {
        const string digits = "0123456789ABCDEF";
        var count = Math.Min(bytes.Length, 64);
        var result = new char[count * 2];
        for (var i = 0; i < count; i++)
        {
            result[i * 2] = digits[bytes[i] >> 4];
            result[i * 2 + 1] = digits[bytes[i] & 0xF];
        }
        return new string(result);
    }

    private static string Hex(ReadOnlySpan<byte> bytes)
    {
        const string digits = "0123456789ABCDEF";
        var count = Math.Min(bytes.Length, 64);
        var result = new char[count * 2];
        for (var i = 0; i < count; i++)
        {
            result[i * 2] = digits[bytes[i] >> 4];
            result[i * 2 + 1] = digits[bytes[i] & 0xF];
        }
        return new string(result);
    }
}
