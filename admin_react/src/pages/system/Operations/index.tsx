import { PageContainer, type PageContainerProps } from '@ant-design/pro-components';
import { history, useAccess, useIntl, useLocation, useModel } from '@umijs/max';
import User from '../User';
import Audit from './Audit';
import Login from './Login';
import Option from './Option';
import Session from './Session';

/** 只挂载已授权的当前标签，切换账号或撤权时销毁旧列表和编辑状态。 */
export default function Operations() {
  const { pathname, search } = useLocation();
  const { initialState } = useModel('@@initialState');
  const access = useAccess();
  const intl = useIntl();
  const user = initialState?.currentUser;
  if (!user) return null;

  const section = pathname.split('/').filter(Boolean).pop();
  const tabs = [
    { key: 'user', visible: section === 'user' && access.showUsers },
    {
      key: 'sessions',
      visible: section === 'user' && access.showSessions,
      content: <Session revoke={!!user.permissions?.includes('system.sessions.revoke')} />,
    },
    { key: 'audits', visible: section === 'audits' && access.showAudits, content: <Audit /> },
    { key: 'logins', visible: section === 'audits' && access.showLogins, content: <Login /> },
    {
      key: 'settings',
      visible: section === 'settings' && access.showSettings,
      content: <Option write={!!user.permissions?.includes('system.settings.write')} />,
    },
  ].filter((t) => t.visible);
  const requested = new URLSearchParams(search).get('tab');
  const active = tabs.find((t) => t.key === requested) ?? tabs[0];
  if (!active) return null;

  const key = active.key + ':' + user.id + ':' + user.permissions?.join(',');
  const page: PageContainerProps = {
    title: tabs.length > 1 ? false : intl.formatMessage({ id: 'menu.system.' + active.key }),
    tabList: tabs.length > 1
      ? tabs.map(({ key }) => ({ key, tab: intl.formatMessage({ id: 'menu.system.' + key }) }))
      : undefined,
    tabActiveKey: active.key,
    onTabChange: (key) => history.push(key === section ? pathname : pathname + '?tab=' + key),
  };
  if (active.key === 'user') return <User key={key} page={page} />;
  return <PageContainer key={key} {...page}>{active.content}</PageContainer>;
}
