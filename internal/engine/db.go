package engine

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"walrus/internal/memtable"
	"walrus/internal/sstable"
	"walrus/internal/wal"

	"github.com/bits-and-blooms/bloom/v3"
)

// Memoty limit 1MB (for testing)
const MemTableLimit = 1 * 1024 * 1024

type DB struct {
	mem     *memtable.MemTable
	walFile *os.File
	sstables []*sstable.SSTableReader
	dir     string
	nextID  int
}

func createSSTableReader(path string) (*sstable.SSTableReader, error) {
	// 1. Open file
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	// 2. Read footer
	// Move to footer
	_, err = f.Seek(-20, io.SeekEnd)
	if err != nil {
		return nil, err
	}

	// Read footer
	var indexOffset uint64
	var filterOffset uint64
	var magic uint32

	binary.Read(f, binary.LittleEndian, &indexOffset)
	binary.Read(f, binary.LittleEndian, &filterOffset)
	binary.Read(f, binary.LittleEndian, &magic)

	// 3. Read bloom filter
	// Move to bloom filter
	_, err = f.Seek(int64(filterOffset), io.SeekStart)
	if err != nil {
		return nil, err
	}
  
	filter := bloom.NewWithEstimates(1000, 0.01)

	// Read bloom filter data from file.
	_, err = filter.ReadFrom(f)
	if err != nil {
		return nil, err
	}

	return &sstable.SSTableReader{
		File: f,
		Filter: filter,
		IndexOffset: indexOffset,
	}, nil
}

func Open(dir string) (*DB, error) {
	// 1. Open/Create wal.log
	walPath := dir + "/wal.log"
	f, err := os.OpenFile(walPath, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, err
	}

	// 2. Recover data from WAL
	data, err := wal.Recover(f)
	if err != nil {
		return nil, err
	}
	
	mt := memtable.New()
	for k, v := range data {
		mt.Set(k, v)
	}
		
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	
	// Slice for files with .wdb resolution
	var validFiles []string

	// 3. Define ID for next SSTable
	maxID := 0
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".wdb") {
			validFiles = append(validFiles, file.Name())

			var id int
			fmt.Sscanf(file.Name(), "%d.wdb", &id)
			if id > maxID {
				maxID = id
			}
		}
	}

	readers := []*sstable.SSTableReader{}

	sort.Sort(sort.Reverse(sort.StringSlice(validFiles)))

	const FooterSize = 20

	for _, filename := range validFiles {
		// 1. Open file
		path := filepath.Join(dir, filename)

		// 2. Create reader
		reader, err := createSSTableReader(path)
		if err != nil {
			return nil, fmt.Errorf("failed to load sstable %s: %w", filename, err)
		}
		
		// 3. Add reader to slice
		readers = append(readers, reader)
	}

	return &DB{
		mem:     mt,
		walFile: f,
		sstables: readers,
		dir:     dir,
		nextID:  maxID + 1,
	}, nil
}

func (d *DB) Set(key string, value []byte) error {
	// 1. Write to WAL
	if err := wal.Write(d.walFile, []byte(key), value); err != nil {
		return err
	}

	// 2. Write to memory
	d.mem.Set(key, value)

	// 3. Check overflow
	if d.mem.Size() > MemTableLimit {
		fmt.Println("MemTable limit reached. Flushing to Disk...")
		return d.Flush()
	}

	return nil
}

func (d *DB) SetUint32(key string, value uint32) error {
	bytesValue := make([]byte, 0)
	binary.LittleEndian.PutUint32(bytesValue, value)

	// 1. Write to WAL
	if err := wal.Write(d.walFile, []byte(key), bytesValue); err != nil {
		return err
	}

	// 2. Write to memory
	d.mem.Set(key, bytesValue)

	// 3. Check overflow
	if d.mem.Size() > MemTableLimit {
		fmt.Println("MemTable limit reached. Flushing to Disk...")
		return d.Flush()
	}

	return nil
}

func (d *DB) SetUint64(key string, value uint64) error {
	bytesValue := make([]byte, 0)
	binary.LittleEndian.PutUint64(bytesValue, value)

	// 1. Write to WAL
	if err := wal.Write(d.walFile, []byte(key), bytesValue); err != nil {
		return err
	}

	// 2. Write to memory
	d.mem.Set(key, bytesValue)

	// 3. Check overflow
	if d.mem.Size() > MemTableLimit {
		fmt.Println("MemTable limit reached. Flushing to Disk...")
		return d.Flush()
	}

	return nil
}

func (d *DB) Get(key string) ([]byte, error) {
	if val, ok := d.mem.Get(key); ok {
		return val, nil
	}
	
	for _, reader := range d.sstables {
		if reader.Filter.Test([]byte(key)) {
			val, _ := sstable.Get(reader.File, reader.IndexOffset, key)
			if val != nil {
				return val, nil
			}
		}
	}
	return nil, nil
}

func (d *DB) flush() error {
	// Flush data to file sstable
	err := sstable.Flush(d.mem.DataMap(), d.dir, d.nextID)
	if err != nil {
		return err
	}

	newFileName := fmt.Sprintf("%06d.wdb", d.nextID)
	path := filepath.Join(d.dir, newFileName)
	
	newReader, err := createSSTableReader(path)
	if err != nil {
		return fmt.Errorf("flush success, but hot-load failed: %w", err)
	}

	// Prepend to list (it's the newest)
	d.sstables = append([]*sstable.SSTableReader{newReader}, d.sstables...)
	d.nextID++
		
	// Clear WAL
	if err := d.walFile.Truncate(0); err != nil {
		return err
	}
	if _, err := d.walFile.Seek(0, 0); err != nil {
		return err
	}

	// Clear memory
	d.mem.Clear()

	fmt.Println("Flush complete. WAL cleared.")
	return nil
}

func (d *DB) Close() error {
	for _, reader := range d.sstables {
		reader.File.Close()
	}
	return d.walFile.Close() 
}
