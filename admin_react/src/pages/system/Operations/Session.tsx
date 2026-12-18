import { Button, Tag } from 'antd';
import type { OnlineSession } from '@/gen/system/v1/system_pb';
import { operations, numberOf } from '@/services/system/rpc';
import Records, { columns } from './Records';

/** 当前设备只显示标识，其他会话按授权提供下线操作。 */
export default function Session({ revoke }: { revoke: boolean }) {
  return (
    <Records<OnlineSession>
      title="在线会话"
      description="仅显示有效会话。强制下线后，该设备需重新登录。"
      list={operations.listSessions}
      columns={[
        ...columns<OnlineSession>({
          username: '账号',
          ip: '来源 IP',
          time: '登录时间',
        }),
        {
          title: '过期时间',
          dataIndex: 'expiresAt',
          render: (v) =>
            new Date(numberOf(v) * 1000).toLocaleString('zh-CN', {
              timeZone: 'Asia/Shanghai',
            }),
        },
      ]}
      action={(r, confirm) =>
        r.current ? (
          <Tag color="blue">当前设备</Tag>
        ) : (
          revoke && (
            <Button
              danger
              type="link"
              onClick={() =>
                confirm('确认让 ' + r.username + ' 在 ' + r.ip + ' 的会话下线？', () =>
                  operations.revokeSession({ id: r.id })
                )
              }
            >
              强制下线
            </Button>
          )
        )
      }
    />
  );
}
