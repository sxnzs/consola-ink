package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

var caret = regexp.MustCompile(`^\x1b\[\?25([hl])\x1b\[([0-9]+);([0-9]+)H`)

type grid struct {
	rows, cols int
	before     []string
}

func geometry() grid {
	cmd := exec.Command("stty", "size")
	cmd.Stdin = os.Stdin
	size, err := cmd.Output()
	var rows, cols int
	if err == nil {
		fmt.Sscan(string(size), &rows, &cols)
	}
	if rows < 1 || rows > 500 || cols < 1 || cols > 1000 {
		rows, cols = 36, 100
	}
	return grid{rows: rows, cols: cols}
}

func (g *grid) draw(data string) string {
	body, meta, _ := strings.Cut(data, "\x1b")
	pos := caret.FindStringSubmatch("\x1b" + meta)
	row, col := 0, 0
	if pos != nil && pos[1] == "h" {
		row, _ = strconv.Atoi(pos[2])
		col, _ = strconv.Atoi(pos[3])
	}
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	body = strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, body)
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	top := max(0, min(row, len(lines))-g.rows)
	lines = lines[top:min(len(lines), top+g.rows)]
	row -= top
	var out strings.Builder
	out.WriteString("\x1b[?25l\x1b[?7l")
	if g.before == nil {
		out.WriteString("\x1b[2J")
	}
	for i := 0; i < max(len(lines), len(g.before)); i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		if i < len(g.before) && g.before[i] == line {
			continue
		}
		fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2K%s", i+1, line)
	}
	if row > 0 && row <= g.rows && col > 0 && col <= g.cols {
		fmt.Fprintf(&out, "\x1b[%d;%dH\x1b[?25h", row, col)
	}
	g.before = lines
	return out.String()
}

func fetch(client *http.Client, url, tag string) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	if tag != "" {
		req.Header.Set("If-None-Match", tag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && tag != "" {
		return nil, tag, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("display: %s", resp.Status)
	}
	data, err := frame(resp.Body)
	return data, resp.Header.Get("ETag"), err
}

// A changed frame buys two short waits. Two consecutive 304s restore idle polling.
type cadence struct {
	burst bool
	fast  int
}

func (c *cadence) delay(changed bool, err error) time.Duration {
	if err != nil {
		c.fast = 0
		return 3 * time.Second
	}
	if c.burst && changed {
		c.fast = 2
	}
	if c.fast > 0 {
		c.fast--
		return 125 * time.Millisecond
	}
	return 350 * time.Millisecond
}

func view(client *http.Client, url string, pace cadence) error {
	resize := make(chan os.Signal, 1)
	signal.Notify(resize, syscall.SIGWINCH)
	defer signal.Stop(resize)
	g := geometry()
	tag := ""
	offline := false
	fmt.Print("\x1b[2J\x1b[HConsola Ink · Connecting to the NUC…")
	defer fmt.Print("\x1b[?7h\x1b[?25h")
	for {
		data, next, err := fetch(client, url, tag)
		tag = next
		delay := pace.delay(data != nil, err)
		if err != nil {
			if !offline {
				fmt.Print("\x1b[?25l\x1b[2J\x1b[HConsola Ink · Waiting for the NUC\r\n\r\nCheck Wi-Fi and run consola on the NUC.\r\nTwo-finger tap for the terminal menu.")
			}
			offline = true
			g.before = nil
			tag = ""
		} else if data != nil {
			offline = false
			if _, err := fmt.Print(g.draw(string(data))); err != nil {
				return err
			}
		}
		select {
		case <-resize:
			g = geometry()
			tag = ""
			offline = false
		case <-time.After(delay):
		}
	}
}
