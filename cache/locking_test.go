package cache

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSameDeviceSerialization(t *testing.T) {
	locker := newStripedLocker()

	var wg sync.WaitGroup
	var active atomic.Int32
	var violations atomic.Int32

	for i := 0; i < 1000; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			release, err := locker.acquire(
				context.Background(),
				"device-01",
			)

			if err != nil {
				t.Error(err)
				return
			}

			defer release()

			if active.Add(1) != 1 {
				violations.Add(1)
			}

			active.Add(-1)
		}()
	}

	wg.Wait()

	if violations.Load() != 0 {
		t.Fatal("concurrent access detected")
	}

	t.Log("1000 concurrent jobs serialized")
}

func TestDifferentDevices(t *testing.T) {
	locker := newStripedLocker()

	first := "device-01"
	second := ""

	for i := 0; i < 1000; i++ {
		candidate := fmt.Sprintf("device-%d", i)

		if locker.index(candidate) != locker.index(first) {
			second = candidate
			break
		}
	}

	if second == "" {
		t.Fatal("different stripe not found")
	}

	releaseFirst, err := locker.acquire(
		context.Background(),
		first,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer releaseFirst()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Second,
	)
	defer cancel()

	releaseSecond, err := locker.acquire(
		ctx,
		second,
	)

	if err != nil {
		t.Fatal("independent device blocked:", err)
	}

	defer releaseSecond()

	t.Log("different stripes work independently")
}

func TestLockCancellation(t *testing.T) {
	locker := newStripedLocker()

	release, err := locker.acquire(
		context.Background(),
		"device-01",
	)

	if err != nil {
		t.Fatal(err)
	}

	defer release()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		20*time.Millisecond,
	)
	defer cancel()

	_, err = locker.acquire(
		ctx,
		"device-01",
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	t.Log("lock waiting respects context timeout")
}
