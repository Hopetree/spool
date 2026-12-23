import { useMemo, useState } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Card,
  Checkbox,
  DatePicker,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { CopyOutlined, PlusOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import dayjs, { type Dayjs } from "dayjs";
import { useNavigate } from "react-router-dom";
import { ApiError } from "../api/client";
import {
  createMCPToken,
  deleteMCPToken,
  listMCPCapabilities,
  listMCPTokens,
  revokeMCPToken,
  rotateMCPToken,
  updateMCPToken,
  type MCPToken,
  type MCPTokenCreated,
  type MCPTokenUpdateInput,
} from "../api/mcp";
import { listUsers } from "../api/users";
import CategoryTree, { type CategoryItem } from "../components/CategoryTree";
import PageHeader from "../components/PageHeader";
import RowActions from "../components/RowActions";
import { useAuthStore } from "../stores/auth";

interface TokenForm {
  name: string;
  user_id: string;
  scopes: string[];
  expires_in_days: number;
}

interface TokenEditForm {
  name: string;
  scopes: string[];
  expires_at: Dayjs | null;
}

const scopeOptions = [
  { value: "read", label: "只读：查询主机、工具、流程、执行等，可提交 MCP 问题反馈" },
  { value: "execute", label: "执行与管理：发起执行，增删改工具/流程/定时任务" },
  { value: "admin", label: "管理：主机、凭据与系统配置（需管理员角色）" },
];

function tokenExpired(token: MCPToken): boolean {
  return token.expires_at ? token.expires_at < Date.now() : false;
}

const scopeLabels: Record<string, string> = { read: "只读", execute: "执行", admin: "管理", any: "所有 Token" };
const scopeColors: Record<string, string> = { read: "blue", execute: "orange", admin: "red", any: "cyan" };
const roleLabels: Record<string, string> = { viewer: "只读", operator: "操作员", admin: "管理员" };

function ConfigBlock({ text }: { text: string }) {
  const { message } = AntApp.useApp();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      message.success("已复制配置");
    } catch {
      message.error("复制失败");
    }
  };
  return (
    <div>
      <div style={{ display: "flex", justifyContent: "flex-end", marginBottom: 8 }}>
        <Button size="small" icon={<CopyOutlined />} onClick={copy}>
          复制
        </Button>
      </div>
      <pre
        style={{
          margin: 0,
          padding: 12,
          overflowX: "auto",
          borderRadius: 6,
          background: "var(--app-surface-muted)",
          color: "var(--app-text)",
          fontFamily: "Menlo, Consolas, monospace",
          fontSize: 12,
          lineHeight: 1.6,
        }}
      >
        {text}
      </pre>
    </div>
  );
}

