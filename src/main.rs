use axum::{
    Router,
    extract::State,
    http::{HeaderMap, StatusCode, header},
    response::Html,
    routing::get,
};
use std::{
    env,
    io::{self, Read},
    process::Stdio,
    sync::{Arc, Mutex},
    time::Duration,
};
use tokio::{
    io::{AsyncReadExt, AsyncWriteExt},
    process::Command,
    time::{sleep, timeout},
};

mod work;

const ADDRESS: &str = "127.0.0.1:8731";
const PAGE: &str = include_str!("index.html");
const LIMIT: usize = 64 * 1024;
type Shared<T> = Arc<Mutex<T>>;

enum Source {
    Pipe(String, Shared<Vec<u8>>),
    Rex(Vec<String>),
}

fn append(buf: &mut Vec<u8>, bytes: &[u8]) {
    buf.extend_from_slice(bytes);
    if buf.len() > LIMIT {
        buf.drain(..buf.len() - LIMIT);
    }
}

fn read_input(mut on_chunk: impl FnMut(&[u8])) -> io::Result<()> {
    let mut input = io::stdin().lock();
    let mut block = [0; 8192];
    loop {
        match input.read(&mut block) {
            Ok(0) => return Ok(()),
            Ok(n) => on_chunk(&block[..n]),
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(e) => return Err(e),
        }
    }
}

fn pipe(name: String) -> Source {
    let data = Shared::<Vec<u8>>::default();
    let dest = data.clone();
    std::thread::spawn(move || {
        if let Err(e) = read_input(|chunk| append(&mut dest.lock().unwrap(), chunk)) {
            eprintln!("stdin: {e}");
        }
    });
    Source::Pipe(name, data)
}

async fn capture(name: &str) -> io::Result<Vec<u8>> {
    let mut child = Command::new("rex")
        .args(["capture", "--trim", "--block", name])
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .kill_on_drop(true)
        .spawn()?;
    let mut output = child.stdout.take().unwrap();
    let mut buf = Vec::new();
    let mut block = [0; 8192];
    loop {
        let n = output.read(&mut block).await?;
        if n == 0 {
            break;
        }
        append(&mut buf, &block[..n]);
    }
    if !child.wait().await?.success() {
        return Err(io::Error::other("rex capture failed"));
    }
    Ok(buf)
}

async fn filter(tool: &str, args: &[&str], input: &[u8]) -> io::Result<Vec<u8>> {
    let mut child = Command::new(tool)
        .args(args)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .kill_on_drop(true)
        .spawn()
        .map_err(|e| io::Error::new(e.kind(), format!("{tool}: {e}")))?;
    let mut stdin = child.stdin.take().unwrap();
    let write = async move { stdin.write_all(input).await };
    let (_, out) = tokio::try_join!(write, child.wait_with_output())?;
    if !out.status.success() {
        return Err(io::Error::other(format!("{tool} failed")));
    }
    Ok(out.stdout)
}

async fn pane(name: &str, bytes: &[u8]) -> io::Result<String> {
    let text = String::from_utf8_lossy(bytes).replace('\0', "");
    let screen = filter("bawk", &[include_str!("screen.awk")], text.as_bytes()).await?;
    let json = filter(
        "bjq",
        &["-Rsc", "--arg", "name", name, "{name:$name,text:.}"],
        &screen,
    )
    .await?;
    String::from_utf8(json).map_err(io::Error::other)
}

fn offline(panes: &[String]) -> String {
    let data = panes.join(",").replace('<', "\\u003c");
    PAGE.replace("/*DEMO*/null", &format!("[{data}]"))
}

async fn snapshot_page() -> io::Result<String> {
    let mut buf = Vec::new();
    read_input(|chunk| append(&mut buf, chunk))?;
    Ok(offline(&[pane("Shell", &buf).await?]))
}

