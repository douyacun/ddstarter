import { Navigate, useAccess } from '@umijs/max';

/** 仅根路径选择默认首页，配置引导权限不授予对话能力。 */
export default function Home() {
  const { canUseAssistant } = useAccess();
  return <Navigate replace to={canUseAssistant ? '/assistant' : '/welcome'} />;
}
