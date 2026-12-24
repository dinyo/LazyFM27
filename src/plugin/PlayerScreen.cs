using System.Diagnostics;
using System.IO.Pipes;
using System.Text;
using FM.UI;
using FM27MetaScout.ReaderApp;
using SI.Bindable;
using SI.Core;
using UnityEngine;
using DateTime = System.DateTime;

namespace LazyFM27;

// Unity calls Update on the game thread; the pipe worker never touches UI objects.
public sealed class PlayerScreen : MonoBehaviour
{
    public PlayerScreen(IntPtr pointer) : base(pointer) { }

    private sealed class Request
    {
        internal uint Id;
        internal int Index;
        internal DateTime Deadline = DateTime.UtcNow.AddSeconds(5);
        internal TaskCompletionSource<string> Completion = new();
    }

    private static readonly object Gate = new();
    private static Request pending;

    internal static void WriteResponse(NamedPipeServerStream pipe)
    {
        using var reader = new BinaryReader(pipe, Encoding.UTF8, true);
        string error = null;
        try
        {
            uint id = reader.ReadUInt32();
            int index = ResolveIndex(id);
            var request = new Request { Id = id, Index = index };
            lock (Gate)
            {
                if (pending != null)
                    throw new InvalidOperationException("Another player profile is opening. Retry.");
                pending = request;
            }
            if (!request.Completion.Task.Wait(TimeSpan.FromSeconds(5)))
            {
                lock (Gate)
                    if (pending == request) pending = null;
                throw new InvalidOperationException("FM did not process navigation. Close any dialog and retry.");
            }
            error = request.Completion.Task.Result;
        }
        catch (Exception e) when (e is not IOException)
        {
            error = e.Message;
        }
        using var writer = new BinaryWriter(pipe, Encoding.UTF8, true);
        writer.Write(error == null ? (byte)1 : (byte)0);
        if (error != null)
        {
            byte[] bytes = Encoding.UTF8.GetBytes(error);
            writer.Write((uint)bytes.Length);
            writer.Write(bytes);
        }
        writer.Flush();
    }

    private static int ResolveIndex(uint id)
    {
        if (id is 0 or uint.MaxValue)
            throw new InvalidOperationException("Invalid player ID.");
        return ResolveIndices(new[] { id })[0];
    }

    internal static int[] ResolveIndices(uint[] ids)
    {
        var wanted = ids.Select((id, index) => (id, index)).ToDictionary(x => x.id, x => x.index);
        var indices = new int[ids.Length];
        int signature = SnapshotCapture.PersonSignatureRva ??
            throw new InvalidOperationException("Run Scan game in this FM session first.");
        using var process = Process.GetCurrentProcess();
        using var game = TargetProcess.Open(process);
        var memory = new ProcessMemory(game, cacheImages: false);
        var layout = MemoryLayout.Current;
        var table = new PersonTableFinder(memory, layout, reportProgress: false).FindAt(signature)
            ?? throw new InvalidOperationException("Player database changed. Run Scan game again.");
        for (int i = 0; i < table.Pointers.Count; i++)
        {
            ulong person = table.Pointers[i];
            var uid = memory.U32(person + layout.OBJ_DUNI);
            if (!wanted.TryGetValue(uid, out int index) ||
                memory.Classify(memory.Ptr(person), person, layout)?.Kind != ObjectKind.Player) continue;
            indices[index] = checked((int)table.Slots[i]);
            wanted.Remove(uid);
            if (wanted.Count == 0) return indices;
        }
        throw new InvalidOperationException("This player is not in the loaded career. Run Scan game again.");
    }

    public void Update()
    {
        PlayingTimeHappiness.Update();
        Training.Update();
        BestXI.Update();
        Availability.Update();
        Interest.Update();
        Request request;
        lock (Gate)
        {
            request = pending;
            pending = null;
        }
        if (request == null) return;
        if (DateTime.UtcNow > request.Deadline)
        {
            request.Completion.TrySetResult("Navigation request expired. Retry.");
            return;
        }
        try
        {
            var handlers = Resources.FindObjectsOfTypeAll<EmbeddedDataHandler>();
            if (handlers.Length != 1)
                throw new InvalidOperationException("Load a career before opening a player profile.");
            // Use the same handler as clicking a player hyperlink inside FM.
            var person = new PersonReference(request.Index);
            if (person.Index != request.Index)
                throw new InvalidOperationException("FM returned an unexpected person index.");
            // FM resolves the report and player panel asynchronously. Do not return
            // the record's value to the pool while those bindings still reference it.
            var evt = new EmbeddedDataClickedEvent
            {
                Record = EmbeddedDataClickedEvent.PackValueInRecordForEvent(TypedValue.Create(person))
            };
            handlers[0].OnClickedEvent(evt);
            Plugin.ReportNavigation(request.Id, person.Index);
            request.Completion.TrySetResult(null);
        }
        catch (Exception e)
        {
            Plugin.ReportScoutError("Player navigation: " + e);
            request.Completion.TrySetResult("FM could not open the player profile. Check the plugin log.");
        }
    }
}
