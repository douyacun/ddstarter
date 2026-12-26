//! 仅云端组合编译。固定目标和方法，禁止界面提供任意外部地址或本地路径。
use serde_json::Value;
use std::sync::Mutex;
use tauri::State;
#[derive(Default)]
pub struct Session(Mutex<(u64, String)>);

// 令牌只保留在 Rust 内存，注销或换号后丢弃旧响应。模型和文件处理无直接连接。
#[tauri::command]
pub async fn request(
    state: State<'_, Session>,
    method: String,
    locale: String,
    body: Value,
) -> Result<Value, String> {
    let config: Value =
        serde_json::from_str(include_str!("../../project.json")).map_err(|_| "项目配置无效")?;
    let endpoint = config["api"].as_str().unwrap_or("");
    // 仅开发构建跟随本机联启端口，发行包只使用项目配置。
    #[cfg(debug_assertions)]
    let dev_origin = std::env::var("DDSTARTER_API_URL").ok();
    #[cfg(debug_assertions)]
    let endpoint = dev_origin.as_deref().unwrap_or(endpoint);
    if config["member"] != true || endpoint.is_empty() {
        return Err("未配置会员服务".into());
    }
    let login = matches!(method.as_str(), "Login" | "Register");
    let path = service(&method, config["agent"] == true)?;
    let (generation, token) = state.0.lock().map_err(|_| "会话不可用")?.clone();
    if !login && token.is_empty() {
        return Err("请先登录".into());
    }
    let url = reqwest::Url::parse(endpoint).map_err(|_| "服务地址无效")?;
    if url.scheme() != "https"
        && !(url.scheme() == "http" && matches!(url.host_str(), Some("localhost" | "127.0.0.1")))
    {
        return Err("请使用安全的会员服务地址".into());
    }
    let client = reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .timeout(std::time::Duration::from_secs(20))
        .build()
        .map_err(|_| "网络不可用")?;
    let mut req = client
        .post(format!(
            "{}/api/{path}/{method}",
            endpoint.trim_end_matches('/')
        ))
        .header("Connect-Protocol-Version", "1")
        .header(
            "Accept-Language",
            if locale.split('-').next() == Some("en") {
                "en-US"
            } else {
                "zh-CN"
            },
        )
        .json(&body);
    if !login {
        req = req.bearer_auth(token)
    }
    let res = req.send().await.map_err(|_| "无法连接会员服务")?;
    let status = res.status();
    let mut data: Value = res.json().await.map_err(|_| "无法解析会员响应")?;
    let mut session = state.0.lock().map_err(|_| "会话不可用")?;
    if generation != session.0 {
        return Err("账号已切换".into());
    }
    if status.as_u16() == 401 || method == "Logout" {
        session.0 += 1;
        session.1.clear()
    }
    if status.as_u16() == 401 && !login {
        return Err("登录已失效，请重新登录".into());
    }
    // 会员助手撤权时通知 WebView 清除私有草稿和旧结果。
    if status.as_u16() == 403 && path.starts_with("member/") {
        session.0 += 1;
        session.1.clear();
        return Err("助手权限已变化".into());
    }
    if !status.is_success() {
        return Err(data["message"].as_str().unwrap_or("请求失败").to_string());
    }
    if data["baseResp"]["code"].as_str() != Some("200") {
        return Err("响应缺少有效的公共结果".into());
    }
    if login {
        session.0 += 1;
        session.1 = data["token"].take().as_str().ok_or("登录响应无效")?.into()
    }
    Ok(data)
}

// 卡片只能通过宿主读取本人运行，不接受原生命令、文件路径或后台审批方法。
fn service(method: &str, agent: bool) -> Result<&'static str, String> {
    Ok(match method {
        "Login" | "Register" | "Logout" | "GetProfile" | "UpdateProfile" | "ListFiles"
        | "DownloadFile" | "UploadFile" => "member.v1.MemberService",
        "ListSessions" | "GetSession" | "CreateSession" | "CreateRun" | "ListEvents"
        | "CancelRun" | "GetRun"
            if agent =>
        {
            "member/agent.v1.AgentService"
        }
        _ => return Err("当前项目未开放此操作".into()),
    })
}

#[cfg(test)]
mod tests {
    use super::service;
    #[test]
    fn member_methods_stay_in_member_channel() {
        assert_eq!(
            service("ListEvents", true).unwrap(),
            "member/agent.v1.AgentService"
        );
        assert!(service("ListEvents", false).is_err());
        for method in [
            "SubmitUIAction",
            "ConfirmRun",
            "process_file",
            "export_result",
        ] {
            assert!(service(method, true).is_err());
        }
    }
}
