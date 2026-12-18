import { LockOutlined, SafetyOutlined, UserOutlined } from '@ant-design/icons';
import type { ProFormInstance } from '@ant-design/pro-components';
import { LoginForm, ProFormText } from '@ant-design/pro-components';
import { Button, Col, message, Row } from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import { Helmet, history, SelectLang, useIntl, useModel } from '@umijs/max';
import Footer from '@/components/Footer';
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
  const formRef = useRef<ProFormInstance<API.LoginForm> | undefined>(undefined);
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
    formRef.current?.resetFields(['captcha_code']);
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
    return () => { requestId.current += 1; };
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
    try {
      values.captcha_id = captchaID;
      values.password = await Util.encryptPassword(values.password);
      const result = await login({ ...values });
      if (result.success) {
        message.success(
          intl.formatMessage({
            id: 'pages.login.success',
            defaultMessage: '登录成功',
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
        const dest = new URL(urlParams.get('redirect') || '/',window.location.origin);
        window.location.href = dest.origin === window.location.origin ? dest.href : '/';
        return;
      }
    } catch (error) {}

    fetchCaptchaID();
  };

  return (
    <div className={styles.container}>
      <Helmet>
        <title>
          {intl.formatMessage({
            id: 'menu.login',
            defaultMessage: '登录',
          })}
          - {Settings.title}
        </title>
      </Helmet>
      <div className={styles.lang} data-lang>
        {SelectLang && <SelectLang />}
      </div>
      <div className={styles.content}>
        <LoginForm<API.LoginForm>
          formRef={formRef}
          logo={<img alt="logo" src="/logo.svg" />}
          title={Settings.title?.toString()}
          subTitle={intl.formatMessage({
            id: 'pages.layouts.userLayout.title',
          })}
          actions={null}
          submitter={{
            submitButtonProps: { disabled: !captchaReady },
            searchConfig: {
              submitText: intl.formatMessage({
                id: 'pages.login.submit',
                defaultMessage: '登录',
              }),
            },
          }}
          onFinish={async (values: API.LoginForm) => {
            if (captchaReady) await handleSubmit(values);
          }}
        >
          <ProFormText
            name="username"
            fieldProps={{
              size: 'large',
              prefix: <UserOutlined className={styles.prefixIcon} />,
            }}
            placeholder={intl.formatMessage({
              id: 'pages.login.username.placeholder',
              defaultMessage: '请输入用户名',
            })}
            rules={[
              {
                required: true,
                message: intl.formatMessage({
                  id: 'pages.login.username.required',
                  defaultMessage: '请输入用户名!',
                }),
              },
            ]}
          />
          <ProFormText.Password
            name="password"
            fieldProps={{
              size: 'large',
              prefix: <LockOutlined className={styles.prefixIcon} />,
            }}
            placeholder={intl.formatMessage({
              id: 'pages.login.password.placeholder',
              defaultMessage: '请输入密码',
            })}
            rules={[
              {
                required: true,
                message: intl.formatMessage({
                  id: 'pages.login.password.required',
                  defaultMessage: '请输入密码！',
                }),
              },
            ]}
          />

          <Row justify={'space-between'} gutter={8}>
            <Col span={17}>
              <ProFormText
                fieldProps={{
                  size: 'large',
                  prefix: <SafetyOutlined />,
                }}
                placeholder={intl.formatMessage({
                  id: 'pages.login.captcha.placeholder',
                  defaultMessage: '请输入验证码',
                })}
                name="captcha_code"
                rules={[
                  {
                    required: true,
                    message: intl.formatMessage({
                      id: 'pages.login.captcha.required',
                      defaultMessage: '请输入验证码！',
                    }),
                  },
                ]}
              />
            </Col>
            <Col span={7}>
              <Button
                aria-label="刷新验证码"
                htmlType="button"
                loading={captchaLoading}
                style={{
                  height: 40,
                  width: '100%',
                  padding: 0,
                  overflow: 'hidden',
                }}
                onClick={fetchCaptchaID}
              >
                {!captchaLoading && !captchaURL && '重新加载'}
                {captchaURL && (
                  <img
                    key={captchaURL}
                    onLoad={() => setCaptchaReady(true)}
                    onError={() => {
                      setCaptchaReady(false);
                      setCaptchaURL('');
                    }}
                    src={`${HOST}${captchaURL}`}
                    alt=""
                    style={{ width: '100%', height: '100%' }}
                  />
                )}
              </Button>
            </Col>
          </Row>
        </LoginForm>
      </div>
      <Footer />
    </div>
  );
};

export default Login;
