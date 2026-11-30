package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestFileRepositoryCRUD(t *testing.T) {
	ctx := context.Background()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL is not set")
	}

	pool, err := NewPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	username := fmt.Sprintf(
		"file_test_%d",
		time.Now().UnixNano(),
	)

	var ownerID int64

	err = pool.QueryRow(
		ctx,
		`INSERT INTO users (username, password_hash)
		 VALUES ($1, $2)
		 RETURNING id`,
		username,
		"test-hash",
	).Scan(&ownerID)

	if err != nil {
		t.Fatal(err)
	}

	defer pool.Exec(
		context.Background(),
		"DELETE FROM users WHERE id = $1",
		ownerID,
	)

	repo := NewFileRepository(pool)

	// 1. Создаём запись о файле.
	file, err := repo.CreateFile(
		ctx,
		ownerID,
		"report.txt",
		"storage/report.txt",
		1024,
		"text/plain",
		"",
	)

	if err != nil {
		t.Fatalf("create file: %v", err)
	}

	if file.ID == 0 {
		t.Fatal("file ID was not generated")
	}

	if file.FileName != "report.txt" {
		t.Fatal("incorrect file name")
	}

	// 2. Получаем файл по ID.
	found, err := repo.GetFileByID(
		ctx,
		ownerID,
		file.ID,
	)

	if err != nil {
		t.Fatalf("get file: %v", err)
	}

	if found.FileName != file.FileName {
		t.Fatal("incorrect retrieved file")
	}

	// 3. Обновляем метаданные после редактирования содержимого.
	updated, err := repo.UpdateFileContentMetadata(
		ctx,
		ownerID,
		file.ID,
		2048,
		"text/plain",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	)
	if err != nil {
		t.Fatalf("update file metadata: %v", err)
	}
	if updated.SizeBytes != 2048 || updated.MimeType != "text/plain" {
		t.Fatalf("incorrect updated metadata: %+v", updated)
	}

	// 4. Получаем список файлов пользователя.
	files, err := repo.ListFilesByOwner(ctx, ownerID)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}

	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}

	// 5. Проверяем защиту от доступа к чужому файлу.
	_, err = repo.GetFileByID(
		ctx,
		ownerID+1,
		file.ID,
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Fatal("access to another user's file was not blocked")
	}

	// 6. Проверяем защиту при удалении.
	err = repo.DeleteFileByID(
		ctx,
		ownerID+1,
		file.ID,
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Fatal("deletion of another user's file was not blocked")
	}

	// 7. Удаляем файл.
	err = repo.DeleteFileByID(
		ctx,
		ownerID,
		file.ID,
	)

	if err != nil {
		t.Fatalf("delete file: %v", err)
	}

	// 8. Проверяем, что запись действительно удалена.
	_, err = repo.GetFileByID(
		ctx,
		ownerID,
		file.ID,
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Fatal("file was not deleted")
	}
}
