using BepInEx;
using BepInEx.Unity.IL2CPP;

namespace LazyFM27;

[BepInPlugin("lazyfm27.debug-transfer-value-probe", "LazyFM27 Debug Transfer Value Probe", "0.1.0")]
public sealed class DebugTransferValueProbePlugin : BasePlugin
{
    public override void Load()
    {
        Log.LogInfo("Read-only FM binding probe loaded. It will not send transfer offers.");
        DebugTransferValueProbe.Install(Log);
    }
}
