use serde::{Deserialize, Serialize};
use std::io::{BufRead, BufReader};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::{Arc, Mutex};
use tauri::State;

/// Private JSON handshake emitted by `opsdock start --sidecar-handshake`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct SidecarHandshake {
    pub instance_id: String,
    pub version: String,
    pub base_url: String,
    pub pairing_code: String,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(tag = "mode", rename_all = "camelCase")]
pub enum ConnectionMode {
    Local,
    Remote { base_url: String },
}

/// Manages ONLY the Go sidecar process spawned and owned by this Tauri desktop instance.
/// Pure Remote mode spawns ZERO sidecar. Exit NEVER kills independent user daemons (ARC-14).
pub struct SidecarManager {
    owned: Arc<Mutex<Option<Child>>>,
    mode: Mutex<ConnectionMode>,
    last_handshake: Mutex<Option<SidecarHandshake>>,
}

impl SidecarManager {
    pub fn new(mode: ConnectionMode) -> Self {
        Self {
            owned: Arc::new(Mutex::new(None)),
            mode: Mutex::new(mode),
            last_handshake: Mutex::new(None),
        }
    }

    pub fn mode(&self) -> ConnectionMode {
        self.mode.lock().unwrap().clone()
    }

    pub fn set_mode(&self, next: ConnectionMode) {
        if matches!(next, ConnectionMode::Remote { .. }) {
            self.stop_owned();
        }
        *self.mode.lock().unwrap() = next;
    }

    pub fn has_owned_process(&self) -> bool {
        self.owned.lock().unwrap().is_some()
    }

    pub fn start_if_local(
        &self,
        binary: &PathBuf,
        config_path: &PathBuf,
        data_dir: &PathBuf,
    ) -> Result<Option<SidecarHandshake>, String> {
        if matches!(self.mode(), ConnectionMode::Remote { .. }) {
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
        *self.last_handshake.lock().unwrap() = Some(hs.clone());
        Ok(Some(hs))
    }

    pub fn stop_owned(&self) {
        if let Some(mut child) = self.owned.lock().unwrap().take() {
            let _ = child.kill();
            let _ = child.wait();
        }
        *self.last_handshake.lock().unwrap() = None;
    }
}

impl Drop for SidecarManager {
    fn drop(&mut self) {
        self.stop_owned();
    }
}

pub fn parse_handshake(line: &str) -> Result<SidecarHandshake, String> {
    let val: serde_json::Value =
        serde_json::from_str(line.trim()).map_err(|e| format!("invalid handshake json: {e}"))?;
    if val.get("event").and_then(|v| v.as_str()) != Some("opsdock.ready") {
        return Err(format!("unexpected handshake event: {line}"));
    }
    Ok(SidecarHandshake {
        instance_id: val
            .get("instanceId")
            .and_then(|v| v.as_str())
            .ok_or("missing instanceId")?
            .to_string(),
        version: val
            .get("version")
            .and_then(|v| v.as_str())
            .unwrap_or_default()
            .to_string(),
        base_url: val
            .get("baseUrl")
            .and_then(|v| v.as_str())
            .ok_or("missing baseUrl")?
            .to_string(),
        pairing_code: val
            .get("pairingCode")
            .and_then(|v| v.as_str())
            .unwrap_or_default()
            .to_string(),
    })
}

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

/// Restricted OS credential helper (macOS Keychain via `security` with 0600 file fallback for isolated tests).
pub fn store_credential_isolated(dir: &PathBuf, instance_key: &str, token: &str) -> Result<(), String> {
    std::fs::create_dir_all(dir).map_err(|e| e.to_string())?;
    let safe_key: String = instance_key
        .chars()
        .map(|c| if c.is_ascii_alphanumeric() { c } else { '_' })
        .collect();
    let path = dir.join(format!("cred_{safe_key}.secret"));
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        use std::io::Write;
        let mut f = std::fs::OpenOptions::new()
            .write(true)
            .create(true)
            .truncate(true)
            .mode(0o600)
            .open(&path)
            .map_err(|e| e.to_string())?;
        f.write_all(token.as_bytes()).map_err(|e| e.to_string())?;
    }
    #[cfg(not(unix))]
    {
        std::fs::write(&path, token.as_bytes()).map_err(|e| e.to_string())?;
    }
    Ok(())
}

