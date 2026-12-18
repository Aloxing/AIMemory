#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use serde::Deserialize;
use std::fs::File;
use std::io::{BufRead, BufReader, Read};
use std::path::{Path, PathBuf};
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::Mutex;
use std::time::{Duration, Instant};
use tauri::{Manager, State};

const DEFAULT_CORE_PORT: u16 = 8787;
const DESKTOP_PREFERENCES_FILE: &str = "desktop-preferences.json";

#[derive(Clone, serde::Serialize)]
struct ServiceInfo {
    base_url: String,
    token: String,
    host: String,
    port: u16,
    preferred_port: u16,
    port_fallback: bool,
    version: String,
    data_dir: String,
}

#[derive(Clone, serde::Serialize, serde::Deserialize, Default)]
struct DesktopPreferences {
    #[serde(default)]
    core_port: Option<u16>,
}

#[derive(serde::Serialize)]
struct CorePortUpdate {
    preferred_port: u16,
    restart_required: bool,
}

#[derive(serde::Serialize)]
struct RestoreOutcome {
    restored: bool,
    restarted: bool,
    service: Option<ServiceInfo>,
    message: String,
}

#[derive(Deserialize)]
struct ReadyInfo {
    #[serde(default = "default_host")]
    host: String,
    port: u16,
    token: String,
    #[serde(default)]
    version: String,
    #[serde(default)]
    data_dir: String,
}

fn default_host() -> String {
    "127.0.0.1".to_string()
}

fn valid_core_port(port: u16) -> bool {
    (1024..=65535).contains(&port)
}

fn preferences_path(directory: &Path) -> PathBuf {
    directory.join(DESKTOP_PREFERENCES_FILE)
}

fn load_preferences(directory: &Path) -> DesktopPreferences {
    std::fs::read_to_string(preferences_path(directory))
        .ok()
        .and_then(|text| serde_json::from_str::<DesktopPreferences>(&text).ok())
        .unwrap_or_default()
}

fn save_preferences(directory: &Path, preferences: &DesktopPreferences) -> Result<(), String> {
    std::fs::create_dir_all(directory).map_err(|e| format!("创建数据目录失败: {e}"))?;
    let body = serde_json::to_string_pretty(preferences)
        .map_err(|e| format!("序列化桌面配置失败: {e}"))?;
    std::fs::write(preferences_path(directory), format!("{body}\n"))
        .map_err(|e| format!("保存桌面配置失败: {e}"))
}

fn preferred_core_port(directory: &Path) -> u16 {
    load_preferences(directory)
        .core_port
        .filter(|port| valid_core_port(*port))
        .unwrap_or(DEFAULT_CORE_PORT)
}

struct ServiceRuntime {
    child: Child,
    // Keeping stdin alive is intentional: when the desktop process exits
    // (including crashes), the pipe closes and the Go service shuts itself down.
    _stdin: Option<ChildStdin>,
    info: ServiceInfo,
}

struct AppState {
    runtime: Mutex<Option<Result<ServiceRuntime, String>>>,
}

#[tauri::command]
fn service_info(state: State<'_, AppState>) -> Result<ServiceInfo, String> {
    let guard = state
        .runtime
        .lock()
        .map_err(|_| "service state lock is poisoned".to_string())?;
    match guard.as_ref() {
        Some(Ok(runtime)) => Ok(runtime.info.clone()),
        Some(Err(message)) => Err(message.clone()),
        None => Err("Core Service has not been started yet".to_string()),
    }
}

#[tauri::command]
fn set_core_port(app: tauri::AppHandle, port: u16) -> Result<CorePortUpdate, String> {
    if !valid_core_port(port) {
        return Err("端口必须在 1024-65535 之间".to_string());
    }
    let directory = data_dir(&app)?;
    let mut preferences = load_preferences(&directory);
    preferences.core_port = Some(port);
    save_preferences(&directory, &preferences)?;
    Ok(CorePortUpdate {
        preferred_port: port,
        restart_required: true,
    })
}

