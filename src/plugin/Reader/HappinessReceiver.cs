using System.Runtime.InteropServices;
using FM27MetaScout.ReaderApp;

namespace LazyFM27;

internal static class HappinessReceiver
{
    // FM 27.2.1 Ppth.valu: the property handler sign-extends AL after the call.
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    private delegate sbyte Level(ulong service, ulong player, ulong team, byte adjust);

    internal static Func<int, int?> Create(ProcessMemory mem, ulong team, IEnumerable<PersonRecord> players)
    {
        if (team == 0 || IntPtr.Size != 8) return null;
        var layout = MemoryLayout.Current;
        ulong image = mem.GpBase;
        ulong service = mem.Ptr(image + 0x58d8178);
        ulong entry = image + 0x38b0ea0;
        if (service == 0 || mem.Ptr(service) != image + 0x4e69f68 ||
            mem.Ptr(image + 0x4e69f68 + 0x2c0) != entry || mem.U32(entry) != 0x57565641) return null;
        ulong club = mem.Ptr(team + layout.TEAM_CLUB);
        if (club == 0) return null;
        var get = Marshal.GetDelegateForFunctionPointer<Level>((nint)entry);
        var byIndex = players.Where(p => p.DatabaseIndex >= 0).ToDictionary(p => p.DatabaseIndex);
        return index =>
        {
            var p = byIndex[index];
            if (mem.Ptr(image + 0x58d8178) != service || mem.Ptr(team + layout.TEAM_CLUB) != club ||
                mem.Ptr(p.PersonAddr) != image + 0x4ee6b68 || mem.U32(p.PersonAddr + layout.OBJ_DUNI) != p.Uid ||
                p.PlAddr + 0x288 != p.PersonAddr || mem.U32(p.PersonAddr - 4) != 0 ||
                mem.U32(mem.Ptr(p.PlAddr + 8) + 4) != 0x280) return null;
            ulong contract = mem.Ptr(p.PersonAddr + layout.PERO_FULL_CONTRACT);
            if (contract == 0) return null;
            int value = get(service, p.PlAddr, team, 1);
            return value is >= -100 and <= 100 ? value : null;
        };
    }
}
