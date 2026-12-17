import { useEffect, useState } from "react";
import {
  App as AntApp,
  Button,
  Card,
  Descriptions,
  Dropdown,
  Popconfirm,
  Space,
  Table,
  Tabs,
  Tag,
  Typography,
} from "antd";
import { DownOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";
import dayjs from "dayjs";
import { ApiError } from "../api/client";
import { listHosts } from "../api/hosts";
import {
  copyTool,
  deleteTool,
  deleteToolVersion,
  downloadToolExport,
  getTool,
  getToolReferences,
  listVersions,
  rollbackTool,
  setToolEnabled,
  paramTypeLabel,
  type ParamType,
  type ToolReferenceFlow,
  type ToolParam,
  type ToolReferenceSchedule,
  type ToolVersion,
} from "../api/tools";
import CodeEditor from "../components/CodeEditor";
import ExecuteToolModal from "../components/ExecuteToolModal";
import ExecutionTable from "../components/ExecutionTable";
import PageHeader from "../components/PageHeader";
import { recordRecentItem } from "../utils/recent";
import { useAuthStore } from "../stores/auth";
import { canManageAssets } from "../utils/permissions";

export default function ToolDetail() {
  const { id } = useParams();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { message, modal } = AntApp.useApp();
  const user = useAuthStore((s) => s.user);
  const canManage = canManageAssets(user?.role);
  const canRun = canManage;

  const [execOpen, setExecOpen] = useState(false);

  const { data: hostPage } = useQuery({
    queryKey: ["hosts", "tool-detail"],
    queryFn: () => listHosts({ page: 1, page_size: 100 }),
  });
  const hostName = (hostID: string) => hostPage?.items.find((h) => h.id === hostID)?.name ?? hostID;
  const { data: detail, isLoading } = useQuery({
    queryKey: ["tool", id],
    queryFn: () => getTool(id!),
    enabled: !!id,
  });
  const { data: versions = [] } = useQuery({
    queryKey: ["tool-versions", id],
    queryFn: () => listVersions(id!),
    enabled: !!id,
  });
  const { data: refs, isLoading: refsLoading } = useQuery({
    queryKey: ["tool-references", id],
    queryFn: () => getToolReferences(id!),
    enabled: !!id,
  });

  useEffect(() => {
    if (!detail) return;
    recordRecentItem("tools", user?.id, { id: detail.id, name: detail.name });
  }, [detail?.id, detail?.name, user?.id]);

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: ["tools"] });
    void qc.invalidateQueries({ queryKey: ["tool-categories"] });
  };

  const rollback = useMutation({
    mutationFn: (no: number) => rollbackTool(id!, no),
    onSuccess: () => {
      message.success("已回滚并生成新版本");
      void qc.invalidateQueries({ queryKey: ["tool", id] });
      void qc.invalidateQueries({ queryKey: ["tool-versions", id] });
      invalidate();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "回滚失败"),
  });

  const removeVersion = useMutation({
    mutationFn: (no: number) => deleteToolVersion(id!, no),
    onSuccess: () => {
      message.success("版本已删除");
      void qc.invalidateQueries({ queryKey: ["tool-versions", id] });
      void qc.invalidateQueries({ queryKey: ["tool", id] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除版本失败"),
  });

  const exportVersion = useMutation({
    mutationFn: () => downloadToolExport(id!),
    onSuccess: ({ blob, fileName }) => {
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = fileName;
      a.click();
      URL.revokeObjectURL(url);
      message.success("已导出当前版本");
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "导出失败"),
  });

  const clone = useMutation({
    mutationFn: () => copyTool(id!),
    onSuccess: (created) => {
      message.success("已克隆");
      invalidate();
      navigate(`/tools/${created.id}`);
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "克隆失败"),
  });

  const removeTool = useMutation({
    mutationFn: () => deleteTool(id!),
    onSuccess: () => {
      message.success("工具已删除");
      invalidate();
      navigate("/tools");
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const toggleEnabled = useMutation({
    mutationFn: (value: boolean) => setToolEnabled(id!, value),
    onSuccess: () => {
      message.success("已更新");
      void qc.invalidateQueries({ queryKey: ["tool", id] });
      invalidate();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "更新失败"),
  });

  const versionsTab = (
    <Table<ToolVersion>
      rowKey="id"
      dataSource={versions}
      pagination={false}
      columns={[
        {
          title: "版本",
          dataIndex: "version_no",
          width: 110,
          render: (v: number) => (
            <Space size={4}>
              v{v}
              {v === detail?.version_no && <Tag color="green">当前</Tag>}
            </Space>
          ),
        },
        { title: "说明", dataIndex: "change_note" },
        {
          title: "创建人",
          width: 160,
          render: (_, r) => r.created_by_name || r.created_by || "—",
        },
        {
          title: "创建时间",
          dataIndex: "created_at",
          width: 170,
          render: (v: number) => dayjs(v).format("YYYY-MM-DD HH:mm"),
        },
        {
          title: "操作",
          width: 240,
          render: (_, r) => (
            <Space>
              <Button
                size="small"
                disabled={r.version_no === 1}
                onClick={() => navigate(`/tools/${id}/versions/compare?from=${r.version_no - 1}&to=${r.version_no}`)}
              >
                对比
              </Button>
              {canManage && (
                <Popconfirm
                  title={`回滚到 v${r.version_no}？`}
                  onConfirm={() => rollback.mutate(r.version_no)}
                  disabled={r.version_no === detail?.version_no}
                >
                  <Button size="small" disabled={r.version_no === detail?.version_no}>
                    回滚
                  </Button>
                </Popconfirm>
              )}
              {canManage && (
                <Popconfirm
                  title={`删除版本 v${r.version_no}？`}
                  description="当前版本或有执行历史的版本不能删除。"
                  onConfirm={() => removeVersion.mutate(r.version_no)}
                  disabled={r.version_no === detail?.version_no}
                >
                  <Button size="small" danger disabled={r.version_no === detail?.version_no}>
                    删除
                  </Button>
                </Popconfirm>
              )}
            </Space>
          ),
        },
      ]}
    />
  );

  const referencesTab = (
    <Space direction="vertical" size={16} style={{ width: "100%" }}>
      <Card title="流程引用" loading={refsLoading}>
        <Table<ToolReferenceFlow>
          rowKey={(r) => `${r.flow_id}-${r.node_name}`}
          dataSource={refs?.flows ?? []}
          pagination={false}
          size="small"
          columns={[
            {
              title: "流程",
              dataIndex: "flow_name",
              render: (v: string, r: ToolReferenceFlow) => (
                <Space>
                  <a onClick={() => navigate(`/flows/${r.flow_id}`)}>{v}</a>
                  {r.flow_enabled ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>}
                </Space>
              ),
            },
            { title: "节点", dataIndex: "node_name" },
          ]}
        />
      </Card>
      <Card title="定时任务引用" loading={refsLoading}>
        <Table<ToolReferenceSchedule>
          rowKey="id"
          dataSource={refs?.schedules ?? []}
          pagination={false}
          size="small"
          columns={[
            {
              title: "定时任务",
              dataIndex: "name",
              render: (v: string, r: ToolReferenceSchedule) => (
                <Space>
                  <a onClick={() => navigate(`/schedules/${r.id}`)}>{v}</a>
                  {r.enabled ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>}
                </Space>
              ),
            },
            { title: "cron", dataIndex: "cron_expr" },
          ]}
        />
      </Card>
    </Space>
  );

  const scriptTab = detail ? (
        <Card title="脚本与参数">
          <Typography.Text type="secondary">脚本内容</Typography.Text>
          <div style={{ marginTop: 8, marginBottom: 16 }}>
            <CodeEditor
              language={detail.version.type}
              value={detail.version.content}
              readOnly
              downloadName={`${detail.name}-v${detail.version.version_no}.${detail.version.type === "python" ? "py" : "sh"}`}
            />
          </div>
          <Typography.Text type="secondary">执行主机参数</Typography.Text>
          <Descriptions
            size="small"
            column={2}
            style={{ marginTop: 8, marginBottom: 16 }}
            items={[
              {
                key: "defaults",
                label: "默认主机",
                children:
                  (detail.host_param?.default_host_ids ?? []).length > 0
                    ? (detail.host_param?.default_host_ids ?? []).map(hostName).join("、")
                    : "（无）",
              },
            ]}
          />
          <Typography.Text type="secondary">参数</Typography.Text>
          <Table<ToolParam>
            rowKey="name"
            dataSource={detail.version.params}
            pagination={false}
            size="small"
            style={{ marginTop: 8 }}
            columns={[
              { title: "变量名", dataIndex: "name" },
              { title: "显示名", dataIndex: "label" },
              { title: "类型", dataIndex: "type", width: 100, render: (v: ParamType) => paramTypeLabel(v) },
              {
                title: "必填",
                dataIndex: "required",
                width: 80,
                render: (v: boolean) => (v ? "是" : "否"),
              },
              {
                title: "默认值",
                dataIndex: "default",
                render: (v: string) => <span style={{ whiteSpace: "pre-wrap" }}>{v}</span>,
              },
              {
                title: "候选项",
                render: (_, p) => (p.options ?? []).join(", ") || "—",
              },
              {
                title: "敏感",
                dataIndex: "sensitive",
                width: 80,
                render: (v: boolean) => (v ? <Tag color="red">是</Tag> : "否"),
              },
              { title: "说明", dataIndex: "description", ellipsis: true },
            ]}
          />
        </Card>
  ) : null;

  return (
    <div>
      <PageHeader
        back={{ label: "返回列表", onClick: () => navigate("/tools") }}
        title={detail?.name ?? "工具"}
        subtitle={detail ? `${detail.category || "默认"} · v${detail.version_no}` : undefined}
        crumbs={[{ title: "工具", to: "/tools" }, { title: "工具详情" }]}
        extra={
          <>
            {canRun && (
              <Button type="primary" onClick={() => setExecOpen(true)}>
                执行
              </Button>
            )}
            {canManage && <Button onClick={() => navigate(`/tools/${id}/edit`)}>编辑</Button>}
            <Dropdown
              trigger={["click"]}
              menu={{
                items: [
                  { key: "export", label: "导出", disabled: exportVersion.isPending },
                  { key: "compare", label: "工具对比" },
                  ...(canManage
                    ? [
                        { type: "divider" as const },
                        { key: "copy", label: "克隆" },
                        { key: "enabled", label: detail?.enabled ? "停用" : "启用" },
                        { type: "divider" as const },
                        { key: "delete", label: "删除工具", danger: true },
                      ]
                    : []),
                ],
                onClick: ({ key }) => {
                  if (key === "export") exportVersion.mutate();
                  if (key === "compare") navigate(`/tools/${id}/compare`);
                  if (key === "copy") clone.mutate();
                  if (key === "enabled") toggleEnabled.mutate(!detail?.enabled);
                  if (key === "delete") {
                    modal.confirm({
                      title: "确认删除该工具？",
                      content: "已被流程、定时任务或执行历史使用时无法删除，只能停用。",
                      okText: "删除",
                      okButtonProps: { danger: true },
                      onOk: () => removeTool.mutate(),
                    });
                  }
                },
              }}
            >
              <Button>
                更多 <DownOutlined />
              </Button>
            </Dropdown>
          </>
        }
      />

      <Card loading={isLoading} style={{ marginBottom: 16 }}>
        {detail && (
          <Descriptions
            column={3}
            size="small"
            items={[
              {
                key: "desc",
                label: "描述",
                span: 3,
                children: (
                  <span style={{ whiteSpace: "pre-wrap" }}>{detail.description || "—"}</span>
                ),
              },
              { key: "type", label: "类型", children: detail.version.type },
              { key: "interp", label: "解释器", children: detail.version.interpreter },
              { key: "timeout", label: "默认超时", children: `${detail.version.timeout_sec}s` },
              { key: "sudo", label: "sudo -n", children: detail.version.sudo ? "是" : "否" },
              { key: "params", label: "参数数量", children: detail.version.params.length },
              {
                key: "updated",
                label: "更新时间",
                children: dayjs(detail.updated_at).format("YYYY-MM-DD HH:mm"),
              },
            ]}
          />
        )}
      </Card>

      <Tabs
        defaultActiveKey="script"
        items={[
          { key: "script", label: "脚本与参数", children: scriptTab },
          {
            key: "history",
            label: "工具历史",
            children: id ? <ExecutionTable kind="tool" refID={id} showFilters /> : <Card>—</Card>,
          },
          { key: "versions", label: "版本列表", children: versionsTab },
          { key: "references", label: "引用对象", children: referencesTab },
        ]}
      />

      <ExecuteToolModal toolID={id ?? null} open={execOpen} onClose={() => setExecOpen(false)} />
    </div>
  );
}
