package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
)

func requestPlayerScreen(id uint32) error {
	pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
	if err != nil {
		return errors.New("the FM plugin is unavailable; install the updated DLL and restart FM")
	}
	defer pipe.Close()
	request := []byte{3, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(request[1:], id)
	if _, err := pipe.Write(request); err != nil {
		return err
	}
	return decodePlayerScreenResponse(pipe)
}

func decodePlayerScreenResponse(reader io.Reader) error {
	var status [1]byte
	if _, err := io.ReadFull(reader, status[:]); err != nil {
		return errors.New("no navigation response; install the updated DLL and restart FM")
	}
	switch status[0] {
	case 1:
		return nil
	case 0:
		message, err := readPipeText(reader, 4096)
		if err != nil {
			return err
		}
		return errors.New(message)
	default:
		return errors.New("the FM plugin returned an invalid navigation response")
	}
}
