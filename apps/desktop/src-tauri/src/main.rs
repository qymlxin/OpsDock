use opsdock_desktop_shell::{ConnectionMode, SidecarManager};

fn main() {
    let mgr = SidecarManager::new(ConnectionMode::Local);
    println!(
        "OpsDock desktop shell ready (mode={:?}, thin host delegating business logic to Go sidecar)",
        mgr.mode()
    );
}
