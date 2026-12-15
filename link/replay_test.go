package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Run via make replay in a private network namespace. No real terminal, pairing
// material or LAN listener is needed. The HTTP test server replaces only TLS.
func TestReplay(t *testing.T) {
	if os.Getenv("CONSOLA_REPLAY") != "1" {
		t.Skip("use make replay")
	}
	var events []struct {
		Hold         int
		Text, Marker string
	}
	payload, err := exec.Command("python3", "../replay.py", "--events").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(payload, &events); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"stock", "burst"} {
		t.Run(mode, func(t *testing.T) {
			server := replayServer(t)
			pace := cadence{burst: mode == "burst"}
			g := grid{rows: 28, cols: 88}
			client := reader(nil)
			defer client.CloseIdleConnections()
			var tag, pending string
			var sent, poll time.Time
			var samples []time.Duration
			var changed, unchanged, received, written, typed int
			var wake, final time.Duration
			start := time.Now()
			deadline := start
			for _, e := range events {
				if e.Marker != "" {
					pending, sent = e.Marker, time.Now()
					if strings.HasPrefix(pending, "Type-") {
						typed++
					}
				}
				if _, err := server.feed.WriteString(e.Text); err != nil {
					t.Fatal(err)
				}
				deadline = deadline.Add(time.Duration(e.Hold) * time.Millisecond)
				for poll.Before(deadline) {
					time.Sleep(time.Until(poll))
					data, next, err := fetch(client, server.url, tag)
					if err != nil {
						t.Fatal(err)
					}
					tag = next
					if data == nil {
						unchanged++
					} else {
						changed++
						received += len(data)
						written += len(g.draw(string(data)))
						if pending != "" && bytes.HasPrefix(data, []byte(pending)) {
							switch {
							case pending == "INK-DONE":
								if !bytes.Equal(data, []byte("INK-DONE"+strings.Repeat("\n", 28)+"\x1b[?25h\x1b[28;88H\n")) {
									t.Fatal("incorrect final frame or cursor")
								}
								final = time.Since(sent)
							case strings.HasPrefix(pending, "Wake-"):
								wake = time.Since(sent)
							case strings.HasPrefix(pending, "Type-"):
								samples = append(samples, time.Since(sent))
							}
							pending = ""
						}
					}
					poll = time.Now().Add(pace.delay(data != nil, nil))
				}
				time.Sleep(time.Until(deadline))
			}
			if wake == 0 || final == 0 || len(samples) == 0 || len(g.before) != 28 || g.before[0] != "INK-DONE" {
				t.Fatal("missing typing samples or wrong final screen")
			}
			sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
			t.Logf("200=%d 304=%d captures/min=%.1f body_bytes=%d draw_bytes=%d typed=%d/%d skipped=%d observed_age_p50=%v p95=%v wake=%v final=%v",
				changed, unchanged, float64(changed+unchanged)/time.Since(start).Minutes(), received, written,
				len(samples), typed, typed-len(samples), samples[(len(samples)-1)/2], samples[(95*len(samples)-1)/100], wake, final)
		})
	}
}

type replaySource struct {
	feed *os.File
	url  string
}

func replayServer(t *testing.T) replaySource {
	t.Helper()
	check, err := net.Listen("tcp", "127.0.0.1:8731")
	if err != nil {
		t.Fatal("port 8731 in use; leave the existing session alone")
	}
	check.Close()
	dir := t.TempDir()
	socket := filepath.Join(dir, "tmux.sock")
	fifo := filepath.Join(dir, "feed")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	feed, err := os.OpenFile(fifo, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { feed.Close() })
	cmd := exec.Command("tmux", "-u", "-S", socket, "-f", "tmux.conf", "new-session", "-d", "-s", "work", "-x", "88", "-y", "28", "cat", fifo)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec.Command("tmux", "-N", "-S", socket, "kill-server").Run() })
	host := exec.Command("../target/release/consola", "--session", socket)
	host.Stderr = os.Stderr
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { host.Process.Kill(); host.Wait() })
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:8731", time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(end) {
			t.Fatal("host did not start")
		}
	}
	relay := httptest.NewServer(mirror(localDisplay))
	t.Cleanup(relay.Close)
	return replaySource{feed, relay.URL + "/screen"}
}
