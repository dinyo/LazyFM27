package main

import (
	"encoding/binary"
	"errors"
	"math"
)

// Compact binary snapshot stream written by the BepInEx plugin. It replaces the
// old multi-hundred-MB JSON text snapshot; values are type-tagged and strings
// are length-prefixed UTF-8.

const snapshotMagic = "LZFM27B1"

const (
	tagObject    = 0x01
	tagEndObject = 0x02
	tagArray     = 0x03
	tagEndArray  = 0x04
	tagKey       = 0x05
	tagString    = 0x06
	tagInt       = 0x07
	tagFloat     = 0x08
	tagTrue      = 0x09
	tagFalse     = 0x0A
	tagNull      = 0x0B
)

type binaryReader struct {
	data []byte
	pos  int
}

func (r *binaryReader) byte() (byte, error) {
	if r.pos >= len(r.data) {
		return 0, errors.New("the scouting snapshot is truncated")
	}
	b := r.data[r.pos]
	r.pos++
	return b, nil
}

func (r *binaryReader) uvarint() (uint64, error) {
	v, n := binary.Uvarint(r.data[r.pos:])
	if n <= 0 {
		return 0, errors.New("the scouting snapshot has an invalid length")
	}
	r.pos += n
	return v, nil
}

func (r *binaryReader) text() (string, error) {
	n, err := r.uvarint()
	if err != nil {
		return "", err
	}
	if n > uint64(len(r.data)-r.pos) || n > 1<<28 {
		return "", errors.New("the scouting snapshot has an invalid string length")
	}
	s := string(r.data[r.pos : r.pos+int(n)])
	r.pos += int(n)
	return s, nil
}

func (r *binaryReader) value() (any, error) {
	tag, err := r.byte()
	if err != nil {
		return nil, err
	}
	switch tag {
	case tagObject:
		out := object{}
		for {
			next, err := r.byte()
			if err != nil {
				return nil, err
			}
			if next == tagEndObject {
				return out, nil
			}
			if next != tagKey {
				return nil, errors.New("the scouting snapshot has an invalid object key")
			}
			key, err := r.text()
			if err != nil {
				return nil, err
			}
			value, err := r.value()
			if err != nil {
				return nil, err
			}
			out[key] = value
		}
	case tagArray:
		out := []any{}
		for {
			if r.pos >= len(r.data) {
				return nil, errors.New("the scouting snapshot array is truncated")
			}
			if r.data[r.pos] == tagEndArray {
				r.pos++
				return out, nil
			}
			value, err := r.value()
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
	case tagString:
		return r.text()
	case tagInt:
		raw, err := r.uvarint()
		if err != nil {
			return nil, err
		}
		return zigzagDecode(raw), nil
	case tagFloat:
		if len(r.data)-r.pos < 8 {
			return nil, errors.New("the scouting snapshot float is truncated")
		}
		bits := binary.LittleEndian.Uint64(r.data[r.pos : r.pos+8])
		r.pos += 8
		return math.Float64frombits(bits), nil
	case tagTrue:
		return true, nil
	case tagFalse:
		return false, nil
	case tagNull:
		return nil, nil
	default:
		return nil, errors.New("the scouting snapshot has an unknown value tag")
	}
}

func zigzagDecode(v uint64) int64 {
	return int64(v>>1) ^ -int64(v&1)
}

func decodeSnapshotBinary(data []byte) (object, error) {
	if len(data) < len(snapshotMagic) || string(data[:len(snapshotMagic)]) != snapshotMagic {
		return nil, errors.New("the scouting scan is not a LazyFM27 binary snapshot")
	}
	r := &binaryReader{data: data, pos: len(snapshotMagic)}
	value, err := r.value()
	if err != nil {
		return nil, err
	}
	if r.pos != len(data) {
		return nil, errors.New("the scouting snapshot has trailing data")
	}
	dump, ok := value.(object)
	if !ok {
		return nil, errors.New("the scouting snapshot root is not an object")
	}
	return dump, nil
}

// Go writer used by tests and migration fixtures to produce the same stream.
type binaryWriter struct {
	data []byte
}

func (w *binaryWriter) byte(b byte) { w.data = append(w.data, b) }
func (w *binaryWriter) uvarint(v uint64) {
	w.data = binary.AppendUvarint(w.data, v)
}
func (w *binaryWriter) text(s string) {
	w.uvarint(uint64(len(s)))
	w.data = append(w.data, s...)
}
func (w *binaryWriter) value(v any) error {
	switch x := v.(type) {
	case object:
		w.byte(tagObject)
		for key, value := range x {
			w.byte(tagKey)
			w.text(key)
			if err := w.value(value); err != nil {
				return err
			}
		}
		w.byte(tagEndObject)
	case map[string]float64:
		obj := make(object, len(x))
		for k, value := range x {
			obj[k] = value
		}
		return w.value(obj)
	case []any:
		w.byte(tagArray)
		for _, value := range x {
			if err := w.value(value); err != nil {
				return err
			}
		}
		w.byte(tagEndArray)
	case map[string]string:
		obj := make(object, len(x))
		for k, value := range x {
			obj[k] = value
		}
		return w.value(obj)
	case []string:
		w.byte(tagArray)
		for _, value := range x {
			if err := w.value(value); err != nil {
				return err
			}
		}
		w.byte(tagEndArray)
	case string:
		w.byte(tagString)
		w.text(x)
	case bool:
		if x {
			w.byte(tagTrue)
		} else {
			w.byte(tagFalse)
		}
	case nil:
		w.byte(tagNull)
	case int:
		w.byte(tagInt)
		w.uvarint(zigzagEncode(int64(x)))
	case int32:
		w.byte(tagInt)
		w.uvarint(zigzagEncode(int64(x)))
	case int64:
		w.byte(tagInt)
		w.uvarint(zigzagEncode(x))
	case uint32:
		w.byte(tagInt)
		w.uvarint(zigzagEncode(int64(x)))
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) && x == math.Trunc(x) && x >= math.MinInt64 && x <= math.MaxInt64 {
			w.byte(tagInt)
			w.uvarint(zigzagEncode(int64(x)))
		} else if math.IsNaN(x) || math.IsInf(x, 0) {
			w.byte(tagNull)
		} else {
			w.byte(tagFloat)
			w.data = binary.LittleEndian.AppendUint64(w.data, math.Float64bits(x))
		}
	default:
		return errors.New("unsupported value in binary snapshot fixture")
	}
	return nil
}

func zigzagEncode(v int64) uint64 {
	return uint64(v<<1) ^ uint64(v>>63)
}

func encodeSnapshotBinary(dump object) ([]byte, error) {
	w := &binaryWriter{data: append([]byte{}, snapshotMagic...)}
	if err := w.value(dump); err != nil {
		return nil, err
	}
	return w.data, nil
}
