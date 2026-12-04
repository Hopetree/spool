import { useMemo, useState } from "react";
import { App as AntApp, Button, Card, Input, Select, Space, Switch, Table, Tag } from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import dayjs from "dayjs";
import { ApiError } from "../api/client";
import {
  copyFlow,
  deleteFlow,
  getFlow,
  listFlowCategories,
  listFlows,
  setFlowEnabled,
  type FlowSummary,
} from "../api/flows";
import CategoryTree from "../components/CategoryTree";
import ExecuteFlowModal from "../components/ExecuteFlowModal";
import PageHeader from "../components/PageHeader";
import RecentAccess from "../components/RecentAccess";
import RowActions from "../components/RowActions";
import { loadRecentItems } from "../utils/recent";
import { useAuthStore } from "../stores/auth";
import { canManageAssets } from "../utils/permissions";
import { useWideLayout } from "../hooks/useWideLayout";

export default function Flows() {
  const qc = useQueryClient();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const user = useAuthStore((s) => s.user);
  const canManage = canManageAssets(user?.role);
  const canRun = canManage;
  const wideLayout = useWideLayout();

  const [keyword, setKeyword] = useState("");
  const [enabled, setEnabled] = useState<string>();
  const [selected, setSelected] = useState("all");
  const [execFlow, setExecFlow] = useState<FlowSummary | null>(null);

  const recent = useMemo(() => loadRecentItems("flows", user?.id), [user?.id]);
  const recentIds = recent.map((flow) => flow.id);

  const { data: categories = [] } = useQuery({ queryKey: ["flow-categories"], queryFn: listFlowCategories });
  // Refresh names and drop entries whose flow no longer exists.
  const { data: recentFlows } = useQuery({
    queryKey: ["flows", "recent", user?.id, recentIds.join(",")],
    enabled: recentIds.length > 0,
    queryFn: async () => {
      const results = await Promise.allSettled(recentIds.map((flowID) => getFlow(flowID)));
      const byID = new Map<string, FlowSummary>();
      results.forEach((result, index) => {
        if (result.status === "fulfilled") byID.set(recentIds[index], result.value);
      });
      return recentIds.map((flowID) => byID.get(flowID)).filter((flow): flow is FlowSummary => !!flow);
    },
  });
  const recentItems = recentFlows ?? recent;
  const { data, isLoading } = useQuery({
    queryKey: ["flows", { keyword, enabled, selected }],
    queryFn: () =>
      listFlows({
        keyword,
        enabled: enabled === "true" ? true : enabled === "false" ? false : undefined,
        category: selected !== "all" && selected !== "__default__" ? selected : undefined,
        uncategorized: selected === "__default__",
      }),
  });
  const flows = data?.items ?? [];

  const toggle = useMutation({
    mutationFn: (v: { id: string; value: boolean }) => setFlowEnabled(v.id, v.value),
    onSuccess: () => {
      message.success("已更新");
      void qc.invalidateQueries({ queryKey: ["flows"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "更新失败"),
  });

  const copy = useMutation({
    mutationFn: copyFlow,
    onSuccess: () => {
      message.success("已复制");
      void qc.invalidateQueries({ queryKey: ["flows"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "复制失败"),
  });

  const remove = useMutation({
    mutationFn: deleteFlow,
    onSuccess: () => {
      message.success("已删除");
      void qc.invalidateQueries({ queryKey: ["flows"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  return (
    <div>
      <PageHeader
        title="流程列表"
        subtitle={`共 ${flows.length} 个`}
        extra={
          canManage && (
            <Button type="primary" onClick={() => navigate("/flows/new")}>
              新建流程
            </Button>
          )
        }
      />

      <div className="page-split" style={{ display: "flex", gap: 16, alignItems: "flex-start" }}>
        <CategoryTree allLabel="全部流程" items={categories} selected={selected} onSelect={setSelected} />

        <div style={{ flex: 1, minWidth: 0 }}>
          <Card size="small" style={{ marginBottom: 16 }} styles={{ body: { padding: 12 } }}>
            <Space wrap>
              <Input.Search allowClear placeholder="名称/描述/工具" style={{ width: 220 }} onSearch={setKeyword} />
              <Select
                allowClear
                placeholder="状态"
                style={{ width: 110 }}
                value={enabled}
                onChange={setEnabled}
                options={[
                  { value: "true", label: "启用" },
                  { value: "false", label: "停用" },
                ]}
              />
            </Space>
          </Card>

          <RecentAccess items={recentItems} to={(flow) => `/flows/${flow.id}`} />

          <Table<FlowSummary>
        rowKey="id"
        size="small"
        loading={isLoading}
        dataSource={flows}
        tableLayout="fixed"
        scroll={{ x: 740 }}
        columns={[
          {
            title: "名称",
            ellipsis: true,
            render: (_, r) => <Link to={`/flows/${r.id}`}>{r.name}</Link>,
          },
          ...(wideLayout
            ? [
                {
                  title: "描述",
                  dataIndex: "description",
                  width: 150,
                  ellipsis: true,
                  render: (v: string) => v || "—",
                },
              ]
            : []),
          {
            title: "分类",
            dataIndex: "category",
            width: 140,
            ellipsis: true,
            render: (v: string) => (v ? <Tag>{v}</Tag> : <Tag>默认</Tag>),
          },
          { title: "工具节点", dataIndex: "node_count", width: 75 },
          { title: "连线", dataIndex: "edge_count", width: 50 },
          {
            title: "状态",
            dataIndex: "enabled",
            width: 60,
            render: (v: boolean, r) => (
              <Switch
                checked={v}
                disabled={!canManage}
                loading={toggle.isPending && toggle.variables?.id === r.id}
                onChange={(value) => toggle.mutate({ id: r.id, value })}
              />
            ),
          },
          {
            title: "更新时间",
            dataIndex: "updated_at",
            width: 140,
            render: (v: number) => dayjs(v).format("YYYY-MM-DD HH:mm"),
          },
          {
            title: "操作",
            width: 155,
            render: (_, r) => (
              <RowActions
                inline={2}
                actions={[
                  ...(canRun ? [{ key: "run", label: "执行", onClick: () => setExecFlow(r) }] : []),
                  ...(canManage
                    ? [{ key: "edit", label: "编辑", onClick: () => navigate(`/flows/${r.id}/edit`) }]
                    : []),
                  ...(canManage
                    ? [
                        { key: "copy", label: "复制", onClick: () => copy.mutate(r.id) },
                        {
                          key: "delete",
                          label: "删除",
                          danger: true,
                          onClick: () => remove.mutate(r.id),
                          confirm: { title: "确认删除该流程？" },
                        },
                      ]
                    : []),
                ]}
              />
            ),
          },
        ]}
          />
        </div>
      </div>

      <ExecuteFlowModal flowID={execFlow?.id ?? null} open={!!execFlow} onClose={() => setExecFlow(null)} />
    </div>
  );
}
