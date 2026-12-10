package jobs

import (
	"context"
	"errors"
	"testing"
)

func TestMutationNilRepositoryResult(t *testing.T) {
	for _, operation := range []string{"update", "status"} {
		t.Run(operation, func(t *testing.T) {
			repo := &MockRepository{
				GetByIDFunc: func(context.Context, uint) (*Job, error) {
					return nil, nil
				},
				UpdateFunc: func(context.Context, *Job) error {
					t.Fatal("nil result reached persistence")
					return nil
				},
			}

			service := NewService(repo, nil, nil)

			var job *Job
			var err error

			if operation == "update" {
				job, err = service.Update(
					context.Background(), 12, 5, "client",
					UpdateJobRequest{},
				)
			} else {
				job, err = service.ChangeStatus(
					context.Background(), 12, 5, "client", "open",
				)
			}

			if job != nil || !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected nil and forbidden, got %v, %v", job, err)
			}
		})
	}
}
