using System;
using System.Collections.Generic;
using System.Globalization;
using System.Reflection;
using BepInEx.Logging;
using HarmonyLib;

namespace LazyFM27;

internal static class PlayingTimeHappiness
{
    private const BindingFlags InstanceFlags =
        BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
    private const BindingFlags StaticFlags =
        BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic;

    private sealed class Channel
    {
        public int PlayerIndex;
        public string Property;
    }

    private sealed class Reading
    {
        public string Level;
        public string Status;
    }

    private static readonly object Gate = new();
    private static readonly Dictionary<object, Channel> Channels = new();
    private static readonly Dictionary<int, Reading> Readings = new();
    private static ManualLogSource log;
    private static bool loggedChannel;
    private static bool loggedValue;

    internal static void Install(ManualLogSource logger)
    {
        log = logger;
        try
        {
            var type = AccessTools.TypeByName("FM.GamePlugin.GameInteropSubsystem");
            var open = FindMethod(type, "OpenChannel", 3);
            var update = FindMethod(type, "UpdateChannelData", 2);
            var close = FindMethod(type, "CloseChannel", 1);
            if (open == null || update == null)
                throw new MissingMethodException("GameInteropSubsystem channel methods");

            var harmony = new Harmony("lazyfm27.playing-time-happiness");
            harmony.Patch(open, prefix: Callback(nameof(ObserveOpenRequest)));
            harmony.Patch(update, prefix: Callback(nameof(ObserveUpdate)));
            if (close != null)
                harmony.Patch(close, prefix: Callback(nameof(ObserveClosed)));

            log.LogInfo("Playing-time happiness capture enabled for FM UI channels.");
        }
        catch (Exception error)
        {
            log.LogWarning($"Playing-time happiness capture unavailable: {error.GetType().Name}");
        }
    }

    internal static bool TryGet(int playerIndex, out string value, out string status)
    {
        lock (Gate)
        {
            if (Readings.TryGetValue(playerIndex, out var reading))
            {
                value = NonEmpty(reading.Level) ?? NonEmpty(reading.Status);
                status = NonEmpty(reading.Status);
                return value != null;
            }
        }

        value = null;
        status = null;
        return false;
    }

    private static MethodBase FindMethod(Type type, string name, int count)
    {
        if (type == null) return null;
        foreach (var method in type.GetMethods(InstanceFlags))
            if (method.Name == name && method.GetParameters().Length == count)
                return method;
        return null;
    }

    private static HarmonyMethod Callback(string name) =>
        new(typeof(PlayingTimeHappiness).GetMethod(name, StaticFlags));

    private static void ObserveOpenRequest(
        [HarmonyArgument(0)] object reference,
        [HarmonyArgument(1)] object property,
        [HarmonyArgument(2)] object key)
    {
        if (reference == null || reference.GetType().Name != "PersonReference") return;
        if (!TryPropertyName(reference.GetType(), property, out var name)) return;
        if (name == "PlayingTimeHappinessLevel")
            name = "level";
        else if (name == "PlayingTimeHappinessLongText")
            name = "status";
        else
            return;

        if (!TryReadIndex(reference, out int playerIndex) || key == null)
            return;

        lock (Gate) Channels[key] = new Channel { PlayerIndex = playerIndex, Property = name };
        if (!loggedChannel)
        {
            loggedChannel = true;
            log.LogInfo("FM requested a playing-time happiness property channel.");
        }
    }

    private static void ObserveUpdate(
        [HarmonyArgument(0)] object key,
        [HarmonyArgument(1)] object data)
    {
        if (key == null) return;

        Channel channel;
        lock (Gate)
            if (!Channels.TryGetValue(key, out channel))
                return;

        var text = ReadValue(data);

        lock (Gate)
        {
            if (!Readings.TryGetValue(channel.PlayerIndex, out var reading))
                Readings[channel.PlayerIndex] = reading = new Reading();
            if (channel.Property == "level")
                reading.Level = text;
            else
                reading.Status = text;
            if (reading.Level == null && reading.Status == null)
                Readings.Remove(channel.PlayerIndex);
        }

        if (text != null && !loggedValue)
        {
            loggedValue = true;
            log.LogInfo("FM supplied playing-time happiness channel data.");
        }
    }

    private static void ObserveClosed([HarmonyArgument(0)] object key)
    {
        if (key == null) return;
        lock (Gate) Channels.Remove(key);
    }

    private static bool TryPropertyName(Type referenceType, object property, out string name)
    {
        name = null;
        if (!TryReadUInt(property, out uint id)) return false;
        try
        {
            var method = referenceType.GetMethod("GetPropertyDescriptionInternal", StaticFlags);
            name = method?.Invoke(null, new object[] { id }) as string;
            return !string.IsNullOrWhiteSpace(name);
        }
        catch { return false; }
    }

    private static bool TryReadUInt(object value, out uint result)
    {
        result = 0;
        if (value == null) return false;
        try
        {
            var field = value.GetType().GetField("id", InstanceFlags);
            var raw = field?.GetValue(value);
            if (raw == null)
                raw = value.GetType().GetProperty("ID", InstanceFlags)?.GetValue(value, null);
            if (raw == null) return false;
            result = Convert.ToUInt32(raw, CultureInfo.InvariantCulture);
            return true;
        }
        catch { return false; }
    }

    private static bool TryReadIndex(object reference, out int index)
    {
        index = 0;
        try
        {
            var raw = reference.GetType().GetProperty("Index", InstanceFlags)?.GetValue(reference, null);
            if (raw == null) return false;
            index = Convert.ToInt32(raw, CultureInfo.InvariantCulture);
            if (index < 0) return false;
            return true;
        }
        catch { return false; }
    }

    private static string ReadValue(object data)
    {
        if (data == null) return null;
        try
        {
            var type = data.GetType();
            if (type.GetProperty("IsNull", InstanceFlags)?.GetValue(data, null) is bool isNull && isNull)
                return null;
            MethodInfo get = null;
            foreach (var method in type.GetMethods(InstanceFlags))
            {
                if (method.Name == "Get" && !method.IsGenericMethod && method.GetParameters().Length == 0)
                {
                    get = method;
                    break;
                }
            }
            var raw = get?.Invoke(data, null);
            if (raw == null) return null;
            var text = raw is IFormattable formatted
                ? formatted.ToString(null, CultureInfo.InvariantCulture)
                : raw.ToString();
            return NonEmpty(text);
        }
        catch { return null; }
    }

    private static string NonEmpty(string value) =>
        string.IsNullOrWhiteSpace(value) ? null : value;
}
