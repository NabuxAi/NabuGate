package adminstore

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Journal stores compact newline-delimited JSON in two bounded segments on the
// existing persistent gateway volume. Each accepted record is synced before
// returning. Rotation preserves the preceding segment, and a crash-truncated
// final line is skipped on replay. No request content is written by this layer.
type Journal struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
}

const DefaultJournalBytes = 8 * 1024 * 1024

func OpenJournal(path string, maxBytes int64, replay func([]byte)) (*Journal, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultJournalBytes
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	j := &Journal{path: path, maxBytes: maxBytes}
	for _, p := range []string{path + ".old", path} {
		f, err := os.Open(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		scan := bufio.NewScanner(f)
		scan.Buffer(make([]byte, 4096), 256*1024)
		for scan.Scan() {
			if json.Valid(scan.Bytes()) {
				replay(scan.Bytes())
			}
		}
		err = scan.Err()
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("replay request journal: %w", err)
		}
	}
	return j, nil
}

func (j *Journal) Append(value any) error {
	if j == nil {
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if int64(len(b)) > j.maxBytes {
		return errors.New("journal record exceeds segment")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	info, err := os.Stat(j.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info != nil && info.Size()+int64(len(b)) > j.maxBytes {
		if err = os.Rename(j.path, j.path+".old"); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	// A killed writer may have left an incomplete last line. A separator
	// ensures the next good record is never merged into it.
	if st, e := f.Stat(); e == nil && st.Size() > 0 {
		last := []byte{0}
		if _, e := f.ReadAt(last, st.Size()-1); e != nil {
			f.Close()
			return e
		}
		if last[0] != '\n' {
			b = append([]byte{'\n'}, b...)
		}
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Ensure the directory entry for creation or rotation survives a host crash.
	if info == nil || info.Size()+int64(len(b)) > j.maxBytes {
		dir, e := os.Open(filepath.Dir(j.path))
		if e != nil {
			return e
		}
		e = dir.Sync()
		dir.Close()
		return e
	}
	return nil
}
