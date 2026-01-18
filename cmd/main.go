package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"walrus/internal/engine"
)

func main() {
	// Используем текущую папку
	db, err := engine.Open("./storage/")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	fmt.Println("🚀 WalrusDB Started")

	// Генерируем "тяжелые" данные для быстрого переполнения
	payload := strings.Repeat("X", 1024) // 1 КБ

	// Генерируем уникальные ключи при каждом запуске
	startID := int(time.Now().UnixNano() % 100000)

	for i := 0; i < 1500; i++ {
		key := fmt.Sprintf("key_%d", startID+i)
		err := db.Set(key, []byte(payload))
		if err != nil {
			log.Fatal(err)
		}

		if i%200 == 0 {
			fmt.Printf("... inserted %d keys\n", i)
		}
	}

	fmt.Println("🏁 Done.")
}
