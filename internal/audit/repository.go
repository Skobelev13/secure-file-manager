package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository работает с журналом операций PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository создаёт репозиторий аудита.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// Save сохраняет действие пользователя в базе данных.
func (r *PostgresRepository) Save(
	ctx context.Context,
	event Event,
) error {

	if r == nil || r.pool == nil {
		return fmt.Errorf("database pool is nil")
	}

	details := event.Details
	if details == nil {
		details = map[string]any{}
	}

	jsonDetails, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("marshal audit details: %w", err)
	}

	query := `
		INSERT INTO operations (
			user_id,
			actor_username,
			action,
			file_id,
			details
		)
		VALUES ($1, $2, $3, $4, $5::jsonb)
	`

	_, err = r.pool.Exec(
		ctx,
		query,
		event.UserID,
		event.ActorUsername,
		event.Action,
		event.FileID,
		string(jsonDetails),
	)

	if err != nil {
		return fmt.Errorf("save audit event: %w", err)
	}

	return nil
}
