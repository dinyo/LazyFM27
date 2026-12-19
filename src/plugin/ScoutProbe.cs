using System;
using System.Collections.Generic;
using System.Reflection;
using BepInEx;
using BepInEx.Unity.IL2CPP;
using HarmonyLib;

namespace LazyFM27;

[BepInPlugin("lazyfm27.scout-probe.v4", "LazyFM27 Scout API Probe", "0.4.0")]
public sealed class ScoutProbe : BasePlugin
{
    private static ScoutProbe current;
    private bool bindingsReported;
    private static readonly HashSet<string> reportedChannels = new HashSet<string>();

    public override void Load()
    {
        current = this;
        Log.LogInfo("Read-only scout API probe v4 loaded. No raw memory, save files, or scouting record values are read or logged.");
        new Harmony("lazyfm27.scout-probe.v4").PatchAll(typeof(ScoutProbe).Assembly);
        foreach (var name in new[] { "FM.UI", "SI.Core", "SI.Interop" })
        {
            try { Describe(Assembly.Load(name)); }
            catch (Exception error) { Log.LogWarning($"{name} unavailable: {error.GetType().Name}"); }
        }
        DescribeTargets();
        DescribeReferenceProperties();
        DescribeBindings();
    }

    private void Describe(Assembly assembly)
    {
        Type[] types;
        try { types = assembly.GetExportedTypes(); }
        catch (ReflectionTypeLoadException error)
        {
            var loaded = new List<Type>();
            foreach (var type in error.Types)
                if (type != null) loaded.Add(type);
            types = loaded.ToArray();
        }
        catch (Exception error)
        {
            Log.LogWarning($"{assembly.GetName().Name} types unavailable: {error.GetType().Name}");
            return;
        }

        var reported = 0;
        foreach (var type in types)
        {
            if (type == null || !Relevant(type.Name)) continue;
            if (IsTarget(type.Name)) DescribeTarget(type);
            var list = "";
            var methodCount = 0;
            foreach (var method in type.GetMethods(BindingFlags.Public | BindingFlags.Static | BindingFlags.Instance | BindingFlags.DeclaredOnly))
            {
                if (!ActionLike(method.Name)) continue;
                if (list.Length > 0) list += " | ";
                list += method.ToString();
                if (++methodCount == 3) break;
            }
            if (list.Length == 0) continue;
            Log.LogInfo($"API {type.FullName}: {list}");
            if (++reported == 60) break;
        }
        Log.LogInfo($"{assembly.GetName().Name}: reported {reported} relevant API types.");
    }

    private void DescribeBindings()
    {
        try
        {
            DescribeGameSubsystems();
            var subsystemType = FindType("SI.Bindable.BindingSubsystem");
            var registryType = FindType("SI.Core.GameSubsystems");
            if (subsystemType == null || registryType == null)
                throw new InvalidOperationException("Game subsystem or binding type was not found.");
            MethodInfo get = null;
            foreach (var method in registryType.GetMethods(BindingFlags.Public | BindingFlags.Static))
                if (method.Name == "Get" && method.IsGenericMethodDefinition) { get = method; break; }
            if (get == null) throw new InvalidOperationException("GameSubsystems.Get<T> was not found.");
            var bindings = get.MakeGenericMethod(subsystemType).Invoke(null, null);
            if (bindings == null) throw new InvalidOperationException("Binding subsystem is not initialized.");
            var dataSet = subsystemType.GetProperty("DataSet").GetValue(bindings, null);
            var root = subsystemType.GetProperty("RootNode").GetValue(bindings, null);
            var count = (int)dataSet.GetType().GetProperty("Count").GetValue(dataSet, null);
            Log.LogInfo($"Bindings available: data={count}; root={root != null}.");
            bindingsReported = true;
        }
        catch (Exception error) { Log.LogWarning($"Bindings inspection unavailable: {error}"); }
    }

