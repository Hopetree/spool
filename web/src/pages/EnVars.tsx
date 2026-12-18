import { useState } from "react";
import { App as AntApp, Button, Form, Input, Modal, Space, Switch, Table, Tag, Tooltip } from "antd";
import { CopyOutlined, EyeInvisibleOutlined, EyeOutlined, UploadOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import dayjs from "dayjs";
import { ApiError } from "../api/client";
import {
  createEnvVar,
  deleteEnvVar,
  revealEnvVar,
  listEnvVars,
  updateEnvVar,
  type EnvVar,
  type EnvVarInput,
} from "../api/envars";
import EnvVarImportModal from "../components/EnvVarImportModal";
import PageHeader from "../components/PageHeader";
import RowActions from "../components/RowActions";

const monoFont = "Menlo, Consolas, monospace";

async function writeClipboard(text: string): Promise<void> {
  if (navigator.clipboard && window.isSecureContext) {
    await navigator.clipboard.writeText(text);
    return;
  }
  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.style.position = "fixed";
  textarea.style.opacity = "0";
  document.body.appendChild(textarea);
  textarea.select();
  const copied = document.execCommand("copy");
  textarea.remove();
  if (!copied) throw new Error("copy failed");
}

function EnvValue({ value }: { value: string }) {
  const { message } = AntApp.useApp();
  if (!value) return <span style={{ color: "var(--app-text-secondary)" }}>—</span>;
  const copy = async () => {
    try {
      await writeClipboard(value);
      message.success("已复制");
    } catch {
      message.error("复制失败，请手动选择复制");
    }
  };
  return (
    <div style={{ display: "flex", alignItems: "center", gap: 4, minWidth: 0, flex: 1 }}>
      <Tooltip
        placement="topLeft"
        title={
          <div
            style={{
              maxWidth: 420,
              maxHeight: 240,
              overflow: "auto",
              whiteSpace: "pre-wrap",
              wordBreak: "break-all",
              fontFamily: monoFont,
              fontSize: 12,
            }}
          >
            {value}
          </div>
        }
      >
        <span
          style={{
            flex: 1,
            minWidth: 0,
            overflow: "hidden",
            textOverflow: "ellipsis",
            whiteSpace: "nowrap",
            fontFamily: monoFont,
            fontSize: 12,
          }}
        >
          {value}
        </span>
      </Tooltip>
      <Button
        type="text"
        size="small"
        icon={<CopyOutlined />}
        onClick={copy}
        title="复制值"
        aria-label="复制值"
      />
    </div>
  );
}

export default function EnVars() {
  const qc = useQueryClient();
  const { message } = AntApp.useApp();
  const [open, setOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [editing, setEditing] = useState<EnvVar | null>(null);
  const [form] = Form.useForm<EnvVarInput>();
  const [revealed, setRevealed] = useState<Record<string, string>>({});

  const { data, isLoading } = useQuery({ queryKey: ["envars"], queryFn: listEnvVars });
  const items = data?.items ?? [];

  const save = useMutation({
    mutationFn: (values: EnvVarInput) =>
      editing ? updateEnvVar(editing.id, values) : createEnvVar(values),
    onSuccess: () => {
      message.success("已保存");
      setOpen(false);
      void qc.invalidateQueries({ queryKey: ["envars"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "保存失败"),
  });

  const reveal = useMutation({
    mutationFn: revealEnvVar,
    onSuccess: (result, id) => {
      setRevealed((prev) => ({ ...prev, [id]: result.value }));
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "获取失败"),
  });

  const remove = useMutation({
    mutationFn: deleteEnvVar,
    onSuccess: () => {
      message.success("已删除");
      void qc.invalidateQueries({ queryKey: ["envars"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const openCreate = () => {
    setEditing(null);
    form.resetFields();
    form.setFieldsValue({ sensitive: false });
    setOpen(true);
  };

  const openEdit = (item: EnvVar) => {
    setEditing(item);
    form.setFieldsValue({
      name: item.name,
      value: "",
      description: item.description,
      sensitive: item.sensitive,
    });
    setOpen(true);
  };

  return (
    <div>
      <PageHeader
        title="环境变量"
        subtitle={`共 ${items.length} 个`}
        crumbs={[{ title: "系统管理", to: "/users" }, { title: "环境变量" }]}
        extra={
          <Space>
            <Button icon={<UploadOutlined />} onClick={() => setImportOpen(true)}>
              批量导入
            </Button>
            <Button type="primary" onClick={openCreate}>
              新增变量
            </Button>
          </Space>
        }
      />
      <Table<EnvVar>
        rowKey="id"
        size="small"
        loading={isLoading}
        dataSource={items}
        scroll={{ x: 1170 }}
        columns={[
          { title: "变量名", dataIndex: "name", width: 220 },
          { title: "说明", dataIndex: "description", width: 200, ellipsis: true },
          {
            title: "值",
            width: 300,
            render: (_, r) => {
              if (!r.sensitive) return <EnvValue value={r.value ?? ""} />;
              const value = revealed[r.id];
              if (value === undefined) {
                return (
                  <Space size={6}>
                    <span style={{ color: "var(--app-text-secondary)" }}>******</span>
                    <Button
                      type="text"
                      size="small"
                      icon={<EyeOutlined />}
                      loading={reveal.isPending && reveal.variables === r.id}
                      title="查看值"
                      aria-label="查看值"
                      onClick={() => reveal.mutate(r.id)}
                    />
                  </Space>
                );
              }
              return (
                <div style={{ display: "flex", alignItems: "center", gap: 4, minWidth: 0, width: "100%" }}>
                  <EnvValue value={value} />
                  <Button
                    type="text"
                    size="small"
                    icon={<EyeInvisibleOutlined />}
                    title="隐藏值"
                    aria-label="隐藏值"
                    onClick={() =>
                      setRevealed((prev) => {
                        const next = { ...prev };
                        delete next[r.id];
                        return next;
                      })
                    }
                  />
                </div>
              );
            },
          },
          {
            title: "敏感",
            dataIndex: "sensitive",
            width: 80,
            render: (v: boolean) => (v ? <Tag color="red">敏感</Tag> : "否"),
          },
          { title: "更新人", dataIndex: "updated_by_name", width: 110 },
          {
            title: "更新时间",
            dataIndex: "updated_at",
            width: 150,
            render: (v: number) => dayjs(v).format("YYYY-MM-DD HH:mm"),
          },
          {
            title: "操作",
            width: 110,
            render: (_, r) => (
              <RowActions
                inline={2}
                actions={[
                  { key: "edit", label: "编辑", onClick: () => openEdit(r) },
                  {
                    key: "delete",
                    label: "删除",
                    danger: true,
                    onClick: () => remove.mutate(r.id),
                    confirm: { title: `确认删除环境变量 ${r.name}？` },
                  },
                ]}
              />
            ),
          },
        ]}
      />

      <Modal
        open={open}
        title={editing ? `编辑环境变量：${editing.name}` : "新增环境变量"}
        onCancel={() => setOpen(false)}
        onOk={() => form.submit()}
        confirmLoading={save.isPending}
        destroyOnClose
        width={560}
      >
        <Form<EnvVarInput> form={form} layout="vertical" onFinish={(values) => save.mutate(values)}>
          <Form.Item
            name="name"
            label="变量名"
            rules={[{ required: true, message: "请输入变量名" }]}
            extra="必须使用统一前缀 SP_，且只能包含大写字母和下划线"
          >
            <Input placeholder="SP_APP_URL" disabled={!!editing} />
          </Form.Item>
          <Form.Item
            name="value"
            label="变量值"
            rules={editing ? [] : [{ required: true, message: "请输入变量值" }]}
            extra={editing ? "留空表示保持原值；保存后不再显示明文" : "保存后不再显示明文"}
          >
            <Input.Password autoComplete="new-password" placeholder={editing ? "留空保持原值" : "变量值"} />
          </Form.Item>
          <Form.Item name="description" label="说明">
            <Input.TextArea autoSize={{ minRows: 2, maxRows: 4 }} placeholder="用途说明" />
          </Form.Item>
          <Form.Item name="sensitive" label="敏感" valuePropName="checked" extra="敏感变量同样只写不读，审计不记录值">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>

      <EnvVarImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        existingNames={items.map((item) => item.name)}
        onImported={() => {
          void qc.invalidateQueries({ queryKey: ["envars"] });
        }}
      />
    </div>
  );
}
