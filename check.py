import contextlib
import functools
import os
import subprocess
import threading
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from tempfile import TemporaryDirectory

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parent
BIN = ROOT / "target/debug/consola"
ART = ROOT / "target/preview"
ART.mkdir(parents=True, exist_ok=True)


@contextlib.contextmanager
def server(*args, **options):
    process = subprocess.Popen([BIN, *args], stderr=subprocess.PIPE, **options)
    try:
        assert b"127.0.0.1:8731" in process.stderr.readline()
        yield process
    finally:
        process.terminate()
        process.wait(timeout=5)


with sync_playwright() as playwright:
    browser = playwright.chromium.launch()
    page = browser.new_page(viewport={"width": 600, "height": 800}, has_touch=True)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on(
        "request",
        lambda r: (
            errors.append(r.url) if not r.url.startswith("http://127.0.0.1:") else None
        ),
    )
    output = page.locator("#screen")
    (ART / "index.html").write_bytes(subprocess.check_output([BIN, "--demo"]))
    handler = functools.partial(SimpleHTTPRequestHandler, directory=ART)
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as httpd:
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        try:
            url = f"http://127.0.0.1:{httpd.server_port}/"
            landscape = browser.new_page(device_scale_factor=2)
            landscape.on("pageerror", lambda e: errors.append(str(e)))
            landscape.goto(url + "landscape.html")
            paper = landscape.locator("canvas")
            assert paper.evaluate("c => [c.width, c.height]") == [1648, 1236]
            for width, height in [(1648, 1236), (600, 800), (320, 480)]:
                landscape.set_viewport_size({"width": width, "height": height})
                box = paper.bounding_box()
                assert 0 < box["width"] <= width and box["height"] <= height
                assert abs(box["width"] / box["height"] - 4 / 3) < 0.01
                assert landscape.evaluate("document.documentElement.scrollWidth <= innerWidth")
                for name in ["Diff", "Log", "Grid", "Prompt"]:
                    landscape.get_by_role("button", name=name).click()
                    assert paper.get_attribute("aria-label").startswith(name + ":")
                if width == 600:
                    landscape.screenshot(path=ART / "landscape.png", scale="css")
            landscape.goto(url + "landscape.html?cols=87&rows=28")
            expect(landscape.locator("#fit")).to_contain_text("Grid clipped")
            landscape.close()
            snapshot = subprocess.check_output(
                [BIN, "--snapshot"],
                input=b"$ echo test\n</script><script>bad()</script>\n",
            )
            page.route(
                url + "test.html",
                lambda route: route.fulfill(body=snapshot, content_type="text/html"),
            )
            page.goto(url + "test.html")
            expect(output).to_contain_text("</script><script>bad()</script>")
            expect(page.locator("header")).to_be_hidden()
            for width, height, font_size in [
                (320, 480, 13),
                (1204, 1280, 24),
                (2560, 1440, 34),
                (600, 800, 18),
            ]:
                page.set_viewport_size({"width": width, "height": height})
                expect(output).to_have_css("font-size", f"{font_size}px")
                box = output.bounding_box()
                assert box["width"] >= width - 32
                assert height * 0.9 < box["height"] <= height - box["y"]
                assert output.evaluate("el => el.scrollWidth <= el.clientWidth")
            output.tap()
            page.locator("#larger").tap()
            output.tap()
            page.set_viewport_size({"width": 1204, "height": 1280})
            expect(output).to_have_css("font-size", "25px")
            page.set_viewport_size({"width": 600, "height": 800})
            page.goto(url)
            expect(output).to_contain_text("OpenCode")
            page.screenshot(path=ART / "reader.png")
            page.get_by_text("Tests", exact=True).tap()
            page.locator("#prev").tap()
            expect(page.locator("#status")).to_have_text("Paused")
            page.keyboard.press("End")
            expect(page.locator("#position")).to_have_text("100%")
            page.locator("#invert").click()
            page.locator("#larger").click()
            for width, height in [(320, 480), (758, 1024), (1280, 800)]:
                page.set_viewport_size({"width": width, "height": height})
                page.wait_for_function(
                    "document.documentElement.scrollWidth <= innerWidth"
                )
                assert page.locator("#screen").bounding_box()["height"] > 100
                page.screenshot(path=ART / f"tests-{width}.png")
            page.get_by_text("Shell", exact=True).tap()
            expect(output).to_contain_text("git status")
        finally:
            httpd.shutdown()
    url = "http://127.0.0.1:8731/"
    with server("--stdin", "Build", stdin=subprocess.PIPE) as process:
        assert page.request.get(url + "panes").status == 403
        assert (
            page.request.get(
                url + "panes", headers={"Host": "invalid.test", "X-Consola": "1"}
            ).status
            == 403
        )
        page.goto(url)
        expect(output).to_have_text("Waiting for output…")
        expect(page.locator("header")).to_be_hidden()
        expect(page.locator("footer")).to_be_hidden()
        expect(page.locator("nav")).to_be_hidden()
        assert output.bounding_box()["height"] > 0.9 * page.viewport_size["height"]
        output.tap()
        expect(page.locator("header")).to_be_visible()
        output.focus()
        page.keyboard.press("Enter")
        expect(page.locator("header")).to_be_hidden()
        process.stdin.write(
            b"old\n" * 260 + b"\033[31mred\033[0m\n<script>bad()</script>\n"
        )
        process.stdin.flush()
        expect(output).to_contain_text("red\n<script>bad()</script>", timeout=8000)
        assert len(output.text_content().splitlines()) == 240
        page.keyboard.press("PageUp")
        process.stdin.write(b"changed\n")
        process.stdin.flush()
        expect(page.locator("#status")).to_contain_text("New output", timeout=8000)
        expect(output).not_to_contain_text("changed")
        output.tap()
        page.locator("#latest").tap()
        expect(output).to_contain_text("changed")
    with TemporaryDirectory() as tmp:
        rex = Path(tmp) / "rex"
        rex.write_text(
            '#!/bin/bash\n[[ $1 == capture && $2 == --trim && $3 == --block ]] || exit 1\nprintf "pane %s\\n" "$4"\n'
        )
        rex.chmod(0o700)
        with server(
            "--rex",
            "Dev",
            "Build",
            env={**os.environ, "PATH": tmp + ":" + os.environ["PATH"]},
        ):
            page.goto(url)
            expect(output).to_have_text("pane Dev")
            page.get_by_text("Build", exact=True).click()
            expect(output).to_have_text("pane Build")
            rex.chmod(0o600)
            try:
                expect(page.locator("#status")).to_contain_text("Offline", timeout=9000)
                expect(output).to_have_text("pane Build")
            finally:
                rex.chmod(0o700)
            expect(page.locator("#status")).to_have_text("Following", timeout=12000)
    assert not errors, errors
    browser.close()
    print("PASS: demo, touch, keyboard, stdin, pause/resume, simulated Rex")
