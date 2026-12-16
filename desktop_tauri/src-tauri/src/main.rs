//! 仅允许系统对话框授予读写路径。原文和完整结果不进入 WebView。
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]
use serde::Serialize;
use std::{
    collections::HashSet,
    fs::{self, File, OpenOptions},
    io::{Read, Write},
    path::Path,
    sync::{
        atomic::{AtomicU64, Ordering},
        Mutex,
    },
};
use tauri::{ipc::Channel, AppHandle, State};
use tauri_plugin_dialog::DialogExt;
#[cfg(feature = "cloud")]
mod cloud;

const LIMIT: u64 = 8 * 1024 * 1024;
// 单窗口保留最后一次成功结果。取消和下一次选择都会使旧任务失效。
#[derive(Default)]
struct Workspace {
    generation: AtomicU64,
    result: Mutex<Option<(u64, String)>>,
}
#[derive(Serialize)]
struct Preview {
    id: u64,
    name: String,
    lines: usize,
    kept: usize,
    preview: String,
}

// 按首次出现顺序去重，定期检查取消和汇报进度。限制单次输入与行数。
fn clean(
    text: &str,
    mut progress: impl FnMut(usize) -> bool,
) -> Result<(String, usize, usize), String> {
    let mut seen = HashSet::new();
    let mut output = String::new();
    let mut total = 0;
    for (i, line) in text.trim_start_matches('\u{feff}').lines().enumerate() {
        if i >= 200000 {
            return Err("请将文本拆分为每份不超过 20 万行".into());
        }
        if i % 4096 == 0 && !progress(i) {
            return Err("已取消".into());
        }
        total += 1;
        let line = line.trim();
        if !line.is_empty() && seen.insert(line) {
            if !output.is_empty() {
                output.push('\n')
            }
            output.push_str(line)
        }
    }
    if output.is_empty() {
        return Err("文件没有可保留的内容，请重新选择".into());
    }
    Ok((output, total, seen.len()))
}

// 异步命令将阻塞的系统选择框和文件处理移出 UI 线程。
#[tauri::command]
async fn process_file(app: AppHandle, progress: Channel<usize>) -> Result<Option<Preview>, String> {
    use tauri::Manager;
    let state = app.state::<Workspace>();
    let id = state.generation.fetch_add(1, Ordering::SeqCst) + 1;
    tauri::async_runtime::spawn_blocking(move || {
        let Some(file) = app
            .dialog()
            .file()
            .add_filter("文本", &["txt", "md"])
            .blocking_pick_file()
        else {
            return Ok(None);
        };
        let path = file.into_path().map_err(|_| "无法访问该文件")?;
        let st = app.state::<Workspace>();
        let source = File::open(&path).map_err(|_| "打开文件失败，请检查权限")?;
        if !source.metadata().map_err(|_| "无法读取文件信息")?.is_file() {
            return Err("请选择普通文件".into());
        }
        let mut buf = Vec::new();
        source
            .take(LIMIT + 1)
            .read_to_end(&mut buf)
            .map_err(|_| "读取文件失败")?;
        if buf.len() as u64 > LIMIT {
            return Err("文件不能超过 8 MiB".into());
        }
        let text = std::str::from_utf8(&buf).map_err(|_| "请选择 UTF-8 编码的文本")?;
        let (out, lines, kept) = clean(text, |n| {
            st.generation.load(Ordering::SeqCst) == id && progress.send(n).is_ok()
        })?;
        let preview = out.chars().take(3000).collect();
        let mut slot = st.result.lock().map_err(|_| "工作区不可用")?;
        if st.generation.load(Ordering::SeqCst) != id {
            return Err("已取消".into());
        }
        *slot = Some((id, out));
        Ok(Some(Preview {
            id,
            name: path
                .file_name()
                .unwrap_or_default()
                .to_string_lossy()
                .into_owned(),
            lines,
            kept,
            preview,
        }))
    })
    .await
    .map_err(|_| "处理线程中断")?
}

// 禁止旧任务覆盖新的处理结果。
#[tauri::command]
fn cancel(state: State<Workspace>) {
    state.generation.fetch_add(1, Ordering::SeqCst);
}

// 先写入同目录私有临时文件并落盘，最后用硬链接原子发布。目标已存在时绝不覆盖。
fn export_new(path: &Path, bytes: &[u8]) -> Result<(), String> {
    let tmp = path.with_file_name(format!(
        ".lines-{}-{}.tmp",
        std::process::id(),
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .unwrap_or_default()
            .as_nanos()
    ));
    let mut options = OpenOptions::new();
    options.create_new(true).write(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options.mode(0o600);
    }
    let mut f = options
        .open(&tmp)
        .map_err(|_| "无法写入临时文件，请更换目录")?;
    let result = (|| {
        f.write_all(bytes)
            .and_then(|_| f.sync_all())
            .map_err(|_| "写入失败，请检查磁盘空间")?;
        drop(f);
        if fs::read(&tmp).map_err(|_| "导出校验失败")? != bytes {
            return Err("导出内容不一致".to_string());
        }
        fs::hard_link(&tmp, path)
            .map_err(|_| "目标已存在或目录不支持安全另存，请换用本地新文件名".to_string())
    })();
    let _ = fs::remove_file(&tmp);
    result
}

// 导出只接受当前结果编号，目标由用户在系统选择器指定。取消选择不记为已保存。
#[tauri::command]
async fn export_result(
    app: AppHandle,
    state: State<'_, Workspace>,
    id: u64,
) -> Result<bool, String> {
    let text = state
        .result
        .lock()
        .map_err(|_| "工作区不可用")?
        .as_ref()
        .filter(|(key, _)| *key == id)
        .map(|(_, text)| text.clone())
        .ok_or("请重新处理文件")?;
    tauri::async_runtime::spawn_blocking(move || {
        let Some(path) = app
            .dialog()
            .file()
            .set_file_name("整理结果.txt")
            .blocking_save_file()
        else {
            return Ok(false);
        };
        export_new(
            &path.into_path().map_err(|_| "无法访问目标目录")?,
            text.as_bytes(),
        )?;
        Ok(true)
    })
    .await
    .map_err(|_| "导出线程中断")?
}

// 默认构建没有网络请求入口，按项目选择编译会员桥接。
fn main() {
    let builder = tauri::Builder::default()
        .manage(Workspace::default())
        .plugin(tauri_plugin_dialog::init());
    #[cfg(feature = "cloud")]
    let builder =
        builder
            .manage(cloud::Session::default())
            .invoke_handler(tauri::generate_handler![
                process_file,
                cancel,
                export_result,
                cloud::request
            ]);
    #[cfg(not(feature = "cloud"))]
    let builder = builder.invoke_handler(tauri::generate_handler![
        process_file,
        cancel,
        export_result
    ]);
    builder
        .run(tauri::generate_context!())
        .expect("无法启动桌面应用");
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn text_and_cancel() {
        assert_eq!(
            clean(" 甲\r\n乙\n甲\n\n", |_| true).unwrap(),
            ("甲\n乙".to_string(), 4, 2)
        );
        assert!(clean("甲", |_| false).is_err());
        assert!(clean(" ", |_| true).is_err())
    }
    #[test]
    fn refuse_overwrite() {
        let path = std::env::temp_dir().join(format!("行简测试-{}.txt", std::process::id()));
        export_new(&path, b"first").unwrap();
        assert!(export_new(&path, b"second").is_err());
        assert_eq!(fs::read(&path).unwrap(), b"first");
        fs::remove_file(path).unwrap()
    }
}
