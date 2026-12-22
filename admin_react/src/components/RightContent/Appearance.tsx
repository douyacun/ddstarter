import english from '@/locales/en-US/common';
import chinese from '@/locales/zh-CN/common';
import { DesktopOutlined, GlobalOutlined, MoonOutlined, SunOutlined } from '@ant-design/icons';
import { setLocale, useIntl } from '@umijs/max';
import { Button, Dropdown } from 'antd';
import { useEffect, useState } from 'react';

const languages = [
  { key: 'zh-CN', label: chinese['common.languageName'] },
  { key: 'en-US', label: english['common.languageName'] },
];

const modes = [
  { key: 'light', icon: <SunOutlined /> },
  { key: 'dark', icon: <MoonOutlined /> },
  { key: 'system', icon: <DesktopOutlined /> },
];

/** 登录页和后台沿用同一主题偏好。切换语言不刷新页面，保留当前输入。 */
export function useAppearance(showLanguage = false) {
  const intl = useIntl();
  const t = (key: string) => intl.formatMessage({ id: 'pages.login.' + key });
  const [mode, setMode] = useState(() => localStorage.getItem('login-theme') || 'system');
  const [media] = useState(() => matchMedia('(prefers-color-scheme: dark)'));
  const [systemDark, setSystemDark] = useState(media.matches);
  useEffect(() => {
    const sync = () => setSystemDark(media.matches);
    media.addEventListener('change', sync);
    return () => media.removeEventListener('change', sync);
  }, [media]);

  const dark = mode === 'system' ? systemDark : mode === 'dark';
  const buttons = [
    <Dropdown
      key="theme"
      trigger={['click']}
      menu={{
        items: modes.map(({ key, icon }) => ({ key, icon, label: t('theme.' + key) })),
        selectable: true,
        selectedKeys: [mode],
        onClick: ({ key }) => {
          setMode(key);
          localStorage.setItem('login-theme', key);
        },
      }}
    >
      <Button
        type="text"
        icon={dark ? <MoonOutlined /> : <SunOutlined />}
        aria-label={t('theme')}
        title={t('theme')}
      />
    </Dropdown>,
    <Dropdown
      key="language"
      trigger={['click']}
      menu={{
        items: languages,
        selectable: true,
        selectedKeys: [intl.locale],
        onClick: ({ key }) => setLocale(key, false),
      }}
    >
      <Button type="text" icon={<GlobalOutlined />} aria-label={t('language')} title={t('language')}>
        {showLanguage && languages.find((item) => item.key === intl.locale)?.label}
      </Button>
    </Dropdown>,
  ];
  return { buttons, dark };
}
