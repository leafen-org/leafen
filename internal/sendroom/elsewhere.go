//go:build !darwin

package sendroom

import (
	"math"
	"syscall"
	"time"
)

// What is only for one system is nothing on the others (system_darwin.go,
// neighbors_darwin.go).

const (
	crumb   = 0
	glance  = time.Duration(0)
	glances = 0
)

// before is what one of Dial's does before it connects.
var before func(network, address string, raw syscall.RawConn) error

// over is that the other end is gone, where a failure said once says it no
// more.
func over(uintptr) bool { return false }

type neighbor struct{}

func (*conn) meet()                {}
func (*conn) stays() bool          { return false }
func (*conn) unread(uintptr) int64 { return 0 }
func (*conn) doubt() int64         { return 0 }

func (*room) ask(time.Time, bool) {}

func mostHere() int64 { return math.MaxInt64 }
