import { operations } from "@/services/system/rpc";
import type { ManagedMember } from "@/gen/system/v1/system_pb";
import { Util } from "@/utils";

/** 只发送可写字段。编辑不回填口令，版本来自列表快照。 */
export async function saveMember(
  row: ManagedMember | undefined,
  values: {
    account: string;
    name: string;
    enabled: boolean;
    assistant: boolean;
    password?: string;
  }
) {
  const { account, name, enabled, assistant, password } = values;
  return operations.saveMember({
    item: {
      id: row?.id,
      version: row?.version,
      account: row?.account ?? account,
      name,
      enabled,
      assistant,
    },
    password: password ? await Util.encryptPassword(password) : undefined,
  });
}

/** 注销保留历史资料及账号占用，服务端同时撤销设备令牌。 */
export function deleteMember(row: ManagedMember) {
  return operations.deleteMember({ id: row.id, version: row.version });
}
