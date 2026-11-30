package filesystem

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Проверяем создание, запись, чтение и удаление файла.
func TestFileManagerReadWriteDelete(t *testing.T) {
	fm, err := NewFileManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()

	content := []byte("Hello, secure file manager!")

	// Записываем файл.
	if err := fm.WriteFile("test.txt", content); err != nil {
		t.Fatal(err)
	}

	// Читаем файл.
	got, err := fm.ReadFile("test.txt")
	if err != nil {
		t.Fatal(err)
	}

	// Сравниваем содержимое.
	if !bytes.Equal(got, content) {
		t.Fatal("file content does not match")
	}

	// Удаляем файл.
	if err := fm.DeleteFile("test.txt"); err != nil {
		t.Fatal(err)
	}

	// Проверяем, что файл действительно удалён.
	if _, err := fm.ReadFile("test.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("file was not deleted")
	}
}

// Проверяем защиту от небезопасных путей.
func TestFileManagerRejectsUnsafePaths(t *testing.T) {
	fm, err := NewFileManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()

	paths := []string{
		"../outside.txt",
		"../../etc/passwd",
		"/tmp/outside.txt",
		".",
		"",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			// Проверяем чтение.
			if _, err := fm.ReadFile(path); err == nil {
				t.Errorf("ReadFile accepted unsafe path: %q", path)
			}

			// Проверяем запись.
			if err := fm.WriteFile(path, []byte("hack")); err == nil {
				t.Errorf("WriteFile accepted unsafe path: %q", path)
			}

			// Проверяем удаление.
			if err := fm.DeleteFile(path); err == nil {
				t.Errorf("DeleteFile accepted unsafe path: %q", path)
			}
		})
	}
}

// Проверяем, что удаление директории запрещено.
func TestDeleteDirectoryRejected(t *testing.T) {
	rootDir := t.TempDir()

	fm, err := NewFileManager(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()

	dir := filepath.Join(rootDir, "folder")

	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}

	if err := fm.DeleteFile("folder"); err == nil {
		t.Fatal("expected error when deleting directory")
	}
}

// Проверяем защиту от выхода за пределы root через symlink.
func TestFileManagerRejectsSymlinkEscape(t *testing.T) {
	rootDir := t.TempDir()
	outsideDir := t.TempDir()

	outsideFile := filepath.Join(outsideDir, "secret.txt")
	original := []byte("secret data")

	if err := os.WriteFile(outsideFile, original, 0600); err != nil {
		t.Fatal(err)
	}

	// Создаём символическую ссылку на внешний файл.
	link := filepath.Join(rootDir, "outside-link.txt")

	if err := os.Symlink(outsideFile, link); err != nil {
		t.Skipf("symlink is unavailable: %v", err)
	}

	fm, err := NewFileManager(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()

	// Проверяем чтение через ссылку.
	if _, err := fm.ReadFile("outside-link.txt"); err == nil {
		t.Fatal("ReadFile followed symlink outside root")
	}

	// Проверяем запись через ссылку.
	if err := fm.WriteFile(
		"outside-link.txt",
		[]byte("hacked"),
	); err == nil {
		t.Fatal("WriteFile followed symlink outside root")
	}

	// Проверяем удаление через ссылку.
	if err := fm.DeleteFile("outside-link.txt"); err == nil {
		t.Fatal("DeleteFile followed symlink outside root")
	}

	// Проверяем, что внешний файл не изменился.
	got, err := os.ReadFile(outsideFile)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, original) {
		t.Fatal("outside file was modified")
	}

	// Проверяем, что сама ссылка осталась на месте.
	if _, err := os.Lstat(link); err != nil {
		t.Fatal("symlink was unexpectedly deleted")
	}
}