    private void DescribeGameSubsystems()
    {
        var registryType = FindType("SI.Core.GameSubsystems");
        var field = registryType?.GetField("s_subsystems", BindingFlags.NonPublic | BindingFlags.Static);
        var systems = field?.GetValue(null);
        if (systems == null)
        {
            Log.LogInfo("Game subsystem registry is not initialized.");
            return;
        }

        var type = systems.GetType();
        var count = (int)type.GetProperty("Count").GetValue(systems, null);
        var item = type.GetProperty("Item");
        Log.LogInfo($"Registered game subsystems: {count}.");
        for (var i = 0; i < count && i < 80; i++)
        {
            var system = item.GetValue(systems, new object[] { i });
            Log.LogInfo($"Subsystem {system.GetType().FullName}.");
        }
    }

    private void DescribeTargets()
    {
        foreach (var name in new[]
        {
            "FM.UI.DatabaseRecordReference",
            "FM.UI.DatabaseRecordReferenceFactory",
            "FM.UI.PersonReference",
            "FM.UI.PersonSearchReference",
            "FM.UI.PersonFilterReference",
            "FM.UI.ClubReference",
            "FM.UI.SearchReference",
            "FM.UI.SearchResultReference",
            "FM.GamePlugin.GameInteropSubsystem",
            "SI.Core.GameSubsystems",
            "SI.Bindable.BindingSubsystem",
        })
        {
            var type = FindType(name);
            if (type != null) DescribeTarget(type);
            else Log.LogInfo($"Target API type unavailable: {name}.");
        }
    }

    private void DescribeReferenceProperties()
    {
        foreach (var name in new[]
        {
            "FM.UI.PersonReference",
            "FM.UI.PersonSearchReference",
            "FM.UI.PersonFilterReference",
            "FM.UI.ClubReference",
            "FM.UI.SearchReference",
            "FM.UI.SearchResultReference",
        })
        {
            try { DescribeReferenceProperties(FindType(name)); }
            catch (Exception error) { Log.LogWarning($"{name} property metadata unavailable: {error.GetType().Name}"); }
        }
    }

    private void DescribeReferenceProperties(Type referenceType)
    {
        if (referenceType == null) return;
        var propertyType = FindType("SI.Bindable.Reference.Core.PropertyID");
        var listDefinition = FindType("Il2CppSystem.Collections.Generic.List`1");
        if (propertyType == null || listDefinition == null)
            throw new InvalidOperationException("PropertyID or IL2CPP list type was not found.");

        MethodInfo getProperties = null;
        MethodInfo getDescription = null;
        MethodInfo getBindingType = null;
        foreach (var method in referenceType.GetMethods(BindingFlags.Public | BindingFlags.Static))
        {
            if (method.Name == "GetPropertiesInternal") getProperties = method;
            else if (method.Name == "GetPropertyDescriptionInternal") getDescription = method;
            else if (method.Name == "GetPropertyTypeInternal") getBindingType = method;
        }
        if (getProperties == null || getDescription == null || getBindingType == null)
            throw new MissingMethodException(referenceType.FullName, "property metadata methods");

        var list = Activator.CreateInstance(listDefinition.MakeGenericType(propertyType));
        getProperties.Invoke(null, new[] { list });
        var listType = list.GetType();
        var count = (int)listType.GetProperty("Count").GetValue(list, null);
        var item = listType.GetProperty("Item");
        var idField = propertyType.GetField("id");
        var idProperty = propertyType.GetProperty("ID");
        var entries = "";
        for (var i = 0; i < count; i++)
        {
            var property = item.GetValue(list, new object[] { i });
            var id = idField != null
                ? idField.GetValue(property)
                : idProperty.GetValue(property, null);
            var description = getDescription.Invoke(null, new[] { id }) as string ?? "?";
            var bindingType = getBindingType.Invoke(null, new[] { id });
            if (entries.Length > 0) entries += " | ";
            entries += $"{property}:{description} [{bindingType}]";
        }
        Log.LogInfo($"Binding properties {referenceType.FullName} ({count}): {entries}");
    }

