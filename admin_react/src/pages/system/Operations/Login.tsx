import type { LoginEntry } from '@/gen/system/v1/system_pb';
import { operations } from '@/services/system/rpc';
import Records, { columns } from './Records';

/** 查询成功登录日志。 */
export default function Login() {
  return (
    <Records<LoginEntry>
      title="登录日志"
      description="成功登录记录，可按账号或 IP 查询。失败的尝试记录在操作审计中。"
      list={operations.listLogins}
      columns={columns<LoginEntry>({ username: '账号', ip: '来源 IP', time: '登录时间' })}
    />
  );
}
