import { useState } from "react";
import {
  App as AntApp,
  Button,
  Card,
  Descriptions,
  Drawer,
  Input,
  Select,
  Space,
  Table,
  Tag,
  Typography,
} from "antd";
import { DeleteOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import dayjs from "dayjs";
import { ApiError } from "../api/client";
import {
  bulkDeleteMCPFeedback,
  deleteMCPFeedback,
  listMCPFeedback,
  updateMCPFeedback,
  type MCPFeedback,
  type MCPFeedbackStatus,
} from "../api/mcp";
import PageHeader from "../components/PageHeader";
import RowActions from "../components/RowActions";

const categoryLabels: Record<string, string> = {
  description_mismatch: "描述或返回不符",
  ambiguous_params: "参数或用法不清",
  unclear_error: "报错信息不清",
  missing_capability: "缺少能力或工具",
  runtime_error: "调用或结果异常",
  other: "其他",
};

const categoryOptions = Object.entries(categoryLabels).map(([value, label]) => ({ value, label }));

const severityLabels: Record<string, string> = { low: "低", medium: "中", high: "高" };
const severityColors: Record<string, string> = { low: "default", medium: "orange", high: "red" };
const severityOptions = [
  { value: "high", label: "高：阻断任务或频繁失败" },
  { value: "medium", label: "中：需要额外试错或绕路" },
  { value: "low", label: "低：文案/示例优化" },
];

const statusLabels: Record<MCPFeedbackStatus, string> = {
  open: "待处理",
  in_progress: "处理中",
  resolved: "已解决",
  ignored: "已忽略",
};
const statusColors: Record<MCPFeedbackStatus, string> = {
  open: "orange",
  in_progress: "blue",
  resolved: "green",
  ignored: "default",
};
const statusOptions = (Object.keys(statusLabels) as MCPFeedbackStatus[]).map((value) => ({
  value,
  label: statusLabels[value],
}));

const roleLabels: Record<string, string> = { admin: "管理员", operator: "操作员", viewer: "只读" };

export default function McpFeedback() {
  const { message, modal } = AntApp.useApp();
  const qc = useQueryClient();
  const [status, setStatus] = useState("");
  const [category, setCategory] = useState("");
  const [severity, setSeverity] = useState("");
  const [search, setSearch] = useState("");
  const [keyword, setKeyword] = useState("");
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<MCPFeedback | null>(null);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [editStatus, setEditStatus] = useState<MCPFeedbackStatus>("open");
  const [editNote, setEditNote] = useState("");

  const { data, isLoading } = useQuery({
    queryKey: ["mcp-feedback", { status, category, severity, keyword, page }],
    queryFn: () => listMCPFeedback({ status, category, severity, keyword, page, page_size: 20 }),
  });

  const update = useMutation({
    mutationFn: (values: { id: string; status: MCPFeedbackStatus; note: string }) =>
      updateMCPFeedback(values.id, { status: values.status, resolution_note: values.note }),
    onSuccess: (updated) => {
      message.success("反馈状态已更新");
      setSelected(updated);
      setEditStatus(updated.status);
      setEditNote(updated.resolution_note ?? "");
      void qc.invalidateQueries({ queryKey: ["mcp-feedback"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "更新失败"),
  });

  const remove = useMutation({
    mutationFn: deleteMCPFeedback,
    onSuccess: (_, id) => {
      message.success("反馈已删除");
      setSelectedIds((prev) => prev.filter((item) => item !== id));
      setSelected((current) => (current?.id === id ? null : current));
      void qc.invalidateQueries({ queryKey: ["mcp-feedback"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const bulkRemove = useMutation({
    mutationFn: bulkDeleteMCPFeedback,
    onSuccess: (res) => {
      message.success(`已删除 ${res.deleted} 条反馈`);
      setSelectedIds([]);
      setSelected(null);
      void qc.invalidateQueries({ queryKey: ["mcp-feedback"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "批量删除失败"),
  });

  const confirmBulkRemove = () => {
    if (selectedIds.length === 0) return;
    modal.confirm({
      title: `确认删除选中的 ${selectedIds.length} 条反馈？`,
      content: "删除后不可恢复。",
      okText: "删除",
      cancelText: "取消",
      okButtonProps: { danger: true },
      onOk: () => bulkRemove.mutate(selectedIds),
    });
  };

  const openDetail = (item: MCPFeedback) => {
    setSelected(item);
    setEditStatus(item.status);
    setEditNote(item.resolution_note ?? "");
  };

  const counts = data?.status_counts ?? {};
  const allCount = Object.values(counts).reduce((sum, n) => sum + n, 0);

  return (
    <div>
      <PageHeader
        title="MCP 反馈"
        subtitle={`共 ${allCount} 条，待处理 ${counts.open ?? 0} 条`}
      />
      <Card size="small" style={{ marginBottom: 16 }} styles={{ body: { padding: 12 } }}>
        <Space wrap>
          <Select
            allowClear
            placeholder="全部状态"
            style={{ width: 140 }}
            value={status || undefined}
            onChange={(value) => {
              setStatus(value ?? "");
              setPage(1);
            }}
            options={statusOptions}
          />
          <Select
            allowClear
            showSearch
            optionFilterProp="label"
            placeholder="全部分类"
            style={{ width: 180 }}
            value={category || undefined}
            onChange={(value) => {
              setCategory(value ?? "");
              setPage(1);
            }}
            options={categoryOptions}
          />
          <Select
            allowClear
            placeholder="全部优先级"
            style={{ width: 230 }}
            value={severity || undefined}
            onChange={(value) => {
              setSeverity(value ?? "");
              setPage(1);
            }}
            options={severityOptions}
          />
          <Input.Search
            allowClear
            placeholder="搜索标题、详情、工具名或提交人"
            style={{ width: 300 }}
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              if (!e.target.value) {
                setKeyword("");
                setPage(1);
              }
            }}
            onSearch={(value) => {
              setKeyword(value.trim());
              setPage(1);
            }}
          />
          <Button
            danger
            icon={<DeleteOutlined />}
            disabled={selectedIds.length === 0}
            loading={bulkRemove.isPending}
            onClick={confirmBulkRemove}
          >
            批量删除{selectedIds.length > 0 ? `（${selectedIds.length}）` : ""}
          </Button>
        </Space>
      </Card>

      <Table<MCPFeedback>
        rowKey="id"
        size="small"
        loading={isLoading}
        dataSource={data?.items ?? []}
        rowSelection={{
          selectedRowKeys: selectedIds,
          onChange: (keys) => setSelectedIds(keys.map(String)),
        }}
        scroll={{ x: 1120 }}
        pagination={{
          current: page,
          pageSize: 20,
          total: data?.total ?? 0,
          onChange: setPage,
          showSizeChanger: false,
          showTotal: (total) => `共 ${total} 条`,
        }}
        columns={[
          {
            title: "标题",
            dataIndex: "title",
            width: 240,
            ellipsis: true,
            render: (v: string, item) => (
              <Typography.Link onClick={() => openDetail(item)} style={{ fontWeight: 500 }}>
                {v}
              </Typography.Link>
            ),
          },
          {
            title: "相关工具",
            dataIndex: "tool_name",
            width: 140,
            ellipsis: true,
            render: (v: string) => (v ? <Typography.Text code>{v}</Typography.Text> : "—"),
          },
          {
            title: "分类",
            dataIndex: "category",
            width: 140,
            render: (v: string) => <Tag>{categoryLabels[v] ?? v}</Tag>,
          },
          {
            title: "优先级",
            dataIndex: "severity",
            width: 90,
            render: (v: string) => (
              <Tag color={severityColors[v] ?? "default"}>{severityLabels[v] ?? v}</Tag>
            ),
          },
          {
            title: "提交人",
            width: 140,
            ellipsis: true,
            render: (_, item) => item.submitter_name || item.submitter_username || "—",
          },
          {
            title: "状态",
            dataIndex: "status",
            width: 90,
            render: (v: MCPFeedbackStatus) => (
              <Tag color={statusColors[v] ?? "default"}>{statusLabels[v] ?? v}</Tag>
            ),
          },
          {
            title: "提交时间",
            dataIndex: "created_at",
            width: 150,
            render: (v: number) => dayjs(v).format("YYYY-MM-DD HH:mm"),
          },
          {
            title: "操作",
            width: 120,
            fixed: "right",
            render: (_, item) => (
              <RowActions
                inline={2}
                actions={[
                  { key: "view", label: "查看", onClick: () => openDetail(item) },
                  {
                    key: "delete",
                    label: "删除",
                    danger: true,
                    loading: remove.isPending && remove.variables === item.id,
                    onClick: () => remove.mutate(item.id),
                    confirm: {
                      title: "确认删除该反馈？",
                      description: `将永久删除「${item.title}」，删除后不可恢复。`,
                    },
                  },
                ]}
              />
            ),
          },
        ]}
      />

      <Drawer
        open={!!selected}
        title="MCP 反馈详情"
        width={600}
        onClose={() => setSelected(null)}
        extra={
          selected && (
            <Tag color={statusColors[selected.status] ?? "default"}>
              {statusLabels[selected.status] ?? selected.status}
            </Tag>
          )
        }
      >
        {selected && (
          <Space direction="vertical" size={16} style={{ width: "100%" }}>
            <div>
              <Typography.Title level={5} style={{ margin: 0 }}>
                {selected.title}
              </Typography.Title>
              <Space wrap size={[6, 6]} style={{ marginTop: 8 }}>
                <Tag>{categoryLabels[selected.category] ?? selected.category}</Tag>
                <Tag color={severityColors[selected.severity] ?? "default"}>
                  优先级：{severityLabels[selected.severity] ?? selected.severity}
                </Tag>
                {selected.tool_name && <Typography.Text code>{selected.tool_name}</Typography.Text>}
              </Space>
            </div>
            <Card size="small" title="问题详情">
              <Typography.Paragraph style={{ whiteSpace: "pre-wrap", marginBottom: 0 }}>
                {selected.detail}
              </Typography.Paragraph>
            </Card>
            {selected.suggestion && (
              <Card size="small" title="改进建议">
                <Typography.Paragraph style={{ whiteSpace: "pre-wrap", marginBottom: 0 }}>
                  {selected.suggestion}
                </Typography.Paragraph>
              </Card>
            )}
            <Descriptions size="small" column={1} bordered>
              <Descriptions.Item label="提交人">
                {selected.submitter_name || selected.submitter_username}
                {selected.submitter_username ? `（${selected.submitter_username}）` : ""}
                {selected.submitter_role ? ` · ${roleLabels[selected.submitter_role] ?? selected.submitter_role}` : ""}
              </Descriptions.Item>
              <Descriptions.Item label="Token">
                {selected.token_name || "—"}
                {selected.token_scopes.length > 0 ? ` · ${selected.token_scopes.join(" / ")}` : ""}
              </Descriptions.Item>
              <Descriptions.Item label="客户端">
                {selected.client || "—"}
                {selected.client_ip ? ` · ${selected.client_ip}` : ""}
              </Descriptions.Item>
              <Descriptions.Item label="平台版本">{selected.platform_version || "—"}</Descriptions.Item>
              <Descriptions.Item label="提交时间">
                {dayjs(selected.created_at).format("YYYY-MM-DD HH:mm:ss")}
              </Descriptions.Item>
              {selected.updated_by_name && (
                <Descriptions.Item label="最近处理">
                  {selected.updated_by_name} · {dayjs(selected.updated_at).format("YYYY-MM-DD HH:mm")}
                </Descriptions.Item>
              )}
            </Descriptions>
            <Card size="small" title="处理">
              <Space direction="vertical" size={12} style={{ width: "100%" }}>
                <div>
                  <Typography.Text type="secondary" style={{ display: "block", marginBottom: 6 }}>
                    状态
                  </Typography.Text>
                  <Select
                    style={{ width: "100%" }}
                    value={editStatus}
                    onChange={(value) => setEditStatus(value)}
                    options={statusOptions}
                  />
                </div>
                <div>
                  <Typography.Text type="secondary" style={{ display: "block", marginBottom: 6 }}>
                    处理备注
                  </Typography.Text>
                  <Input.TextArea
                    rows={4}
                    maxLength={2000}
                    showCount
                    value={editNote}
                    onChange={(e) => setEditNote(e.target.value)}
                    placeholder="记录优化方案、发布版本或忽略原因"
                  />
                </div>
                <Button
                  type="primary"
                  loading={update.isPending}
                  onClick={() => update.mutate({ id: selected.id, status: editStatus, note: editNote })}
                >
                  保存处理结果
                </Button>
              </Space>
            </Card>
          </Space>
        )}
      </Drawer>
    </div>
  );
}
