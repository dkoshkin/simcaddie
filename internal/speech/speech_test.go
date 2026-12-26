// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package speech

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func zipped(t *testing.T, name, content string) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	f, err := z.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestUnpack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	if err := unpack(zipped(t, "a/b.txt", "hello"), dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "a", "b.txt")) //nolint:gosec // A test's own folder.
	if err != nil || string(got) != "hello" {
		t.Errorf("got %q, %v", got, err)
	}
	if err := unpack(zipped(t, "../b.txt", "hello"), dir); err == nil {
		t.Error("unpacked a file outside the folder")
	}
}

func TestParseWords(t *testing.T) {
	got := parseWords(`{"result": [{"conf": 0.9, "end": 0.6, "start": 0.3, "word": "driver"}], "text": "driver"}`)
	if len(got) != 1 || got[0].Text != "driver" || got[0].Conf != 0.9 || got[0].End != 0.6 {
		t.Errorf("%+v", got)
	}
	if got := parseWords("{"); got != nil {
		t.Errorf("%+v", got)
	}
}
