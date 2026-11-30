package archive

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateZIPAndExtractZIP(t *testing.T) {
	sourceDir := t.TempDir()

	// Создаем тестовый файл.
	content := []byte("Hello secure file manager")

	err := os.WriteFile(
		filepath.Join(sourceDir, "test.txt"),
		content,
		0644,
	)
	if err != nil {
		t.Fatal(err)
	}

	// Создаем вложенную директорию.
	nestedDir := filepath.Join(sourceDir, "nested")

	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(nestedDir, "data.txt"),
		content,
		0644,
	); err != nil {
		t.Fatal(err)
	}

	// Создаем ZIP.
	zipPath := filepath.Join(t.TempDir(), "test.zip")

	if err := CreateZIP(sourceDir, zipPath); err != nil {
		t.Fatalf("CreateZIP failed: %v", err)
	}

	// Извлекаем ZIP.
	destDir := filepath.Join(t.TempDir(), "extracted")

	if err := ExtractZIP(zipPath, destDir); err != nil {
		t.Fatalf("ExtractZIP failed: %v", err)
	}

	// Проверяем содержимое.
	extracted, err := os.ReadFile(
		filepath.Join(destDir, "test.txt"),
	)
	if err != nil {
		t.Fatal(err)
	}

	if string(extracted) != string(content) {
		t.Fatal("file content does not match")
	}

	// Проверяем вложенный файл.
	extractedNested, err := os.ReadFile(
		filepath.Join(destDir, "nested", "data.txt"),
	)
	if err != nil {
		t.Fatal(err)
	}

	if string(extractedNested) != string(content) {
		t.Fatal("nested file content does not match")
	}
}

func TestExtractZIPRejectsZipSlip(t *testing.T) {
	tempDir := t.TempDir()

	zipPath := filepath.Join(tempDir, "malicious.zip")

	// Создаем ZIP с опасным путем.
	file, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}

	writer := zip.NewWriter(file)

	entry, err := writer.Create("../outside.txt")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := entry.Write([]byte("malicious data")); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	destDir := filepath.Join(tempDir, "extracted")

	// Извлечение должно завершиться ошибкой.
	err = ExtractZIP(zipPath, destDir)

	if err == nil {
		t.Fatal("expected Zip Slip protection error")
	}

	// Проверяем, что файл за пределами директории не создан.
	outsideFile := filepath.Join(tempDir, "outside.txt")

	if _, err := os.Stat(outsideFile); !os.IsNotExist(err) {
		t.Fatal("Zip Slip vulnerability detected: outside file created")
	}
}

func TestExtractZIPDoesNotOverwriteExistingFile(t *testing.T) {
	tempDir := t.TempDir()

	zipPath := filepath.Join(tempDir, "test.zip")

	file, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}

	writer := zip.NewWriter(file)

	entry, err := writer.Create("test.txt")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := entry.Write([]byte("new content")); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	destDir := filepath.Join(tempDir, "extracted")

	if err := os.MkdirAll(destDir, 0755); err != nil {
		t.Fatal(err)
	}

	existingFile := filepath.Join(destDir, "test.txt")

	if err := os.WriteFile(
		existingFile,
		[]byte("original content"),
		0644,
	); err != nil {
		t.Fatal(err)
	}

	// Ожидаем ошибку при попытке перезаписи.
	err = ExtractZIP(zipPath, destDir)

	if err == nil {
		t.Fatal("expected error when overwriting existing file")
	}

	// Проверяем, что исходное содержимое сохранилось.
	content, err := os.ReadFile(existingFile)
	if err != nil {
		t.Fatal(err)
	}

	if string(content) != "original content" {
		t.Fatal("existing file was modified")
	}
}

func TestExtractZIPRejectsTooManyEntries(t *testing.T) {
	tempDir := t.TempDir()
	zipPath := filepath.Join(tempDir, "many-files.zip")

	file, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for i := 0; i <= maxArchiveEntries; i++ {
		entry, err := writer.Create(fmt.Sprintf("file-%d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	err = ExtractZIP(zipPath, filepath.Join(tempDir, "out"))
	if err == nil {
		t.Fatal("expected archive entry limit error")
	}
}
