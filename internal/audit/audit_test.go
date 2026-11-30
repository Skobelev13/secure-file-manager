package audit

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	event  Event
	called bool
	err    error
}

func (f *fakeRepository) Save(
	ctx context.Context,
	event Event,
) error {
	f.event = event
	f.called = true
	return f.err
}

func TestLogSavesEvent(t *testing.T) {
	repo := &fakeRepository{}

	service := NewService(repo)

	event := Event{
		ActorUsername: "maksim",
		Action:        "file_upload",
		Details: map[string]any{
			"filename": "test.txt",
		},
	}

	err := service.Log(context.Background(), event)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.called {
		t.Fatal("expected repository to be called")
	}

	if repo.event.Action != "file_upload" {
		t.Errorf("unexpected action: %s", repo.event.Action)
	}
}

func TestLogRejectsEmptyUsername(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	event := Event{
		Action: "file_upload",
	}

	err := service.Log(context.Background(), event)

	if err == nil {
		t.Fatal("expected error for empty username")
	}

	if repo.called {
		t.Fatal("repository should not be called")
	}
}

func TestLogRejectsEmptyAction(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	event := Event{
		ActorUsername: "maksim",
	}

	err := service.Log(context.Background(), event)

	if err == nil {
		t.Fatal("expected error for empty action")
	}
}

func TestLogReturnsRepositoryError(t *testing.T) {
	expectedErr := errors.New("database error")

	repo := &fakeRepository{
		err: expectedErr,
	}

	service := NewService(repo)

	event := Event{
		ActorUsername: "maksim",
		Action:        "file_upload",
	}

	err := service.Log(context.Background(), event)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected wrapped database error, got: %v", err)
	}
}
func TestLogRejectsEmptyActionWithoutCallingRepository(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	event := Event{
		ActorUsername: "maksim",
		Action:        "   ",
	}

	err := service.Log(context.Background(), event)

	if err == nil {
		t.Fatal("expected error for empty action")
	}

	if repo.called {
		t.Fatal("repository should not be called")
	}
}

func TestLogRejectsNilRepository(t *testing.T) {
	service := NewService(nil)

	event := Event{
		ActorUsername: "maksim",
		Action:        "file_upload",
	}

	err := service.Log(context.Background(), event)

	if err == nil {
		t.Fatal("expected error for nil repository")
	}
}
