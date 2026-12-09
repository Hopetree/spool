import { useState } from "react";
import {
  App as AntApp,
  Button,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Switch,
  Table,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../api/client";
import {
  createChannel,
  deleteChannel,
  listChannels,
  listNotifyRecipients,
  testChannel,
  updateChannel,
  type Channel,
  type ChannelInput,
} from "../api/notify";
import PageHeader from "../components/PageHeader";
import RowActions from "../components/RowActions";

const emptyEmail = {
  host: "",
  port: 465,
  username: "",
  from: "",
  from_name: "",
  tls: "ssl" as const,
};

export default function Channels() {
  const qc = useQueryClient();
  const { message } = AntApp.useApp();
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<Channel | null>(null);
  const [testing, setTesting] = useState<Channel | null>(null);
  const [form] = Form.useForm<ChannelInput>();
  const [testForm] = Form.useForm<{ user_id: string }>();

  const { data = [], isLoading } = useQuery({ queryKey: ["notify-channels"], queryFn: listChannels });
  const { data: recipients = [] } = useQuery({
    queryKey: ["notify-recipients"],
    queryFn: listNotifyRecipients,
  });
  const eligible = recipients.filter((u) => u.enabled && u.has_email);

  const save = useMutation({
    mutationFn: (values: ChannelInput) =>
      editing ? updateChannel(editing.id, values) : createChannel(values),
    onSuccess: () => {
      message.success("已保存");
      setOpen(false);
      void qc.invalidateQueries({ queryKey: ["notify-channels"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "保存失败"),
  });

  const remove = useMutation({
    mutationFn: deleteChannel,
    onSuccess: () => {
      message.success("已删除");
      void qc.invalidateQueries({ queryKey: ["notify-channels"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  const test = useMutation({
    mutationFn: ({ id, userID }: { id: string; userID: string }) => testChannel(id, userID),
    onSuccess: () => {
      message.success("测试邮件已发送");
      setTesting(null);
      testForm.resetFields();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "发送失败"),
  });

  const openCreate = () => {
    setEditing(null);
    form.resetFields();
    form.setFieldsValue({ type: "email", enabled: true, email: { ...emptyEmail } });
    setOpen(true);
  };
  const openEdit = (ch: Channel) => {
    setEditing(ch);
    form.setFieldsValue({
      name: ch.name,
      type: "email",
      enabled: ch.enabled,
      secret: "",
      email: ch.email ?? { ...emptyEmail },
    });
    setOpen(true);
  };
  const openTest = (ch: Channel) => {
    setTesting(ch);
    testForm.resetFields();
  };

  return (
    <div>
      <PageHeader
        title="通知渠道"
        subtitle={`共 ${data.length} 个；渠道只配置发信方式，收件人在定时任务中选择用户`}
        extra={
          <Button type="primary" onClick={openCreate}>
            新增渠道
          </Button>
        }
      />
      <Table<Channel>
        rowKey="id"
        size="small"
        loading={isLoading}
        dataSource={data}
        columns={[
          { title: "名称", dataIndex: "name" },
          {
            title: "SMTP 服务器",
            dataIndex: "email",
            render: (_, ch) => (ch.email ? `${ch.email.host}:${ch.email.port}` : "—"),
          },
          {
            title: "加密",
            width: 100,
            render: (_, ch) => <Tag>{ch.email?.tls?.toUpperCase() ?? "—"}</Tag>,
          },
          {
            title: "发件人",
            dataIndex: "email",
            ellipsis: true,
            render: (_, ch) =>
              ch.email ? `${ch.email.from_name ? ch.email.from_name + " " : ""}<${ch.email.from}>` : "—",
          },
          {
            title: "密码",
            dataIndex: "has_secret",
            width: 90,
            render: (v: boolean) => (v ? "已配置" : "无"),
          },
          {
            title: "启用",
            dataIndex: "enabled",
            width: 80,
            render: (v: boolean) => (v ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>),
          },
          {
            title: "操作",
            width: 150,
            render: (_, r) => (
              <RowActions
                inline={2}
                actions={[
                  { key: "test", label: "测试", onClick: () => openTest(r) },
                  { key: "edit", label: "编辑", onClick: () => openEdit(r) },
                  {
                    key: "delete",
                    label: "删除",
                    danger: true,
                    onClick: () => remove.mutate(r.id),
                    confirm: { title: "确认删除该渠道？" },
                  },
                ]}
              />
            ),
          },
        ]}
      />

      <Modal
        open={open}
        title={editing ? "编辑通知渠道" : "新增通知渠道"}
        onCancel={() => setOpen(false)}
        onOk={() => form.submit()}
        confirmLoading={save.isPending}
        destroyOnClose
        width={560}
      >
        <Form<ChannelInput> form={form} layout="vertical" onFinish={(values) => save.mutate(values)}>
          <Form.Item name="type" hidden initialValue="email">
            <Input />
          </Form.Item>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: "请输入名称" }]}>
            <Input />
          </Form.Item>
          <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
            <Form.Item
              name={["email", "host"]}
              label="SMTP 服务器"
              rules={[{ required: true, message: "请输入 SMTP 服务器" }]}
              style={{ flex: "1 1 220px", minWidth: 0 }}
            >
              <Input placeholder="smtp.example.com" />
            </Form.Item>
            <Form.Item
              name={["email", "port"]}
              label="端口"
              rules={[{ required: true, message: "请输入端口" }]}
              style={{ flex: "0 1 100px", minWidth: 0 }}
            >
              <InputNumber min={1} max={65535} style={{ width: "100%" }} />
            </Form.Item>
            <Form.Item name={["email", "tls"]} label="加密方式" style={{ flex: "0 1 130px", minWidth: 0 }}>
              <Select
                options={[
                  { value: "ssl", label: "SSL" },
                  { value: "starttls", label: "STARTTLS" },
                  { value: "none", label: "不加密" },
                ]}
              />
            </Form.Item>
          </div>
          <Form.Item
            name={["email", "username"]}
            label="用户名"
            extra="通常为发件邮箱；留空表示服务器不需要认证"
          >
            <Input placeholder="sender@example.com" autoComplete="off" />
          </Form.Item>
          <Form.Item
            name="secret"
            label="密码/授权码"
            extra={editing ? "留空表示不修改；QQ/163 等邮箱请使用授权码" : "QQ/163 等邮箱请使用授权码"}
          >
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
            <Form.Item
              name={["email", "from"]}
              label="发件人邮箱"
              rules={[
                { required: true, message: "请输入发件人邮箱" },
                { type: "email", message: "发件人邮箱格式不正确" },
              ]}
              style={{ flex: "1 1 220px", minWidth: 0 }}
            >
              <Input placeholder="sender@example.com" />
            </Form.Item>
            <Form.Item name={["email", "from_name"]} label="发件人名称" style={{ flex: "1 1 160px", minWidth: 0 }}>
              <Input placeholder="Spool" />
            </Form.Item>
          </div>
          <Form.Item name="enabled" label="启用" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        open={!!testing}
        title={`测试通知：${testing?.name ?? ""}`}
        onCancel={() => setTesting(null)}
        onOk={() => testForm.submit()}
        confirmLoading={test.isPending}
        destroyOnClose
      >
        <Form form={testForm} layout="vertical" onFinish={(values) => test.mutate({ id: testing!.id, userID: values.user_id })}>
          <Form.Item
            name="user_id"
            label="测试接收用户"
            rules={[{ required: true, message: "请选择测试接收用户" }]}
            extra="测试邮件会发送到该用户个人信息中配置的邮箱"
          >
            <Select
              showSearch
              optionFilterProp="label"
              placeholder="选择用户"
              options={recipients.map((u) => ({
                value: u.id,
                label: `${u.display_name} (${u.username})${
                  !u.enabled ? " [已停用]" : !u.has_email ? " · 未配置邮箱" : ""
                }`,
                disabled: !u.enabled || !u.has_email,
              }))}
            />
          </Form.Item>
          {eligible.length === 0 && (
            <Typography.Text type="warning">
              暂无已配置邮箱的启用用户，请先在“个人信息”或用户管理中填写邮箱。
            </Typography.Text>
          )}
        </Form>
      </Modal>
    </div>
  );
}
