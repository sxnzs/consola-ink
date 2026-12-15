use crate::{ADDRESS, check_reader};
use axum::{
    Router,
    extract::State,
    http::{HeaderMap, StatusCode, header},
    response::{Html, IntoResponse},
    routing::get,
};
use std::{env, io, os::unix::fs::PermissionsExt, path::PathBuf, process, time::Duration};
use tokio::{net::TcpListener, process::Command, time::timeout};

#[derive(Clone)]
enum Display {
    Kitty(String),
    Session(String),
}

fn tmux_frame(data: &[u8]) -> Option<Vec<u8>> {
    let data = data.strip_suffix(b"\n")?;
    let offset = data.iter().rposition(|&b| b == b'\n')? + 1;
    let mut cursor = std::str::from_utf8(&data[offset..]).ok()?.split(':');
    let visible = match cursor.next()? {
        "1" => 'h',
        "0" => 'l',
        _ => return None,
    };
    let row = cursor.next()?.parse::<u16>().ok()?.checked_add(1)?;
    let col = cursor.next()?.parse::<u16>().ok()?.checked_add(1)?;
    let mut frame = data[..offset].to_vec();
    frame.extend_from_slice(format!("\x1b[?25{visible}\x1b[{row};{col}H\n").as_bytes());
    Some(frame)
}

async fn screen(
    State(display): State<Display>,
    headers: HeaderMap,
) -> Result<impl IntoResponse, StatusCode> {
    check_reader(&headers)?;
    let mut command = match &display {
        Display::Kitty(socket) => {
            let mut cmd = Command::new("kitten");
            cmd.args([
                "@",
                "--to",
                socket,
                "get-text",
                "--extent=screen",
                "--add-wrap-markers",
                "--add-cursor",
            ]);
            cmd
        }
        Display::Session(socket) => {
            let mut cmd = Command::new("tmux");
            cmd.args([
                "-N",
                "-S",
                socket,
                "capture-pane",
                "-p",
                "-t",
                "=work:",
                ";",
                "display-message",
                "-p",
                "-t",
                "=work:",
                "#{cursor_flag}:#{cursor_y}:#{cursor_x}",
            ]);
            cmd
        }
    };
    let output = timeout(Duration::from_secs(2), command.kill_on_drop(true).output())
        .await
        .map_err(|_| StatusCode::GATEWAY_TIMEOUT)?
        .map_err(|_| StatusCode::SERVICE_UNAVAILABLE)?;
    if !output.status.success() {
        return Err(StatusCode::SERVICE_UNAVAILABLE);
    }
    Ok((
        [
            (header::CONTENT_TYPE, "text/plain; charset=utf-8"),
            (header::CACHE_CONTROL, "no-store"),
            (header::X_CONTENT_TYPE_OPTIONS, "nosniff"),
        ],
        match display {
            Display::Kitty(_) => output.stdout,
            Display::Session(_) => tmux_frame(&output.stdout).ok_or(StatusCode::BAD_GATEWAY)?,
        },
    ))
}

pub async fn run() -> io::Result<()> {
    let runtime = PathBuf::from(
        env::var_os("XDG_RUNTIME_DIR")
            .ok_or_else(|| io::Error::other("Start --work in your desktop session"))?,
    );
    if !runtime.is_absolute() || runtime.metadata()?.permissions().mode() & 0o077 != 0 {
        return Err(io::Error::other("Expected a private XDG_RUNTIME_DIR"));
    }
    let listener = TcpListener::bind(ADDRESS).await?;
    let socket = format!("unix:{}/consola-{}.sock", runtime.display(), process::id());
    let mut terminal = Command::new("kitty")
        .args([
            "--config",
            "NONE",
            "--title",
            "Consola Ink · Work",
            "--listen-on",
            &socket,
            "-o",
            "allow_remote_control=socket-only",
            "-o",
            "font_family=Berkeley Mono Variable",
            "-o",
            "font_size=16",
            "-o",
            "window_padding_width=8",
            "-o",
            "background=#111315",
            "-o",
            "foreground=#efefeb",
            "-o",
            "cursor_blink_interval=0",
        ])
        .spawn()?;
    let app = router(Display::Kitty(socket));
    eprintln!("Type in Consola Ink · Work. Read-only mirror: http://{ADDRESS}/");
    tokio::select! {
        result = axum::serve(listener, app).into_future() => result,
        result = terminal.wait() => {
            if result?.success() { Ok(()) } else { Err(io::Error::other("Kitty exited with an error")) }
        }
    }
}

pub async fn session(socket: &str) -> io::Result<()> {
    let listener = TcpListener::bind(ADDRESS).await?;
    axum::serve(listener, router(Display::Session(socket.to_owned()))).await
}

fn router(display: Display) -> Router {
    Router::new()
        .route(
            "/",
            get(|| async {
                (
                    [
                        (header::X_FRAME_OPTIONS, "DENY"),
                        (header::CACHE_CONTROL, "no-store"),
                    ],
                    Html(include_str!("work.html")),
                )
            }),
        )
        .route("/screen", get(screen))
        .with_state(display)
}

#[test]
fn screen_protocol() {
    assert_eq!(
        tmux_frame(b"line\n\n1:1:3\n").unwrap(),
        b"line\n\n\x1b[?25h\x1b[2;4H\n"
    );
    assert_eq!(tmux_frame(b"\n0:0:0\n").unwrap(), b"\n\x1b[?25l\x1b[1;1H\n");
    for invalid in [b"".as_slice(), b"partial", b"\n1:1:\n", b"\n1:65535:0\n"] {
        assert!(tmux_frame(invalid).is_none());
    }
}
