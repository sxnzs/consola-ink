.PHONY: build host kindle demo check replay

build: host kindle

host:
	cargo build --release --locked
	cd link && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../target/release/consola-link .

kindle:
	mkdir -p target/release
	cd link && CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o ../target/release/display .

demo:
	cargo build --locked
	mkdir -p target/preview
	target/debug/consola --demo > target/preview/index.html
	target/debug/consola --snapshot < src/demo.txt > target/preview/terminal.html
	cp preview/kindle.html preview/landscape.html target/preview/
	python3 replay.py --preview > target/preview/pages.js

replay: host
	cd link && CONSOLA_REPLAY=1 go test -count=1 -run '^TestReplay$$' -v .

check:
	cargo test --locked
	cd link && go test ./...
	shellcheck link/start link/pair link/install-firewall link/*.sh
	desktop-file-validate link/consola.desktop
