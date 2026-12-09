import { useEffect } from "react";
import { App as AntApp, Button, Card, Descriptions, Form, Input, Typography } from "antd";
import { useMutation } from "@tanstack/react-query";
import { ApiError } from "../api/client";
import { updateProfile } from "../api/users";
import PageHeader from "../components/PageHeader";
import { useAuthStore, type Role } from "../stores/auth";

const roleLabel: Record<Role, string> = { admin: "管理员", operator: "操作员", viewer: "只读" };

interface ProfileForm {
  email: string;
}

export default function Profile() {
  const user = useAuthStore((s) => s.user);
  const fetchMe = useAuthStore((s) => s.fetchMe);
  const { message } = AntApp.useApp();
  const [form] = Form.useForm<ProfileForm>();

  useEffect(() => {
    form.setFieldsValue({ email: user?.email ?? "" });
  }, [user?.email, form]);

  const save = useMutation({
    mutationFn: (values: ProfileForm) => updateProfile(values.email ?? ""),
    onSuccess: async () => {
      message.success("个人信息已保存");
      await fetchMe();
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "保存失败"),
  });

  return (
    <div style={{ maxWidth: 560 }}>
      <PageHeader title="个人信息" subtitle="通知对象选中你时，会使用这里配置的邮箱发送通知" />
      <Card>
        <Descriptions
          size="small"
          column={1}
          style={{ marginBottom: 24 }}
          items={[
            { key: "username", label: "用户名", children: user?.username ?? "—" },
            { key: "display_name", label: "显示名", children: user?.display_name ?? "—" },
            { key: "role", label: "角色", children: roleLabel[user?.role ?? "viewer"] },
          ]}
        />
        <Form<ProfileForm> form={form} layout="vertical" onFinish={(values) => save.mutate(values)}>
          <Form.Item
            name="email"
            label="通知邮箱"
            rules={[{ type: "email", message: "邮箱格式不正确" }]}
            extra="定时任务选择你作为通知对象时，执行结果会发送到该邮箱；留空表示不接收邮件通知"
          >
            <Input placeholder="you@example.com" autoComplete="email" />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={save.isPending}>
            保存
          </Button>
          <Typography.Paragraph type="secondary" style={{ marginTop: 16, marginBottom: 0 }}>
            邮箱由你本人维护，管理员也可以在用户管理中代为设置。
          </Typography.Paragraph>
        </Form>
      </Card>
    </div>
  );
}
