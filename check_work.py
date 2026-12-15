import os
import subprocess
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parent
URL = "http://127.0.0.1:8731/"

with sync_playwright() as playwright:
    browser = playwright.chromium.launch()
    page = browser.new_page(viewport={"width": 600, "height": 800})
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    app = subprocess.Popen(
        [ROOT / "target/release/consola", "--work"], cwd=ROOT, stderr=subprocess.PIPE
    )
    control = [
        "kitten",
        "@",
        "--to",
        f"unix:{os.environ['XDG_RUNTIME_DIR']}/consola-{app.pid}.sock",
    ]
    try:
        startup = app.stderr.readline()
        assert URL.encode() in startup, startup
        page.goto(URL)
        output = page.locator("#screen")
        expect(page.locator("#notice")).to_be_hidden(timeout=9000)
        assert page.request.get(URL + "screen").status == 403
        assert page.request.post(URL + "screen").status == 405
        assert (
            page.request.get(
                URL + "screen", headers={"Host": "invalid.test", "X-Consola": "1"}
            ).status
            == 403
        )
        subprocess.run(
            [*control, "send-text", "echo CONSOLA-(math 19 + 23)\\r"],
            check=True,
            timeout=4,
        )
        expect(output).to_contain_text("CONSOLA-42", timeout=6000)
        expect(page.locator("#cursor")).to_be_visible()
        subprocess.run(
            [
                *control,
                "send-text",
                "clear; pwd; bfd -t f -d 2 -E target; echo DISPLAY-(math 20 + 6)\\r",
            ],
            check=True,
            timeout=4,
        )
        expect(output).to_contain_text("DISPLAY-26", timeout=6000)
        expect(output).not_to_contain_text("CONSOLA-42")
        for w, h in [(600, 800), (1204, 1280), (800, 600)]:
            page.set_viewport_size({"width": w, "height": h})
            page.wait_for_function(
                'document.querySelector("main").scrollWidth <= innerWidth-18 && document.querySelector("main").scrollHeight <= innerHeight-18',
                timeout=3000,
            )
        subprocess.run([*control, "send-text", "exit\\r"], check=True, timeout=4)
        assert app.wait(timeout=6) == 0
        expect(output).to_be_empty(timeout=6000)
        expect(page.locator("#notice")).to_contain_text("disconnected")
        assert not errors, errors
        print(
            "PASS: live Fish commands, cursor, clear, resizing, read-only access, disconnect"
        )
    finally:
        if app.poll() is None:
            subprocess.run([*control, "close-window"], timeout=4, check=False)
            app.terminate()
            app.wait(timeout=5)
        browser.close()
