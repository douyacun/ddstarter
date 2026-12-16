import { GithubOutlined } from '@ant-design/icons';
import { DefaultFooter } from '@ant-design/pro-components';
import React from 'react';

const Footer: React.FC = () => {
  return (
    <DefaultFooter
      style={{
        background: 'none',
      }}
      copyright="Powered by Go Admin Prime"
      links={[
        {
          key: 'Ant Design Pro',
          title: 'Ant Design Pro',
          href: 'https://pro.ant.design',
          blankTarget: true,
        },
        {
          key: 'github',
          title: <GithubOutlined />,
          href: 'https://github.com/go-admin-prime/go_admin_prime',
          blankTarget: true,
        },
        {
          key: 'go-admin-prime',
          title: 'go-admin-prime',
          href: 'https://github.com/go-admin-prime/go_admin_prime',
          blankTarget: true,
        },
      ]}
    />
  );
};

export default Footer;
