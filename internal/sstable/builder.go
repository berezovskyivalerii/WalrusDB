package sstable

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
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

type SSTableReader struct {
	File        *os.File
	Filter      *bloom.BloomFilter
	IndexOffset uint64
}

func makeFilename(dir string, id int) string {
	return filepath.Join(dir, fmt.Sprintf("%06d.wdb", id))
}

// Get searchs 'key' in 'dir' 
func Get(file *os.File, indexOffset uint64, key string) ([]byte, error) {
	_, err := file.Seek(int64(indexOffset), io.SeekStart)
	if err != nil {
		return nil, err
	}
	
	const FooterSize = 20

	// Check where index block ends
	stat, _ := file.Stat()
	footerStart := stat.Size() - FooterSize 

	var foundDataOffset int64 = -1

	// 2. Running throgh index block
	for {
		currentPos, _ := file.Seek(0, io.SeekCurrent)
		if currentPos >= footerStart {
		  break // Index block ends
		}

		// Read index row: [KeyLen] [Key] [Offset]
		var kLen uint32
		err = binary.Read(file, binary.LittleEndian, &kLen)
		if err != nil { break }

		// Read key
		keyBuf := make([]byte, kLen)
		_, err = file.Read(keyBuf)
		if err != nil { break }
		readKey := string(keyBuf)

		// Read offset
		var dOffset uint64
		err = binary.Read(file, binary.LittleEndian, &dOffset)
		if err != nil { break }

		// 3. Compare keys
		if readKey == key {
		  foundDataOffset = int64(dOffset)
		  break // Key was found!
		}
	}

	// Case: key was not found
	if foundDataOffset == -1 {
		return nil, nil
	}

	// 4. Move to data block.
	_, err = file.Seek(foundDataOffset, io.SeekStart)
	if err != nil {
		return nil, err	
	}

	// Row format in Data Block: [KeyLen] [ValLen] [Key] [Value]
	// We need to read ValLen and Value. 
	// KeyLen and Key skip.

	var dataKeyLen uint32
	var dataValLen uint32

	binary.Read(file, binary.LittleEndian, &dataKeyLen) // Read key length
	binary.Read(file, binary.LittleEndian, &dataValLen) // Read value length
	
	// Skip key bytes
	file.Seek(int64(dataKeyLen), io.SeekCurrent)

	// Read value
	valueBuf := make([]byte, dataValLen)
	_, err = file.Read(valueBuf)
	if err != nil {
		return nil, err 
	}

	return valueBuf, nil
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
