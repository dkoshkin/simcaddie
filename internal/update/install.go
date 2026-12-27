// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxDownload  = 200 << 20
	stallAfter   = 30 * time.Second // without any data
	tryFor       = 10 * time.Second // to start the new program
	maxRedirects = 10
	retryFor     = 2 * time.Second // for a file that is in use
	retryEvery   = 50 * time.Millisecond
)

// What the player is told, so these do not name the package. The log has the details.
var (
	errUnzip      = errors.New("unzip simcaddie to a folder first")
	errUnfinished = errors.New("the download did not finish")
	errDamaged    = errors.New("the download was damaged")

	errFolder = errors.New("cannot write to the simcaddie folder")
	//nolint:staticcheck // It is a name.
	errStart = errors.New("Windows did not let the new version start")
)

// Installer replaces the running program with a newer one. The new files are next to it.
type Installer struct {
	exe     string // the program, which keeps its path
	temp    string // the new one, until it is known to be good
	backup  string // the old one, until the new one works
	tempDir string // of the system
	client  *http.Client

	stallAfter, tryFor, retryFor time.Duration
}

// NewInstaller is for the program at a path.
func NewInstaller(exe string) *Installer {
	ext := filepath.Ext(exe)
	name := strings.TrimSuffix(exe, ext)
	return &Installer{
		exe:        exe,
		temp:       name + ".downloading" + ext,
		backup:     name + ".before-update" + ext,
		tempDir:    os.TempDir(),
		client:     &http.Client{CheckRedirect: stayEncrypted},
		stallAfter: stallAfter,
		tryFor:     tryFor,
		retryFor:   retryFor,
	}
}

// stayEncrypted follows GitHub to its storage, but never from HTTPS to HTTP.
func stayEncrypted(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("redirected away from HTTPS")
	}
	return nil
}

// Download gets a release that Latest found, and checks that it is whole and starts. It changes
// nothing about the running program.
func (i *Installer) Download(ctx context.Context, r *Release, progress func(percent int)) (err error) {
	if inside(i.tempDir, i.exe) {
		return errUnzip // Windows opened it from inside the zip, and deletes that folder
	}
	//nolint:gosec // It is a program, next to the running one.
	f, err := os.OpenFile(i.temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		log.Printf("update: %v", err)
		return errFolder
	}
	defer func() {
		if err != nil {
			i.DeleteTemp()
		}
	}()
	err = i.fetch(
		ctx,
		r,
		f,
		progress,
	)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = i.try(ctx, r.Version)
	}
	return forPlayer(err)
}

// forPlayer logs an error, and gives the text for the player.
func forPlayer(err error) error {
	if err == nil {
		return nil
	}
	log.Printf("update: %v", err)
	for _, known := range []error{errDamaged, errStart} {
		if errors.Is(err, known) {
			return known
		}
	}
	return errUnfinished
}

func (i *Installer) fetch(ctx context.Context, r *Release, f *os.File, progress func(percent int)) error {
	if r.size <= 0 || r.size > maxDownload {
		return fmt.Errorf("%w: GitHub lists %d bytes", errDamaged, r.size)
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	stalled := time.AfterFunc(i.stallAfter, stop)
	defer stalled.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.file, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := i.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub answered %s", resp.Status)
	}
	sum := sha256.New()
	meter := &meter{size: r.size, progress: progress, arrived: func() { stalled.Reset(i.stallAfter) }}
	n, err := io.Copy(io.MultiWriter(f, sum, meter), io.LimitReader(resp.Body, r.size+1))
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); n != r.size || got != r.sha256 {
		return fmt.Errorf("%w: got %d bytes with SHA-256 %s, want %d with %s", errDamaged, n, got, r.size, r.sha256)
	}
	return f.Sync() // or a power cut after the update could leave an empty program
}

// try runs the new program once, before anything is replaced. Windows or an antivirus may block it.
func (i *Installer) try(ctx context.Context, version string) error {
	ctx, stop := context.WithTimeout(ctx, i.tryFor)
	defer stop()
	cmd := exec.CommandContext(ctx, i.temp, "-version") //nolint:gosec // The download that was just checked.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%w: %w", errStart, err)
	}
	if got := strings.TrimSpace(string(out)); got != version {
		return fmt.Errorf("%w: it says it is version %q, not %s", errStart, got, version)
	}
	return nil
}

// Replace puts the downloaded program in the place of the running one, which is kept as a backup.
// Windows allows renaming a running program.
func (i *Installer) Replace() error {
	if err := i.replace(); err != nil {
		log.Printf("update: %v", err)
		i.DeleteTemp()
		return errFolder
	}
	return nil
}

func (i *Installer) replace() error {
	if err := i.rename(i.exe, i.backup); err != nil {
		return err
	}
	if err := i.rename(i.temp, i.exe); err != nil {
		return errors.Join(err, i.Undo())
	}
	return nil
}

// Undo gives the old program its name back.
func (i *Installer) Undo() error { return i.rename(i.backup, i.exe) }

// DeleteTemp deletes a download that is not used.
func (i *Installer) DeleteTemp() { i.remove(i.temp) }

// DeleteBackup deletes the program from before the update.
func (i *Installer) DeleteBackup() { i.remove(i.backup) }

func (i *Installer) rename(from, to string) error {
	return i.retry(func() error { return os.Rename(from, to) })
}

func (i *Installer) remove(path string) {
	if err := i.retry(func() error { return os.Remove(path) }); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("update: %v", err) // the next start tries again
	}
}

// retry repeats a change to a file for a moment. On Windows it can fail while an antivirus reads the
// file, or right after a program ended. Quitting does not stop it, because the program could be halfway
// replaced.
func (i *Installer) retry(change func() error) error {
	for end := time.Now().Add(i.retryFor); ; time.Sleep(retryEvery) {
		err := change()
		isFinal := err == nil || errors.Is(err, fs.ErrNotExist)
		if isFinal || time.Now().After(end) {
			return err
		}
	}
}

// inside is whether a file is somewhere in a folder.
func inside(folder, file string) bool {
	folder, folderErr := filepath.EvalSymlinks(folder) // also turns short names on Windows into long ones
	file, fileErr := filepath.EvalSymlinks(file)
	if folderErr != nil || fileErr != nil {
		return false
	}
	path, err := filepath.Rel(folder, file)
	return err == nil && filepath.IsLocal(path)
}

// meter reports how much of a download has arrived.
type meter struct {
	size, done int64
	percent    int
	progress   func(percent int)
	arrived    func()
}

func (m *meter) Write(p []byte) (int, error) {
	m.arrived()
	m.done += int64(len(p))
	if percent := int(min(100, m.done*100/m.size)); percent != m.percent {
		m.percent = percent
		m.progress(percent)
	}
	return len(p), nil
}
