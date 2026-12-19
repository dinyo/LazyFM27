using System;
using System.Collections.Generic;
using System.Globalization;
using System.Reflection;
using System.Threading;
using BepInEx.Logging;
using HarmonyLib;

namespace LazyFM27;

internal static class DebugTransferValueProbe
{
    private const uint PropertyId = 1148474739;
    private const string PropertyName = "DebugMaxAcceptableTransferValue";
    private const BindingFlags InstanceFlags =
        BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
    private const BindingFlags StaticFlags =
        BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic;

    private sealed class Channel
    {
        public int PlayerIndex;
        public object Subsystem;
    }

    private static readonly object Gate = new();
    private static readonly HashSet<int> RequestedIndexes = new();
    private static readonly Dictionary<object, Channel> Channels = new();
    private static readonly Dictionary<int, string> Readings = new();
    private static ManualLogSource log;
    private static MethodInfo openChannel;
    private static MethodInfo closeChannel;
    private static bool loggedRequest;
    private static bool loggedValue;
    private static long nextKey = 0x4C465A4D00000000L;

    internal static void Install(ManualLogSource logger)
    {
        log = logger;
        try
        {
            var subsystemType = AccessTools.TypeByName("FM.GamePlugin.GameInteropSubsystem");
            openChannel = FindMethod(subsystemType, "OpenChannel", 3);
            var updateChannel = FindMethod(subsystemType, "UpdateChannelData", 2);
            closeChannel = FindMethod(subsystemType, "CloseChannel", 1);
            if (openChannel == null || updateChannel == null)
                throw new MissingMethodException("GameInteropSubsystem channel methods");

            var harmony = new Harmony("lazyfm27.debug-transfer-value");
            harmony.Patch(openChannel, postfix: Callback(nameof(AfterOpenChannel)));
            harmony.Patch(updateChannel, postfix: Callback(nameof(AfterUpdateChannel)));

            log.LogInfo($"{PropertyName} binding probe enabled (read-only).");
        }
        catch (Exception error)
        {
            log.LogWarning($"{PropertyName} binding probe unavailable: {error.GetType().Name}");
        }
    }

    internal static bool TryGet(int playerIndex, out string value)
    {
        lock (Gate)
            return Readings.TryGetValue(playerIndex, out value);
    }

    private static MethodInfo FindMethod(Type type, string name, int parameterCount)
    {
        if (type == null) return null;
        foreach (var method in type.GetMethods(InstanceFlags))
            if (method.Name == name && method.GetParameters().Length == parameterCount)
                return method;
        return null;
    }

    private static HarmonyMethod Callback(string name) =>
        new(typeof(DebugTransferValueProbe).GetMethod(name, StaticFlags));

    private static void AfterOpenChannel(
        object __instance,
        [HarmonyArgument(0)] object reference,
        [HarmonyArgument(1)] object property)
    {
        if (reference == null || reference.GetType().Name != "PersonReference") return;
        if (!TryReadUInt(property, out uint requestedProperty) || requestedProperty == PropertyId)
            return;
        if (!TryReadIndex(reference, out int playerIndex)) return;

        lock (Gate)
            if (!RequestedIndexes.Add(playerIndex))
                return;

        object key = null;
        try
        {
            var propertyType = AccessTools.TypeByName("SI.Bindable.Reference.Core.PropertyID");
            var keyType = AccessTools.TypeByName("SI.Bindable.Bindings+Key");
            if (propertyType == null || keyType == null)
                throw new TypeLoadException("PropertyID or Bindings.Key");

            var identifier = CreatePropertyId(propertyType);
            key = Activator.CreateInstance(
                keyType,
                new object[] { unchecked((ulong)Interlocked.Increment(ref nextKey)) });

            lock (Gate)
                Channels[key] = new Channel { PlayerIndex = playerIndex, Subsystem = __instance };

            openChannel.Invoke(__instance, new[] { reference, identifier, key });
            if (!loggedRequest)
            {
                loggedRequest = true;
                log.LogInfo($"{PropertyName} channel requested from a live PersonReference.");
            }
        }
        catch (Exception error)
        {
            lock (Gate)
            {
                RequestedIndexes.Remove(playerIndex);
                if (key != null) Channels.Remove(key);
            }
            log.LogWarning($"{PropertyName} channel request failed: {error.GetType().Name}");
        }
    }

    private static void AfterUpdateChannel(
        [HarmonyArgument(0)] object key,
        [HarmonyArgument(1)] object data)
    {
        if (key == null) return;

        Channel channel;
        lock (Gate)
            if (!Channels.TryGetValue(key, out channel))
                return;

        var value = ReadValue(data, out var valueType);
        lock (Gate)
        {
            Channels.Remove(key);
            Readings[channel.PlayerIndex] = value;
        }

        try { closeChannel?.Invoke(channel.Subsystem, new[] { key }); }
        catch { }

        if (!loggedValue)
        {
            loggedValue = true;
            var kind = ReadBindingKind();
            log.LogInfo($"{PropertyName} returned for person index {channel.PlayerIndex}: " +
                        $"value={value ?? "<null>"}, type={valueType ?? "unknown"}, binding={kind ?? "unknown"}.");
        }
    }

    private static object CreatePropertyId(Type propertyType)
    {
        var constructor = propertyType.GetConstructor(
            InstanceFlags, null, new[] { typeof(uint) }, null);
        if (constructor != null)
            return constructor.Invoke(new object[] { PropertyId });

        var value = Activator.CreateInstance(propertyType);
        var field = propertyType.GetField("id", InstanceFlags);
        if (field == null)
            throw new MissingFieldException(propertyType.FullName, "id");
        field.SetValue(value, PropertyId);
        return value;
    }

    private static string ReadBindingKind()
    {
        try
        {
            var referenceType = AccessTools.TypeByName("FM.UI.PersonReference");
            var method = referenceType?.GetMethod("GetPropertyTypeInternal", StaticFlags);
            return method?.Invoke(null, new object[] { PropertyId })?.ToString();
        }
        catch { return null; }
    }

    private static bool TryReadUInt(object value, out uint result)
    {
        result = 0;
        if (value == null) return false;
        try
        {
            var type = value.GetType();
            var raw = type.GetField("id", InstanceFlags)?.GetValue(value);
            if (raw == null)
                raw = type.GetProperty("ID", InstanceFlags)?.GetValue(value, null);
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
            return index >= 0;
        }
        catch { return false; }
    }

    private static string ReadValue(object data, out string valueType)
    {
        valueType = null;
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
            valueType = raw.GetType().FullName;
            return raw is IFormattable formatted
                ? formatted.ToString(null, CultureInfo.InvariantCulture)
                : raw.ToString();
        }
        catch { return null; }
    }
}
