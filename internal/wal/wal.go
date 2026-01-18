package wal

import (
	"encoding/binary"
	"io"
	"os"
)

// Write добавляет запись в конец файла
func Write(f *os.File, key []byte, value []byte) error {
	// Формат: [KeyLen(4)] [ValLen(4)] [Key] [Value]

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

// Recover читает файл и возвращает восстановленные данные
func Recover(f *os.File) (map[string][]byte, error) {
	data := make(map[string][]byte)

	// Переходим в начало файла
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}

	for {
		var keyLen uint32
		var valLen uint32

		// Читаем заголовки
		err := binary.Read(f, binary.LittleEndian, &keyLen)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		binary.Read(f, binary.LittleEndian, &valLen)

		// Читаем данные
		keyBuf := make([]byte, keyLen)
		valBuf := make([]byte, valLen)

		f.Read(keyBuf)
		f.Read(valBuf)

		data[string(keyBuf)] = valBuf
	}

	return data, nil
}
