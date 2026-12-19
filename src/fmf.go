package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const fmfLimit = 32 * 1024 * 1024
const memberHeader = "\x10\x00\x00\x00\x10\x00\x00\x00"

var fmfFilter = runtime.FileFilter{DisplayName: "FM shortlist (*.fmf)", Pattern: "*.fmf"}

func (a *App) ImportFmf() (object, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Filters: []runtime.FileFilter{fmfFilter}})
	if err != nil || path == "" {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := readBounded(file, fmfLimit)
	if err != nil {
		return nil, err
	}
	return unpackFMF(data)
}

func (a *App) ExportFmf(name string, ids []uint32) ([]uint32, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		DefaultFilename: "Shortlist.fmf", Filters: []runtime.FileFilter{fmfFilter},
	})
	if err != nil || path == "" {
		return []uint32{}, err
	}
	data, err := packFMF(name, ids)
	if err != nil {
		return nil, err
	}
	return ids, writeLocal(path, data)
}

func decodeFMF(data []byte) ([]byte, error) {
	input := bytes.NewReader(data)
	var reader io.ReadCloser
	var err error
	switch {
	case bytes.HasPrefix(data, []byte("\x28\xb5\x2f\xfd")):
		decoder, err := zstd.NewReader(input, zstd.WithDecoderMaxMemory(64*1024*1024), zstd.WithDecoderConcurrency(1))
		if err != nil {
			return nil, err
		}
		reader = decoder.IOReadCloser()
	case bytes.HasPrefix(data, []byte("\x1f\x8b")):
		reader, err = gzip.NewReader(input)
	case len(data) > 0 && data[0] == 0x78:
		reader, err = zlib.NewReader(input)
	default:
		return data, nil
	}
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return readBounded(reader, fmfLimit)
}

type fmfReader struct {
	*bytes.Reader
	err error
}

func (r *fmfReader) take(count int) []byte {
	if r.err != nil || count > r.Len() {
		r.err = io.ErrUnexpectedEOF
		return nil
	}
	data := make([]byte, count)
	_, r.err = io.ReadFull(r.Reader, data)
	return data
}

func (r *fmfReader) u32() uint32 {
	if raw := r.take(4); raw != nil {
		return binary.LittleEndian.Uint32(raw)
	}
	return 0
}

func (r *fmfReader) u64() uint64 {
	if raw := r.take(8); raw != nil {
		return binary.LittleEndian.Uint64(raw)
	}
	return 0
}

func (r *fmfReader) text() string {
	size := r.u32()
	if size > 1024*1024 {
		r.err = errors.New("invalid FMF string length")
		return ""
	}
	raw := r.take(int(size))
	if !utf8.Valid(raw) {
		r.err = errors.New("invalid FMF text")
	}
	return string(raw)
}

func unpackFMF(file []byte) (object, error) {
	if len(file) < 64 || len(file) > fmfLimit || !bytes.HasPrefix(file, []byte("\x02\x01afe.")) {
		return nil, errors.New("invalid FMF shortlist archive")
	}
	version := file[6]
	if version != 7 && version != 8 {
		return nil, errors.New("unsupported FMF version")
	}
	marker := append([]byte("\x02\x01fmf."), version, 0, 0)
	index := bytes.LastIndex(file, marker)
	if index < 26 {
		return nil, errors.New("FMF manifest not found")
	}
	manifest, err := decodeFMF(file[index+len(marker):])
	if err != nil {
		return nil, err
	}
	r := fmfReader{Reader: bytes.NewReader(manifest)}
	title := r.text()
	count := r.u32()
	for range count {
		ext := r.text()
		for field := 0; field < 16 && !strings.HasPrefix(ext, "."); field++ {
			ext = r.text()
		}
		offset, size := r.u64(), r.u64()
		r.take(24)
		if r.err != nil {
			return nil, r.err
		}
		if ext != ".slf" {
			continue
		}
		if offset > uint64(index-26) || size < 40 || size > uint64(index-26)-offset {
			return nil, errors.New("invalid FMF shortlist member")
		}
		member := file[26+offset : 26+offset+size]
		if string(member[:8]) != memberHeader {
			return nil, errors.New("invalid FMF encryption header")
		}
		payload := slices.Clone(member[40:])
		cryptMember(payload, member[8:40])
		raw, err := decodeFMF(payload)
		if err != nil {
			return nil, err
		}
		if len(raw) < 18 || !bytes.HasPrefix(raw, []byte("\x03\x01fls.")) {
			return nil, errors.New("invalid FMF shortlist data")
		}
		payloadReader := fmfReader{Reader: bytes.NewReader(raw[13:])}
		name := payloadReader.text()
		if name == "" {
			name = title
		}
		players := payloadReader.u32()
		if players > 500_000 || int(players) > payloadReader.Len()/4 {
			return nil, errors.New("invalid FMF player count")
		}
		ids := make([]uint32, 0, players)
		for range players {
			ids = append(ids, payloadReader.u32())
		}
		return object{"name": name, "ids": shortlistIDs(ids)}, payloadReader.err
	}
	return nil, errors.New("shortlist member not found")
}

