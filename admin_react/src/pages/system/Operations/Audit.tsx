import { msg } from '@/i18n';
import { Badge, Space, Tag, Typography } from 'antd';
import type { AuditEntry } from '@ddstarter/proto/system/v1/system_pb';
import { operations } from '@/services/system/rpc';
import Records, { columns } from './Records';

/** 关联请求编号与追踪号，便于核对操作结果。 */
export default function Audit() {
  return (
    <Records<AuditEntry>
      mobileColumns={[
        { title: msg('records.operation'), ellipsis: true, render: (_, row) => (
          <>{row.operation}<small className="row-note">{row.username}</small></>
        ) },
        { title: msg('records.result'), width: 74, render: (_, row) => row.result === 'ok'
          ? <Badge status="success" text={msg('records.success')} /> : <Badge status="error" text={row.result} /> },
      ]}
      description={msg('records.auditHint')}
      width={1420}
      list={operations.listAudits}
      columns={[
        ...columns<AuditEntry>({
          time: msg('records.time'),
          username: msg('records.operator'),
          operation: msg('records.operation'),
          target: msg('records.target'),
        }),
        {
          title: msg('records.result'),
          dataIndex: 'result',
          render: (v) => <Tag color={v === 'ok' ? 'success' : 'error'}>{v === 'ok' ? msg('records.success') : String(v)}</Tag>,
        },
        ...columns<AuditEntry>({ ip: msg('common.ip') }),
        {
          title: msg('records.related'),
          render: (_, r) => (
            <Space orientation="vertical" size={0}>
              {r.trace && <Typography.Text copyable={{ text: r.trace }}>{msg('records.trace')} {r.trace}</Typography.Text>}
              {r.requestId && (
                <Typography.Text copyable={{ text: r.requestId }}>{msg('records.request')} {r.requestId}</Typography.Text>
              )}
            </Space>
          ),
        },
      ]}
    />
  );
}
