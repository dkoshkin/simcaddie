//go:build e2e

// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

const oldVersion, newVersion = "0.1.0", "0.2.0"

// fakeGitHub has one release. It is filled in after the programs are built, because they need its address.
type fakeGitHub struct {
	url     string
	program []byte
}

func (g *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const page, file = "/releases/tag/v" + newVersion, "/releases/download/v" + newVersion + "/"
	const program = "simcaddie_windows_amd64.exe"
	switch r.URL.Path {
	case "/latest":
		_, _ = fmt.Fprintf(w, `{"tag_name": "v%s", "html_url": %q, "body": "### Fixes\n* fix: a", "assets": [
			{"name": %q, "size": %d, "digest": "sha256:%x", "browser_download_url": %q}]}`,
			newVersion, g.url+page, program, len(g.program), sha256.Sum256(g.program), g.url+file+program)
	case file + program:
		_, _ = w.Write(g.program)
	default:
		http.NotFound(w, r)
	}
}

// build makes a program of this version that looks for updates at the fake GitHub.
func (g *fakeGitHub) build(version string) []byte {
	GinkgoHelper()
	const source = "github.com/dkoshkin/simcaddie/"
	path, err := gexec.Build(source+"cmd/simcaddie", "-ldflags", fmt.Sprintf(
		"-X main.version=%s -X %[2]sinternal/update.latestURL=%[3]s/latest -X %[2]sinternal/update.releases=%[3]s/releases",
		version,
		source,
		g.url,
	))
	Expect(err).NotTo(HaveOccurred())
	data, err := os.ReadFile(path) //nolint:gosec // Built just now.
	Expect(err).NotTo(HaveOccurred())
	return data
}

var _ = Describe("An update", func() {
	It("updates itself", func(ctx SpecContext) {
		if runtime.GOOS != "windows" {
			Skip("only Windows installs updates")
		}
		github := &fakeGitHub{}
		server := httptest.NewServer(github)
		DeferCleanup(server.Close)
		github.url = server.URL

		home := GinkgoT().TempDir()
		exe := filepath.Join(home, "My simcaddie.exe")
		old := github.build(oldVersion)
		github.program = github.build(newVersion)
		Expect(os.WriteFile(exe, old, 0o700)).To(Succeed()) //nolint:gosec // It is a program.

		a := startProgram(ctx, exe, home)
		DeferCleanup(func(ctx context.Context) { // a running program cannot be deleted, so this waits for it
			_ = interrupt(a.session.Command.Process) // also reaches the program it started
			Eventually(ctx, func() error { return os.Remove(exe) }).WithTimeout(startTimeout).Should(Succeed())
		})
		a.setWake(ctx, "jupiter")
		a.game.NewShot(1, "8")
		Eventually(ctx, a.state).Should(And(
			HaveField("Version", oldVersion),
			HaveField("Newer.Version", newVersion),
			HaveField("Newer.Fixes", Equal([]string{"A"})),
			HaveField("Install.Supported", BeTrue()),
			HaveField("Club", "8 Iron"),
		))
		resp, err := request(ctx, http.MethodPost, a.url+"/api/do", []byte(`{"do": "install"}`))
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.Body.Close()).To(Succeed())
		Expect(resp).To(HaveHTTPStatus(http.StatusUnprocessableEntity), "during a round")

		a.game.End()
		Eventually(func() (int, error) {
			resp, err := request(ctx, http.MethodPost, a.url+"/api/do", []byte(`{"do": "install"}`))
			if err != nil {
				return 0, err
			}
			return resp.StatusCode, resp.Body.Close()
		}).Should(Equal(http.StatusNoContent))
		Eventually(a.session).WithTimeout(startTimeout).Should(gexec.Exit(0))
		Eventually(ctx, a.state).WithTimeout(startTimeout).Should(And(
			HaveField("Version", newVersion),
			HaveField("Wake", "jupiter"),
			HaveField("Speech.OK", BeTrue()),
			HaveField("Pureplay.OK", BeTrue()),
		))
		Expect(a.game.Prompts()).To(Equal(1), "the player had to approve the app again")
		Expect(os.ReadFile(exe)).To(HaveLen(len(github.program))) //nolint:gosec // Made by this test.
		Eventually(func() ([]string, error) { return filepath.Glob(filepath.Join(home, "*.exe")) }).
			WithTimeout(10*time.Second).Should(Equal([]string{exe}), "the old program is still there")
	}, SpecTimeout(5*time.Minute))
})
