import {
  ClockCircleOutlined,
  CloudServerOutlined,
  DeploymentUnitOutlined,
  ThunderboltOutlined,
  ToolOutlined,
} from "@ant-design/icons";
import { Button, Card, Col, Row, Space, Statistic, Tooltip, Typography } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import dayjs from "dayjs";
import { getOverview, type OverviewTrendDay } from "../api/overview";
import ExecutionTable from "../components/ExecutionTable";
import PageHeader from "../components/PageHeader";
import { useAuthStore } from "../stores/auth";
import { canManageAssets } from "../utils/permissions";

export default function Home() {
  const navigate = useNavigate();
  const user = useAuthStore((s) => s.user);
  const canWrite = canManageAssets(user?.role);

  const { data: overview } = useQuery({
    queryKey: ["overview"],
    queryFn: getOverview,
    refetchInterval: 30000,
  });

  const assets = overview?.assets;
  const days: OverviewTrendDay[] = overview?.trend.days ?? [];
  const trendTotal = overview?.trend.total ?? 0;
  const trendFailed = overview?.trend.failed ?? 0;
  const barMax = Math.max(1, ...days.map((day) => day.success + day.failed + day.other));
  const rate = overview?.trend.total ? Math.round((overview.trend.success / overview.trend.total) * 1000) / 10 : null;

  const stats = [
    {
      key: "hosts",
      title: "主机",
      value: assets?.hosts.total ?? 0,
      suffix:
        assets && assets.hosts.enabled !== assets.hosts.total ? `启用 ${assets.hosts.enabled}` : undefined,
      icon: <CloudServerOutlined />,
      color: "#1677ff",
      onClick: () => navigate("/hosts"),
    },
    {
      key: "tools",
      title: "工具",
      value: assets?.tools.total ?? 0,
      suffix: undefined as string | undefined,
      icon: <ToolOutlined />,
      color: "#52c41a",
      onClick: () => navigate("/tools"),
    },
    {
      key: "flows",
      title: "流程",
      value: assets?.flows.total ?? 0,
      suffix: undefined as string | undefined,
      icon: <DeploymentUnitOutlined />,
      color: "#722ed1",
      onClick: () => navigate("/flows"),
    },
    {
      key: "schedules",
      title: "定时任务",
      value: assets?.schedules.total ?? 0,
      suffix: assets && assets.schedules.enabled > 0 ? `启用 ${assets.schedules.enabled}` : undefined,
      icon: <ClockCircleOutlined />,
      color: "#fa8c16",
      onClick: () => navigate("/schedules"),
    },
  ];

  return (
    <div>
      <PageHeader title="工作台" subtitle={`内网运维总览 · ${dayjs().format("YYYY-MM-DD")}`} />

      <Row gutter={16}>
        {stats.map((s) => (
          <Col key={s.key} xs={12} md={6}>
            <Card hoverable onClick={s.onClick} styles={{ body: { padding: 20 } }}>
              <Space align="start" size={16}>
                <span
                  style={{
                    width: 40,
                    height: 40,
                    borderRadius: 10,
                    display: "inline-flex",
                    alignItems: "center",
                    justifyContent: "center",
                    fontSize: 20,
                    color: s.color,
                    background: `${s.color}14`,
                  }}
                >
                  {s.icon}
                </span>
                <Statistic
                  title={s.title}
                  value={s.value}
                  valueStyle={{ fontSize: 24, fontWeight: 600 }}
                  suffix={s.suffix ? <span style={{ fontSize: 12, color: "var(--app-text-secondary)", marginLeft: 6 }}>{s.suffix}</span> : undefined}
                />
              </Space>
            </Card>
          </Col>
        ))}
      </Row>

      <Card
        style={{ marginTop: 16 }}
        title="最近 7 天执行"
        extra={
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {days.length
              ? `${dayjs(days[0].date).format("MM-DD")} ~ ${dayjs(days[days.length - 1].date).format("MM-DD")}`
              : "—"}
          </Typography.Text>
        }
        styles={{ body: { padding: "16px 20px 12px" } }}
      >
        <div className="trend-layout" style={{ display: "flex", gap: 24, alignItems: "flex-end" }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ display: "flex", alignItems: "flex-end", gap: 12, height: 132 }}>
              {days.map((b) => {
                const total = b.success + b.failed + b.other;
                const dayRate = total ? Math.round((b.success / total) * 1000) / 10 : null;
                return (
                  <Tooltip
                    key={b.date}
                    title={
                      <div style={{ minWidth: 150 }}>
                        <div style={{ fontWeight: 600, marginBottom: 4 }}>{dayjs(b.date).format("dddd")}</div>
                        <div>总执行：{total} 次</div>
                        <div>
                          成功：{b.success} · 失败：{b.failed} · 其他：{b.other}
                        </div>
                        <div>成功率：{dayRate === null ? "—" : `${dayRate}%`}</div>
                      </div>
                    }
                  >
                    <div
                      style={{
                        flex: 1,
                        alignSelf: "stretch",
                        display: "flex",
                        flexDirection: "column",
                        justifyContent: "flex-end",
                        gap: 6,
                      }}
                    >
                      <div
                        style={{
                          height: Math.max(4, Math.round((total / barMax) * 104)),
                          display: "flex",
                          flexDirection: "column-reverse",
                          borderRadius: 4,
                          overflow: "hidden",
                          background: "var(--app-track)",
                        }}
                      >
                        {b.success > 0 && (
                          <div style={{ height: `${(b.success / Math.max(total, 1)) * 100}%`, background: "#52c41a" }} />
                        )}
                        {b.failed > 0 && (
                          <div style={{ height: `${(b.failed / Math.max(total, 1)) * 100}%`, background: "#ff4d4f" }} />
                        )}
                        {b.other > 0 && (
                          <div style={{ height: `${(b.other / Math.max(total, 1)) * 100}%`, background: "#bfbfbf" }} />
                        )}
                      </div>
                      <div style={{ textAlign: "center", fontSize: 11, color: "var(--app-text-secondary)" }}>
                        {dayjs(b.date).format("MM-DD")}
                      </div>
                    </div>
                  </Tooltip>
                );
              })}
            </div>
          </div>
          <div className="trend-stats" style={{ display: "flex", gap: 24, flex: "none" }}>
            <Statistic title="总执行" value={trendTotal} valueStyle={{ fontSize: 22 }} />
            <Statistic
              title="成功率"
              value={rate ?? "—"}
              suffix={rate === null ? undefined : "%"}
              valueStyle={{ fontSize: 22, color: rate !== null && rate < 90 ? "#ff4d4f" : "#52c41a" }}
            />
            <Statistic
              title="失败"
              value={trendFailed}
              valueStyle={{ fontSize: 22, color: trendFailed > 0 ? "#ff4d4f" : undefined }}
            />
          </div>
        </div>
        <Space size={16} style={{ marginTop: 8, fontSize: 12, color: "var(--app-text-secondary)" }}>
          <span>
            <span style={{ display: "inline-block", width: 8, height: 8, borderRadius: 2, background: "#52c41a", marginRight: 4 }} />
            成功
          </span>
          <span>
            <span style={{ display: "inline-block", width: 8, height: 8, borderRadius: 2, background: "#ff4d4f", marginRight: 4 }} />
            失败
          </span>
          <span>
            <span style={{ display: "inline-block", width: 8, height: 8, borderRadius: 2, background: "#bfbfbf", marginRight: 4 }} />
            其他
          </span>
        </Space>
      </Card>

      <Card style={{ marginTop: 16 }} title="快捷操作" styles={{ body: { padding: 16 } }}>
        <Space wrap>
          <Button icon={<ThunderboltOutlined />} onClick={() => navigate("/adhoc")}>
            临时命令
          </Button>
          <Button onClick={() => navigate("/tools/new")} disabled={!canWrite}>
            新建工具
          </Button>
          <Button onClick={() => navigate("/flows/new")} disabled={!canWrite}>
            新建流程
          </Button>
          <Button onClick={() => navigate("/schedules/new")} disabled={!canWrite}>
            新建定时任务
          </Button>
          <Button onClick={() => navigate("/files")}>文件分发</Button>
        </Space>
      </Card>

      <Card style={{ marginTop: 16 }} title="执行历史">
        <ExecutionTable pageSize={10} showKind showVersion showFilters showKindFilter serverPagination />
      </Card>
    </div>
  );
}
