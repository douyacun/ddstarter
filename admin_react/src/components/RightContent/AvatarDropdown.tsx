import { msg } from '@/i18n';
import {
  LogoutOutlined,
  SettingOutlined,
  UserOutlined,
} from '@ant-design/icons';
import {history, useIntl, useModel} from '@umijs/max';
import type {MenuProps} from 'antd';
import {Spin} from 'antd';
import {createStyles} from 'antd-style';
import React from 'react';
import {flushSync} from 'react-dom';
import HeaderDropdown from '../HeaderDropdown';
import {removeToken,getToken} from '@/utils/auth';
import {logout} from "@/services/system/login";

export type GlobalHeaderRightProps = {
  menu?: boolean;
  preferences?: React.ReactNode;
  children?: React.ReactNode;
};

/** 展示当前登录账号的名称。 */
export const AvatarName = () => {
  const {initialState} = useModel('@@initialState');
  const {currentUser} = initialState || {};
  return <span className="account-name" title={currentUser?.name}>{currentUser?.name}</span>;
};

const useStyles = createStyles(({token}) => {
  return {
    action: {
      display: 'flex',
      height: '48px',
      marginLeft: 'auto',
      overflow: 'hidden',
      alignItems: 'center',
      padding: '0 8px',
      cursor: 'pointer',
      borderRadius: token.borderRadius,
      '&:hover': {
        backgroundColor: token.colorBgTextHover,
      },
    },
  };
});

/** 提供本人资料与退出入口，退出后清理本地登录状态。 */
export const AvatarDropdown: React.FC<GlobalHeaderRightProps> = ({
                                                                   menu,
                                                                   preferences,
                                                                   children,
                                                                 }) => {
  /**
   * 主动退出时不携带上一账号的页面地址，重新登录按本人权限选择首页。
   */
  const loginOut = async () => {
    const token=getToken();
    try {await logout();} catch { /* 即使网络中断也清理当前标签页 */ }
    if(token!==getToken())return;
    removeToken();
    history.replace('/user/login');
  };

  const {styles} = useStyles();

  const {initialState, setInitialState} = useModel('@@initialState');

  useIntl();
  const onMenuClick: MenuProps['onClick'] = (event) => {
    const {key} = event;
    if (key === 'logout') {
      flushSync(() => {
        setInitialState((s) => ({...s, currentUser: undefined}));
      });
      loginOut();
      return;
    }
    history.push(`/account/${key}`);
  };

  const loading = (
    <span className={styles.action}>
      <Spin
        size="small"
        style={{
          marginLeft: 8,
          marginRight: 8,
        }}
      />
    </span>
  );

  if (!initialState) {
    return loading;
  }

  const {currentUser} = initialState;

  if (!currentUser || !currentUser.name) {
    return loading;
  }

  const menuItems = [
    ...(menu ? [
      // {key: 'center', icon: <UserOutlined/>, label: '个人中心',},
      {key: 'profile', icon: <SettingOutlined/>, label: msg('common.profile'),},
      {type: 'divider' as const,},
    ] : []),
    {
      key: 'logout',
      icon: <LogoutOutlined/>,
      label: msg('common.logout'),
    },
  ];

  return (
    <HeaderDropdown
      trigger={['click']}
      placement="topLeft"
      popupRender={preferences ? (menuNode) => (
        <div className="account-popup">
          <div className="account-options">{preferences}</div>
          {menuNode}
        </div>
      ) : undefined}
      menu={{
        selectedKeys: [],
        onClick: onMenuClick,
        items: menuItems,
      }}
    >
      {children}
    </HeaderDropdown>
  );
};
