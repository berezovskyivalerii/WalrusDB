package memtable

import (
	"sync"
)

type MemTable struct {
	data         map[string][]byte
	sync.RWMutex     
	sizeBytes    int 
}

func New() *MemTable {
	return &MemTable{
		data: make(map[string][]byte),
	}
}

func (m *MemTable) Set(key string, value []byte) {
	m.Lock()
	defer m.Unlock()
	valueExisting, ok := m.data[key]

	if ok {
		m.sizeBytes += len(value) - len(valueExisting)
	} else {
  	m.sizeBytes += len(key) + len(value)
	}
	m.data[key] = value
}

func (m *MemTable) Get(key string) ([]byte, bool) {
	m.RLock()
	defer m.RUnlock()
	val, ok := m.data[key]
	return val, ok
}

func (m *MemTable) Size() int {
	m.RLock()
	defer m.RUnlock()
	return m.sizeBytes
}

func (m *MemTable) Clear() {
	m.Lock()
	defer m.Unlock()
	m.data = make(map[string][]byte)
	m.sizeBytes = 0
}

func (m *MemTable) DataMap() map[string][]byte {
	m.RLock()
	defer m.RUnlock()

	snapshot := make(map[string][]byte, len(m.data))
	for k, v := range m.data {
		snapshot[k] = v
	}
	return snapshot
}
