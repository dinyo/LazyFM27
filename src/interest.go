package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

func interestClub(snapshot object, name string) uint32 {
	meta := asObject(snapshot["meta"])
	if name == "" || stringValue(meta["myClub"]) != name {
		return 0
	}
	if id := uint32(asFloat(meta["myClubId"])); id != 0 {
		return id
	}
	var found uint32
	for _, team := range asRows(snapshot["clubs"]) {
		if !strings.EqualFold(strings.TrimSpace(stringValue(team["name"])), strings.TrimSpace(name)) || truthy(team["_fm27Synthetic"]) {
			continue
		}
		id := uint32(asFloat(team["id"]))
		if found != 0 && found != id {
			return 0
		}
		found = id
	}
	if found != 0 {
		return found
	}
	// Last resort for snapshots created before club IDs were adapted: infer the
	// manager's club from the most common linked player club ID.
	var bestID uint32
	bestCount := 0
	counts := map[uint32]int{}
	wanted := strings.ToLower(strings.TrimSpace(name))
	for _, player := range asRows(snapshot["players"]) {
		if strings.ToLower(strings.TrimSpace(stringValue(player["club"]))) != wanted {
			continue
		}
		id := uint32(asFloat(player["clubId"]))
		if id != 0 {
			counts[id]++
		}
	}
	for id, count := range counts {
		if count > bestCount || (count == bestCount && bestID != 0 && id < bestID) {
			bestID, bestCount = id, count
		}
	}
	return bestID
}

func (a *App) CheckInterest(ids []uint32, club string) (object, error) {
	if len(ids) < 1 || len(ids) > 4 {
		return nil, errors.New("invalid interest batch size")
	}
	if !a.scan.TryLock() {
		return nil, errors.New("another FM request is running")
	}
	defer a.scan.Unlock()
	a.waitDomainRestore()
	a.mu.RLock()
	clubID := interestClub(a.domainSnapshot, club)
	a.mu.RUnlock()
	if clubID == 0 {
		return nil, errors.New("scan the current career to identify your club")
	}
	packet := binary.LittleEndian.AppendUint32([]byte{12}, clubID)
	packet = append(packet, byte(len(ids)))
	for i, id := range ids {
		if id == 0 || id == ^uint32(0) {
			return nil, errors.New("invalid player ID")
		}
		for _, previous := range ids[:i] {
			if previous == id {
				return nil, errors.New("duplicate player ID")
			}
		}
		packet = binary.LittleEndian.AppendUint32(packet, id)
	}
	pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("start FM with the updated plugin and load a career")
	}
	defer pipe.Close()
	if _, err := pipe.Write(packet); err != nil {
		return nil, err
	}
	return decodeInterest(pipe, ids)
}

func decodeInterest(r io.Reader, ids []uint32) (object, error) {
	var status [1]byte
	if _, err := io.ReadFull(r, status[:]); err != nil {
		return nil, errors.New("no interest response; update the DLL and restart FM")
	}
	if status[0] == 0 {
		message, err := readPipeText(r, 4096)
		if err != nil {
			return nil, err
		}
		return nil, errors.New(message)
	}
	values := []string{"Unavailable: unsupported player", "Below -10000", "Passed -10000", "Passed 5000", "Passed 10000", "Already at club"}
	data := make([]byte, 2*len(ids))
	if status[0] != 1 {
		return nil, errors.New("invalid interest response")
	}
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	rows := object{}
	for i, id := range ids {
		t, l := data[2*i], data[2*i+1]
		if int(t) >= len(values) || int(l) >= len(values) {
			return nil, errors.New("invalid FM interest level")
		}
		rows[strconv.FormatUint(uint64(id), 10)] = object{"transfer": values[t], "loan": values[l]}
	}
	return rows, nil
}
