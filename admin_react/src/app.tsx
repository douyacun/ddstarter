import { msg } from '@/i18n';
import {useAppearance} from '@/components/RightContent/Appearance';
import {UserOutlined} from '@ant-design/icons';
import type {Settings as LayoutSettings} from '@ant-design/pro-components';
import type {RunTimeLayoutConfig} from '@umijs/max';
import { getToken, loginURL } from '@/utils/auth';
import {history} from '@umijs/max';
import React from 'react';
import {
  AvatarDropdown,
  AvatarName,
} from '@/components';
import defaultSettings from '../config/defaultSettings';
import {getFlatMenus, MenuDataItem, transformRoute} from "@umijs/route-utils";
import {fetchCurrentMenus, getCurrentUser} from "@/services/system/login";
import routes from "../config/routes";
import {Avatar, Grid} from "antd";
import { useAssistantLayout } from './pages/Assistant/Navigation';

const loginPath = '/user/login';

type InitialStateProps = {
  fetchInitData?: () => Promise<{
    currentUser?: API.User;
    flatMenus?: Record<string, MenuDataItem>;
  }>;
  settings?: Partial<LayoutSettings>;
  routePathCodeMap?: Record<string, string>;
  currentUser?: API.User;
  flatMenus?: Record<string, MenuDataItem>;
  loading?: boolean;
};

/**
 * 构建路由与操作编码映射，登录页只提供登录成功后的初始化入口。
 * */
export async function getInitialState(): Promise<InitialStateProps> {
  const fetchInitData = async () => {

    const convToMenuItems = (
      menus?: API.Menu[],
      parent_code?: string,
    ): MenuDataItem[] | undefined => {
      if (!menus) {
        return undefined;
      }
      const result: MenuDataItem[] = [];
      menus.forEach((menu) => {
        if (!menu.code) {
          return;
        }
        const code = parent_code ? `${parent_code}.${menu.code}` : `${menu.code}`;
        const menuItem: MenuDataItem = {
          key: code,
          path: code,
          children: convToMenuItems(menu.children, code),
        };
        result.push(menuItem);
      });
      return result;
    };

    try {
      // 当前登录用户信息
      const userRes = await getCurrentUser();
      const currentUser = userRes.data;
      if (currentUser) {
        currentUser.statusChecked = currentUser?.status === 1;
      }

      // 当前菜单信息
      let flatMenus: Record<string, MenuDataItem> = {};
      try {
        const menus = await fetchCurrentMenus();
        if (menus.data) {
          const menuItems = convToMenuItems(menus.data);
          flatMenus = getFlatMenus(menuItems);
        }
        return {currentUser, flatMenus};
      } catch (e) {
        console.error(e);
      }

      return {currentUser, flatMenus};

    } catch (error) {
      history.replace(loginURL(window.location));
    }
    return {};
  };

  const flatRouteMenus = getFlatMenus(transformRoute(routes).menuData);
  const routePathCodeMap: Record<string, string> = {};
  Object.keys(flatRouteMenus).forEach((key) => {
    const menu = flatRouteMenus[key];
    let code = menu.code;
    if (menu.pro_layout_parentKeys) {
      const codes: string[] = [];
      menu.pro_layout_parentKeys.forEach((p) => {
        codes.push(flatRouteMenus[p].code);
      });
      if (codes.length > 0) {
        code = `${codes.join('.')}.${code}`;
      }
    }
    routePathCodeMap[menu.path!] = code;
  });

  if (history.location.pathname.replace(/\/$/, '') !== loginPath) {
    const data = await fetchInitData();
    return {
      fetchInitData: fetchInitData,
      settings: defaultSettings as Partial<LayoutSettings>,
      routePathCodeMap,
      ...data,
    };
  }

  return {
    fetchInitData: fetchInitData,
    settings: defaultSettings as Partial<LayoutSettings>,
    routePathCodeMap,
  };
}


// ProLayout 支持的api https://procomponents.ant.design/components/layout
export const layout: RunTimeLayoutConfig = ({
                                              initialState,
                                              setInitialState,
                                            }) => {

  const compactHeader = Grid.useBreakpoint().md === false;
  const appearance = useAppearance();
  // 撤权后只刷新账号和菜单，避免迟到请求覆盖新账号，也不重放业务写入。
  React.useEffect(() => {
    let generation = 0;
    const refresh = async () => {
      const token = getToken();
      const version = ++generation;
      if (!token || !initialState?.fetchInitData) return;
      const data = await initialState.fetchInitData();
      if (version === generation && getToken() === token && data?.currentUser) {
        setInitialState(prev => ({ ...prev, ...data }));
      }
    };
    // 换回标签页时立即更新，停留期间定期同步其他管理员提交的撤权。
    const poll = () => { if (!document.hidden && history.location.pathname.replace(/\/$/, '') !== loginPath) void refresh(); };
    const timer = window.setInterval(poll, 30000);
    window.addEventListener('focus', poll);
    window.addEventListener('ddstarter:permissions', refresh);
    return () => {
      generation++;
      window.clearInterval(timer);
      window.removeEventListener('focus',poll);
      window.removeEventListener('ddstarter:permissions', refresh);
    };
  }, [initialState?.fetchInitData, setInitialState]);

  return {
    waterMarkProps: {
      content: initialState?.currentUser?.name,
    },
    onPageChange: () => {
      const {location} = history;
      // 如果没有登录，重定向到 login
      if (!initialState?.currentUser && location.pathname !== loginPath) {
        history.replace(loginURL(window.location));
      }
    },
    menuHeaderRender: undefined,
    menuProps: { inlineIndent: 14 },
    ...initialState?.settings,
    ...(compactHeader && { token: { header: { heightLayoutHeader: 44 } } }),
    navTheme: appearance.dark ? 'realDark' : 'light',
    headerContentRender: (props, dom) => props.isMobile ? <span className="mobile-brand">{defaultSettings.title}</span> : dom,
    menuFooterRender: props => {
      const compact = props?.collapsed && !props.isMobile;
      return (
        <div className="account-bar" data-compact={!!compact}>
          <AvatarDropdown menu preferences={compact ? appearance.buttons : undefined}>
            <button type="button" className="account-trigger" aria-label={msg('common.accountMenu')}>
              <Avatar size={24} style={{backgroundColor: 'var(--ant-color-primary)'}} icon={<UserOutlined/>}/>
              {!compact && <AvatarName/>}
            </button>
          </AvatarDropdown>
          {!compact && appearance.buttons}
        </div>
      );
    },
    ...useAssistantLayout(initialState?.currentUser),
  };
};
