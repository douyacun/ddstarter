import { DefaultFooter } from '@ant-design/pro-components';
import settings from '../../../config/defaultSettings';

/** 登录页只显示当前项目名称，不启用组件默认的外部链接。 */
const Footer: React.FC = () => (
  <DefaultFooter
    style={{ background: 'none' }}
    copyright={settings.title?.toString()}
    links={false}
  />
);

export default Footer;
