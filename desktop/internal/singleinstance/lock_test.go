package singleinstance

import (
	"testing"
)

func TestAcquire_Success(t *testing.T) {
	release, err := Acquire()
	if err != nil {
		t.Fatalf("Acquire() failed on first call: %v", err)
	}
	defer release()
}

func TestAcquire_DoubleAcquireFails(t *testing.T) {
	release, err := Acquire()
	if err != nil {
		t.Fatalf("first Acquire() failed: %v", err)
	}
	defer release()

	_, err2 := Acquire()
	if err2 == nil {
		t.Error("second Acquire() should fail while first is held")
	}
}

func TestAcquire_ReleaseThenReacquire(t *testing.T) {
	release, err := Acquire()
	if err != nil {
		t.Fatal(err)
	}
	release()

	release2, err2 := Acquire()
	if err2 != nil {
		t.Fatalf("re-acquire after release failed: %v", err2)
	}
	defer release2()
}
