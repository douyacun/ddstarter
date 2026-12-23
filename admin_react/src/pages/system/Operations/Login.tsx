import { msg } from '@/i18n';
import type { LoginEntry } from '@ddstarter/proto/system/v1/system_pb';
import { operations } from '@/services/system/rpc';
import Records, { columns } from './Records';

/** 查询成功登录日志。 */
export default function Login() {
  return (
    <Records<LoginEntry>
      mobileColumns={[
        { title: msg('common.account'), ellipsis: true, render: (_, row) => (
          <>{row.username}<small className="row-note">{row.ip}</small></>
        ) },
        { title: msg('common.loginTime'), dataIndex: 'time', width: 104 },
      ]}
      description={msg('records.loginHint')}
      list={operations.listLogins}
      columns={columns<LoginEntry>({ username: msg('common.account'), ip: msg('common.ip'), time: msg('common.loginTime') })}
    />
  );
}