async fn demo() -> io::Result<String> {
    let agent = pane("OpenCode", include_bytes!("demo.txt")).await?;
    let shell = pane("Shell", b"$ pwd\n/home/dev/projects/consola\n\n$ git status -sb\n## main\n M src/reader.js\n M tests/reader.js\n\n$ git diff --stat\n src/reader.js   | 14 ++++++++++----\n tests/reader.js |  6 ++++++\n\n 2 files changed\n 16 insertions, 4 deletions\n\n$ ").await?;
    let mut log = String::from("$ npm test\n\n");
    for size in [14, 16, 18, 20, 22, 24] {
        for width in [320, 400, 600, 758, 800, 1072] {
            log.push_str(&format!("PASS  reflow  {width:4}px  type {size}px\n"));
        }
    }
    log.push_str("\n36 passed, 0 failed\n");
    let tests = pane("Tests", log.as_bytes()).await?;
    Ok(offline(&[agent, shell, tests]))
}

async fn snapshot(source: &Source) -> io::Result<String> {
    match source {
        Source::Pipe(name, data) => {
            let buf = data.lock().unwrap().clone();
            Ok(format!("[{}]", pane(name, &buf).await?))
        }
        Source::Rex(names) => {
            let mut panes = Vec::new();
            for name in names {
                let bytes = timeout(Duration::from_secs(5), capture(name)).await??;
                panes.push(pane(name, &bytes).await?);
            }
            Ok(format!("[{}]", panes.join(",")))
        }
    }
}

fn check_reader(headers: &HeaderMap) -> Result<(), StatusCode> {
    if headers.get(header::HOST).and_then(|v| v.to_str().ok()) != Some(ADDRESS)
        || headers.get("x-consola").and_then(|v| v.to_str().ok()) != Some("1")
    {
        return Err(StatusCode::FORBIDDEN);
    }
    Ok(())
}

async fn feed(
    State(state): State<Shared<Option<String>>>,
    headers: HeaderMap,
) -> Result<impl axum::response::IntoResponse, StatusCode> {
    check_reader(&headers)?;
    let json = state
        .lock()
        .unwrap()
        .clone()
        .ok_or(StatusCode::SERVICE_UNAVAILABLE)?;
    Ok((
        [
            (header::CONTENT_TYPE, "application/json"),
            (header::CACHE_CONTROL, "no-store"),
        ],
        json,
    ))
}

#[tokio::main(flavor = "current_thread")]
async fn main() -> io::Result<()> {
    let args = env::args().skip(1).collect::<Vec<_>>();
    let source = match args.as_slice() {
        [flag] if flag == "--work" => return work::run().await,
        [flag, socket] if flag == "--session" => return work::session(socket).await,
        [flag] if flag == "--snapshot" => {
            print!("{}", snapshot_page().await?);
            return Ok(());
        }
        [flag] if flag == "--demo" => {
            print!("{}", demo().await?);
            return Ok(());
        }
        [flag, name] if flag == "--stdin" && !name.trim().is_empty() => pipe(name.clone()),
        [flag, names @ ..]
            if flag == "--rex"
                && (1..=3).contains(&names.len())
                && names.iter().all(|n| !n.trim().is_empty()) =>
        {
            Source::Rex(names.to_vec())
        }
        _ => {
            return Err(io::Error::other(
                "usage: consola --work | --session SOCKET | --demo | --snapshot | --stdin NAME | --rex BLOCK [BLOCK [BLOCK]]",
            ));
        }
    };
    let listener = tokio::net::TcpListener::bind(ADDRESS).await?;
    let state = Arc::new(Mutex::new(Some(snapshot(&source).await?)));
    let app = Router::new()
        .route("/", get(|| async { Html(PAGE) }))
        .route("/panes", get(feed))
        .with_state(state.clone());
    tokio::spawn(async move {
        loop {
            sleep(Duration::from_secs(3)).await;
            let next = snapshot(&source)
                .await
                .inspect_err(|e| eprintln!("refresh: {e}"))
                .ok();
            *state.lock().unwrap() = next;
        }
    });
    eprintln!("Consola Ink · read-only · http://{ADDRESS}/");
    axum::serve(listener, app).await
}
