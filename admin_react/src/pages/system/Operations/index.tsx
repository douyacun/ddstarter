import { useLocation, useModel } from '@umijs/max';
import Audit from './Audit';
import Login from './Login';
import Member from './Member';
import Option from './Option';
import Session from './Session';

const pages = {
  logins: Login,
  audits: Audit,
  sessions: Session,
  members: Member,
  settings: Option,
  dictionary: Option,
};

/** 模块、账号或权限改变时销毁旧列表、表单与确认框。 */
export default function Operations() {
  const { pathname } = useLocation();
  const { initialState } = useModel('@@initialState');
  const user = initialState?.currentUser;
  const section = pathname.split('/').filter(Boolean).pop() as keyof typeof pages;
  if (!user || !Object.hasOwn(pages, section)) return null;
  const Page = pages[section];
  const has = (action: string) => user.permissions?.includes('system.' + section + '.' + action) ?? false;
  return (
    <Page
      key={section + ':' + user.id + ':' + user.permissions?.join(',')}
      dictionary={section === 'dictionary'}
      write={has('write')}
      revoke={has('revoke')}
      remove={has('delete')}
    />
  );
}