    private static Type FindType(string fullName)
    {
        foreach (var assembly in AppDomain.CurrentDomain.GetAssemblies())
        {
            try
            {
                var type = assembly.GetType(fullName, false);
                if (type != null) return type;
            }
            catch { }
        }
        return null;
    }

    private void DescribeTarget(Type type)
    {
        var methods = type.GetMethods(BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.Instance | BindingFlags.Static | BindingFlags.DeclaredOnly);
        var list = "";
        foreach (var method in methods)
        {
            if (method.IsSpecialName) continue;
            if (list.Length > 0) list += " | ";
            list += method.ToString();
        }
        Log.LogInfo($"Target API {type.FullName}: {list}");
    }

    private static bool Relevant(string name)
    {
        return ContainsAny(name, "Person", "Player", "Staff", "Club", "Database", "Record", "Search", "Table");
    }

    private static bool IsTarget(string name)
    {
        return name == "PersonReference" || name == "ClubReference" ||
            name == "PersonSearchReference" || name == "PersonFilterReference" ||
            name == "SearchReference" || name == "SearchResultReference" ||
            name == "DatabaseRecordReference" ||
            name == "DatabaseRecordReferenceFactory";
    }

    private static bool ActionLike(string name)
    {
        return ContainsAny(name, "Get", "Find", "Search", "Query", "Load", "Resolve", "Create", "Fetch", "Request");
    }

    private static bool ContainsAny(string value, params string[] parts)
    {
        foreach (var part in parts)
            if (value.IndexOf(part, StringComparison.OrdinalIgnoreCase) >= 0) return true;
        return false;
    }

    [HarmonyPatch]
    private static class OpenChannelPatch
    {
        private static MethodBase TargetMethod()
        {
            var type = FindType("FM.GamePlugin.GameInteropSubsystem");
            if (type == null) throw new TypeLoadException("FM.GamePlugin.GameInteropSubsystem");
            foreach (var method in type.GetMethods(BindingFlags.Public | BindingFlags.Instance))
                if (method.Name == "OpenChannel" && method.GetParameters().Length == 3)
                    return method;
            throw new MissingMethodException(type.FullName, "OpenChannel");
        }

        [HarmonyPostfix]
        private static void Postfix(object __0, object __1)
        {
            if (current == null || __0 == null || __1 == null) return;
            var referenceType = __0.GetType();
            if (!IsTarget(referenceType.Name) &&
                referenceType.Name != "PersonReference")
                return;

            var propertyType = FindType("SI.Bindable.Reference.Core.PropertyID");
            var idField = propertyType?.GetField("id");
            var idProperty = propertyType?.GetProperty("ID");
            if (idField == null && idProperty == null) return;
            var id = Convert.ToUInt32(idField != null
                ? idField.GetValue(__1)
                : idProperty.GetValue(__1, null));
            var describe = referenceType.GetMethod(
                "GetPropertyDescriptionInternal",
                BindingFlags.Public | BindingFlags.Static);
            var propertyName = describe?.Invoke(null, new object[] { id }) as string ?? id.ToString();
            var channel = $"{referenceType.FullName}.{propertyName}";
            lock (reportedChannels)
            {
                if (!reportedChannels.Add(channel)) return;
            }
            current.Log.LogInfo($"Opened UI binding channel: {channel} (metadata only).");
        }
    }

    [HarmonyPatch]
    private static class GameSubsystemRegistrationPatch
    {
        private static MethodBase TargetMethod()
        {
            var registryType = FindType("SI.Core.GameSubsystems");
            foreach (var method in registryType.GetMethods(BindingFlags.Public | BindingFlags.Static))
                if (method.Name == "Register" && method.GetParameters().Length == 1)
                    return method;
            throw new MissingMethodException("GameSubsystems.Register(ISubsystem)");
        }

        [HarmonyPostfix]
        private static void Postfix(object subsystem)
        {
            if (subsystem?.GetType().FullName == "SI.Bindable.BindingSubsystem" && !current.bindingsReported)
                current.DescribeBindings();
        }
    }
}
