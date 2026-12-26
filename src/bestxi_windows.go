package main

import (
	"encoding/binary"
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

type XIPick struct {
	ID       uint32 `json:"id"`
	Position int    `json:"position"`
}

func validateXI(players []XIPick) error {
	ids := map[uint32]bool{}
	positions := map[int]bool{}
	for _, p := range players {
		if p.ID == 0 || p.ID == ^uint32(0) || ids[p.ID] || p.Position < 1 || p.Position > 24 || positions[p.Position] {
			return errors.New("select distinct players and positions")
		}
		ids[p.ID], positions[p.Position] = true, true
	}
	if len(players) != 11 || !positions[1] {
		return errors.New("a complete XI including a goalkeeper is required")
	}
	return nil
}

// Native scans can omit myClubId and list both squads under the same name.
// Start with the live manager's club UID, never the first name match.
func matchesManagedClub(snapshot object, liveID uint32) bool {
	meta := asObject(snapshot["meta"])
	name := foldDomain(stringValue(meta["myClub"]))
	if liveID == 0 || name == "" {
		return false
	}
	if id := asFloat(meta["myClubId"]); id > 0 {
		return id == float64(liveID)
	}
	for _, club := range asRows(snapshot["clubs"]) {
		if asFloat(club["id"]) == float64(liveID) && !truthy(club["_fm27Synthetic"]) {
			return foldDomain(stringValue(club["name"])) == name
		}
	}
	return false
}

func (a *App) PickBestXI(players []XIPick) error {
	if err := validateXI(players); err != nil {
		return err
	}
	window, err := fmWindow()
	if err != nil {
		return err
	}
	var pid uint32
	windows.GetWindowThreadProcessId(window, &pid)
	base, err := fixtureBase(pid)
	if err != nil {
		return err
	}
	h, err := windows.OpenProcess(windows.PROCESS_VM_READ|windows.PROCESS_QUERY_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	r := fixtureReader{h, base}
	club := r.club()
	if club == 0 {
		return errors.New("FM could not identify one active club manager")
	}
	a.waitDomainRestore()
	a.mu.RLock()
	matches := matchesManagedClub(a.domainSnapshot, uint32(r.ptr(club+12)))
	a.mu.RUnlock()
	if !matches {
		return errors.New("the active FM club does not match the loaded snapshot")
	}
	begin, end := r.ptr(club+24), r.ptr(club+32)
	if begin == 0 || end-begin > 32*8 || (end-begin)%8 != 0 {
		return errors.New("FM team list unavailable")
	}
	var team uint32
	owner := r.ptr(r.ptr(r.ptr(r.ptr(base+0x58cd8d0)+32)) + 0x78)
	for p := begin; p < end; p += 8 {
		t := r.ptr(p)
		if r.ptr(t) == base+0x4e9e6b8 && r.ptr(t+48) == club && byte(r.ptr(t+40)) == 0 && r.ptr(t+128) == owner {
			if team != 0 {
				return errors.New("multiple managed first teams")
			}
			team, _ = r.calendarIDs(t)
		}
	}
	if team == 0 || owner == 0 {
		return errors.New("managed first team unavailable")
	}
	buf := binary.LittleEndian.AppendUint32([]byte{8}, pid)
	buf = binary.LittleEndian.AppendUint32(buf, team)
	for _, p := range players {
		buf = binary.LittleEndian.AppendUint32(buf, p.ID)
		buf = append(buf, byte(p.Position))
	}
	pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
	if err != nil {
		return errors.New("FM plugin unavailable or busy")
	}
	defer pipe.Close()
	if _, err := pipe.Write(buf); err != nil {
		return err
	}
	return decodePlayerScreenResponse(pipe)
}
