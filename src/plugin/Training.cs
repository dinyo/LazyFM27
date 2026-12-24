using FM.GamePlugin;
using SI.Bindable;
using TypedValue = SI.Core.TypedValue;
using SI.Interop;
using SI.Bindable.Reference.Core;
using System.IO.Pipes;
using System.Text;

namespace LazyFM27;

// Dispatch service requests on the game thread. UI bindings are diagnostic only.
internal static class Training
{
    internal const string BuildMarker = "training-service-v4";
    private const uint Begin = 1222759635, Select = 1483633258, Confirm = 3824478846;
    internal static GameInteropSubsystem Channel;
    private static Request pending;
    private static Request active;
    private static GameInteropSubsystem activeChannel;
    private static InteropReference activeCalendar;
    private static bool editing;
    private static Bindings.Key calendarKey;
    private static bool calendarOpen;
    private static bool calendarReady;
    private static uint calendarGeneration;
    private static string stage;
    private static ulong nextKey = 0x4C464D2700000000;
    // FM 27.2.1 CalendarReference registry. Only read-only properties may be probed.
    private static readonly (uint Id, string Name)[] BindingsToCheck = {
        (0x63495858, "TrainingScheduleWeeks"),
        (0x7A6D4735, "IsTrainingCalendar"),
        (0x69796669, "WeeksOverview"),
        (0x43547245, "MonthEvents")
    };
    private static int bindingIndex;
    private static int preferredBinding, attempts;
    private static DateTime nextBinding;
    private static int replyCount;

    internal static bool WaitingForReply => calendarOpen && !calendarReady;

    internal static void ObserveReply(ulong key, uint generation, TypedValue value)
    {
        if (!WaitingForReply) return;
        replyCount++;
        if (key != nextKey || (generation != calendarGeneration && generation != 0)) return;
        calendarReady = value != null && !value.IsNull &&
            (BindingsToCheck[bindingIndex].Id != 0x7A6D4735 || bool.TryParse(value.AsString(), out var training) && training);
        if (calendarReady) preferredBinding = bindingIndex;
        if (!calendarReady) stage = "waiting for non-empty " + BindingsToCheck[bindingIndex].Name;
    }

    private sealed class Request
    {
        internal int Process, Team, Manager, Old, Next, Slot;
        internal DateTime Date;
        internal DateTime Today;
        internal uint Uid;
        internal ushort[] Expected;
        internal bool LoadWeek, Probe;
        internal readonly DateTime Deadline = DateTime.UtcNow.AddSeconds(5);
        internal readonly TaskCompletionSource<string> Result = new();
    }

    internal static void Observe(uint id)
    {
        editing = id == Begin || id == Select || id == Confirm;
    }

    private static InteropReference Calendar(Request request)
    {
        bool Matches(InteropReference reference) =>
            reference != null && reference.ID.ID == 1346455660 &&
            reference.TryGetProperty(0x5465616D, out var team) && team == request.Team &&
            reference.TryGetProperty(0x4868756D, out var manager) && manager == request.Manager;
        var keys = new Il2CppSystem.Collections.Generic.List<InteropReference.Pair>();
        keys.Add(new InteropReference.Pair(0x31303020, 1));
        keys.Add(new InteropReference.Pair(0x31313020, 9));
        keys.Add(new InteropReference.Pair(0x47756964, Random.Shared.Next(1, 10000000)));
        keys.Add(new InteropReference.Pair(0x4868756D, request.Manager));
        keys.Add(new InteropReference.Pair(0x5465616D, request.Team));
        var calendar = new FM.UI.CalendarReference(keys);
        if (!Matches(calendar)) throw new InvalidOperationException("FM calendar reference mismatch.");
        return calendar;
    }

    internal static void WriteResponse(NamedPipeServerStream pipe, bool loadWeek, bool probe = false)
    {
        using var reader = new BinaryReader(pipe, Encoding.UTF8, true);
        var request = new Request {
            LoadWeek = loadWeek,
            Probe = probe,
            Process = reader.ReadInt32(), Team = reader.ReadInt32(), Manager = reader.ReadInt32(),
            Date = DateTime.UnixEpoch.AddDays(reader.ReadUInt16()), Slot = reader.ReadByte(),
            Old = reader.ReadUInt16(), Next = reader.ReadUInt16()
        };
        if (!probe)
        {
            request.Uid = reader.ReadUInt32();
            request.Today = DateTime.UnixEpoch.AddDays(reader.ReadUInt16());
            request.Expected = new[] { reader.ReadUInt16(), reader.ReadUInt16(), reader.ReadUInt16() };
        }
        Interlocked.Exchange(ref pending, request);
        if (!request.Result.Task.Wait(6000))
            Interlocked.CompareExchange(ref pending, null, request);
        var error = request.Result.Task.IsCompleted ? request.Result.Task.Result : "FM did not process training. Check the calendar.";
        using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
        writer.Write(error == null ? (byte)1 : (byte)0);
        if (error != null)
        {
            var bytes = Encoding.UTF8.GetBytes(error);
            writer.Write(bytes.Length);
            writer.Write(bytes);
        }
        writer.Flush();
    }

