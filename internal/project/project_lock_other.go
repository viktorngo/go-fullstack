//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !windows

package project

import (
	"errors"
	"os"
	"runtime"
)

func tryProjectLock(*os.File) error {
	return errors.New("project locking is unsupported on " + runtime.GOOS)
}
