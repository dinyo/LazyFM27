using System;
using System.Collections.Generic;
using System.Globalization;
using System.Reflection;
using System.Threading;
using BepInEx.Logging;
using FM.GamePlugin;
using HarmonyLib;
using DateTime = System.DateTime;
using TypedValue = SI.Core.TypedValue;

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
        public ulong Key;
        public uint Generation;
        public DateTime RequestedAt;
        public bool HasReply;
        public string Value;
        public string ValueType;
    }

    private static readonly object Gate = new();
    private static readonly HashSet<int> RequestedIndexes = new();
    private static readonly Dictionary<ulong, Channel> Channels = new();
    private static readonly Dictionary<int, string> Readings = new();
    private static ManualLogSource log;
    private static MethodInfo openChannel;
    private static MethodInfo sendRequests;
    private static MethodInfo processReplies;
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
            var personType = AccessTools.TypeByName("FM.UI.PersonReference");
            var personConstructor = personType?.GetConstructor(
                InstanceFlags, null, new[] { typeof(int) }, null);
            openChannel = FindMethod(subsystemType, "OpenChannel", 3);
            sendRequests = FindMethod(subsystemType, "SendRequests", 0);
            processReplies = FindMethod(subsystemType, "ProcessReplies", 0);
            closeChannel = FindMethod(subsystemType, "CloseChannel", 1);
            var handlerType = AccessTools.TypeByName("FM.UI.InteropDataHandler");
            var channelChanged = FindMethod(handlerType, "OnChannelDataChanged", 4);
            var subsystemChannelChanged = FindMethod(
                subsystemType, "OnChannelDataChanged", 4);
            if (personConstructor == null || openChannel == null || sendRequests == null ||
                processReplies == null || closeChannel == null ||
                (channelChanged == null && subsystemChannelChanged == null))
                throw new MissingMethodException("GameInteropSubsystem channel methods");

            var harmony = new Harmony("lazyfm27.debug-transfer-value");
            harmony.Patch(personConstructor, postfix: Callback(nameof(AfterPersonReferenceCreated)));
            harmony.Patch(openChannel, postfix: Callback(nameof(AfterOpenChannel)));
            if (channelChanged != null)
                harmony.Patch(channelChanged, prefix: Callback(nameof(BeforeChannelDataChanged)));
            if (subsystemChannelChanged != null)
                harmony.Patch(subsystemChannelChanged, prefix: Callback(nameof(BeforeChannelDataChanged)));

            log.LogInfo($"{PropertyName} binding probe enabled (read-only; observes inbound channel replies).");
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

    internal static void Update()
    {
        object subsystem = null;
        Channel[] channels;
        lock (Gate)
        {
            foreach (var channel in Channels.Values)
            {
                subsystem = channel.Subsystem;
                break;
            }
            channels = new Channel[Channels.Count];
            Channels.Values.CopyTo(channels, 0);
        }
        if (channels.Length == 0) return;

        try { processReplies.Invoke(subsystem, null); }
        catch (Exception error)
        {
            log.LogWarning($"{PropertyName} reply processing failed: {error.GetType().Name}");
        }

        var now = DateTime.UtcNow;
        foreach (var channel in channels)
        {
            if (channel.HasReply)
            {
                try
                {
                    closeChannel.Invoke(channel.Subsystem, new object[] {
                        Activator.CreateInstance(
                            AccessTools.TypeByName("SI.Bindable.Bindings+Key"),
                            new object[] { channel.Key })
                    });
                    sendRequests.Invoke(channel.Subsystem, null);
                }
                catch (Exception error)
                {
                    log.LogWarning($"{PropertyName} channel close failed: {error.GetType().Name}");
                }

                if (!loggedValue)
                {
                    loggedValue = true;
                    var kind = ReadBindingKind();
                    log.LogInfo($"{PropertyName} returned for person index {channel.PlayerIndex}: " +
                                $"value={channel.Value ?? "<null>"}, type={channel.ValueType ?? "unknown"}, " +
                                $"binding={kind ?? "unknown"}.");
                }
                lock (Gate) Channels.Remove(channel.Key);
            }
            else if (now - channel.RequestedAt > TimeSpan.FromSeconds(5))
            {
                try
                {
                    var keyType = AccessTools.TypeByName("SI.Bindable.Bindings+Key");
                    var key = Activator.CreateInstance(keyType, new object[] { channel.Key });
                    closeChannel.Invoke(channel.Subsystem, new[] { key });
                    sendRequests.Invoke(channel.Subsystem, null);
                }
                catch { }
                lock (Gate) Channels.Remove(channel.Key);
                log.LogWarning($"{PropertyName} channel timed out for person index {channel.PlayerIndex}.");
            }
        }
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
        RequestValue(reference, __instance);
    }

    private static void AfterPersonReferenceCreated(object __instance)
    {
        if (__instance == null || !TryReadIndex(__instance, out _)) return;
        try
        {
            var subsystem = SI.Core.GameSubsystems.Get<GameInteropSubsystem>();
            if (subsystem != null)
                RequestValue(__instance, subsystem);
        }
        catch { }
    }

    private static void RequestValue(object reference, object subsystem)
    {
        if (!TryReadIndex(reference, out int playerIndex)) return;
        lock (Gate)
            if (RequestedIndexes.Count > 0 || !RequestedIndexes.Add(playerIndex))
                return;

        object key = null;
        ulong keyValue = 0;
        try
        {
            var propertyType = AccessTools.TypeByName("SI.Bindable.Reference.Core.PropertyID");
            var keyType = AccessTools.TypeByName("SI.Bindable.Bindings+Key");
            if (propertyType == null || keyType == null)
                throw new TypeLoadException("PropertyID or Bindings.Key");

            var identifier = CreatePropertyId(propertyType);
            keyValue = unchecked((ulong)Interlocked.Increment(ref nextKey));
            key = Activator.CreateInstance(
                keyType,
                new object[] { keyValue });
            var channel = new Channel {
                PlayerIndex = playerIndex,
                Subsystem = subsystem,
                Key = keyValue,
                RequestedAt = DateTime.UtcNow
            };

            lock (Gate)
                Channels[keyValue] = channel;

            channel.Generation = Convert.ToUInt32(
                openChannel.Invoke(subsystem, new[] { reference, identifier, key }),
                CultureInfo.InvariantCulture);
            sendRequests.Invoke(subsystem, null);
            if (!loggedRequest)
            {
                loggedRequest = true;
                log.LogInfo($"{PropertyName} channel requested from a live PersonReference; request sent.");
            }
        }
        catch (Exception error)
        {
            lock (Gate)
            {
                RequestedIndexes.Remove(playerIndex);
                if (keyValue != 0) Channels.Remove(keyValue);
            }
            log.LogWarning($"{PropertyName} channel request failed: {error.GetType().Name}");
        }
    }

    private static void BeforeChannelDataChanged(
        [HarmonyArgument(0)] Il2CppSystem.ReadOnlySpan<ulong> keys,
        [HarmonyArgument(1)] Il2CppSystem.ReadOnlySpan<uint> generations,
        [HarmonyArgument(2)] Il2CppSystem.Collections.Generic.List<TypedValue> values)
    {
        try
        {
            var keyValues = keys.ToArray();
            var generationValues = generations.ToArray();
            var count = Math.Min(Math.Min(keyValues.Length, generationValues.Length), values.Count);
            for (var i = 0; i < count; i++)
            {
                Channel channel;
                lock (Gate)
                    if (!Channels.TryGetValue(keyValues[i], out channel))
                        continue;
                if (channel.Generation != 0 && generationValues[i] != 0 &&
                    channel.Generation != generationValues[i])
                    continue;

                var value = ReadValue(values[i], out var valueType);
                lock (Gate)
                {
                    channel.Value = value;
                    channel.ValueType = valueType;
                    channel.HasReply = true;
                    Readings[channel.PlayerIndex] = value;
                }
            }
        }
        catch (Exception error)
        {
            log.LogWarning($"{PropertyName} reply decoding failed: {error.GetType().Name}");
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
