import { LockOutlined, SafetyOutlined, UserOutlined } from '@ant-design/icons';
import type { ProFormInstance } from '@ant-design/pro-components';
import { LoginForm, ProFormText } from '@ant-design/pro-components';
import { Button, Col, message, Row } from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import { Helmet, history, SelectLang, useIntl, useModel } from 'umi';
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

const Login: React.FC = () => {
  const { initialState, setInitialState } = useModel('@@initialState');
  const intl = useIntl();
  const formRef = useRef<ProFormInstance<API.LoginForm>>(null);
  const [captchaID, setCaptchaID] = useState('');
  const [captchaURL, setCaptchaURL] = useState('');

  const fetchCaptchaID = () => {
    getCaptchaId().then((res?) => {
      if (res && res.data && res.data.captcha_id) {
        const cid = res.data.captcha_id;
        setCaptchaID(cid);
        setCaptchaURL(getCaptchaImageURL(cid));
      }
    });
  };

  useEffect(() => {
    fetchCaptchaID();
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
        window.location.href = urlParams.get('redirect') || '/';
        return;
      }
    } catch (error) {}

    formRef.current?.resetFields(['captcha_code']);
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
            searchConfig: {
              submitText: intl.formatMessage({
                id: 'pages.login.submit',
                defaultMessage: '登录',
              }),
            },
          }}
          initialValues={{
            username: 'go-admin-prime',
            password: 'go-admin-prime',
          }}
          onFinish={async (values: API.LoginForm) => {
            await handleSubmit(values);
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
                loading={!captchaURL}
                style={{
                  height: 40,
                  width: '100%',
                  padding: 0,
                  overflow: 'hidden',
                }}
                onClick={() => {
                  setCaptchaURL(getCaptchaImageURL(captchaID));
                }}
              >
                {captchaURL && (
                  <img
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
