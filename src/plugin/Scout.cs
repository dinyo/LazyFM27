global using System;
global using System.Collections.Generic;
global using System.IO;
global using System.Linq;
global using System.Threading;
global using System.Threading.Tasks;
using System.Diagnostics;
using System.IO.Pipes;
using FM27MetaScout.ReaderApp;

namespace LazyFM27;

internal static class Scout
{
    internal static void Start()
    {
        ScanLog.Kind = "BepInEx";
        ScanLog.Version = "1.6.0";
        new Thread(Serve) { IsBackground = true, Name = "LazyFM27 Scout" }.Start();
    }

    private static void Serve()
    {
        try
        {
            using var pipe = new NamedPipeServerStream("LazyFM27.Scout", PipeDirection.InOut,
                1, PipeTransmissionMode.Byte, PipeOptions.CurrentUserOnly);
            while (true)
            {
                pipe.WaitForConnection();
                try
                {
                    switch (pipe.ReadByte())
                    {
                        case 12:
                            Interest.WriteResponse(pipe);
                            pipe.WaitForPipeDrain();
                            break;
                        case 1:
                            pipe.WriteByte(Scan() ? (byte)1 : (byte)0);
                            pipe.WaitForPipeDrain();
                            break;
                        case 2:
                            GameShortlist.WriteResponse(pipe);
                            pipe.WaitForPipeDrain();
                            break;
                        case 3:
                            PlayerScreen.WriteResponse(pipe);
                            pipe.WaitForPipeDrain();
                            break;
                        case 9:
                            Training.WriteResponse(pipe, false);
                            pipe.WaitForPipeDrain();
                            break;
                        case 10:
                            Training.WriteResponse(pipe, true);
                            pipe.WaitForPipeDrain();
                            break;
                        case 6:
                            Training.WriteResponse(pipe, false, probe: true);
                            pipe.WaitForPipeDrain();
                            break;
                        case 11:
                            Availability.WriteResponse(pipe);
                            pipe.WaitForPipeDrain();
                            break;
                        case 8:
                            BestXI.WriteResponse(pipe);
                            pipe.WaitForPipeDrain();
                            break;
                        case 7:
                            GameTactic.WriteResponse(pipe);
                            pipe.WaitForPipeDrain();
                            break;
                    }
                }
                catch (IOException) { }
                finally { pipe.Disconnect(); }
            }
        }
        catch (Exception e) { Plugin.ReportScoutError(e.GetType().Name); }
    }

    private static bool Scan()
    {
        try
        {
            using var fm = Process.GetCurrentProcess();
            using var game = TargetProcess.Open(fm);
            return SnapshotCapture.TryDump(game) == SnapshotCapture.DumpOutcome.Done;
        }
        catch (Exception e) { Plugin.ReportScoutError(e.GetType().Name); return false; }
        finally { SnapshotCapture.ReleaseScan(); }
    }
}