#[tauri::command]
fn clear_webview_cache(window: tauri::WebviewWindow) -> Result<(), String> {
    window
        .clear_all_browsing_data()
        .map_err(|error| format!("清理 WebView 缓存失败: {error}"))
}

#[tauri::command]
fn restart_core(app: tauri::AppHandle) -> Result<ServiceInfo, String> {
    let old = take_runtime(&app)?;
    if let Some(Ok(runtime)) = old {
        stop_service(runtime);
    }
    let result = spawn_service(&app);
    let info = result.as_ref().ok().map(|runtime| runtime.info.clone());
    let error = result.as_ref().err().cloned();
    store_runtime(&app, result)?;
    match info {
        Some(info) => Ok(info),
        None => Err(error.unwrap_or_else(|| "Core Service 重启失败".to_string())),
    }
}

#[tauri::command]
fn save_backup_as(app: tauri::AppHandle, name: String) -> Result<Option<String>, String> {
    let source = resolve_backup_name(&app, &name)?;
    validate_sqlite_file(&source)?;
    let Some(target) = rfd::FileDialog::new()
        .set_title("另存为数据库备份")
        .set_file_name(&name)
        .add_filter("SQLite 数据库", &["db"])
        .save_file()
    else {
        return Ok(None);
    };
    if target != source {
        if let Some(parent) = target.parent() {
            std::fs::create_dir_all(parent)
                .map_err(|error| format!("创建目标目录失败: {error}"))?;
        }
        std::fs::copy(&source, &target).map_err(|error| format!("保存备份失败: {error}"))?;
    }
    Ok(Some(target.to_string_lossy().to_string()))
}

#[tauri::command]
fn pick_backup_file() -> Option<String> {
    rfd::FileDialog::new()
        .set_title("选择要恢复的数据库备份")
        .add_filter("SQLite 数据库", &["db", "sqlite", "sqlite3"])
        .pick_file()
        .map(|path| path.to_string_lossy().to_string())
}

#[tauri::command]
fn restore_backup(
    app: tauri::AppHandle,
    source: String,
    safety: String,
) -> Result<RestoreOutcome, String> {
    let data_directory = data_dir(&app)?;
    let database_path = data_directory.join("database").join("aimemory.db");
    let source_path = resolve_restore_source(&app, &source)?;
    let safety_path = resolve_backup_name(&app, &safety)?;
    validate_sqlite_file(&source_path)?;
    validate_sqlite_file(&safety_path)?;
    validate_aimemory_backup(&app, &source_path)?;
    validate_aimemory_backup(&app, &safety_path)?;
    if source_path == database_path {
        return Err("不能从当前正在使用的数据库文件恢复".to_string());
    }

    let old = take_runtime(&app)?;
    if let Some(Ok(runtime)) = old {
        stop_service(runtime);
    }

    if let Err(error) = install_database_file(&database_path, &source_path) {
        let rollback = install_database_file(&database_path, &safety_path);
        let restart = spawn_service(&app);
        let service = restart.as_ref().ok().map(|runtime| runtime.info.clone());
        let message = match (&rollback, &restart) {
            (Ok(()), Ok(_)) => {
                format!("恢复数据库失败，已回退到恢复前备份。原因: {error}")
            }
            (Ok(()), Err(restart_error)) => {
                format!("恢复数据库失败，回退数据库后 Core 仍无法启动: {error}; {restart_error}")
            }
            (Err(rollback_error), _) => {
                format!("恢复数据库失败，且回退恢复前备份也失败: {error}; {rollback_error}")
            }
        };
        store_runtime(&app, restart)?;
        return Ok(RestoreOutcome {
            restored: false,
            restarted: true,
            service,
            message,
        });
    }

    match spawn_service(&app) {
        Ok(runtime) => {
            let service = runtime.info.clone();
            store_runtime(&app, Ok(runtime))?;
            Ok(RestoreOutcome {
                restored: true,
                restarted: true,
                service: Some(service),
                message: "数据库已恢复，Core Service 已重启".to_string(),
            })
        }
        Err(start_error) => {
            let rollback = install_database_file(&database_path, &safety_path);
            let restarted = spawn_service(&app);
            let service = restarted.as_ref().ok().map(|runtime| runtime.info.clone());
            let message = match rollback {
                Ok(()) => format!("备份无法启动，已回退到恢复前备份: {start_error}"),
                Err(rollback_error) => {
                    format!("备份无法启动，且回退恢复前备份失败: {start_error}; {rollback_error}")
                }
            };
            store_runtime(&app, restarted)?;
            Ok(RestoreOutcome {
                restored: false,
                restarted: true,
                service,
                message,
            })
        }
    }
}

