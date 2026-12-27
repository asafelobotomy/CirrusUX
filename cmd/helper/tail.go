package main

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"cirrusux/internal/helperapi"
)

// tailFile is the last n lines of a log. A log that doesn't exist yet (the
// first scan or check hasn't run) is empty, not an error.
func tailFile(path string, n int) (helperapi.Lines, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return helperapi.Lines{Lines: []string{}}, nil
	}
	if err != nil {
		return helperapi.Lines{}, err
	}
	defer f.Close()
	// Lines over 1 MB are skipped, not fatal: the rest of the log still reads.
	ring := make([]string, 0, n)
	r := bufio.NewReaderSize(f, 64*1024)
	for {
		line, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			skipLine(r)
			continue
		}
		if len(line) > 0 {
			if len(ring) == n {
				ring = ring[1:]
			}
			ring = append(ring, strings.TrimRight(string(line), "\r\n"))
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return helperapi.Lines{Lines: ring}, nil
			}
			return helperapi.Lines{Lines: ring}, err
		}
	}
}

// skipLine discards the rest of an over-long line.
func skipLine(r *bufio.Reader) {
	for {
		_, err := r.ReadSlice('\n')
		if !errors.Is(err, bufio.ErrBufferFull) {
			return
		}
	}
}
