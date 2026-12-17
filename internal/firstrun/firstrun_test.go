package firstrun

import (
	"context"
	"testing"
)

func TestRegistry_StepsReturnsInRegistrationOrder(t *testing.T) {
	r := NewRegistry()
	r.Register(Step{ID: "a", Title: "A"})
	r.Register(Step{ID: "b", Title: "B"})
	r.Register(Step{ID: "c", Title: "C"})

	steps := r.Steps()
	if len(steps) != 3 {
		t.Fatalf("Steps() returned %d steps, want 3", len(steps))
	}
	for i, want := range []string{"a", "b", "c"} {
		if steps[i].ID != want {
			t.Errorf("Steps()[%d].ID = %q, want %q", i, steps[i].ID, want)
		}
	}
}

func TestRegistry_StepsReturnsACopy(t *testing.T) {
	r := NewRegistry()
	r.Register(Step{ID: "a"})

	steps := r.Steps()
	steps[0].ID = "mutated"

	fresh := r.Steps()
	if fresh[0].ID != "a" {
		t.Errorf("mutating a previous Steps() call's slice affected the registry: got %q, want %q", fresh[0].ID, "a")
	}
}

func TestStep_CompletedCallback(t *testing.T) {
	r := NewRegistry()
	completed := false
	r.Register(Step{
		ID: "a",
		Completed: func(ctx context.Context) (bool, error) {
			return completed, nil
		},
	})

	got, err := r.Steps()[0].Completed(context.Background())
	if err != nil {
		t.Fatalf("Completed() returned error: %v", err)
	}
	if got {
		t.Error("Completed() = true, want false before the underlying condition changes")
	}

	completed = true
	got, err = r.Steps()[0].Completed(context.Background())
	if err != nil {
		t.Fatalf("Completed() returned error: %v", err)
	}
	if !got {
		t.Error("Completed() = false, want true after the underlying condition changed -- it should be computed live, not cached")
	}
}
