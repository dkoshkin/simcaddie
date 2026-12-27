//go:build e2e

// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"

	"github.com/dkoshkin/simcaddie/internal/pureplay/pureplaytest"
)

const startTimeout = time.Minute // unpacking and loading the speech model takes a while

// state is the part of what the page is told that these tests look at.
type state struct {
	Wake    string
	Sounds  bool
	Club    string
	Speech  struct{ OK bool }
	History []struct{ Said, Label, Result string }

	Pureplay struct{ OK bool }

	Version string
	Newer   *struct{ Version string }
	Install struct {
		Supported bool
		Problem   string
	}
}

// LastResult is that of the newest command.
func (s *state) LastResult() string {
	if len(s.History) == 0 {
		return ""
	}
	return s.History[0].Result
}

// simcaddie is the running program, with its own folders and its own fake game.
type simcaddie struct {
	program  string
	game     *pureplaytest.Game
	gameAddr string
	home     string
	url      string
	session  *gexec.Session
}

// startApp starts the program for one test, and waits until it is ready for commands.
func startApp(ctx context.Context) *simcaddie {
	GinkgoHelper()
	a := startProgram(ctx, program, GinkgoT().TempDir())
	DeferCleanup(a.quit)
	return a
}

// startProgram does that for a program at another path, with its folders in home. The test has to stop it.
func startProgram(ctx context.Context, path, home string) *simcaddie {
	GinkgoHelper()
	game := pureplaytest.New()
	server := httptest.NewServer(game)
	DeferCleanup(server.Close)
	DeferCleanup(game.Disconnect)
	a := &simcaddie{program: path, game: game, gameAddr: server.Listener.Addr().String(), home: home}
	a.start(ctx)
	return a
}

func (a *simcaddie) start(ctx context.Context) {
	GinkgoHelper()
	addr := freeAddr(ctx)
	a.url = "http://" + addr
	//nolint:gosec // The program this suite built.
	cmd := exec.Command(a.program,
		"-background", "-addr", addr, "-pureplay", a.gameAddr, "-data", filepath.Join(a.home, "data"))
	// Its own home, so the settings of whoever runs this are left alone.
	cmd.Env = append(os.Environ(), "HOME="+a.home, "XDG_CONFIG_HOME="+a.home, "XDG_CACHE_HOME="+a.home,
		"AppData="+a.home, "LocalAppData="+a.home, "TMP="+a.temp(), "TEMP="+a.temp(), "TMPDIR="+a.temp())
	Expect(os.MkdirAll(a.temp(), 0o700)).To(Succeed())
	separate(cmd)
	var err error
	a.session, err = gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
	Expect(err).NotTo(HaveOccurred())
	Eventually(ctx, a.state).WithTimeout(startTimeout).Should(And(
		HaveField("Speech.OK", BeTrue()),
		HaveField("Pureplay.OK", BeTrue()),
	))
}

// temp is where the program thinks the system has its temporary files. It does not update from there.
func (a *simcaddie) temp() string { return filepath.Join(a.home, "tmp") }

// quit stops the program and checks that it ends well.
func (a *simcaddie) quit() {
	GinkgoHelper()
	defer a.session.Kill() // in case it does not
	Expect(interrupt(a.session.Command.Process)).To(Succeed())
	Eventually(a.session).Should(gexec.Exit(0))
}

// state is what the page would show now.
func (a *simcaddie) state(ctx context.Context) (*state, error) {
	resp, err := request(ctx, http.MethodGet, a.url+"/api/events", nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() // it would go on forever
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil {
		return nil, err
	}
	s := new(state)
	return s, json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), s)
}

// do is something the player does on the page.
func (a *simcaddie) do(ctx context.Context, action map[string]any) {
	GinkgoHelper()
	body, err := json.Marshal(action)
	Expect(err).NotTo(HaveOccurred())
	a.post(ctx, "/api/do", body)
}

func (a *simcaddie) setWake(ctx context.Context, word string) {
	GinkgoHelper()
	a.do(ctx, map[string]any{"do": "wake", "name": word})
}

// run clicks a command on the page.
func (a *simcaddie) run(ctx context.Context, command string) {
	GinkgoHelper()
	a.do(ctx, map[string]any{"do": "run", "name": command})
}

func (a *simcaddie) post(ctx context.Context, path string, body []byte) {
	GinkgoHelper()
	resp, err := request(ctx, http.MethodPost, a.url+path, body)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = resp.Body.Close() }()
	Expect(resp).To(HaveHTTPStatus(http.StatusNoContent))
}

