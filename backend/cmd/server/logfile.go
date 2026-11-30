package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// maxLogBytes: at start, a log file larger than this is moved to
	// "<file>.1" (replacing the older one), so the disk can't fill up.
	maxLogBytes = 50 << 20
	// logFileMode lets the server's own user read a log the container wrote.
	logFileMode = 0o644
	// logDirMode is for the logs folder when the app creates it itself.
	logDirMode = 0o755
	// oldLogSuffix names the one older log file that is kept.
	oldLogSuffix = ".1"
)

// logWriter sends the log to stdout and appends it to path. In Docker, path
// is in the repo's logs/ folder on the host, so the log outlives rebuilds of
// the container (Docker's own log of stdout does not). The returned close
// func is never nil.
func logWriter(path string) (io.Writer, func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), logDirMode); err != nil {
		return nil, nil, err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		if err := os.Rename(path, path+oldLogSuffix); err != nil {
			return nil, nil, err
		}
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, logFileMode)
	if err != nil {
		return nil, nil, err
	}
	return io.MultiWriter(os.Stdout, f), func() { _ = f.Close() }, nil
}
