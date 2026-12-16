import { Skeleton } from 'antd';

/** 路由组件加载期间的占位视图。 */
const Loading: React.FC = () => (
  <Skeleton style={{ margin: '24px 40px', height: '60vh' }} active />
);

export default Loading;
