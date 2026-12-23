import { msg } from '@/i18n';
import { getLocale } from '@umijs/max';
import { Button, Tag } from 'antd';
import type { OnlineSession } from '@ddstarter/proto/system/v1/system_pb';
import { operations, numberOf } from '@/services/system/rpc';
import Records, { columns } from './Records';

/** 当前设备只显示标识，其他会话按授权提供下线操作。 */
export default function Session({ revoke }: { revoke: boolean }) {
  return (
    <Records<OnlineSession>
      mobileColumns={[
        { title: msg('common.account'), dataIndex: 'username', ellipsis: true, render: (_, row) => (
          <>{row.username}{row.current && <small className="row-note">{msg('records.device')}</small>}</>
        ) },
        { title: msg('common.ip'), dataIndex: 'ip', ellipsis: true },
      ]}
      description={msg('records.sessionHint')}
      list={operations.listSessions}
      columns={[
        ...columns<OnlineSession>({
          username: msg('common.account'),
          ip: msg('common.ip'),
          time: msg('common.loginTime'),
        }),
        {
          title: msg('records.expires'),
          dataIndex: 'expiresAt',
          render: (_, row) =>
            new Date(numberOf(row.expiresAt) * 1000).toLocaleString(getLocale(), {
              timeZone: 'Asia/Shanghai',
            }),
        },
      ]}
      action={(r, confirm) =>
        r.current ? (
          <Tag color="blue">{msg('records.device')}</Tag>
        ) : (
          revoke && (
            <Button
              danger
              type="link"
              onClick={() =>
                confirm(msg('records.revoke', { user: r.username, ip: r.ip }), () =>
                  operations.revokeSession({ id: r.id })
                )
              }
            >
              {msg('records.end')}
            </Button>
          )
        )
      }
    />
  );
}
