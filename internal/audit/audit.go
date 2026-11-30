package audit

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Event описывает действие пользователя.
type Event struct {
	UserID        *int64
	ActorUsername string
	Action        string
	FileID        *int64
	Details       map[string]any
}

// EventRepository описывает работу с журналом операций.
type EventRepository interface {
	Save(ctx context.Context, event Event) error
}

// Service реализует работу с аудитом.
type Service struct {
	repo EventRepository
}

// NewService создаёт сервис аудита.
func NewService(repo EventRepository) *Service {
	return &Service{repo: repo}
}

// Log записывает действие пользователя.
func (s *Service) Log(ctx context.Context, event Event) error {
	if s.repo == nil {
		return errors.New("audit repository is nil")
	}

	if strings.TrimSpace(event.ActorUsername) == "" {
		return errors.New("actor username is required")
	}

	if strings.TrimSpace(event.Action) == "" {
		return errors.New("action is required")
	}

	if err := s.repo.Save(ctx, event); err != nil {
		return fmt.Errorf("log audit event: %w", err)
	}

	return nil
}
