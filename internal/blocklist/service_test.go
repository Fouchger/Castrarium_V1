package blocklist

import (
	"context"
	"errors"
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

// A permission check must happen before any repository access, so a Service with nil
// repositories is safe to exercise here -- these tests only ever take the permission-denied
// early return.

func TestService_Block_PermissionDenied(t *testing.T) {
	svc := NewService(nil, nil)
	requester := &db.User{ID: 1, Permissions: 0}

	if _, err := svc.Block(context.Background(), requester, 42, db.MediaTypeMovie, nil); !errors.Is(err, ErrPermissionDenied) {
		t.Errorf("Block() error = %v, want ErrPermissionDenied", err)
	}
}

func TestService_Unblock_PermissionDenied(t *testing.T) {
	svc := NewService(nil, nil)
	requester := &db.User{ID: 1, Permissions: int64(auth.PermissionViewBlocklist)}

	if err := svc.Unblock(context.Background(), requester, 42, db.MediaTypeMovie); !errors.Is(err, ErrPermissionDenied) {
		t.Errorf("Unblock() error = %v, want ErrPermissionDenied (ViewBlocklist alone isn't enough to unblock)", err)
	}
}

func TestService_List_PermissionDenied(t *testing.T) {
	svc := NewService(nil, nil)
	requester := &db.User{ID: 1, Permissions: 0}

	if _, err := svc.List(context.Background(), requester); !errors.Is(err, ErrPermissionDenied) {
		t.Errorf("List() error = %v, want ErrPermissionDenied", err)
	}
}
