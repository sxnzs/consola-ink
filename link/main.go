package main

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const limit = 512 * 1024
const localDisplay = "http://127.0.0.1:8731/screen"

func identity(server bool) (*tls.Config, error) {
	own, peer := "display", "host"
	if server {
		own, peer = peer, own
	}
	cert, err := tls.LoadX509KeyPair(own+".crt", own+".key")
	if err != nil {
		return nil, err
	}
	pem, err := os.ReadFile(peer + ".crt")
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("invalid pairing certificate")
	}
	config := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}}
	if server {
		config.ClientCAs = roots
		config.ClientAuth = tls.RequireAndVerifyClientCert
	} else {
		config.RootCAs = roots
		config.ServerName = "folio-host"
	}
	return config, nil
}

func reader(config *tls.Config) *http.Client {
	return &http.Client{
		Transport:     &http.Transport{TLSClientConfig: config, IdleConnTimeout: 20 * time.Second},
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func frame(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil || len(data) == 0 || len(data) > limit {
		return nil, errors.New("invalid frame")
	}
	return data, nil
}

func mirror(local string) http.Handler {
	source := reader(nil)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/screen" {
			http.NotFound(w, r)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, local, nil)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		req.Header.Set("X-Consola", "1")
		resp, err := source.Do(req)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		data, err := frame(resp.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		tag := fmt.Sprintf(`"%x"`, sha256.Sum256(data))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(data)
	})
}

func run(mode, addr string, burst bool) error {
	config, err := identity(mode == "serve")
	if err != nil {
		return err
	}
	if mode == "serve" {
		server := http.Server{Addr: addr, Handler: mirror(localDisplay), TLSConfig: config,
			ReadTimeout: 6 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}
		return server.ListenAndServeTLS("", "")
	}
	return view(reader(config), "https://"+addr+"/screen", cadence{burst: burst})
}

func main() {
	burst := len(os.Args) == 4 && os.Args[1] == "view" && os.Args[3] == "--burst"
	if !burst && (len(os.Args) != 3 || (os.Args[1] != "serve" && os.Args[1] != "view")) {
		fmt.Fprintln(os.Stderr, "usage: consola-link serve ADDRESS:PORT | view ADDRESS:PORT [--burst]")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2], burst); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
