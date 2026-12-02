package singleinstance

import (
	"errors"
	"net"
	"testing"
	"time"
)

func TestAcquire_Success(t *testing.T) {
	release, _, err := Acquire()
	if err != nil {
		t.Fatalf("Acquire() failed on first call: %v", err)
	}
	defer release()
}

func TestAcquire_DoubleAcquireFails(t *testing.T) {
	release, _, err := Acquire()
	if err != nil {
		t.Fatalf("first Acquire() failed: %v", err)
	}
	defer release()

	_, _, err2 := Acquire()
	if !errors.Is(err2, ErrAlreadyRunning) {
		t.Errorf("second Acquire() = %v, want ErrAlreadyRunning", err2)
	}
}

func TestAcquire_ReleaseThenReacquire(t *testing.T) {
	release, _, err := Acquire()
	if err != nil {
		t.Fatal(err)
	}
	release()

	release2, _, err2 := Acquire()
	if err2 != nil {
		t.Fatalf("re-acquire after release failed: %v", err2)
	}
	defer release2()
}

func TestAcquire_SecondLaunchActivatesFirst(t *testing.T) {
	release, activations, err := Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if _, _, err = Acquire(); err == nil {
		t.Fatal("second Acquire() should fail while first is held")
	}
	select {
	case <-activations:
	case <-time.After(2 * time.Second):
		t.Fatal("running instance was not activated by the second launch")
	}
}

func TestAcquire_StrayConnectionDoesNotActivate(t *testing.T) {
	release, activations, err := Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	conn, err := net.Dial("tcp", lock_addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
	conn.Close()

	select {
	case <-activations:
		t.Error("an unrelated connection must not activate the instance")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestAcquire_ReleaseClosesActivations(t *testing.T) {
	release, activations, err := Acquire()
	if err != nil {
		t.Fatal(err)
	}
	release()
	select {
	case _, open := <-activations:
		if open {
			t.Error("expected channel to be closed, got a value")
		}
	case <-time.After(2 * time.Second):
		t.Error("activations channel was not closed on release")
	}
}
