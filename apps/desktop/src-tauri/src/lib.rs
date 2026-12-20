use std::io::{BufRead, BufReader};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::{Arc, Mutex};

/// Private JSON handshake emitted by `opsdock start --sidecar-handshake`.
/// Never persisted in CLI args, URLs, logs, or browser localStorage (A3 / ARC-14).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SidecarHandshake {
    pub instance_id: String,
    pub version: String,
    pub base_url: String,
    pub pairing_code: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum ConnectionMode {
    Local,
    Remote { base_url: String },
}

/// Manages ONLY the sidecar process spawned and owned by this desktop instance.
/// Pure Remote mode spawns ZERO sidecar. Exit NEVER touches independent user daemons (ARC-14).
pub struct SidecarManager {
    owned: Arc<Mutex<Option<Child>>>,
    mode: ConnectionMode,
}

impl SidecarManager {
    pub fn new(mode: ConnectionMode) -> Self {
        Self {
            owned: Arc::new(Mutex::new(None)),
            mode,
        }
    }

    pub fn mode(&self) -> &ConnectionMode {
        &self.mode
    }

    pub fn has_owned_process(&self) -> bool {
        self.owned.lock().unwrap().is_some()
    }

    pub fn owned_pid(&self) -> Option<u32> {
        self.owned.lock().unwrap().as_ref().map(|c| c.id())
    }

    /// Starts the Go sidecar ONLY when mode is `ConnectionMode::Local`.
    pub fn start_if_local(
        &self,
        binary: &PathBuf,
        config_path: &PathBuf,
        data_dir: &PathBuf,
    ) -> Result<Option<SidecarHandshake>, String> {
        if matches!(self.mode, ConnectionMode::Remote { .. }) {
            // Pure remote mode: MUST NOT spawn local sidecar (ARC-14 / ARC-35).
            return Ok(None);
        }

        let mut child = Command::new(binary)
            .arg("start")
            .arg("--config")
            .arg(config_path)
            .arg("--data-dir")
            .arg(data_dir)
            .arg("--listen")
            .arg("127.0.0.1:0")
            .arg("--sidecar-handshake")
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .spawn()
            .map_err(|e| format!("spawn sidecar failed: {e}"))?;

        let stdout = child
            .stdout
            .take()
            .ok_or_else(|| "missing sidecar stdout".to_string())?;
        let mut reader = BufReader::new(stdout);
        let mut line = String::new();
        reader
            .read_line(&mut line)
            .map_err(|e| format!("read handshake failed: {e}"))?;

        let hs = parse_handshake(&line)?;
        *self.owned.lock().unwrap() = Some(child);
        Ok(Some(hs))
    }

    /// Stops ONLY the child process owned by this manager.
    pub fn stop_owned(&self) {
        if let Some(mut child) = self.owned.lock().unwrap().take() {
            let _ = child.kill();
            let _ = child.wait();
        }
    }
}

impl Drop for SidecarManager {
    fn drop(&mut self) {
        self.stop_owned();
    }
}

fn json_str_field(raw: &str, key: &str) -> Option<String> {
    let needle = format!("\"{}\":\"", key);
    let start = raw.find(&needle)? + needle.len();
    let rest = &raw[start..];
    let end = rest.find('"')?;
    Some(rest[..end].to_string())
}

pub fn parse_handshake(line: &str) -> Result<SidecarHandshake, String> {
    let event = json_str_field(line, "event").unwrap_or_default();
    if event != "opsdock.ready" {
        return Err(format!("unexpected handshake event: {line}"));
    }
    Ok(SidecarHandshake {
        instance_id: json_str_field(line, "instanceId")
            .ok_or_else(|| "missing instanceId".to_string())?,
        version: json_str_field(line, "version").unwrap_or_default(),
        base_url: json_str_field(line, "baseUrl").ok_or_else(|| "missing baseUrl".to_string())?,
        pairing_code: json_str_field(line, "pairingCode").unwrap_or_default(),
    })
}

/// File-based single-instance guard for desktop launches (ARC-14).
pub fn acquire_single_instance_marker(dir: &PathBuf) -> Result<PathBuf, String> {
    std::fs::create_dir_all(dir).map_err(|e| e.to_string())?;
    let marker = dir.join("desktop.instance.lock");
    match std::fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .open(&marker)
    {
        Ok(_) => Ok(marker),
        Err(e) => Err(format!("single-instance lock held: {e}")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::time::{SystemTime, UNIX_EPOCH};

    fn temp_dir(tag: &str) -> PathBuf {
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap()
            .as_nanos();
        let p = std::env::temp_dir().join(format!("opsdock-tauri-{tag}-{nanos}"));
        std::fs::create_dir_all(&p).unwrap();
        p
    }

    #[test]
    fn remote_mode_never_spawns_sidecar() {
        let mgr = SidecarManager::new(ConnectionMode::Remote {
            base_url: "https://team.opsdock.example".into(),
        });
        let dummy = PathBuf::from("/nonexistent/opsdock");
        let res = mgr.start_if_local(&dummy, &dummy, &dummy).unwrap();
        assert!(res.is_none());
        assert!(!mgr.has_owned_process());
    }

    #[test]
    fn single_instance_guard_blocks_duplicate() {
        let d = temp_dir("single");
        let lock = acquire_single_instance_marker(&d).unwrap();
        assert!(acquire_single_instance_marker(&d).is_err());
        let _ = std::fs::remove_file(lock);
        let _ = std::fs::remove_dir_all(d);
    }

    #[test]
    fn local_sidecar_handshake_and_owned_cleanup_only() {
        let repo_root = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
            .join("..")
            .join("..")
            .join("..");
        let sidecar = repo_root
            .join("apps/desktop/src-tauri/binaries/opsdock-aarch64-apple-darwin");
        if !sidecar.exists() {
            eprintln!("skipping live sidecar test: binary not staged yet");
            return;
        }
        let cfg = repo_root.join("configs/local.yaml");

        // Start an independent user daemon first; desktop exit MUST leave it alive!
        let daemon_dir = temp_dir("daemon");
        let mut independent = Command::new(&sidecar)
            .args(["start", "--config"])
            .arg(&cfg)
            .arg("--data-dir")
            .arg(&daemon_dir)
            .arg("--listen")
            .arg("127.0.0.1:0")
            .arg("--sidecar-handshake")
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .spawn()
            .unwrap();
        let mut dr = BufReader::new(independent.stdout.take().unwrap());
        let mut dl = String::new();
        dr.read_line(&mut dl).unwrap();
        let _daemon_hs = parse_handshake(&dl).unwrap();

        // Now start desktop-owned sidecar in its own dataDir
        let owned_dir = temp_dir("owned");
        let mgr = SidecarManager::new(ConnectionMode::Local);
        let hs = mgr
            .start_if_local(&sidecar, &cfg, &owned_dir)
            .unwrap()
            .expect("expected handshake in local mode");
        assert!(hs.base_url.starts_with("http://127.0.0.1:"));
        assert!(!hs.pairing_code.is_empty());
        assert!(mgr.has_owned_process());

        // Stop desktop-owned sidecar -> independent daemon MUST still be running!
        mgr.stop_owned();
        assert!(!mgr.has_owned_process());
        assert!(independent.try_wait().unwrap().is_none(), "independent daemon was killed!");

        // Cleanup independent daemon
        let _ = independent.kill();
        let _ = independent.wait();
        let _ = std::fs::remove_dir_all(daemon_dir);
        let _ = std::fs::remove_dir_all(owned_dir);
    }
}