func shortlistIDs(ids []uint32) []uint32 {
	ids = slices.DeleteFunc(ids, func(id uint32) bool { return id == 0 || id == math.MaxUint32 })
	slices.Sort(ids)
	return slices.Compact(ids)
}

func cryptMember(data, key []byte) {
	block, _ := aes.NewCipher(key[:16])
	cipher.NewCTR(block, key[16:]).XORKeyStream(data, data)
}

func appendText(output []byte, text string) []byte {
	return append(binary.LittleEndian.AppendUint32(output, uint32(len(text))), text...)
}

func packFMF(name string, ids []uint32) ([]byte, error) {
	name = strings.TrimSpace(name)
	chars := []rune(name)
	name = strings.Map(func(char rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, char) {
			return '_'
		}
		return char
	}, string(chars[:min(len(chars), 80)]))
	if name == "" {
		name = "Shortlist"
	}
	ids = shortlistIDs(slices.Clone(ids))
	if len(ids) == 0 || len(ids) > 500_000 {
		return nil, errors.New("invalid shortlist size")
	}
	details := appendText([]byte("\x03\x01moa.\x04\x00"), "PLAYER_SHORTLIST_TYPE_HANDLER")
	details = appendText(details, name)
	details = append(details, make([]byte, 10)...)
	details = append(details, bytes.Repeat([]byte{0xff}, 16)...)
	details = appendText(details, "Player")
	details = append(details, 1, 0, 1, 0, 2, 0xba, 0x56, 0, 0, 1, 0, 0x10, 1)
	shortlist := appendText([]byte("\x03\x01fls.\x02\x00\x01\x57\xd2\x8c\x00"), name)
	shortlist = binary.LittleEndian.AppendUint32(shortlist, uint32(len(ids)))
	for _, id := range ids {
		shortlist = binary.LittleEndian.AppendUint32(shortlist, id)
	}
	shortlist = append(shortlist, 0)

	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	defer encoder.Close()
	var body []byte
	var entries [3][3]uint64
	for i, data := range [][]byte{details, {1, 0, 0, 0, 0, 0, 0, 0, 0, 0}, shortlist} {
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return nil, err
		}
		packed := encoder.EncodeAll(data, nil)
		cryptMember(packed, key[:])
		entries[i] = [3]uint64{uint64(len(body)), uint64(len(packed) + 40), uint64(len(data))}
		body = append(body, memberHeader...)
		body = append(body, key[:]...)
		body = append(body, packed...)
	}
	entry := func(manifest []byte, title, ext string, index int) []byte {
		manifest = appendText(appendText(manifest, title), ext)
		for _, field := range entries[index] {
			manifest = binary.LittleEndian.AppendUint64(manifest, field)
		}
		return append(manifest, "\x00\x09\x6e\x88\xf1\xff\xff\xff\x00\x09\x6e\x88\xf1\xff\xff\xff"...)
	}
	manifest := binary.LittleEndian.AppendUint32(appendText(nil, name), 2)
	manifest = entry(manifest, "image", ".img", 1)
	manifest = entry(manifest, name, ".slf", 2)
	manifest = appendText(binary.LittleEndian.AppendUint32(manifest, 1), "_data")
	manifest = entry(binary.LittleEndian.AppendUint32(manifest, 1), "details", ".aom", 0)
	manifest = binary.LittleEndian.AppendUint32(manifest, 0)

	file := binary.LittleEndian.AppendUint32([]byte("\x02\x01afe.\x08\x00\x00"), uint32(len(body)+17))
	file = append(file, 0, 0, 0, 0, 0x11, 0, 0, 0, 0, 0, 0, 0, 3)
	file = append(file, body...)
	file = append(file, "\x02\x01fmf.\x08\x00\x00"...)
	return encoder.EncodeAll(manifest, file), nil
}
