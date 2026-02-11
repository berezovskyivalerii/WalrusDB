package wal

import (
	"encoding/binary"
	"io"
	"os"
)

// Write adds row to the end of file
func Write(f *os.File, key []byte, value []byte) error {
	// Format: [KeyLen(4)] [ValLen(4)] [Key] [Value]

	if err := binary.Write(f, binary.LittleEndian, uint32(len(key))); err != nil {
		return err
	}
	if err := binary.Write(f, binary.LittleEndian, uint32(len(value))); err != nil {
		return err
	}
	if _, err := f.Write(key); err != nil {
		return err
	}
	if _, err := f.Write(value); err != nil {
		return err
	}
	return nil
}

// Recover reads data and returns recovered data
func Recover(f *os.File) (map[string][]byte, error) {
	data := make(map[string][]byte)

	// Move where file starts
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}

	for {
		var keyLen uint32
		var valLen uint32

		// Read titles
		err := binary.Read(f, binary.LittleEndian, &keyLen)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		binary.Read(f, binary.LittleEndian, &valLen)

		// Read data
		keyBuf := make([]byte, keyLen)
		valBuf := make([]byte, valLen)

		f.Read(keyBuf)
		f.Read(valBuf)

		data[string(keyBuf)] = valBuf
	}

	return data, nil
}
