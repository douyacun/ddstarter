import { message, notification } from 'antd';

export function showPolicyResult(
  data: { policy_refresh_pending?: boolean } | null | undefined,
  success: string,
) {
  if (data?.policy_refresh_pending) {
    notification.warning({
      message: '数据已保存，权限刷新失败',
      description: '请联系管理员重新加载权限策略，无需重复提交。',
      duration: 0,
    });
  } else {
    message.success(success);
  }
}
