package singleinstance

import (
	"fmt"
	"net"
)

// lock_addr is an arbitrary local TCP address used as a single-instance lock.
// Port 47293 is unregistered and unlikely to conflict.
const lock_addr = "127.0.0.1:47293"

// Acquire tries to bind the lock address. If another instance already holds
// it, an error is returned. The returned func closes the listener.
func Acquire() (func(), error) {
	ln, err := net.Listen("tcp", lock_addr)
	if err != nil {
		return nil, fmt.Errorf("ymm is already running")
	}
	return func() { ln.Close() }, nil
}
