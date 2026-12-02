package singleinstance

import (
	"bufio"
	"errors"
	"net"
	"time"
)

// lock_addr is an arbitrary local TCP address used as a single-instance lock.
// Port 47293 is unregistered and unlikely to conflict.
const lock_addr = "127.0.0.1:47293"

const activate_msg = "ymm-activate\n"

// ErrAlreadyRunning is returned by Acquire when another instance holds the lock.
var ErrAlreadyRunning = errors.New("ymm is already running")

// Acquire tries to bind the lock address. While the lock is held, each later
// launch sends a value on the returned channel so the running instance can
// bring itself forward; the channel closes on release. If another instance
// already holds the lock, it is asked to come forward and ErrAlreadyRunning
// is returned.
func Acquire() (func(), <-chan struct{}, error) {
	ln, err := net.Listen("tcp", lock_addr)
	if err != nil {
		activate_running_instance()
		return nil, nil, ErrAlreadyRunning
	}

	activations := make(chan struct{}, 1)
	go func() {
		defer close(activations)
		for {
			conn, accept_err := ln.Accept()
			if accept_err != nil {
				return
			}
			if is_activation(conn) {
				select {
				case activations <- struct{}{}:
				default:
				}
			}
		}
	}()
	return func() { ln.Close() }, activations, nil
}

func is_activation(conn net.Conn) bool {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && line == activate_msg
}

func activate_running_instance() {
	conn, err := net.DialTimeout("tcp", lock_addr, time.Second)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
	_, _ = conn.Write([]byte(activate_msg))
}
