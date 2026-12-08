package adminstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Keep translation files separate from wallet/account state: publishing a
// large language pack must not make every usage-counter write more expensive.
var localeFileCode = regexp.MustCompile("^[a-z]{2}$")

const maxLocaleBytes = 4 << 20

func (s *Store) localePath(code string) (string, error) {
	if !localeFileCode.MatchString(code) {
		return "", errors.New("invalid locale")
	}
	return s.path + ".locale-" + code + ".json", nil
}

func (s *Store) readLocale(code string) (map[string]string, error) {
	path, err := s.localePath(code)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Size() > maxLocaleBytes {
		return nil, errors.New("locale file too large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if err = json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]string{}
	}
	return out, nil
}

func (s *Store) LocaleOverrides(code string) (map[string]string, error) {
	s.localeMu.Lock()
	defer s.localeMu.Unlock()
	return s.readLocale(code)
}

// PatchLocaleOverrides merges a validated patch; null values restore the
// bundled translation. Readers observe either the old or the new whole file.
func (s *Store) PatchLocaleOverrides(code string, updates map[string]*string) (map[string]string, error) {
	s.localeMu.Lock()
	defer s.localeMu.Unlock()
	path, err := s.localePath(code)
	if err != nil {
		return nil, err
	}
	values, err := s.readLocale(code)
	if err != nil {
		return nil, err
	}
	for k, v := range updates {
		if v == nil {
			delete(values, k)
		} else {
			values[k] = *v
		}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	if len(data) > maxLocaleBytes {
		return nil, errors.New("locale file too large")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".locale-*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return nil, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return nil, fmt.Errorf("publish locale: %w", err)
	}
	return values, nil
}
