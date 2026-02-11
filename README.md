# WalrusDB

WalrusDB is a high-performance embedded Key-Value database written in Go. It utilizes the **Log-Structured Merge-tree (LSM Tree)** architecture to provide efficient write throughput and reliable data storage.

## Features

* **In-Memory Storage:** Fast read/write operations using an in-memory MemTable.
* **Persistence:** A Write-Ahead Log (WAL) ensures data durability and recovery in case of crashes.
* **LSM Engine:** Automatic flushing of in-memory data to disk as **SSTables** (Sorted String Tables) when the memory limit is reached.
* **Read Optimization:**
    * **Bloom Filters:** Instantly determine if a key is absent in an SSTable, significantly reducing unnecessary disk I/O.
    * **Sparse Index:** Efficient lookup of data offsets within files.
* **Thread Safety:** Fully thread-safe operations supporting concurrent access.

## Project Structure

* `cmd/` — Application entry point.
* `internal/engine/` — Core database logic (orchestrator connecting MemTable, WAL, and SSTables).
* `internal/memtable/` — In-memory data structure implementation.
* `internal/wal/` — Write-Ahead Log implementation.
* `internal/sstable/` — Disk storage logic (writing .wdb files, indexing, bloom filters).

## Usage

Here is a simple example of how to use WalrusDB in your Go code:

```go
package main

import (
    "fmt"
    "log"
    "walrus/internal/engine"
)

func main() {
    // 1. Open the database (specify the directory for data files)
    db, err := engine.Open("./data")
    if err != nil {
        log.Fatal(err)
    }
    defer db.Close()

    // 2. Write data
    err = db.Set("username", []byte("admin"))
    if err != nil {
        log.Fatal(err)
    }

    // 3. Read data
    val, err := db.Get("username")
    if err != nil {
        log.Fatal(err)
    }
    
    if val != nil {
        fmt.Printf("Found value: %s\n", string(val))
    } else {
        fmt.Println("Key not found")
    }
}

```

## How It Works

### Write Path

1. Data is appended to the **WAL** (file `wal.log`) for durability.
2. Data is inserted into the **MemTable** (in-memory hash map).
3. When the MemTable reaches its size limit (default 1MB), it is flushed to disk as a new **.wdb** file (SSTable).
4. The WAL is truncated/cleared.

### Read Path

1. The system searches for the key in the **MemTable**.
2. If not found, it searches through **SSTables** (from newest to oldest):
* Checks the **Bloom Filter** (is the key potentially in this file?).
* If the filter returns true, it looks up the offset in the **Index**.
* Reads the value from the disk.



## Running

```bash
go run ./cmd/main.go

```