fn take_runtime(
    app: &tauri::AppHandle,
) -> Result<Option<Result<ServiceRuntime, String>>, String> {
    let state = app.state::<AppState>();
    let mut guard = state
        .runtime
        .lock()
        .map_err(|_| "service state lock is poisoned".to_string())?;
    Ok(guard.take())
}

fn store_runtime(
    app: &tauri::AppHandle,
    result: Result<ServiceRuntime, String>,
) -> Result<(), String> {
    let state = app.state::<AppState>();
    let mut guard = state
        .runtime
        .lock()
        .map_err(|_| "service state lock is poisoned".to_string())?;
    *guard = Some(result);
    Ok(())
}

fn stop_service(mut runtime: ServiceRuntime) {
    runtime._stdin = None;
    let deadline = Instant::now() + Duration::from_secs(8);
    loop {
        match runtime.child.try_wait() {
            Ok(Some(_)) => return,
            Ok(None) if Instant::now() < deadline => {
                std::thread::sleep(Duration::from_millis(100));
            }
            _ => {
                let _ = runtime.child.kill();
                let _ = runtime.child.wait();
                return;
            }
        }
    }
}

fn validate_backup_name(name: &str) -> Result<(), String> {
    let trimmed = name.trim();
    if trimmed.is_empty()
        || trimmed.contains('/')
        || trimmed.contains('\\')
        || trimmed.contains("..")
        || !trimmed.to_ascii_lowercase().ends_with(".db")
    {
        return Err("备份文件名无效".to_string());
    }
    Ok(())
}

fn backups_directory(app: &tauri::AppHandle) -> Result<PathBuf, String> {
    Ok(data_dir(app)?.join("exports").join("backups"))
}

fn resolve_backup_name(app: &tauri::AppHandle, name: &str) -> Result<PathBuf, String> {
    validate_backup_name(name)?;
    Ok(backups_directory(app)?.join(name.trim()))
}

fn resolve_restore_source(app: &tauri::AppHandle, source: &str) -> Result<PathBuf, String> {
    let path = PathBuf::from(source);
    if path.is_absolute() {
        Ok(path)
    } else {
        resolve_backup_name(app, source)
    }
}

fn validate_sqlite_file(path: &Path) -> Result<(), String> {
    let metadata = std::fs::metadata(path).map_err(|error| {
        format!("无法读取数据库文件 {}: {error}", path.to_string_lossy())
    })?;
    if !metadata.is_file() {
        return Err(format!("不是数据库文件: {}", path.to_string_lossy()));
    }
    if metadata.len() < 100 {
        return Err("数据库文件过小，无法作为恢复来源".to_string());
    }
    let mut file = File::open(path).map_err(|error| format!("打开数据库文件失败: {error}"))?;
    let mut header = [0_u8; 16];
    file.read_exact(&mut header)
        .map_err(|error| format!("读取数据库文件头失败: {error}"))?;
    if &header != b"SQLite format 3\0" {
        return Err("所选文件不是有效 SQLite 数据库".to_string());
    }
    Ok(())
}

