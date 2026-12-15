"""Synthetic terminal output for the landscape preview, local A/B and device filming."""

import argparse
import json
import sys
import time


def page(title, body, row, col):
    lines = body.strip("\n").splitlines()
    assert len(lines) <= 28
    return {"title": title, "lines": lines, "row": row, "col": col}


grid = ["+" + "-" * 86 + "+"] + ["|" + " " * 86 + "|"] * 26
grid.append(grid[0])
for at, text in [
    (2, "88 columns  /  28 rows"),
    (4, "0 O   1 l I   5 S   8 B"),
    (6, "Wide: 界   Combining: e\u0301   End: |"),
    (24, "Bottom right: cursor"),
]:
    grid[at] = "|   " + text.ljust(83 - text.count("界") + text.count("\u0301")) + "|"

pages = [
    page(
        "Prompt",
        """
  ~/projects/consola-ink  main
  $ make check

    Running terminal checks

    ok    capture active pane and cursor
    ok    preserve indentation and blank lines
    ok    clear a shortened line
    ok    reconnect to the work session

  4 passed, 0 failed

  $ git status --short
   M link/view.go
   M link/main_test.go

  $""",
        17,
        5,
    ),
    page(
        "Diff",
        """
  $ git diff -- link/view.go

  diff --git a/link/view.go b/link/view.go
  --- a/link/view.go
  +++ b/link/view.go
  @@ -111,9 +111,8 @@
       for {
           data, next, err := fetch(client, url, tag)
           tag = next
  -        delay := 350 * time.Millisecond
  +        delay := pace.delay(data != nil, err)
           if err != nil {
               offline = true
               tag = ""
  -            delay = 3 * time.Second
           }
       }

  $""",
        19,
        5,
    ),
    page(
        "Log",
        "\n".join(
            f"  {n:04}  frame  {n * 13:04}   capture {1 + n % 5:2} ms   rows {n % 8 + 1:2}   ok"
            for n in range(1, 28)
        ),
        28,
        3,
    ),
    page("Grid", "\n".join(grid), 27, 87),
]


def events(full):
    # Each record is (hold after write in ms, ANSI bytes as text, optional marker).
    for p in pages:
        body = "\r\n".join(p["lines"])
        yield (
            3000 if full else 500,
            f"\033[2J\033[H{body}\033[{p['row']};{p['col']}H",
            "",
        )
    yield (500, "\033[2;2H", "")  # cursor only
    yield (500, "\033[2J\033[HLong line to erase: 0123456789", "")
    yield (600000 if full else 1500, "\r\033[KIdle", "")
    for n in range(20 if full else 1):
        mark = f"Wake-{n:02}"
        yield (5000 if full else 1000, "\r\033[K" + mark, mark)
    for n in range(100):
        mark = f"Type-{n:03}"
        yield (100, "\r\033[K" + mark, mark)
    for n in range(1200 if full else 40):
        yield (50, f"\r\nLog {n:04}  capture complete", "")
    yield (1500, "\033[2J\033[HINK-DONE\033[28;88H", "INK-DONE")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument(
        "--preview", action="store_true", help="generate the demo fixture"
    )
    mode.add_argument(
        "--events", action="store_true", help="emit timed records for the local test"
    )
    mode.add_argument(
        "--emit", action="store_true", help="play directly in this 88 × 28 terminal"
    )
    parser.add_argument(
        "--full",
        action="store_true",
        help="include 10 min idle, 20 wakes and 60 s logs",
    )
    args = parser.parse_args()
    if args.preview:
        print("const pages = " + json.dumps(pages) + ";")
    elif args.events:
        print(
            json.dumps(
                [
                    {"hold": ms, "text": text, "marker": m}
                    for ms, text, m in events(args.full)
                ]
            )
        )
    else:
        deadline = time.monotonic()
        for ms, text, _ in events(args.full):
            sys.stdout.write(text)
            sys.stdout.flush()
            deadline += ms / 1000
            time.sleep(max(0, deadline - time.monotonic()))


if __name__ == "__main__":
    main()
