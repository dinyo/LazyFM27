using System.Globalization;
using System.Text;

namespace LazyFM27.ReaderApp;

/// <summary>Compact type-tagged binary snapshot writer (no JSON).</summary>
public sealed class SnapshotBuffer : System.IDisposable
{
    private const byte TagObject = 1;
    private const byte TagEndObject = 2;
    private const byte TagArray = 3;
    private const byte TagEndArray = 4;
    private const byte TagKey = 5;
    private const byte TagString = 6;
    private const byte TagInt = 7;
    private const byte TagFloat = 8;
    private const byte TagTrue = 9;
    private const byte TagFalse = 10;
    private const byte TagNull = 11;

    private static readonly byte[] Magic = Encoding.ASCII.GetBytes("LZFM27B1");

    private readonly string _path;
    private readonly FileStream _w;
    private byte[] _buf = new byte[1 << 20];
    private int _pos;
    private bool _closed;

    public SnapshotBuffer(string path)
    {
        _path = path;
        _w = new FileStream(path, FileMode.Create, FileAccess.Write, FileShare.Read, 1 << 20);
        _w.Write(Magic, 0, Magic.Length);
    }

    private void FlushBuf()
    {
        if (_pos == 0) return;
        _w.Write(_buf, 0, _pos);
        _pos = 0;
    }

    private void Ensure(int extra)
    {
        if (_pos + extra > _buf.Length) FlushBuf();
        if (extra > _buf.Length) _buf = new byte[extra];
    }

    private void U8(byte value)
    {
        Ensure(1);
        _buf[_pos++] = value;
    }

    private void Varint(ulong value)
    {
        Ensure(10);
        while (value >= 0x80)
        {
            _buf[_pos++] = (byte)(value | 0x80);
            value >>= 7;
        }
        _buf[_pos++] = (byte)value;
    }

    private void Text(string value)
    {
        var bytes = Encoding.UTF8.GetBytes(value);
        Varint((ulong)bytes.Length);
        Ensure(bytes.Length);
        Buffer.BlockCopy(bytes, 0, _buf, _pos, bytes.Length);
        _pos += bytes.Length;
    }

    public void BeginObj() => U8(TagObject);
    public void EndObj() => U8(TagEndObject);
    public void BeginArr() => U8(TagArray);
    public void EndArr() => U8(TagEndArray);
    public void Key(string name) { U8(TagKey); Text(name); }

    public void Val(string s)
    {
        if (s == null) { U8(TagNull); return; }
        U8(TagString);
        Text(s);
    }

    public void Val(long v)
    {
        U8(TagInt);
        Varint(unchecked((ulong)((v << 1) ^ (v >> 63))));
    }

    public void Val(double v)
    {
        if (!double.IsFinite(v)) { U8(TagNull); return; }
        U8(TagFloat);
        Ensure(8);
        long bits = BitConverter.DoubleToInt64Bits(v);
        for (int i = 0; i < 8; i++) _buf[_pos++] = (byte)(bits >> (8 * i));
    }

    public void Val(bool v) => U8(v ? TagTrue : TagFalse);
    public void Null() => U8(TagNull);

    public void Prop(string k, string v) { Key(k); Val(v); }
    public void Prop(string k, long v) { Key(k); Val(v); }
    public void Prop(string k, bool v) { Key(k); Val(v); }
    public void Null4(string k) { Key(k); Null(); }
    public void PropOpt(string k, long? v) { if (v.HasValue) { Key(k); Val(v.Value); } }

    public void Close()
    {
        if (_closed) return;
        FlushBuf();
        _w.Flush();
        _w.Dispose();
        _closed = true;
    }

    public void Dispose()
    {
        if (_closed) return;
        _closed = true;
        try { _w.Dispose(); } catch { }
        try { if (File.Exists(_path)) File.Delete(_path); } catch { }
    }
}