fn validate_aimemory_backup(app: &tauri::AppHandle, path: &Path) -> Result<(), String> {
    let binary = core_binary(app)?;
    let mut command = Command::new(&binary);
    command.arg("--validate-backup").arg(path);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        command.creation_flags(CREATE_NO_WINDOW);
    }
    let output = command
        .output()
        .map_err(|error| format!("启动数据库备份校验失败: {error}"))?;
    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        let message = stderr
            .lines()
            .last()
            .unwrap_or("所选文件不是有效的 AIMemory 数据库备份")
            .trim();
        return Err(message.to_string());
    }
    if !String::from_utf8_lossy(&output.stdout).contains("AIMEMORY_BACKUP_VALID") {
        return Err("数据库备份校验未返回有效结果".to_string());
    }
    Ok(())
}

fn install_database_file(database_path: &Path, source: &Path) -> Result<(), String> {
    let directory = database_path
        .parent()
        .ok_or_else(|| "数据库路径没有父目录".to_string())?;
    let temporary = directory.join("aimemory.restore.tmp");
    let _ = std::fs::remove_file(&temporary);
    std::fs::copy(source, &temporary).map_err(|error| format!("复制数据库失败: {error}"))?;
    let database_text = database_path.to_string_lossy().to_string();
    for suffix in ["-wal", "-shm", "-journal"] {
        let _ = std::fs::remove_file(format!("{database_text}{suffix}"));
    }
    if database_path.exists() {
        std::fs::remove_file(database_path)
            .map_err(|error| format!("移除当前数据库失败: {error}"))?;
    }
    std::fs::rename(&temporary, database_path)
        .map_err(|error| format!("替换数据库失败: {error}"))
}

fn data_dir(app: &tauri::AppHandle) -> Result<PathBuf, String> {
    let base = app
        .path()
        .local_data_dir()
        .or_else(|_| app.path().app_data_dir())
        .map_err(|e| format!("无法确定本地数据目录: {e}"))?;
    Ok(base.join("AIMemoryData"))
}

fn core_binary(app: &tauri::AppHandle) -> Result<PathBuf, String> {
    let exe_name = if cfg!(windows) { "aimemory.exe" } else { "aimemory" };

    // `tauri dev` runs the Go module directly from the repository. This path is
    // compiled in only for debug builds and doesn't exist in shipped installers.
    #[cfg(debug_assertions)]
    {
        let dev = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
            .join("..")
            .join("..")
            .join("core")
            .join("bin")
            .join(exe_name);
        if dev.exists() {
            return Ok(dev);
        }
    }

    let mut candidates: Vec<PathBuf> = Vec::new();
    if let Ok(resource_dir) = app.path().resource_dir() {
        candidates.push(resource_dir.join("binaries").join(exe_name));
    }
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            candidates.push(dir.join("binaries").join(exe_name));
            candidates.push(dir.join(exe_name));
        }
    }
    for candidate in &candidates {
        if candidate.exists() {
            return Ok(candidate.clone());
        }
    }
    Err(format!(
        "找不到 Go Core Service 二进制（{}）。请重新构建桌面应用或确认 resources/binaries/{} 已打包。",
        candidates
            .iter()
            .map(|p| p.display().to_string())
            .collect::<Vec<_>>()
            .join("; "),
        exe_name
    ))
}

fn spawn_service(app: &tauri::AppHandle) -> Result<ServiceRuntime, String> {
    let binary = core_binary(app)?;
    let directory = data_dir(app)?;
    std::fs::create_dir_all(&directory).map_err(|e| format!("创建数据目录失败: {e}"))?;
    let preferred_port = preferred_core_port(&directory);

    match spawn_core_on_port(&binary, &directory, preferred_port) {
        Ok(mut runtime) => {
            runtime.info.preferred_port = preferred_port;
            runtime.info.port_fallback = false;
            Ok(runtime)
        }
        Err(fixed_error) => {
            eprintln!(
                "[AIMemory] 固定端口 {preferred_port} 启动失败，将回退到随机端口: {fixed_error}"
            );
            let mut runtime = spawn_core_on_port(&binary, &directory, 0).map_err(|fallback_error| {
                format!(
                    "Core Service 无法启动：固定端口 {preferred_port} 失败（{fixed_error}）；随机端口回退失败（{fallback_error}）"
                )
            })?;
            runtime.info.preferred_port = preferred_port;
            runtime.info.port_fallback = true;
            Ok(runtime)
        }
    }
}

