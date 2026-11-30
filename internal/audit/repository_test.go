package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"secure-file-manager/internal/database"
)

func TestPostgresRepositorySave(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	pool, err := database.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	actor := fmt.Sprintf(
		"test_audit_%d",
		time.Now().UnixNano(),
	)

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		_, _ = pool.Exec(
			cleanupCtx,
			"DELETE FROM operations WHERE actor_username = $1",
			actor,
		)
	}()

	repo := NewPostgresRepository(pool)

	event := Event{
		ActorUsername: actor,
		Action:        "file_upload",
		Details: map[string]any{
			"filename": "test.txt",
			"size":     123,
		},
	}

	// Проверяем запись события.
	err = repo.Save(ctx, event)
	if err != nil {
		t.Fatalf("failed to save event: %v", err)
	}

	// Читаем сохранённую запись из PostgreSQL.
	var (
		gotActor   string
		gotAction  string
		rawDetails []byte
		userIsNull bool
		fileIsNull bool
	)

	err = pool.QueryRow(
		ctx,
		`
		SELECT
			actor_username,
			action,
			details,
			user_id IS NULL,
			file_id IS NULL
		FROM operations
		WHERE actor_username = $1
		`,
		actor,
	).Scan(
		&gotActor,
		&gotAction,
		&rawDetails,
		&userIsNull,
		&fileIsNull,
	)

	if err != nil {
		t.Fatalf("failed to read event: %v", err)
	}

	if gotActor != actor {
		t.Fatal("incorrect actor username")
	}

	if gotAction != "file_upload" {
		t.Fatal("incorrect action")
	}

	// Проверяем JSONB.
	var details map[string]any

	if err := json.Unmarshal(rawDetails, &details); err != nil {
		t.Fatalf("invalid JSON details: %v", err)
	}

	if details["filename"] != "test.txt" {
		t.Fatal("incorrect filename in JSONB")
	}

	if details["size"] != float64(123) {
		t.Fatal("incorrect file size in JSONB")
	}

	// Проверяем NULL в user_id и file_id.
	if !userIsNull || !fileIsNull {
		t.Fatal("expected NULL user_id and file_id")
	}
}
