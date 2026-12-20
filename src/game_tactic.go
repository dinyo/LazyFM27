package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

func (a *App) ImportGameTactic() ([]int, error) {
	if !a.scan.TryLock() {
		return nil, errors.New("a game scan or import is already running; try again when it finishes")
	}
	defer a.scan.Unlock()

	pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("the FM scouting plugin is unavailable; start FM, load a career, and try again")
	}
	defer pipe.Close()
	if _, err := pipe.Write([]byte{7}); err != nil {
		return nil, fmt.Errorf("could not request the in-possession tactic: %w", err)
	}
	return decodeGameTactic(pipe)
}

func decodeGameTactic(reader io.Reader) ([]int, error) {
	var status [1]byte
	if _, err := io.ReadFull(reader, status[:]); err != nil {
		return nil, errors.New("no tactic response; install the updated DLL and restart FM")
	}
	if status[0] == 0 {
		message, err := readPipeText(reader, maxShortlistMessage)
		if err != nil {
			return nil, err
		}
		return nil, errors.New(message)
	}
	if status[0] != 1 {
		return nil, errors.New("the FM scouting plugin returned an invalid tactic response")
	}

	var count [1]byte
	if _, err := io.ReadFull(reader, count[:]); err != nil {
		return nil, fmt.Errorf("could not read tactic size: %w", err)
	}
	if count[0] != 11 {
		return nil, errors.New("Football Manager returned an incomplete tactic; expected 11 positions")
	}

	var raw [11]byte
	if _, err := io.ReadFull(reader, raw[:]); err != nil {
		return nil, fmt.Errorf("could not read all tactic positions: %w", err)
	}
	var seen [25]bool
	ids := make([]int, len(raw))
	for i, id := range raw {
		if id == 0 || id > 24 || seen[id] {
			return nil, errors.New("Football Manager returned an invalid tactic position")
		}
		seen[id] = true
		ids[i] = int(id)
	}
	if !seen[1] {
		return nil, errors.New("FM tactic is missing a goalkeeper")
	}
	return ids, nil
}
