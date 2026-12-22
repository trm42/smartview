// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// Path is the default config location under os.UserConfigDir.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate the config directory: %w", err)
	}
	return filepath.Join(dir, "smartview", "config.toml"), nil
}

// LoadIfPresent is [Load], except that a missing file yields the defaults.
func LoadIfPresent(path string) (Config, error) {
	c, err := Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	return c, err
}

// template is what Save writes; toml.Encoder emits no comments. Every
// interpolated value is a bool or from a closed set, so the output is valid TOML.
const template = `# smartview configuration
#
#   Linux:  ~/.config/smartview/config.toml
#   macOS:  ~/Library/Application Support/smartview/config.toml
#
# Override the path with --config PATH. A command-line flag always wins over
# this file, and this file always wins over the built-in default.

# Colour theme.
theme = %q

# Auto-refresh cadence, as a Go duration: "2s", "10s", "30s", "1m", "5m".
refresh_interval = %q

# Skip drives that are spun down instead of waking them to be read. The last
# reading is kept and marked stale. ATA only: NVMe has no standby to check, so
# this has no effect on an NVMe-only machine.
standby_aware = %t

# Always draw all six detail tabs, muting the ones this drive reports no data
# for, so a tab keeps the same number and position on every drive.
show_unavailable_tabs = %t

# Which screen to open on: "drives" or "fleet".
start_view = %q
`

// Save writes c to path atomically (temp file plus rename), creating the
// directory if needed.
func Save(path string, c Config) error {
	// Write through a symlink (a dotfiles checkout) rather than replace the link with a file.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	dir := filepath.Dir(path)
	own, err := inheritOwner(path)
	if err != nil {
		return err
	}
	if err := own.mkdirAll(dir); err != nil {
		return err
	}
	body := fmt.Sprintf(template, c.Theme, c.RefreshInterval.Duration().String(),
		c.StandbyAware, c.ShowUnavailableTabs, c.StartView)

	tmp, err := writeTemp(dir, body, own)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// ownership is what a saved file takes from what it replaces, so a save under sudo leaves
// the config readable by the user it belongs to.
type ownership struct {
	uid, gid int
	mode     fs.FileMode
}

// inheritOwner reads path's ownership, or its nearest existing ancestor's when path is new.
func inheritOwner(path string) (ownership, error) {
	const newFileMode = 0o600
	for p := path; ; p = filepath.Dir(p) {
		fi, err := os.Stat(p)
		if errors.Is(err, fs.ErrNotExist) && p != filepath.Dir(p) {
			continue
		}
		if err != nil {
			return ownership{}, fmt.Errorf("inspect %s: %w", p, err)
		}
		own := ownership{uid: -1, gid: -1, mode: newFileMode} // -1 leaves an id unchanged
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			own.uid, own.gid = int(st.Uid), int(st.Gid)
		}
		if p == path {
			own.mode = fi.Mode().Perm()
		}
		return own, nil
	}
}

// mkdirAll creates dir and any missing parents, handing each one it creates to the owner.
func (o ownership) mkdirAll(dir string) error {
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		missing = append(missing, d)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if os.Geteuid() != 0 {
		return nil
	}
	for _, d := range missing {
		if err := os.Lchown(d, o.uid, o.gid); err != nil {
			return fmt.Errorf("set the owner of %s: %w", d, err)
		}
	}
	return nil
}

// apply gives f the mode and, as root, the owner; only root can hand a file to someone else.
func (o ownership) apply(f *os.File) error {
	if os.Geteuid() == 0 {
		if err := f.Chown(o.uid, o.gid); err != nil {
			return fmt.Errorf("set the owner of %s: %w", f.Name(), err)
		}
	}
	if err := f.Chmod(o.mode); err != nil {
		return fmt.Errorf("set the mode of %s: %w", f.Name(), err)
	}
	return nil
}

// writeTemp writes body to a new file in dir and returns its closed name,
// removing it on any failure.
func writeTemp(dir, body string, own ownership) (name string, err error) {
	f, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return "", fmt.Errorf("create a temporary file in %s: %w", dir, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close %s: %w", f.Name(), cerr)
		}
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	if _, err = f.WriteString(body); err != nil {
		return "", fmt.Errorf("write %s: %w", f.Name(), err)
	}
	if err = own.apply(f); err != nil {
		return "", err
	}
	return f.Name(), nil
}
