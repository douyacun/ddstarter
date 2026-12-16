declare namespace API {
  type Captcha = {
    /** 验证码编号 */
    captcha_id?: string;
  };

  type LoginForm = {
    /** 验证码文本，保留前导零 */
    captcha_code: string;
    /** 验证码编号 */
    captcha_id: string;
    /** 提交前使用 RSA-OAEP 加密的口令，响应不回填 */
    password: string;
    /** 登录名 */
    username: string;
  };

  type LoginToken = {
    /** 当前标签页的登录凭据 */
    access_token?: string;
    /** 过期时刻，Unix 秒 */
    expires_at?: number;
    /** 授权方案，默认 Bearer */
    token_type?: string;
  };

  type UpdateLoginPassword = {
    /** 新密码密文 */
    new_password: string;
    /** 仅供页面二次确认 */
    confirm_password?: string;
    /** 旧密码密文 */
    old_password: string;
  };

  type Menu = {
    /** 缺省表示未分类，不能推断只读 */
    has_write?: boolean;
    /** 子菜单 */
    children?: Menu[];
    /** 业务编码 */
    code?: string;
    /** 创建时间，北京时间 */
    created_at?: string;
    /** 业务说明 */
    description?: string;
    /** 记录编号 */
    id?: number;
    /** 显示名称 */
    name?: string;
    /** 父菜单编号，根节点为 0 */
    parent_id?: number;
    /** 上级路径 */
    parent_path?: string;
    /** 页面或兼容接口路径 */
    path?: string;
    /** 菜单扩展属性 */
    properties?: string;
    /** 菜单关联资源 */
    resources?: MenuResource[];
    /** 排序权重 */
    sequence?: number;
    /** 1 启用，0 停用 */
    status?: number;
    /** page 页面或 button 按钮 */
    type?: string;
    /** 更新时间，北京时间 */
    updated_at?: string;
    /** 开关控件使用的状态 */
    statusChecked?: boolean;
    /** 上级菜单名称 */
    parent_name?: string;
  };

  type MenuResource = {
    /** 创建时间，北京时间 */
    created_at?: string;
    /** 记录编号 */
    id?: number;
    /** 关联菜单编号 */
    menu_id?: number;
    /** HTTP 方法 */
    method?: string;
    /** 页面或兼容接口路径 */
    path?: string;
    /** 更新时间，北京时间 */
    updated_at?: string;
  };

  type Role = {
    /** 角色编辑版本，更新时原样提交 */
    version?: string;
    /** 关联账号数，未提供不等于零 */
    account_count?: number;
    /** 业务编码 */
    code?: string;
    /** 创建时间，北京时间 */
    created_at?: string;
    /** 业务说明 */
    description?: string;
    /** 记录编号 */
    id?: number;
    /** 角色菜单绑定，空数组清空绑定 */
    menus?: RoleMenu[];
    /** 显示名称 */
    name?: string;
    /** 排序权重 */
    sequence?: number;
    /** 1 启用，0 停用 */
    status?: number;
    /** 更新时间，北京时间 */
    updated_at?: string;
    /** 开关控件使用的状态 */
    statusChecked?: boolean;
  };

  type RoleMenu = {
    /** 创建时间，北京时间 */
    created_at?: string;
    /** 记录编号 */
    id?: number;
    /** 关联菜单编号 */
    menu_id?: string;
    /** 关联角色编号 */
    role_id?: number;
    /** 更新时间，北京时间 */
    updated_at?: string;
  };

  type User = {
    /** 本人可用的操作编码 */
    permissions?: string[];
    /** 创建时间，北京时间 */
    created_at?: string;
    /** 记录编号 */
    id?: number;
    /** 登录名 */
    username?: string;
    /** 显示名称 */
    name?: string;
    /** 联系邮箱 */
    email?: string;
    /** 联系电话 */
    phone?: string;
    /** 账号备注 */
    remark?: string;
    /** 账号的角色绑定 */
    roles?: UserRole[];
    /** 1 启用，0 停用 */
    status?: number;
    /** 提交前使用 RSA-OAEP 加密的口令，响应不回填 */
    password?: string;
    /** 更新时间，北京时间 */
    updated_at?: string;
    /** 开关控件使用的状态 */
    statusChecked?: boolean;
  };

  type UserRole = {
    /** 创建时间，北京时间 */
    created_at?: string;
    /** 记录编号 */
    id?: number;
    /** 关联角色编号 */
    role_id?: number;
    /** 角色名称 */
    role_name?: string;
    /** 更新时间，北京时间 */
    updated_at?: string;
    /** 账号编号 */
    user_id?: string;
  };

  type Logger = {
    /** 创建时间，北京时间 */
    created_at?: string;
    /** 日志数据 */
    data?: string;
    /** 记录编号 */
    id?: number;
    /** 日志级别 */
    level?: string;
    /** 日志内容 */
    message?: string;
    /** 错误堆栈 */
    stack?: string;
    /** 日志标签 */
    tag?: string;
    /** 请求追踪编号 */
    trace_id?: string;
    /** 账号编号 */
    user_id?: string;
    /** 账号名称 */
    user_name?: string;
    /** 登录名 */
    login_name?: string;
  };
}
