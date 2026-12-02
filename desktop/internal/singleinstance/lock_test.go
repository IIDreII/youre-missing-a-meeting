package singleinstance

import (
	"errors"
	"testing"
)

func TestAcquire_Success(t *testing.T) {
	release, err := Acquire(t.TempDir())
	if err != nil {
		t.Fatalf("Acquire() failed on first call: %v", err)
	}
	defer release()
}

func TestAcquire_DoubleAcquireFails(t *testing.T) {
	dir := t.TempDir()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatalf("first Acquire() failed: %v", err)
	}
	defer release()

	_, err2 := Acquire(dir)
	if !errors.Is(err2, ErrAlreadyRunning) {
		t.Errorf("second Acquire() should report ErrAlreadyRunning, got %v", err2)
	}
}

func TestAcquire_ReleaseThenReacquire(t *testing.T) {
	dir := t.TempDir()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	release()

	release2, err2 := Acquire(dir)
	if err2 != nil {
		t.Fatalf("re-acquire after release failed: %v", err2)
	}
	defer release2()
}
