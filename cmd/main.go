package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"walrus/internal/engine"
)

func main() {
	cleanUp("./storage/")

	// 1. ОТКРЫТИЕ БД
	db, err := engine.Open("./storage/")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	fmt.Println("🚀 WalrusDB Started")

	// 2. ПОДГОТОВКА ТЕСТОВОГО КЛЮЧА
	targetKey := "secret_user"
	targetValue := "I_AM_PERSISTENT_DATA"

	if err := db.Set(targetKey, []byte(targetValue)); err != nil {
		log.Fatal(err)
	}

	// 3. ВЫТЕСНЕНИЕ (FLUSH)
	fmt.Println("🌊 Flooding memory to trigger Flush...")

	payload := strings.Repeat("D", 1024) // 1 КБ данных
	for i := 0; i < 1200; i++ {          // 1200 * 1 КБ = ~1.2 МБ
		k := fmt.Sprintf("dummy_key_%d", i)
		if err := db.Set(k, []byte(payload)); err != nil {
			log.Fatal(err)
		}
	}

	// В этот момент в консоли должно появиться сообщение "MemTable limit reached..."
	// MemTable очистилась. Наш targetKey теперь живет ТОЛЬКО на диске.

	fmt.Println("⏸  Data flushed. Reading back target key...")

	// 4. ПРОВЕРКА (READ)
	// Читаем targetKey. Если код SSTable работает верно, он найдет его на диске.
	val, err := db.Get(targetKey)

	// Шаг 4.1: Проверяем технические ошибки (диск, права доступа и т.д.)
	if err != nil {
		log.Fatalf("❌ Disk error: %v", err)
	}

	// Шаг 4.2: Проверяем ЛОГИЧЕСКОЕ наличие (val == nil значит "не найдено")
	if val == nil {
		fmt.Printf("❌ FAIL: Key '%s' not found! (SSTable read failed)\n", targetKey)
		return
	}

	// Шаг 4.3: Сверяем данные
	if string(val) != targetValue {
		fmt.Printf("❌ FAIL: Value mismatch! Got '%s', want '%s'\n", string(val), targetValue)
		return
	}

	// 5. ПРОВЕРКА НЕСУЩЕСТВУЮЩЕГО (Bloom Filter Test)
	fmt.Println("🔍 Checking missing key...")
	valMissing, err := db.Get("key_that_does_not_exist")
	if err != nil {
		log.Fatal(err)
	}

	// ВАЖНОЕ ИСПРАВЛЕНИЕ ЗДЕСЬ:
	// Если valMissing != nil — значит мы нашли "фантомные" данные (ошибка логики).
	// Если valMissing == nil — значит всё работает правильно.
	if valMissing != nil {
		fmt.Println("⚠️  WARNING: Found a key that shouldn't exist (Check Bloom Filter logic)")
		// Для отладки можно вывести, что мы там нашли
		fmt.Printf("   Got value length: %d bytes\n", len(valMissing))
	} else {
		fmt.Println("✅ Bloom Filter seems to work (key not found).")
	}

	fmt.Println("✅ SUCCESS! Data recovered from disk successfully.")
}

// Вспомогательная функция для удаления .wdb и .log файлов перед тестом
func cleanUp(dir string) {
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".wdb") || strings.HasSuffix(f.Name(), ".log") {
			os.Remove(filepath.Join(dir, f.Name()))
		}
	}
}
