package grabber

import (
	"context"
	"testing"
	"time"
)

// Cross-seed injects nothing until it compares files (#758).
func TestCrossSeedScanIsOff(t *testing.T) {
	done := make(chan struct{})
	go func() {
		(&App{}).StartCrossSeedScan(context.Background())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the cross-seed scan is running")
	}
}
