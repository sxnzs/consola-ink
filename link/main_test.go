package main

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMirror(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pair")
	if err := exec.Command("./pair", dir).Run(); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	server, err := identity(true)
	if err != nil {
		t.Fatal(err)
	}
	display, err := identity(false)
	if err != nil {
		t.Fatal(err)
	}
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Consola") != "1" || r.URL.Path != "/screen" {
			t.Error("wrong upstream request")
		}
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "live\r\n")
	}))
	defer source.Close()
	relay := httptest.NewUnstartedServer(mirror(source.URL + "/screen"))
	relay.Config.ErrorLog = log.New(io.Discard, "", 0)
	relay.TLS = server
	relay.StartTLS()
	defer relay.Close()
	url := relay.URL + "/screen"
	c := reader(display)
	data, tag, err := fetch(c, url, "")
	if err != nil || string(data) != "live\r\n" || tag == "" {
		t.Fatal(err, tag)
	}
	if data, _, err := fetch(c, url, tag); err != nil || data != nil {
		t.Fatal("unchanged screen was sent")
	}
	unpaired := display.Clone()
	unpaired.Certificates = nil
	if _, _, err := fetch(reader(unpaired), url, ""); err == nil {
		t.Fatal("unauthenticated viewer accepted")
	}
	if _, _, err := fetch(c, relay.URL+"/other", ""); err == nil {
		t.Fatal("unexpected endpoint")
	}
	response, err := c.Post(url, "text/plain", strings.NewReader("not a command"))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 404 {
		t.Fatal("input permitted")
	}
	source.Close()
	if _, _, err := fetch(c, url, ""); err == nil {
		t.Fatal("stale display")
	}
}

func TestCadence(t *testing.T) {
	for _, burst := range []bool{false, true} {
		c := cadence{burst: burst}
		for i, step := range []struct {
			changed bool
			err     error
			ms      int
		}{
			{false, nil, 350}, {true, nil, 125}, {false, nil, 125},
			{true, nil, 125}, {false, nil, 125}, {false, nil, 350},
			{false, nil, 350}, {true, nil, 125}, {false, io.EOF, 3000},
			{false, nil, 350}, {true, nil, 125},
		} {
			want := time.Duration(step.ms) * time.Millisecond
			if !burst && step.err == nil {
				want = 350 * time.Millisecond
			}
			if got := c.delay(step.changed, step.err); got != want {
				t.Fatalf("burst=%t step %d: got %v, want %v", burst, i, got, want)
			}
		}
	}
}

func TestScreen(t *testing.T) {
	g := grid{rows: 3, cols: 80}
	first := g.draw("hello\r\nworld\rnext\r\x1b[?25h\x1b[3;4H\x1b[?12h\n")
	if !strings.Contains(first, "\x1b[3;4H\x1b[?25h") || len(g.before) != 3 {
		t.Fatalf("%q", first)
	}
	diff := g.draw("hello\r\nnew\rnext\r\x1b[?25l\x1b[3;1H\n")
	if strings.Contains(diff, "hello") || !strings.Contains(diff, "new") || strings.Contains(diff, "\x1b[?25h") {
		t.Fatal("bad partial refresh")
	}
	clean := g.draw("bad\a\x1b]52;attack\a")
	if strings.ContainsAny(clean, "\a]") || !strings.Contains(clean, "\x1b[3;1H\x1b[2K") {
		t.Fatal("bad frame cleanup")
	}
	for _, data := range [][]byte{nil, make([]byte, limit+1)} {
		if _, err := frame(bytes.NewReader(data)); err == nil {
			t.Fatal("invalid frame accepted")
		}
	}
}
