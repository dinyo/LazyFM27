using System.Diagnostics;
using System.Runtime.InteropServices;
using FM27MetaScout.ReaderApp;

namespace LazyFM27;

// FM 27.2.1 only. Plugin.Load checks the game_plugin image hash before starting the pipe.
internal static class TrainingService
{
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate ulong Lookup(ulong service, ulong owner, ulong team, ref uint date);
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate byte Schedule(ulong service, ulong owner, ulong team, ref uint monday, [In] byte[] days);

    private static readonly Lazy<ProcessMemory> Memory = new(() =>
        new ProcessMemory(TargetProcess.Open(Process.GetCurrentProcess()), cacheImages: false));

    private static void Require(bool ok, string reason)
    {
        if (!ok) throw new InvalidOperationException(reason);
    }

    private static uint DateKey(DateTime date) => (uint)(date.Year << 16 | date.DayOfYear);

    private static ulong FindCalendar(ProcessMemory m, ulong service, ulong owner, ulong team)
    {
        ulong first = m.Ptr(service + 64), last = m.Ptr(service + 72);
        Require(first != 0 && last > first && last - first <= 1024 && (last - first) % 8 == 0,
            "FM training managers unavailable.");
        for (ulong p = first; p < last; p += 8)
        {
            ulong manager = m.Ptr(p);
            if (m.Ptr(manager + 144) != owner + 0x440) continue;
            ulong node = m.Ptr(m.Ptr(manager + 64) + 8);
            for (int depth = 0; depth < 32 && node != 0 && m.U8(node + 25) == 0; depth++)
            {
                ulong key = m.Ptr(node + 32);
                if (key == team) return node;
                node = m.Ptr(node + (team < key ? 0UL : 16UL));
            }
        }
        throw new InvalidOperationException("No FM training calendar for this manager and team.");
    }

    private static ulong FindWeek(ProcessMemory m, ulong node, uint monday)
    {
        ulong first = m.Ptr(node + 72), last = m.Ptr(node + 80);
        Require(first != 0 && last > first && last - first <= 1024 && (last - first) % 8 == 0,
            "Invalid training week list.");
        for (ulong p = first; p < last; p += 8)
        {
            ulong week = m.Ptr(p);
            if ((m.U32(week + 12) & 0xffff01ff) == monday) return week;
        }
        return 0;
    }

    internal static void Execute(int teamID, int managerID, uint uid, DateTime today, DateTime date,
        int slot, ushort[] expected, ushort next, bool loadOnly)
    {
        var m = Memory.Value;
        ulong image = m.GpBase;
        ulong service = m.Ptr(image + 0x58ca090);
        Require(image != 0 && service != 0 && m.Ptr(service) == image + 0x4eee458 &&
            m.U32(image + 0x1732760) == 0x83485756 && m.U32(image + 0x17327b0) == 0x57565641,
            "Unrecognized FM training service.");
        ulong humans = m.Ptr(image + 0x58cd8d0), first = m.Ptr(humans + 32);
        ulong owner = m.Ptr(m.Ptr(first) + 0x78);
        Require(first != 0 && m.Ptr(humans + 40) == first + 8 && m.Ptr(owner) == image + 0x4e7cf7c &&
            (m.U32(owner + 0x448) | 0x01000000) == managerID &&
            (m.U32(image + 0x5884560) & 0xffff01ff) == DateKey(today) &&
            date > today && date <= today.AddDays(366), "FM manager or date changed.");
        ulong table = m.Ptr(m.Ptr(image + 0x58d9660) + 128);
        ulong start = m.Ptr(table), end = m.Ptr(table + 8);
        ulong index = (uint)teamID & 0xffffff;
        Require((teamID >> 24) == 0x18 && start != 0 && end > start && end - start <= 40000000 &&
            index < (end - start) / 8, "Invalid FM team index.");
        ulong team = m.Ptr(start + index * 8);
        Require(m.Ptr(team) == image + 0x4e9e6b8 && m.U32(team + 8) == index &&
            uid != 0 && m.U32(team + 12) == uid, "FM team changed.");
        ulong club = m.Ptr(team + 48), senior = m.Ptr(m.Ptr(club + 24));
        Require(club != 0 && m.Ptr(senior + 48) == club && m.Ptr(senior + 128) == owner,
            "FM club changed.");
        ulong node = FindCalendar(m, service, owner, team);
        int day = ((int)date.DayOfWeek + 6) % 7;
        uint monday = DateKey(date.AddDays(-day));
        ulong week = FindWeek(m, node, monday);
        if (loadOnly)
        {
            if (week != 0) return;
            // Request a missing week through the same lookup used by FM's Begin handler.
            var lookup = Marshal.GetDelegateForFunctionPointer<Lookup>((nint)(image + 0x1732760));
            uint requested = DateKey(date);
            week = lookup(service, owner, team, ref requested);
            Require(week != 0 && week == FindWeek(m, FindCalendar(m, service, owner, team), monday),
                $"FM did not load {date:yyyy-MM-dd} for team {uid}.");
            return;
        }
        Require(week != 0, "Refresh training weeks before applying.");
        var days = new byte[56];
        uint packed = m.U32(week + 12);
        Require((packed & 0xffff01ff) == monday && m.ReadBlock(week + 16, days, days.Length),
            "Could not read the FM training week.");
        int offset = day * 8 + 2;
        for (int i = 0; i < 3; i++)
            Require(expected[i] <= 304 && BitConverter.ToUInt16(days, offset + 2 * i) == expected[i],
                "Protected or changed training day.");
        // Only the private copy is edited. FM owns validation and publication of the schedule.
        BitConverter.TryWriteBytes(days.AsSpan(offset + slot * 2, 2), next);
        var apply = Marshal.GetDelegateForFunctionPointer<Schedule>((nint)(image + 0x17327b0));
        Require(apply(service, owner, team, ref packed, days) == 1, "FM rejected the training schedule.");
    }
}
