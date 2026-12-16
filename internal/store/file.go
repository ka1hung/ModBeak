package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// File is the config file of this running program. The first instance uses
// config.v2.json, later ones config.v2-2.json and so on, so two windows never
// overwrite each other.
type File struct {
	Path     string
	Instance int
	lock     *os.File
}

// DefaultDir is the folder v1 uses.
func DefaultDir() (string, error) {
	if d := os.Getenv("MODBEAK_CONFIG_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(base, "com.ka1hung", "modbeak"), nil
	case "darwin":
		return filepath.Join(base, "com.ka1hung.modbeak"), nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	// path_provider used either name on Linux, depending on the v1 build.
	if _, err := os.Stat(filepath.Join(data, "modbeak", "config.json")); err == nil {
		return filepath.Join(data, "modbeak"), nil
	}
	return filepath.Join(data, "com.ka1hung.modbeak"), nil
}

// Open takes the first config file in dir that no other instance is using.
func Open(dir string) (*File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for n := 1; n <= 50; n++ {
		name := "config.v2.json"
		if n > 1 {
			name = fmt.Sprintf("config.v2-%d.json", n)
		}
		p := filepath.Join(dir, name)
		l, err := lockFile(p + ".lock")
		if err == nil {
			return &File{Path: p, Instance: n, lock: l}, nil
		}
		if !errors.Is(err, errLocked) {
			return nil, err
		}
	}
	return nil, errors.New("too many ModBeak windows are open")
}

// Close releases the file for other instances.
func (f *File) Close() { _ = f.lock.Close() }

// Load reads the config. On the very first start it imports the v1 file, which
// is never modified. notice is a message for the user, if any.
func (f *File) Load() (c *Config, notice string, err error) {
	empty := &Config{}
	empty.Normalize()
	b, err := os.ReadFile(f.Path)
	if err == nil {
		if c, err = Parse(b); err == nil {
			return c, "", nil
		}
		bad := f.Path + time.Now().Format(".20060102-150405.bad")
		if e := os.Rename(f.Path, bad); e != nil {
			return nil, "", e
		}
		return empty, "The config file was damaged. It was kept as " + filepath.Base(bad), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, "", err
	}
	if f.Instance > 1 {
		return empty, "", nil
	}
	b, err = os.ReadFile(filepath.Join(filepath.Dir(f.Path), "config.json"))
	if err != nil {
		return empty, "", nil
	}
	if c, err = Parse(b); err != nil {
		return empty, "Could not import the v1 config: " + err.Error(), nil
	}
	return c, fmt.Sprintf("Imported %d devices and %d watches from ModBeak v1", len(c.Devices), len(c.Watches)), nil
}

// Save writes the config through a temporary file.
func (f *File) Save(c *Config) error { return Write(f.Path, c) }

// Write saves a config to any path, replacing the file in one step.
func Write(path string, c *Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

var errLocked = errors.New("locked")
