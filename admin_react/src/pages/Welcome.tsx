import { useEffect, useState } from "react";
import { useModel, useAccess, Link } from "@umijs/max";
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
  TeamOutlined,
  UserOutlined,
  DesktopOutlined,
  HistoryOutlined,
} from "@ant-design/icons";
import { operations } from "@/services/system/rpc";
import type { OverviewResponse } from "@/gen/system/v1/system_pb";

/** 工作台仅展示本人有权查看的统计与快捷入口。 */
export default function Welcome() {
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
      name: "后台账号",
      count: data?.users,
      url: "user",
      show: access.showUsers,
      icon: <UserOutlined />,
    },
    {
      name: "注册会员",
      count: data?.members,
      url: "members",
      show: access.showMembers,
      icon: <TeamOutlined />,
    },
    {
      name: "在线会话",
      count: data?.sessions,
      url: "sessions",
      show: access.showSessions,
      icon: <DesktopOutlined />,
    },
    {
      name: "今日操作",
      count: data?.operations,
      url: "audits",
      show: access.showAudits,
      icon: <HistoryOutlined />,
    },
  ].filter((x) => x.show);
  const links = [
    ["角色管理", "role", access.showRoles],
    ["菜单管理", "menu", access.showMenus],
    ["登录日志", "logins", access.showLogins],
    ["系统配置", "settings", access.showSettings],
    ["数据字典", "dictionary", access.showDictionary],
  ] as const;
  return (
    <PageContainer
      title={data?.title || "管理工作台"}
      extra={
        <Button
          icon={<ReloadOutlined />}
          onClick={() => setRefresh((x) => x + 1)}
        >
          刷新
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
            你好，{user?.name || user?.username}
          </Typography.Title>
          <div
            style={{
              color: "#d4e8f4",
              whiteSpace: "pre-wrap",
              overflowWrap: "anywhere",
            }}
          >
            {data?.notice || "在这里查看最新状态，或进入常用管理页面。"}
          </div>
        </Card>
        {failed ? (
          <Alert type="error" showIcon title="概览加载失败，请刷新" />
        ) : !data ? (
          <Spin />
        ) : stats.length ? (
          <Row gutter={[16, 16]}>
            {stats.map((s) => (
              <Col key={s.url} xs={24} sm={12} xl={6}>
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
          <Empty description="当前账号暂无可查看的统计指标" />
        )}
        <Card title="常用入口">
          <Space wrap size="middle">
            {links
              .filter((l) => l[2])
              .map(([name, key]) => (
                <Link key={key} to={"/system/" + key}>
                  {name} <ArrowRightOutlined />
                </Link>
              ))}
            <Link to="/account/profile">
              个人设置 <ArrowRightOutlined />
            </Link>
          </Space>
        </Card>
      </Space>
    </PageContainer>
  );
}