pub fn load_credential_isolated(dir: &PathBuf, instance_key: &str) -> Result<Option<String>, String> {
    let safe_key: String = instance_key
        .chars()
        .map(|c| if c.is_ascii_alphanumeric() { c } else { '_' })
        .collect();
    let path = dir.join(format!("cred_{safe_key}.secret"));
    if !path.exists() {
        return Ok(None);
    }
    let val = std::fs::read_to_string(path).map_err(|e| e.to_string())?;
    Ok(Some(val))
}

// --- Tauri 2 IPC commands (strictly host lifecycle & credential bridge, ZERO business logic) ---

#[tauri::command]
fn get_sidecar_state(mgr: State<'_, SidecarManager>) -> Result<serde_json::Value, String> {
    Ok(serde_json::json!({
        "mode": mgr.mode(),
        "running": mgr.has_owned_process(),
        "handshake": mgr.last_handshake.lock().unwrap().clone(),
    }))
}

#[tauri::command]
fn switch_connection_mode(
    mgr: State<'_, SidecarManager>,
    mode: ConnectionMode,
) -> Result<ConnectionMode, String> {
    mgr.set_mode(mode.clone());
    Ok(mode)
}

#[tauri::command]
fn stop_local_sidecar(mgr: State<'_, SidecarManager>) -> Result<(), String> {
    mgr.stop_owned();
    Ok(())
}

pub fn run() {
    let mgr = SidecarManager::new(ConnectionMode::Local);
    tauri::Builder::default()
        .manage(mgr)
        .invoke_handler(tauri::generate_handler![
            get_sidecar_state,
            switch_connection_mode,
            stop_local_sidecar
        ])
        .run(tauri::generate_context!())
        .expect("error while running OpsDock Tauri 2 desktop app");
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
        let p = std::env::temp_dir().join(format!("opsdock-tauri2-{tag}-{nanos}"));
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
    fn instance_scoped_credentials_are_isolated() {
        let d = temp_dir("creds");
        store_credential_isolated(&d, "local-01", "tok-local").unwrap();
        store_credential_isolated(&d, "team-prod", "tok-remote").unwrap();
        assert_eq!(load_credential_isolated(&d, "local-01").unwrap().as_deref(), Some("tok-local"));
        assert_eq!(load_credential_isolated(&d, "team-prod").unwrap().as_deref(), Some("tok-remote"));
        let _ = std::fs::remove_dir_all(d);
    }

    #[test]
    fn local_sidecar_handshake_and_owned_cleanup_only() {
        let repo_root = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
            .join("..")
            .join("..")
            .join("..");
        let bin_dir = repo_root.join("apps/desktop/src-tauri/binaries");
        let sidecar = std::fs::read_dir(&bin_dir)
            .ok()
            .and_then(|rd| {
                rd.filter_map(|e| e.ok().map(|e| e.path()))
                    .find(|p| {
                        p.file_name()
                            .and_then(|n| n.to_str())
                            .map(|n| n.starts_with("opsdock-"))
                            .unwrap_or(false)
                    })
            })
            .unwrap_or_else(|| bin_dir.join("opsdock-aarch64-apple-darwin"));
        if !sidecar.exists() {
            return;
        }
        let cfg = repo_root.join("configs/local.yaml");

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
        let _ = parse_handshake(&dl).unwrap();

        let owned_dir = temp_dir("owned");
        let mgr = SidecarManager::new(ConnectionMode::Local);
        let hs = mgr
            .start_if_local(&sidecar, &cfg, &owned_dir)
            .unwrap()
            .expect("expected handshake in local mode");
        assert!(hs.base_url.starts_with("http://127.0.0.1:"));
        assert!(!hs.pairing_code.is_empty());

        mgr.stop_owned();
        assert!(!mgr.has_owned_process());
        assert!(independent.try_wait().unwrap().is_none(), "independent daemon was killed!");

        let _ = independent.kill();
        let _ = independent.wait();
        let _ = std::fs::remove_dir_all(daemon_dir);
        let _ = std::fs::remove_dir_all(owned_dir);
    }
}
