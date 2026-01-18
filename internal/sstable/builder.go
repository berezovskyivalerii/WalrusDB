package sstable

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/bits-and-blooms/bloom/v3"
)

const MagicNumber uint32 = 0x1CE

type IndexEntry struct {
	Key    string
	Offset uint64
}

func makeFilename(dir string, id int) string {
	return filepath.Join(dir, fmt.Sprintf("%06d.wdb", id))
}

func Flush(data map[string][]byte, dir string, id int) error {
	path := makeFilename(dir, id)
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := bufio.NewWriter(file)

	// 1. Подготовка ключей
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// 2. Подготовка Bloom Filter
	// Оценка: n=кол-во ключей, p=1% вероятность ошибки
	filter := bloom.NewWithEstimates(uint(len(keys)), 0.01)
	for _, k := range keys {
		filter.Add([]byte(k))
	}

	// 3. Запись DATA BLOCK
	var currentOffset uint64 = 0
	var indexEntries []IndexEntry

	for _, key := range keys {
		val := data[key]

		entry := IndexEntry{Key: key, Offset: currentOffset}
		indexEntries = append(indexEntries, entry)

		// Запись: [KL][VL][K][V]
		binary.Write(writer, binary.LittleEndian, uint32(len(key)))
		binary.Write(writer, binary.LittleEndian, uint32(len(val)))
		writer.WriteString(key)
		writer.Write(val)

		written := 4 + 4 + len(key) + len(val)
		currentOffset += uint64(written)
	}

	// 4. Запись FILTER BLOCK
	filterOffset := currentOffset
	bytesWritten, err := filter.WriteTo(writer) // Правильная запись фильтра
	if err != nil {
		return err
	}
	currentOffset += uint64(bytesWritten)

	// 5. Запись INDEX BLOCK
	indexOffset := currentOffset
	for _, entry := range indexEntries {
		binary.Write(writer, binary.LittleEndian, uint32(len(entry.Key)))
		writer.WriteString(entry.Key)
		binary.Write(writer, binary.LittleEndian, entry.Offset)
	}

	// 6. Запись FOOTER
	binary.Write(writer, binary.LittleEndian, uint64(indexOffset))
	binary.Write(writer, binary.LittleEndian, uint64(filterOffset))
	binary.Write(writer, binary.LittleEndian, MagicNumber)

	return writer.Flush()
}