    private static void OpenBinding()
    {
        var binding = BindingsToCheck[bindingIndex];
        if (!FM.UI.CalendarReference.AcceptsPropertyInternal(binding.Id))
            throw new InvalidOperationException("FM lacks " + binding.Name);
        calendarKey = new Bindings.Key(++nextKey);
        calendarReady = false;
        stage = "opening " + binding.Name;
        calendarGeneration = activeChannel.OpenChannel(activeCalendar, new PropertyID(binding.Id), calendarKey);
        calendarOpen = true;
        activeChannel.SendRequests();
        nextBinding = DateTime.UtcNow.AddSeconds(1);
    }

    internal static void Update()
    {
        if (active == null)
        {
            active = Interlocked.Exchange(ref pending, null);
            if (active == null) return;
            try
            {
                if (Plugin.Active || Environment.ProcessId != active.Process ||
                    DateTime.UtcNow > active.Deadline || active.Slot > 2 || active.Old > 304 ||
                    active.Next is not (2 or 3 or 4 or 6 or 200 or 201 or 202 or 228 or 229 or 231 or 235 or 300 or 301 or 303))
                    throw new InvalidOperationException("Invalid or expired training request.");
                if (editing) throw new InvalidOperationException("Finish the open training edit in FM before applying.");
                if (!active.Probe)
                {
                    if (!active.LoadWeek && active.Expected[active.Slot] != active.Old)
                        throw new InvalidOperationException("Invalid previous session.");
                    if (!active.LoadWeek)
                        Plugin.ReportTraining(active.Team, active.Date, active.Slot, active.Old, active.Next);
                    TrainingService.Execute(active.Team, active.Manager, active.Uid, active.Today, active.Date,
                        active.Slot, active.Expected, (ushort)active.Next, active.LoadWeek);
                    Finish(null);
                    return;
                }
                activeChannel = Channel ?? SI.Core.GameSubsystems.Get<GameInteropSubsystem>();
                if (activeChannel == null) throw new InvalidOperationException("FM calendar service unavailable.");
                activeCalendar = Calendar(active);
                if (!PlayingTimeHappiness.RepliesInstalled)
                    throw new InvalidOperationException("FM channel reply observer unavailable. Check BepInEx log.");
                replyCount = attempts = 0;
                bindingIndex = preferredBinding;
                OpenBinding();
            }
            catch (Exception e) { Finish(e.Message); return; }
        }

        if (DateTime.UtcNow > active.Deadline) { Finish($"FM training timed out while {stage}. Observed {replyCount} channel values."); return; }
        // Let the game's normal request/reply loop create the native handler
        // before beginning the edit. Do not block the Unity thread.
        try
        {
            if (active.Probe) activeChannel.ProcessReplies();
            // Wait only for our own binding, not all outstanding FM UI replies.
            if (active.Probe && !calendarReady)
            {
                if (DateTime.UtcNow >= nextBinding && attempts + 1 < BindingsToCheck.Length)
                {
                    activeChannel.CloseChannel(calendarKey);
                    calendarOpen = false;
                    attempts++;
                    bindingIndex = (bindingIndex + 1) % BindingsToCheck.Length;
                    OpenBinding();
                }
                return;
            }
            Plugin.ReportCalendar(active.Team, BindingsToCheck[bindingIndex].Name);
            Finish(null);
        }
        catch (Exception e) { Finish(e.Message); }
    }

    private static void Finish(string error)
    {
        var request = active;
        if (calendarOpen)
        {
            try
            {
                activeChannel.CloseChannel(calendarKey);
                activeChannel.SendRequests();
            }
            catch (Exception e)
            {
                error ??= "FM could not close the background training channel: " + e.Message;
            }
            calendarOpen = false;
        }
        active = null;
        activeCalendar = null;
        activeChannel = null;
        if (error != null) Plugin.ReportScoutError("Training: " + error);
        request?.Result.TrySetResult(error);
    }
}