fn spawn_core_on_port(binary: &Path, directory: &Path, port: u16) -> Result<ServiceRuntime, String> {
    let mut command = Command::new(binary);
    command
        .arg("--data-dir")
        .arg(directory)
        .arg("--port")
        .arg(port.to_string())
        .arg("--watch-stdin")
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null());

    // Do not flash a console window when the GUI app spawns the Go console binary.
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        command.creation_flags(CREATE_NO_WINDOW);
    }

    let mut child = command
        .spawn()
        .map_err(|e| format!("启动 Go Core Service 失败（{}）: {e}", binary.display()))?;

    let stdin = child.stdin.take();
    let stdout = child
        .stdout
        .take()
        .ok_or_else(|| "无法读取 Core Service stdout".to_string())?;
    let mut reader = BufReader::new(stdout);
    let mut line = String::new();
    let mut ready: Option<ReadyInfo> = None;
    for _ in 0..40 {
        line.clear();
        let read = reader.read_line(&mut line).map_err(|e| {
            let _ = child.kill();
            format!("读取 Core Service 握手输出失败: {e}")
        })?;
        if read == 0 {
            break;
        }
        let trimmed = line.trim();
        if let Some(payload) = trimmed.strip_prefix("AIMEMORY_READY ") {
            match serde_json::from_str::<ReadyInfo>(payload) {
                Ok(info) => {
                    ready = Some(info);
                    break;
                }
                Err(e) => {
                    let _ = child.kill();
                    return Err(format!("无法解析 Core Service 握手信息: {e}"));
                }
            }
        }
    }
    let ready = match ready {
        Some(info) => info,
        None => {
            let _ = child.kill();
            return Err(format!(
                "Core Service 没有返回 AIMEMORY_READY 握手信息（{}）。请检查 logs/core.log。",
                binary.display()
            ));
        }
    };
    if ready.token.is_empty() || ready.port == 0 {
        let _ = child.kill();
        return Err("Core Service 返回了无效的端口或令牌".to_string());
    }

    let data_dir_string = if ready.data_dir.is_empty() {
        directory.to_string_lossy().to_string()
    } else {
        ready.data_dir.clone()
    };
    let connect_host = match ready.host.as_str() {
        "" | "0.0.0.0" | "::" => "127.0.0.1",
        host => host,
    };
    let info = ServiceInfo {
        base_url: format!("http://{connect_host}:{}", ready.port),
        token: ready.token,
        host: ready.host,
        port: ready.port,
        preferred_port: port,
        port_fallback: false,
        version: if ready.version.is_empty() {
            "1.0.0".to_string()
        } else {
            ready.version
        },
        data_dir: data_dir_string,
    };

    Ok(ServiceRuntime {
        child,
        _stdin: stdin,
        info,
    })
}

fn main() {
    tauri::Builder::default()
        .manage(AppState {
            runtime: Mutex::new(None),
        })
    .invoke_handler(tauri::generate_handler![
        service_info,
        set_core_port,
        clear_webview_cache,
        restart_core,
        save_backup_as,
        pick_backup_file,
        restore_backup
    ])
        .setup(|app| {
            let handle = app.handle().clone();
            let result = spawn_service(&handle);
            if let Err(error) = &result {
                eprintln!("[AIMemory] {error}");
            }
            let state = handle.state::<AppState>();
            let mut guard = state
                .runtime
                .lock()
                .map_err(|_| "service state lock is poisoned")?;
            *guard = Some(result);
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while building AIMemory desktop application")
        .run(|app_handle, event| {
            if let tauri::RunEvent::Exit = event {
                let state = app_handle.state::<AppState>();
                let taken = match state.runtime.lock() {
                    Ok(mut guard) => guard.take(),
                    Err(_) => None,
                };
                if let Some(Ok(mut runtime)) = taken {
                    let _ = runtime.child.kill();
                    let _ = runtime.child.wait();
                }
            }
        });
}
