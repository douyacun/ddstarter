declare namespace API {
  type Captcha = {
    /** Captcha ID */
    captcha_id?: string;
  };

  type LoginForm = {
    /** Captcha verify code */
    captcha_code: string;
    /** Captcha verify id */
    captcha_id: string;
    /** RSA-OAEP encrypted password */
    password: string;
    /** Login name */
    username: string;
  };

  type LoginToken = {
    /** Access token (JWT) */
    access_token?: string;
    /** Expired time (Unit: second) */
    expires_at?: number;
    /** Token type (Usage: Authorization=${token_type} ${access_token}) */
    token_type?: string;
  };

  type UpdateLoginPassword = {
    /** RSA-OAEP encrypted new password */
    new_password: string;
    confirm_password?: string;
    /** RSA-OAEP encrypted old password */
    old_password: string;
  };

  type Menu = {
    has_write?: boolean;
    /** Child menus */
    children?: Menu[];
    /** Code of menu (unique for each level) */
    code?: string;
    /** Create time */
    created_at?: string;
    /** Details about menu */
    description?: string;
    /** Unique ID */
    id?: number;
    /** Display name of menu */
    name?: string;
    /** Parent ID (From Menu.ID) */
    parent_id?: number;
    /** Parent path (split by .) */
    parent_path?: string;
    /** Access path of menu */
    path?: string;
    /** Properties of menu (JSON) */
    properties?: string;
    /** Resources of menu */
    resources?: MenuResource[];
    /** Sequence for sorting */
    sequence?: number;
    /** Status of menu (0, 1) */
    status?: number;
    /** Type of menu (page, button) */
    type?: string;
    /** Update time */
    updated_at?: string;
    statusChecked?: boolean;
    parent_name?: string;
  };

  type MenuResource = {
    /** Create time */
    created_at?: string;
    /** Unique ID */
    id?: number;
    /** From Menu.ID */
    menu_id?: number;
    /** HTTP method */
    method?: string;
    /** API request path (e.g. /api/v1/users/:id) */
    path?: string;
    /** Update time */
    updated_at?: string;
  };

  type Role = {
    version?: string;
    account_count?: number;
    /** Code of role (unique) */
    code?: string;
    /** Create time */
    created_at?: string;
    /** Details about role */
    description?: string;
    /** Unique ID */
    id?: number;
    /** Role menu list */
    menus?: RoleMenu[];
    /** Display name of role */
    name?: string;
    /** Sequence for sorting */
    sequence?: number;
    /** Status of role (disabled, enabled) */
    status?: number;
    /** Update time */
    updated_at?: string;
    statusChecked?: boolean;
  };

  type RoleMenu = {
    /** Create time */
    created_at?: string;
    /** Unique ID */
    id?: number;
    /** From Menu.ID */
    menu_id?: string;
    /** From Role.ID */
    role_id?: number;
    /** Update time */
    updated_at?: string;
  };

  type User = {
    /** Create time */
    created_at?: string;
    /** Unique ID */
    id?: number;
    /** Username for login */
    username?: string;
    /** Name of user */
    name?: string;
    /** Email of user */
    email?: string;
    /** Phone number of user */
    phone?: string;
    /** Remark of user */
    remark?: string;
    /** Roles of user */
    roles?: UserRole[];
    /** Status of user (activated, freezed) */
    status?: number;
    password?: string;
    /** Update time */
    updated_at?: string;
    statusChecked?: boolean;
  };

  type UserRole = {
    /** Create time */
    created_at?: string;
    /** Unique ID */
    id?: number;
    /** From Role.ID */
    role_id?: number;
    /** From Role.Name */
    role_name?: number;
    /** Update time */
    updated_at?: string;
    /** From User.ID */
    user_id?: string;
  };

  type Logger = {
    /** Create time */
    created_at?: string;
    /** Log data */
    data?: string;
    /** Unique ID */
    id?: number;
    /** Log level */
    level?: string;
    /** Log message */
    message?: string;
    /** Error stack */
    stack?: string;
    /** Log tag */
    tag?: string;
    /** Trace ID */
    trace_id?: string;
    /** User ID */
    user_id?: string;
    /** From User.Name */
    user_name?: string;
    login_name?: string;
  };
}