export default function McpAccess() {
  const navigate = useNavigate();
  const { message } = AntApp.useApp();
  const qc = useQueryClient();
  const me = useAuthStore((state) => state.user);
  const isAdmin = me?.role === "admin";
  const [createOpen, setCreateOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [editing, setEditing] = useState<MCPToken | null>(null);
  const [created, setCreated] = useState<MCPTokenCreated | null>(null);
  const [secretTitle, setSecretTitle] = useState("Token 已创建");
  const [capCategory, setCapCategory] = useState("all");
  const [form] = Form.useForm<TokenForm>();
  const [editForm] = Form.useForm<TokenEditForm>();

  const { data: tokenData, isLoading } = useQuery({
    queryKey: ["mcp-tokens"],
    queryFn: listMCPTokens,
    enabled: isAdmin,
  });
  const { data: capabilities } = useQuery({
    queryKey: ["mcp-capabilities"],
    queryFn: listMCPCapabilities,
    enabled: isAdmin,
  });
  const { data: users = [] } = useQuery({
    queryKey: ["users"],
    queryFn: listUsers,
    enabled: isAdmin,
  });

  const tokens = tokenData?.items ?? [];
  const capabilityTools = capabilities?.tools ?? [];
  const capabilityCategories = useMemo<CategoryItem[]>(() => {
    const counts = new Map<string, number>();
    capabilityTools.forEach((tool) => {
      const category = tool.category || "未分类";
      counts.set(category, (counts.get(category) ?? 0) + 1);
    });
    return Array.from(counts, ([path, count]) => ({ path, count })).sort((a, b) =>
      a.path.localeCompare(b.path, "zh-CN"),
    );
  }, [capabilities]);
  const visibleCapabilityTools =
    capCategory === "all"
      ? capabilityTools
      : capabilityTools.filter((tool) => (tool.category || "未分类") === capCategory);
  const endpoint = `${window.location.origin}/mcp`;
  const tokenPlaceholder = "<YOUR_MCP_TOKEN>";
  const configs = {
    generic: JSON.stringify(
      {
        mcpServers: {
          spool: {
            url: endpoint,
            headers: { Authorization: `Bearer ${tokenPlaceholder}` },
          },
        },
      },
      null,
      2,
    ),
    claude: JSON.stringify(
      {
        mcpServers: {
          spool: {
            type: "http",
            url: endpoint,
            headers: { Authorization: `Bearer ${tokenPlaceholder}` },
          },
        },
      },
      null,
      2,
    ),
    cursor: JSON.stringify(
      {
        mcpServers: {
          spool: {
            url: endpoint,
            headers: { Authorization: "Bearer ${env:SPOOL_MCP_TOKEN}" },
          },
        },
      },
      null,
      2,
    ),
    cline: JSON.stringify(
      {
        mcpServers: {
          spool: {
            type: "streamableHttp",
            url: endpoint,
            headers: { Authorization: "Bearer ${env:SPOOL_MCP_TOKEN}" },
          },
        },
      },
      null,
      2,
    ),
  };

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: ["mcp-tokens"] });
  };

  const create = useMutation({
    mutationFn: createMCPToken,
    onSuccess: (data) => {
      setCreateOpen(false);
      setSecretTitle("Token 已创建");
      setCreated(data);
      form.resetFields();
      invalidate();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "创建失败"),
  });

  const edit = useMutation({
    mutationFn: ({ id, values }: { id: string; values: MCPTokenUpdateInput }) => updateMCPToken(id, values),
    onSuccess: () => {
      message.success("Token 已更新");
      setEditOpen(false);
      setEditing(null);
      invalidate();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "更新失败"),
  });

  const rotate = useMutation({
    mutationFn: rotateMCPToken,
    onSuccess: (data) => {
      setSecretTitle("Token 已轮换");
      setCreated(data);
      invalidate();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "轮换失败"),
  });

  const remove = useMutation({
    mutationFn: deleteMCPToken,
    onSuccess: () => {
      message.success("Token 已删除");
      invalidate();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const revoke = useMutation({
    mutationFn: revokeMCPToken,
    onSuccess: () => {
      message.success("Token 已吊销");
      invalidate();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "吊销失败"),
  });

  const openEdit = (token: MCPToken) => {
    setEditing(token);
    editForm.setFieldsValue({
      name: token.name,
      scopes: token.scopes,
      expires_at: token.expires_at ? dayjs(token.expires_at) : null,
    });
    setEditOpen(true);
  };

  const copyToken = async () => {
    if (!created) return;
    try {
      await navigator.clipboard.writeText(created.token);
      message.success("Token 已复制");
    } catch {
      message.error("复制失败");
    }
  };

  if (!isAdmin) {
    return (
      <Card>
        <Typography.Title level={4}>MCP 接入仅管理员可配置</Typography.Title>
        <Button onClick={() => navigate("/")}>返回工作台</Button>
      </Card>
    );
  }

  return (
    <div>
      <PageHeader
        title="MCP 接入"
        subtitle="通过独立 Token 让 Agent 查询、执行、管理平台任务并反馈使用问题"
        crumbs={[{ title: "系统管理", to: "/users" }, { title: "MCP 接入" }]}
        extra={
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              form.setFieldsValue({
                name: "",
                user_id: me?.id ?? "",
                scopes: ["read"],
                expires_in_days: 90,
              });
              setCreateOpen(true);
            }}
          >
            创建 Token
          </Button>
        }
      />

      <Card title="接入信息" style={{ marginBottom: 16 }}>
        <Space direction="vertical" size={10} style={{ width: "100%" }}>
          <div>
            <Typography.Text type="secondary">MCP 端点</Typography.Text>
            <div style={{ marginTop: 4 }}>
              <Typography.Text code copyable={{ text: endpoint }}>
                {endpoint}
              </Typography.Text>
            </div>
          </div>
          <Space size={24} wrap>
            <span>
              <Typography.Text type="secondary">协议版本：</Typography.Text>
              {capabilities?.protocol_version ?? "2025-03-26"}
            </span>
            <span>
              <Typography.Text type="secondary">认证方式：</Typography.Text>
              <Typography.Text code>Authorization: Bearer &lt;Token&gt;</Typography.Text>
            </span>
            <span>
              <Typography.Text type="secondary">当前能力：</Typography.Text>
              只读查询 + 执行 + 运维资产管理 + MCP 问题反馈
            </span>
          </Space>
          <Alert
            type="info"
            showIcon
            message="每个 Token 绑定一个平台用户，权限 = 用户角色 + Token scope；每次 MCP 调用按真实用户写入审计。"
          />
        </Space>
      </Card>

      <Card title={`访问令牌（${tokens.length}）`} style={{ marginBottom: 16 }}>
        <Table<MCPToken>
          rowKey="id"
          size="small"
          loading={isLoading}
          dataSource={tokens}
          pagination={false}
          scroll={{ x: 1120 }}
          columns={[
            { title: "名称", dataIndex: "name", width: 140, ellipsis: true },
            {
              title: "所属用户",
              width: 150,
              render: (_, token) => (
                <Space direction="vertical" size={0}>
                  <span>{token.display_name || token.username}</span>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {token.username}
                  </Typography.Text>
                </Space>
              ),
            },
            {
              title: "权限",
              width: 160,
              render: (_, token) => (
                <Space size={4} wrap>
                  {token.scopes.map((scope) => (
                    <Tag key={scope} color={scopeColors[scope] ?? "default"}>
                      {scopeLabels[scope] ?? scope}
                    </Tag>
                  ))}
                </Space>
              ),
            },
            {
              title: "创建时间",
              dataIndex: "created_at",
              width: 150,
              render: (v: number) => dayjs(v).format("YYYY-MM-DD HH:mm"),
            },
            {
              title: "最近使用",
              width: 160,
              render: (_, token) => {
                if (!token.last_used_at) return "—";
                const line = dayjs(token.last_used_at).format("YYYY-MM-DD HH:mm");
                return (
                  <Tooltip title={`${token.last_used_ip || "未知 IP"} · ${token.last_used_client || "未知客户端"}`}>
                    <span>{line}</span>
                  </Tooltip>
                );
              },
            },
            {
              title: "有效期",
              width: 130,
              render: (_, token) => (token.expires_at ? dayjs(token.expires_at).format("YYYY-MM-DD") : "永不过期"),
            },
            {
              title: "状态",
              width: 80,
              render: (_, token) => {
                if (token.revoked) return <Tag>已吊销</Tag>;
                if (tokenExpired(token)) return <Tag color="orange">已过期</Tag>;
                return <Tag color="green">有效</Tag>;
              },
            },
            {
              title: "操作",
              width: 160,
              fixed: "right",
              render: (_, token) => {
                const expired = tokenExpired(token);
                const actions = [
                  ...(!token.revoked
                    ? [
                        { key: "edit", label: "编辑", onClick: () => openEdit(token) },
                      ]
                    : []),
                  ...(!token.revoked && !expired
                    ? [
                        {
                          key: "rotate",
                          label: "轮换",
                          onClick: () => rotate.mutate(token.id),
                          confirm: {
                            title: "确认轮换该 Token？",
                            description: "旧 Token 会立即失效，新 Token 只显示一次，请立即复制保存。",
                          },
                        },
                        {
                          key: "revoke",
                          label: "吊销",
                          danger: true,
                          onClick: () => revoke.mutate(token.id),
                          confirm: {
                            title: "确认吊销该 Token？",
                            description: "使用该 Token 的客户端将立即无法访问，操作不可撤销。",
                          },
                        },
                      ]
                    : []),
                  {
                    key: "delete",
                    label: "删除",
                    danger: true,
                    onClick: () => remove.mutate(token.id),
                    confirm: {
                      title: "确认删除该 Token 记录？",
                      description: token.revoked
                        ? "删除后记录不可恢复。"
                        : "该 Token 会立即失效，且记录不可恢复。",
                    },
                  },
                ];
                return <RowActions actions={actions} inline={2} />;
              },
            },
          ]}
        />
      </Card>

      <Card title="接入配置" style={{ marginBottom: 16 }}>
        <Tabs
          items={[
            { key: "generic", label: "通用 JSON", children: <ConfigBlock text={configs.generic} /> },
            { key: "claude", label: "Claude Desktop", children: <ConfigBlock text={configs.claude} /> },
            { key: "cursor", label: "Cursor", children: <ConfigBlock text={configs.cursor} /> },
            { key: "cline", label: "Cline", children: <ConfigBlock text={configs.cline} /> },
          ]}
        />
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          客户端配置字段可能随版本变化，请按客户端文档调整；Token 建议通过环境变量传入，不要提交到代码仓库。
        </Typography.Text>
      </Card>

      <Card title={`能力清单（${capabilities?.tools.length ?? 0}）`}>
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message="这里展示全部能力；MCP tools/list 会按 Token scope 和用户角色过滤。只读 Token 只能查询；需要执行或管理运维资产时，请重新创建带“执行与管理”权限的 Token。文件传输仅开放历史与详情查询，上传、下载和取消请在 Web 控制台操作。"
        />
        <div className="page-split" style={{ display: "flex", gap: 16, alignItems: "flex-start" }}>
          <CategoryTree
            title="分类"
            allLabel="全部能力"
            items={capabilityCategories}
            selected={capCategory}
            onSelect={setCapCategory}
            width={200}
            showDefault={false}
          />
          <div style={{ flex: 1, minWidth: 0 }}>
            <Table
              rowKey="name"
              size="small"
              dataSource={visibleCapabilityTools}
              pagination={false}
              scroll={{ x: 860 }}
              columns={[
                {
                  title: "工具",
                  width: 220,
                  render: (_, item) => (
                    <Space direction="vertical" size={0}>
                      <Typography.Text code>{item.name}</Typography.Text>
                      {item.title && <Typography.Text type="secondary">{item.title}</Typography.Text>}
                    </Space>
                  ),
                },
                {
                  title: "分类",
                  width: 110,
                  render: (_, item) => item.category || "未分类",
                },
                { title: "用途", dataIndex: "description", width: 380, ellipsis: { showTitle: true } },
                {
                  title: "权限",
                  width: 90,
                  render: (_, item) => (
                    <Tag color={scopeColors[item.scope] ?? "default"}>{scopeLabels[item.scope] ?? item.scope}</Tag>
                  ),
                },
                {
                  title: "最低角色",
                  width: 100,
                  render: (_, item) => roleLabels[item.role] ?? item.role,
                },
              ]}
            />
          </div>
        </div>
      </Card>

      <Modal
        open={createOpen}
        title="创建 MCP Token"
        okText="创建"
        cancelText="取消"
        confirmLoading={create.isPending}
        onOk={() => form.submit()}
        onCancel={() => setCreateOpen(false)}
        destroyOnClose
      >
        <Form<TokenForm> form={form} layout="vertical" onFinish={(values) => create.mutate(values)}>
          <Form.Item
            name="name"
            label="名称"
            rules={[{ required: true, message: "请输入 Token 名称" }]}
          >
            <Input placeholder="如：本地 Claude Desktop" maxLength={64} />
          </Form.Item>
          <Form.Item name="user_id" label="所属用户" rules={[{ required: true, message: "请选择用户" }]}>
            <Select
              showSearch
              optionFilterProp="label"
              options={users.map((user) => ({
                value: user.id,
                label: `${user.display_name || user.username}（${user.username}）${
                  user.must_change_password ? " · 需先改密" : ""
                }`,
                disabled: !user.enabled || user.must_change_password,
              }))}
            />
          </Form.Item>
          <Form.Item
            name="scopes"
            label="权限"
            rules={[{ required: true, message: "请选择至少一个权限" }]}
          >
            <Checkbox.Group options={scopeOptions} />
          </Form.Item>
          <Form.Item
            name="expires_in_days"
            label="有效期（天）"
            extra="0 表示永不过期；建议设置有效期。"
            rules={[{ required: true, message: "请输入有效期" }]}
          >
            <InputNumber min={0} max={3650} style={{ width: "100%" }} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        open={editOpen}
        title={editing ? `编辑 Token：${editing.name}` : "编辑 Token"}
        okText="保存"
        cancelText="取消"
        confirmLoading={edit.isPending}
        onOk={() => editForm.submit()}
        onCancel={() => {
          setEditOpen(false);
          setEditing(null);
        }}
        destroyOnClose
      >
        <Form<TokenEditForm>
          form={editForm}
          layout="vertical"
          onFinish={(values) => {
            if (!editing) return;
            edit.mutate({
              id: editing.id,
              values: {
                name: values.name,
                scopes: values.scopes,
                expires_at: values.expires_at ? values.expires_at.valueOf() : null,
              },
            });
          }}
        >
          <Form.Item
            name="name"
            label="名称"
            rules={[{ required: true, message: "请输入 Token 名称" }]}
          >
            <Input maxLength={64} />
          </Form.Item>
          <Form.Item
            name="scopes"
            label="权限"
            rules={[{ required: true, message: "请选择至少一个权限" }]}
          >
            <Checkbox.Group options={scopeOptions} />
          </Form.Item>
          <Form.Item name="expires_at" label="有效期" extra="留空表示永不过期；只能设置未来时间。">
            <DatePicker
              showTime
              style={{ width: "100%" }}
              format="YYYY-MM-DD HH:mm"
              disabledDate={(current) => current.isBefore(dayjs().startOf("day"))}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        open={!!created}
        title={secretTitle}
        onCancel={() => setCreated(null)}
        footer={
          <Button type="primary" onClick={() => setCreated(null)}>
            我已保存
          </Button>
        }
        maskClosable={false}
      >
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message="Token 只显示这一次，关闭后无法再次查看。请立即复制并妥善保存。"
        />
        <Input.TextArea value={created?.token} readOnly autoSize={{ minRows: 2, maxRows: 4 }} />
        <Button icon={<CopyOutlined />} style={{ marginTop: 12 }} onClick={copyToken}>
          复制 Token
        </Button>
      </Modal>
    </div>
  );
}
