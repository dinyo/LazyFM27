package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const maxGameShortlistPlayers = 500_000
const maxShortlistMessage = 4096

func (a *App) LoadGameShortlist() (object, error) {
	if !a.scan.TryLock() {
		return nil, errors.New("a game scan is already running; try again when it finishes")
	}
	defer a.scan.Unlock()

	pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("the FM scouting plugin is unavailable; start FM, load a career, and try again")
	}
	defer pipe.Close()

	if _, err := pipe.Write([]byte{2}); err != nil {
		return nil, fmt.Errorf("could not request the game shortlist: %w", err)
	}

	return decodeGameShortlist(pipe)
}

func decodeGameShortlist(pipe io.Reader) (object, error) {
	var status [1]byte
	if _, err := io.ReadFull(pipe, status[:]); err != nil {
		return nil, errors.New("no shortlist response; install the updated DLL and restart FM")
	}
	if status[0] == 0 {
		message, err := readPipeText(pipe, maxShortlistMessage)
		if err != nil {
			return nil, err
		}
		return nil, errors.New(message)
	}
	if status[0] != 1 {
		return nil, errors.New("the FM scouting plugin returned an invalid response")
	}

	var count uint32
	if err := binary.Read(pipe, binary.LittleEndian, &count); err != nil {
		return nil, fmt.Errorf("could not read shortlist size: %w", err)
	}
	if count == 0 || count > maxGameShortlistPlayers {
		return nil, errors.New("the game shortlist was empty or had an invalid size")
	}

	raw := make([]byte, int(count)*4)
	if _, err := io.ReadFull(pipe, raw); err != nil {
		return nil, fmt.Errorf("could not read all shortlist IDs: %w", err)
	}
	ids := make([]uint32, 0, count)
	seen := make(map[uint32]struct{}, count)
	for offset := 0; offset < len(raw); offset += 4 {
		id := binary.LittleEndian.Uint32(raw[offset : offset+4])
		if id == 0 || id == ^uint32(0) {
			return nil, errors.New("Football Manager returned an invalid player ID")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	version, err := readPipeText(pipe, 128)
	if err != nil {
		return nil, err
	}
	return object{"ok": true, "ids": ids, "gameVersion": strings.TrimSpace(version)}, nil
}

func readPipeText(reader io.Reader, limit uint32) (string, error) {
	var size uint32
	if err := binary.Read(reader, binary.LittleEndian, &size); err != nil {
		return "", fmt.Errorf("could not read the FM response: %w", err)
	}
	if size > limit {
		return "", errors.New("the FM response message was too large")
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(reader, data); err != nil {
		return "", fmt.Errorf("could not read the FM response: %w", err)
	}
	return string(data), nil
}
