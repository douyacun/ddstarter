import { msg } from '@/i18n';
import { useEffect, useState } from "react";
import { useIntl, useModel, useAccess, Link } from "@umijs/max";
import { PageContainer } from "@ant-design/pro-components";
import {
  Alert,
  Button,
  Card,
  Col,
  Row,
  Space,
  Statistic,
  Typography,
  Empty,
  Spin,
} from "antd";
import {
  ReloadOutlined,
  ArrowRightOutlined,
  UserOutlined,
  DesktopOutlined,
  HistoryOutlined,
} from "@ant-design/icons";
import { operations } from "@/services/system/rpc";
import type { OverviewResponse } from "@ddstarter/proto/system/v1/system_pb";

/** 工作台仅展示本人有权查看的统计与快捷入口。 */
export default function Welcome() {
  useIntl();
  const { initialState } = useModel("@@initialState");
  const access = useAccess();
  const [data, setData] = useState<OverviewResponse>();
  const [refresh, setRefresh] = useState(0);
  const [failed, setFailed] = useState(false);
  const user = initialState?.currentUser;
  const grants = user?.permissions?.join(",");
  useEffect(() => {
    const controller = new AbortController();
    setFailed(false);
    operations
      .overview({}, { signal: controller.signal })
      .then((v) => {
        if (!controller.signal.aborted) setData(v);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [user?.id, grants, refresh]);
  const stats = [
    {
      name: msg('home.users'),
      count: data?.users,
      url: "user",
      show: access.showUsers,
      icon: <UserOutlined />,
    },
    {
      name: msg('home.sessions'),
      count: data?.sessions,
      url: "user?tab=sessions",
      show: access.showSessions,
      icon: <DesktopOutlined />,
    },
    {
      name: msg('home.actions'),
      count: data?.operations,
      url: "audits",
      show: access.showAudits,
      icon: <HistoryOutlined />,
    },
  ].filter((x) => x.show);
  const links = [
    [msg('home.roles'), "role", access.showRoles],
    [msg('home.menus'), "menu", access.showMenus],
    [msg('home.logins'), "audits?tab=logins", access.showLogins],
    [msg('home.settings'), "settings", access.showSettings],
  ] as const;
  return (
    <PageContainer
      title={data?.title || msg('home.title')}
      extra={
        <Button
          icon={<ReloadOutlined />}
          onClick={() => setRefresh((x) => x + 1)}
        >
          {msg('common.refresh')}
        </Button>
      }
    >
      <Space orientation="vertical" size={20} style={{ width: "100%" }}>
        <Card
          style={{
            background: "linear-gradient(110deg,#102d50,#165c77)",
            border: 0,
          }}
        >
          <Typography.Title level={3} style={{ color: "white", marginTop: 0 }}>
            {msg('home.welcome', { name: user?.name || user?.username || '' })}
          </Typography.Title>
          <div
            style={{
              color: "#d4e8f4",
              whiteSpace: "pre-wrap",
              overflowWrap: "anywhere",
            }}
          >
            {data?.notice || msg('home.intro')}
          </div>
        </Card>
        {failed ? (
          <Alert type="error" showIcon title={msg('home.loadError')} />
        ) : !data ? (
          <Spin />
        ) : stats.length ? (
          <Row gutter={[16, 16]}>
            {stats.map((s) => (
              <Col key={s.url} xs={24} sm={12} xl={8}>
                <Link to={"/system/" + s.url}>
                  <Card hoverable>
                    <Statistic
                      title={s.name}
                      prefix={s.icon}
                      value={String(s.count)}
                    />
                  </Card>
                </Link>
              </Col>
            ))}
          </Row>
        ) : (
          <Empty description={msg('home.empty')} />
        )}
        <Card title={msg('home.shortcuts')}>
          <Space wrap size="middle">
            {links
              .filter((l) => l[2])
              .map(([name, key]) => (
                <Link key={key} to={"/system/" + key}>
                  {name} <ArrowRightOutlined />
                </Link>
              ))}
            <Link to="/account/profile">
              {msg('common.profile')} <ArrowRightOutlined />
            </Link>
          </Space>
        </Card>
      </Space>
    </PageContainer>
  );
}
