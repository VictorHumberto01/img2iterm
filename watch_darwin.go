//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Waiting for macOS to finish writing before reading the wallpaper
const debounce = 1500 * time.Millisecond

// Open for event notifications only
const oEvtOnly = 0x8000

// Regenerates the profile when the wallpaper changes, until iTerm2 exits.
// It waits on kqueue for the folder where macOS records the wallpaper and
// for the iTerm2 process, so waiting uses no CPU
func watchWallpaper(maxDeviation float64) error {
	pid := itermPID()
	if pid == 0 {
		return errors.New("iTerm2 is not running")
	}

	kq, err := syscall.Kqueue()
	if err != nil {
		return err
	}
	defer syscall.Close(kq)

	exit := syscall.Kevent_t{Fflags: syscall.NOTE_EXIT}
	syscall.SetKevent(&exit, pid, syscall.EVFILT_PROC, syscall.EV_ADD)
	if _, err := syscall.Kevent(kq, []syscall.Kevent_t{exit}, nil, nil); err != nil {
		return fmt.Errorf("watching iTerm2: %w", err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	store := filepath.Join(home, "Library", "Application Support", "com.apple.wallpaper", "Store")
	index := filepath.Join(store, "Index.plist")

	// The folder changes when macOS replaces the index; the index itself
	// changes when it is rewritten in place. Watch both
	if fd := watchPath(kq, store); fd < 0 {
		logf("not watching %s", store)
	}
	indexFd := watchPath(kq, index)

	regenerate := func() {
		changed, err := update("", maxDeviation)
		switch {
		case err != nil:
			logf("error: %v", err)
		case changed:
			logf("updated the profile")
		}
	}
	// The wallpaper may have changed while iTerm2 was closed
	regenerate()

	events := make([]syscall.Kevent_t, 8)
	var deadline time.Time
	for {
		var timeout *syscall.Timespec
		if !deadline.IsZero() {
			ts := syscall.NsecToTimespec(max(0, time.Until(deadline).Nanoseconds()))
			timeout = &ts
		}
		n, err := syscall.Kevent(kq, nil, events, timeout)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		for _, ev := range events[:n] {
			if ev.Filter == syscall.EVFILT_PROC {
				return nil
			}
		}
		if n > 0 {
			deadline = time.Now().Add(debounce)
			continue
		}

		deadline = time.Time{}
		// The index may have been replaced. Closing the old descriptor also
		// removes its event
		if indexFd >= 0 {
			syscall.Close(indexFd)
		}
		indexFd = watchPath(kq, index)
		regenerate()
	}
}

// Registers a vnode event for the path. Returns the descriptor, or -1
func watchPath(kq int, path string) int {
	fd, err := syscall.Open(path, oEvtOnly, 0)
	if err != nil {
		return -1
	}
	ev := syscall.Kevent_t{Fflags: syscall.NOTE_WRITE | syscall.NOTE_DELETE | syscall.NOTE_RENAME | syscall.NOTE_EXTEND}
	syscall.SetKevent(&ev, fd, syscall.EVFILT_VNODE, syscall.EV_ADD|syscall.EV_CLEAR)
	if _, err := syscall.Kevent(kq, []syscall.Kevent_t{ev}, nil, nil); err != nil {
		syscall.Close(fd)
		return -1
	}
	return fd
}

// The iTerm2 process this one belongs to: the closest ancestor named iTerm2
// (AutoLaunch scripts may run through a wrapper), or any running iTerm2
func itermPID() int {
	pid := os.Getppid()
	for i := 0; i < 10 && pid > 1; i++ {
		out, err := exec.Command("ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			break
		}
		fields := strings.Fields(string(out))
		if len(fields) < 2 {
			break
		}
		if filepath.Base(strings.Join(fields[1:], " ")) == "iTerm2" {
			return pid
		}
		pid, _ = strconv.Atoi(fields[0])
	}

	out, err := exec.Command("pgrep", "-nx", "iTerm2").Output()
	if err != nil {
		return 0
	}
	pid, _ = strconv.Atoi(strings.TrimSpace(string(out)))
	return pid
}

// Output of AutoLaunch scripts appears in iTerm2's Script Console
func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "img2iterm: "+format+"\n", args...)
}
