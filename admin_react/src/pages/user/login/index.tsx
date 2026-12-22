import {
  ArrowRightOutlined,
  LockOutlined,
  SafetyCertificateOutlined,
  UserOutlined,
} from '@ant-design/icons';
import {
  Button,
  ConfigProvider,
  Form,
  Input,
  message,
  theme,
} from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import { Helmet, useIntl, useModel } from '@umijs/max';
import { useAppearance } from '@/components/RightContent/Appearance';
import { HOST } from '@/services';
import {
  getCaptchaId,
  getCaptchaImageURL,
  login,
} from '@/services/system/login';
import { Auth, Util } from '@/utils';
import Settings from '../../../../config/defaultSettings';
import styles from './index.less';

/** 提交验证码和加密口令，成功后加载本人资料及导航。 */
const Login: React.FC = () => {
  const { initialState, setInitialState } = useModel('@@initialState');
  const intl = useIntl();
  const [form] = Form.useForm<API.LoginForm>();
  const [submitting, setSubmitting] = useState(false);
  const { buttons, dark } = useAppearance(true);
  const t = (key: string) => intl.formatMessage({ id: 'pages.login.' + key });

  const [captchaID, setCaptchaID] = useState('');
  const [captchaURL, setCaptchaURL] = useState('');

  const [captchaLoading, setCaptchaLoading] = useState(true);
  const [captchaReady, setCaptchaReady] = useState(false);
  const requestId = useRef(0);

  // 刷新时同步失效旧答案，只有最后一次请求返回的图片加载成功后才允许登录。
  const fetchCaptchaID = async () => {
    const id = ++requestId.current;
    setCaptchaLoading(true);
    setCaptchaReady(false);
    setCaptchaURL('');
    form.setFieldValue('captcha_code', '');
    try {
      const res = await getCaptchaId();
      if (requestId.current !== id) return;
      const cid = res?.data?.captcha_id;
      if (cid) {
        setCaptchaID(cid);
        setCaptchaURL(getCaptchaImageURL(cid));
      }
    } catch {
      // 请求层处理网络错误，保留可用的重试按钮。
    } finally {
      if (requestId.current === id) setCaptchaLoading(false);
    }
  };

  useEffect(() => {
    fetchCaptchaID();
    return () => {
      requestId.current += 1;
    };
  }, []);

  const fetchInitData = async () => {
    const initData = await initialState?.fetchInitData?.();
    if (initData) {
      await setInitialState((s) => ({
        ...s,
        ...initData,
      }));
    }
  };

  const handleSubmit = async (values: API.LoginForm) => {
    if (!captchaReady || submitting) return;
    setSubmitting(true);
    try {
      const result = await login({
        ...values,
        captcha_id: captchaID,
        password: await Util.encryptPassword(values.password),
      });
      if (result.success) {
        message.success(
          intl.formatMessage({
            id: 'pages.login.success',
          }),
        );
        Util.setUsername(values.username);

        if (result.data?.access_token) {
          Auth.setToken(
            result.data?.access_token,
            result.data?.token_type,
            result.data?.expires_at,
          );
        }
        await fetchInitData();

        const urlParams = new URL(window.location.href).searchParams;
        const dest = new URL(
          urlParams.get('redirect') || '/',
          window.location.origin,
        );
        window.location.href =
          dest.origin === window.location.origin ? dest.href : '/';
        return;
      }
    } catch {
      // 请求层展示错误，下次提交必须使用新的验证码。
    } finally {
      setSubmitting(false);
    }

    fetchCaptchaID();
  };

  const primary = Settings.colorPrimary || '#1890ff';

  return (
    <ConfigProvider
      button={{ autoInsertSpace: false }}
      theme={{
        algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: {
          colorPrimary: primary,
          borderRadius: 9,
          controlHeightLG: 44,
          fontSizeLG: 15,
        },
      }}
    >
      <div
        className={styles.container}
        data-dark={dark}
        style={{ '--primary': primary } as React.CSSProperties}
      >
        <Helmet>
          <title>
            {t('submit')} - {Settings.title}
          </title>
        </Helmet>
        <svg
          className={styles.waves}
          viewBox="0 0 1440 900"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          {Array.from({ length: 36 }, (_, i) => (
            <path
              key={i}
              d={`M -10 ${405 + i * 10} C 245 ${345 + i * 2}, 340 ${755 - i * 2}, 720 ${645 + i * 3} S 1210 ${295 + i * 14}, 1450 ${444 + i * 6}`}
            />
          ))}
        </svg>
        <header className={styles.tools}>{buttons}</header>
        <main className={styles.card}>
          <div className={styles.brand}>
            <img src={Settings.logo} width="50" height="50" alt="" />
            <h1>{Settings.title}</h1>
            <p>
              {intl.formatMessage({ id: 'pages.layouts.userLayout.title' })}
            </p>
          </div>
          <Form
            form={form}
            layout="vertical"
            requiredMark={false}
            size="large"
            onFinish={handleSubmit}
          >
            <Form.Item
              name="username"
              label={t('username.label')}
              rules={[{ required: true, message: t('username.required') }]}
            >
              <Input
                autoComplete="username"
                placeholder={t('username.prompt')}
                prefix={<UserOutlined />}
              />
            </Form.Item>
            <Form.Item
              name="password"
              label={t('password.placeholder')}
              rules={[{ required: true, message: t('password.required') }]}
            >
              <Input.Password
                autoComplete="current-password"
                placeholder={t('password.prompt')}
                prefix={<LockOutlined />}
              />
            </Form.Item>
            <div className={styles.challenge}>
              <Form.Item
                name="captcha_code"
                label={t('captcha.placeholder')}
                rules={[{ required: true, message: t('captcha.required') }]}
              >
                <Input
                  autoComplete="off"
                  inputMode="numeric"
                  placeholder={t('captcha.prompt')}
                  prefix={<SafetyCertificateOutlined />}
                />
              </Form.Item>
              <button
                className={styles.captcha}
                aria-label={t('refresh')}
                type="button"
                disabled={captchaLoading || submitting}
                onClick={fetchCaptchaID}
              >
                {captchaURL ? (
                  <img
                    key={captchaURL}
                    src={HOST + captchaURL}
                    alt=""
                    onLoad={() => setCaptchaReady(true)}
                    onError={() => {
                      setCaptchaReady(false);
                      setCaptchaURL('');
                    }}
                  />
                ) : (
                  !captchaLoading && t('retry')
                )}
              </button>
            </div>
            <Button
              className={styles.submit}
              type="primary"
              htmlType="submit"
              block
              disabled={!captchaReady}
              loading={submitting}
            >
              {t('submit')}
              {!submitting && <ArrowRightOutlined />}
            </Button>
          </Form>
        </main>
        <footer>
          © {new Date().getFullYear()} {Settings.title}
        </footer>
      </div>
    </ConfigProvider>
  );
};

export default Login;