// say speaks with a synthetic voice into the page's microphone.
func (a *simcaddie) say(ctx context.Context, text string) {
	GinkgoHelper()
	path := filepath.Join(GinkgoT().TempDir(), "say.wav")
	out, err := speech(ctx, text, path).CombinedOutput()
	Expect(err).NotTo(HaveOccurred(), "%s", out)
	wav, err := os.ReadFile(path) //nolint:gosec // Made just now.
	Expect(err).NotTo(HaveOccurred())
	rate := binary.LittleEndian.Uint32(wav[24:])
	_, samples, found := bytes.Cut(wav, []byte("data"))
	Expect(found).To(BeTrue(), "no samples in the WAV file")
	samples = samples[4:] // after their size

	quiet := func(ms uint32) []byte { return make([]byte, rate*ms/1000*4) }
	audio := quiet(300)
	for i := 0; i+1 < len(samples); i += 2 {
		v := int16(binary.LittleEndian.Uint16(samples[i:])) //nolint:gosec // The same bits, as a signed number.
		audio = binary.LittleEndian.AppendUint32(audio, math.Float32bits(float32(v)/32768))
	}
	audio = append(audio, quiet(1500)...)              // the end of the sentence
	a.do(ctx, map[string]any{"do": "mic", "on": true}) // the page's, and not one of the PC's
	a.post(ctx, fmt.Sprintf("/api/audio?session=1&rate=%d", rate), audio)
}

func request(ctx context.Context, method, url string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}

// freeAddr is an address that nothing listens on.
func freeAddr(ctx context.Context) string {
	GinkgoHelper()
	l, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

var _ = Describe("SimCaddie", func() {
	It("serves its page and shows the club Pureplay is on", func(ctx SpecContext) {
		a := startApp(ctx)
		resp, err := request(ctx, http.MethodGet, a.url+"/", nil)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = resp.Body.Close() }()
		Expect(resp).To(HaveHTTPStatus(http.StatusOK))
		Expect(io.ReadAll(resp.Body)).To(ContainSubstring("SimCaddie"))

		a.game.NewShot(1, "8")
		Eventually(ctx, a.state).Should(HaveField("Club", "8 Iron"))
	})

	It("selects a club from the page", func(ctx SpecContext) {
		a := startApp(ctx)
		a.game.NewShot(1, "8")
		Eventually(ctx, a.state).Should(HaveField("Club", "8 Iron"))

		a.run(ctx, "seven iron")
		Eventually(a.game.Current).Should(Equal("7"))
		Eventually(ctx, a.state).Should(HaveField("LastResult()", "Pureplay is on your 7 Iron."))
	})

	It("moves the aim from the page", func(ctx SpecContext) {
		a := startApp(ctx)
		a.game.NewShot(1, "8")
		Eventually(ctx, a.state).Should(HaveField("Club", "8 Iron"))

		a.run(ctx, "aim left ten feet")
		Eventually(a.game.Commands).Should(ConsistOf("aim.nudge -1.27")) // 10 feet at 150 yards
		Eventually(ctx, a.state).Should(
			HaveField("LastResult()", "Moved 10 feet left, for a target 150 yards away."),
		)
	})

	It("selects a club by voice", func(ctx SpecContext) {
		a := startApp(ctx)
		a.game.NewShot(1, "8")
		Eventually(ctx, a.state).Should(HaveField("Club", "8 Iron"))

		a.say(ctx, "seven iron") // ignored, because it has no wake word
		a.say(ctx, "hey, nine iron")
		Eventually(a.game.Current).Should(Equal("9"))
		Eventually(ctx, a.state).Should(HaveField("LastResult()", "Pureplay is on your 9 Iron."))
		Expect(a.game.Commands()).To(Equal([]string{"9"}))
	})

	It("says why it could not press a key", func(ctx SpecContext) {
		a := startApp(ctx)
		a.run(ctx, "mulligan")
		Eventually(ctx, a.state).Should(HaveField("LastResult()", keyProblem))
	})

	It("lists the PC's microphones", func(ctx SpecContext) {
		a := startApp(ctx)
		resp, err := request(ctx, http.MethodGet, a.url+"/api/mics", nil)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = resp.Body.Close() }()
		Expect(resp).To(HaveHTTPStatus(http.StatusOK))
		var names []string // there may be none
		Expect(json.NewDecoder(resp.Body).Decode(&names)).To(Succeed())
	})

	It("lists the PC's output devices", func(ctx SpecContext) {
		a := startApp(ctx)
		resp, err := request(ctx, http.MethodGet, a.url+"/api/speakers", nil)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = resp.Body.Close() }()
		Expect(resp).To(HaveHTTPStatus(http.StatusOK))
		var speakers struct{ Names []string } // there may be none
		Expect(json.NewDecoder(resp.Body).Decode(&speakers)).To(Succeed())
		Expect(speakers.Names).NotTo(BeNil())
	})

	It("keeps its settings and Pureplay's approval after a restart", func(ctx SpecContext) {
		a := startApp(ctx)
		Expect(a.state(ctx)).To(And(HaveField("Wake", "hey"), HaveField("Sounds", BeTrue())))
		a.setWake(ctx, "jupiter")
		a.do(ctx, map[string]any{"do": "sounds", "on": false})

		a.quit()
		a.start(ctx)
		Expect(a.state(ctx)).To(And(HaveField("Wake", "jupiter"), HaveField("Sounds", BeFalse())))
		Expect(a.game.Prompts()).To(Equal(1), "the player had to approve the app again")
	})
})
