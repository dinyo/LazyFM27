package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
)

func (a *App) CheckAvailability(ids []uint32) (object, error) {
	if len(ids) == 0 || len(ids) > 256 {
		return nil, errors.New("select a squad of 1–256 players")
	}
	if !a.scan.TryLock() {
		return nil, errors.New("FM is busy; retry after the current request")
	}
	defer a.scan.Unlock()
	pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("start FM with the updated plugin and load a career")
	}
	defer pipe.Close()
	buf := binary.LittleEndian.AppendUint16([]byte{11}, uint16(len(ids)))
	for _, id := range ids {
		buf = binary.LittleEndian.AppendUint32(buf, id)
	}
	if _, err := pipe.Write(buf); err != nil {
		return nil, err
	}
	return decodeAvailability(pipe, ids)
}

func decodeAvailability(r io.Reader, ids []uint32) (object, error) {
	var status [1]byte
	if _, err := io.ReadFull(r, status[:]); err != nil {
		return nil, errors.New("no availability response; update the DLL and restart FM")
	}
	if status[0] == 0 {
		message, err := readPipeText(r, 4096)
		if err != nil {
			return nil, err
		}
		return nil, errors.New(message)
	}
	flags := make([]byte, len(ids))
	if _, err := io.ReadFull(r, flags); err != nil || status[0] != 1 {
		return nil, errors.New("invalid FM availability response")
	}
	blocked := map[uint32]string{}
	checked := []uint32{}
	for i, bits := range flags {
		// Low bits carry positive results; the next three mark answered checks.
		if bits > 63 || bits&7&^(bits>>3) != 0 {
			return nil, errors.New("invalid FM availability flags")
		}
		if bits>>3&3 == 3 {
			checked = append(checked, ids[i])
		}
		var reasons []string
		if bits&1 != 0 {
			reasons = append(reasons, "Injured")
		}
		if bits&2 != 0 {
			reasons = append(reasons, "Suspended")
		}
		if bits&4 != 0 && len(reasons) == 0 {
			reasons = append(reasons, "Unavailable in FM")
		}
		if len(reasons) > 0 {
			blocked[ids[i]] = strings.Join(reasons, " · ")
		}
	}
	return object{"blocked": blocked, "checked": checked}, nil
}
