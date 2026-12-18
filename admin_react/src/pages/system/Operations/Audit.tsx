import { Space, Tag, Typography } from 'antd';
import type { AuditEntry } from '@/gen/system/v1/system_pb';
import { operations } from '@/services/system/rpc';
import Records, { columns } from './Records';

/** 关联请求编号与追踪号，便于核对操作结果。 */
export default function Audit() {
  return (
    <Records<AuditEntry>
      title="操作审计"
      description="按账号、方法、结果、请求编号或追踪号查找操作。"
      width={1420}
      list={operations.listAudits}
      columns={[
        ...columns<AuditEntry>({
          time: '发生时间',
          username: '操作者',
          operation: '操作方法',
          target: '目标编号',
        }),
        {
          title: '结果',
          dataIndex: 'result',
          render: (v) => <Tag color={v === 'ok' ? 'success' : 'error'}>{v === 'ok' ? '成功' : v}</Tag>,
        },
        ...columns<AuditEntry>({ ip: '来源 IP' }),
        {
          title: '关联信息',
          render: (_, r) => (
            <Space orientation="vertical" size={0}>
              {r.trace && <Typography.Text copyable={{ text: r.trace }}>追踪号 {r.trace}</Typography.Text>}
              {r.requestId && (
                <Typography.Text copyable={{ text: r.requestId }}>请求号 {r.requestId}</Typography.Text>
              )}
            </Space>
          ),
        },
      ]}
    />
  );
}
