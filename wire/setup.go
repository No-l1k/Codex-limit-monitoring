package wire

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
)

type Setup struct{ Server, Code string }

const marker = "LimitSetupV1"

func (s Setup) Footer() []byte {
	data, _ := json.Marshal(s)
	return append(binary.LittleEndian.AppendUint32(data, uint32(len(data))), marker...)
}

// Return the original executable length so the installed copy contains no invitation.
func ReadSetup(file io.ReaderAt, size int64) (Setup, int64, error) {
	var s Setup
	var tail [4 + len(marker)]byte
	offset := size - int64(len(tail))
	if offset < 0 {
		return s, size, nil
	}
	if _, err := file.ReadAt(tail[:], offset); err != nil {
		return s, size, err
	}
	if string(tail[4:]) != marker {
		return s, size, nil
	}
	length := int64(binary.LittleEndian.Uint32(tail[:]))
	if length > 4096 || length >= offset {
		return s, size, errors.New("invalid setup size")
	}
	data := make([]byte, length)
	if _, err := file.ReadAt(data, offset-length); err != nil {
		return s, size, err
	}
	if json.Unmarshal(data, &s) != nil || s.Server == "" || s.Code == "" {
		return s, size, errors.New("invalid setup data")
	}
	return s, offset - length, nil
}
