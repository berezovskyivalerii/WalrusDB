package engine

import (
	"fmt"
	"os"
	"strings"

	"walrus/internal/memtable"
	"walrus/internal/sstable"
	"walrus/internal/wal"
)

// Лимит памяти (1 МБ для теста)
const MemTableLimit = 1 * 1024 * 1024

type DB struct {
	mem     *memtable.MemTable
	walFile *os.File
	dir     string
	nextID  int
}

func Open(dir string) (*DB, error) {
	// 1. Открываем/Создаем WAL
	walPath := dir + "/wal.log"
	f, err := os.OpenFile(walPath, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, err
	}

	// 2. Восстанавливаем данные из WAL
	data, err := wal.Recover(f)
	if err != nil {
		return nil, err
	}

	mt := memtable.New()
	for k, v := range data {
		mt.Set(k, v)
	}

	// 3. Определяем ID для следующей SSTable
	files, _ := os.ReadDir(dir)
	maxID := 0
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".wdb") {
			var id int
			fmt.Sscanf(file.Name(), "%d.wdb", &id)
			if id > maxID {
				maxID = id
			}
		}
	}

	return &DB{
		mem:     mt,
		walFile: f,
		dir:     dir,
		nextID:  maxID + 1,
	}, nil
}

func (d *DB) Set(key string, value []byte) error {
	// 1. Пишем в WAL
	if err := wal.Write(d.walFile, []byte(key), value); err != nil {
		return err
	}

	// 2. Пишем в память
	d.mem.Set(key, value)

	// 3. Проверяем переполнение
	if d.mem.Size() > MemTableLimit {
		fmt.Println("⚠️  MemTable limit reached. Flushing to Disk...")
		return d.Flush()
	}

	return nil
}

func (d *DB) Get(key string) ([]byte, bool) {
	// Пока ищем только в памяти.
	// (Поиск в SSTable - это следующий шаг развития проекта)
	return d.mem.Get(key)
}

func (d *DB) Flush() error {
	// Сбрасываем данные в файл SSTable
	err := sstable.Flush(d.mem.DataMap(), d.dir, d.nextID)
	if err != nil {
		return err
	}

	d.nextID++

	// Очищаем WAL
	if err := d.walFile.Truncate(0); err != nil {
		return err
	}
	if _, err := d.walFile.Seek(0, 0); err != nil {
		return err
	}

	// Очищаем память
	d.mem.Clear()

	fmt.Println("✅  Flush complete. WAL cleared.")
	return nil
}

func (d *DB) Close() error {
	return d.walFile.Close()
}
