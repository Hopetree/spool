import { useEffect, useState } from "react";
import {
  App as AntApp,
  AutoComplete,
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Select,
  Space,
  Switch,
  Typography,
} from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";
import { ApiError } from "../api/client";
import { listHosts } from "../api/hosts";
import {
  createTool,
  getTool,
  listToolCategories,
  updateTool,
  type ParamType,
  type ToolInput,
  type ToolType,
} from "../api/tools";
import CodeEditor from "../components/CodeEditor";
import PageHeader from "../components/PageHeader";
import { UnsavedChangesModal, useUnsavedChanges } from "../hooks/useUnsavedChanges";
import { useAuthStore } from "../stores/auth";
import { canManageAssets } from "../utils/permissions";
import { hasReservedEnvPrefix, isValidEnvName } from "../utils/paramNames";

interface ParamForm {
  name: string;
  label?: string;
  type: ParamType;
  required?: boolean;
  default?: string;
  optionsText?: string;
  rows?: number;
  description?: string;
  sensitive?: boolean;
}

interface FormValues {
  name: string;
  category?: string;
  description?: string;
  type: ToolType;
  interpreter?: string;
  content: string;
  timeout_sec?: number;
  sudo?: boolean;
  change_note?: string;
  version_no?: number | null;
  host_default_ids?: string[];
  params?: ParamForm[];
}

const paramTypeOptions: { value: ParamType; label: string }[] = [
  { value: "string", label: "字符串" },
  { value: "int", label: "整数" },
  { value: "bool", label: "布尔" },
  { value: "select", label: "枚举" },
  { value: "multiline", label: "多行文本" },
];

export default function ToolEditor() {
  const { id } = useParams();
  const isNew = !id;
  const qc = useQueryClient();
  const navigate = useNavigate();
  const { message } = AntApp.useApp();
  const user = useAuthStore((s) => s.user);
  const canManage = canManageAssets(user?.role);

  const [form] = Form.useForm<FormValues>();
  const [dirty, setDirty] = useState(false);
  const { blocker, allowNavigation } = useUnsavedChanges(dirty);
  const scriptType = (Form.useWatch("type", form) ?? "shell") as ToolType;
  const toolName = Form.useWatch("name", form) as string | undefined;

  const { data: detail } = useQuery({
    queryKey: ["tool", id],
    queryFn: () => getTool(id!),
    enabled: !!id,
  });
  const { data: categories = [] } = useQuery({
    queryKey: ["tool-categories"],
    queryFn: listToolCategories,
    enabled: canManage,
  });
  const { data: hostPage } = useQuery({
    queryKey: ["hosts", "tool-editor"],
    queryFn: () => listHosts({ page: 1, page_size: 100 }),
  });
  const hosts = hostPage?.items ?? [];

  useEffect(() => {
    if (!detail) return;
    form.setFieldsValue({
      name: detail.name,
      category: detail.category,
      description: detail.description,
      type: detail.version.type,
      interpreter: detail.version.interpreter,
      content: detail.version.content,
      timeout_sec: detail.version.timeout_sec,
      sudo: detail.version.sudo,
      change_note: "",
      version_no: undefined,
      host_default_ids: detail.host_param?.default_host_ids ?? [],
      params: detail.version.params.map((p) => ({ ...p, optionsText: (p.options ?? []).join(", ") })),
    });
  }, [detail, form]);

  const save = useMutation({
    mutationFn: (values: FormValues) => {
      const input: ToolInput = {
        name: values.name,
        category: values.category ?? "",
        description: values.description ?? "",
        type: values.type,
        interpreter: values.interpreter ?? "",
        content: values.content,
        timeout_sec: values.timeout_sec ?? 300,
        sudo: !!values.sudo,
        change_note: values.change_note ?? "",
        version_no: values.version_no ?? undefined,
        host_param: {
          default_host_ids: values.host_default_ids ?? [],
        },
        params: (values.params ?? []).map((p) => ({
          name: p.name,
          label: p.label ?? "",
          type: p.type,
          required: !!p.required,
          default: p.default ?? "",
          options: (p.optionsText ?? "")
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean),
          rows: p.type === "multiline" ? p.rows || 3 : 0,
          description: p.description ?? "",
          sensitive: !!p.sensitive,
        })),
      };
      return isNew ? createTool(input) : updateTool(id!, input);
    },
    onSuccess: (created) => {
      message.success("已保存");
      void qc.invalidateQueries({ queryKey: ["tools"] });
      void qc.invalidateQueries({ queryKey: ["tool-categories"] });
      void qc.invalidateQueries({ queryKey: ["tool", created.id] });
      void qc.invalidateQueries({ queryKey: ["tool-versions", created.id] });
      allowNavigation();
      navigate(`/tools/${created.id}`, { replace: true });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "保存失败"),
  });

  const categoryOptions = categories.filter((c) => c.path).map((c) => ({ value: c.path }));

  if (!canManage) {
    return (
      <Card>
        <Typography.Title level={4}>工具编辑仅管理员或操作员可用</Typography.Title>
        <Button onClick={() => navigate(isNew ? "/tools" : `/tools/${id}`)}>返回</Button>
      </Card>
    );
  }

  return (
    <div>
      <PageHeader
        back={{ label: "返回", onClick: () => navigate(isNew ? "/tools" : `/tools/${id}`) }}
        title={isNew ? "新建工具" : `编辑工具：${detail?.name ?? ""}`}
        crumbs={[{ title: "工具", to: "/tools" }, { title: isNew ? "新建工具" : "编辑工具" }]}
        extra={
          <Button type="primary" loading={save.isPending} onClick={() => form.submit()}>
            保存为新版本
          </Button>
        }
      />
      <UnsavedChangesModal blocker={blocker} />

      <Form<FormValues>
        form={form}
        layout="vertical"
        disabled={!canManage}
        onValuesChange={() => setDirty(true)}
        onFinish={(values) => save.mutate(values)}
        initialValues={{
          type: "shell",
          interpreter: "/bin/bash",
          timeout_sec: 300,
          sudo: false,
          host_default_ids: [],
          params: [],
          category: "",
        }}
      >
        <Card title="基本信息" style={{ marginBottom: 16 }}>
          <Space wrap align="start">
            <Form.Item name="name" label="名称" rules={[{ required: true, message: "请输入名称" }]} style={{ width: 220 }}>
              <Input />
            </Form.Item>
            <Form.Item
              name="category"
              label="分类"
              extra="格式：运维/部署/应用；留空归入“默认”"
              style={{ width: 260 }}
            >
              <AutoComplete
                options={categoryOptions}
                placeholder="如：运维/部署/应用"
                filterOption={(input, option) =>
                  String(option?.value ?? "").toLowerCase().includes(input.toLowerCase())
                }
              />
            </Form.Item>
            <Form.Item name="type" label="类型" style={{ width: 120 }}>
              <Select
                options={[
                  { value: "shell", label: "Shell" },
                  { value: "python", label: "Python" },
                ]}
              />
            </Form.Item>
            <Form.Item name="interpreter" label="解释器" style={{ width: 190 }}>
              <Input placeholder="/bin/bash 或 python3" />
            </Form.Item>
            <Form.Item name="timeout_sec" label="超时（秒）" style={{ width: 130 }}>
              <InputNumber min={1} max={86400} style={{ width: "100%" }} />
            </Form.Item>
            <Form.Item name="sudo" label="sudo -n 执行" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Space>
          <Form.Item name="description" label="描述">
            <Input.TextArea autoSize={{ minRows: 2, maxRows: 6 }} />
          </Form.Item>
        </Card>

        <Card title="脚本" style={{ marginBottom: 16 }}>
          <Form.Item name="content" label="脚本内容" rules={[{ required: true, message: "请输入脚本内容" }]}>
            <CodeEditor
              language={scriptType}
              readOnly={!canManage}
              downloadName={
                toolName ? `${toolName}.${scriptType === "python" ? "py" : "sh"}` : undefined
              }
            />
          </Form.Item>
        </Card>

        <Card title="执行主机参数" style={{ marginBottom: 16 }}>
          <Space wrap align="start">
            <Form.Item
              name="host_default_ids"
              label="默认主机"
              extra="流程节点选择“工具默认值”时使用；留空则必须为节点单独配置"
              style={{ minWidth: 360 }}
            >
              <Select
                mode="multiple"
                allowClear
                optionFilterProp="label"
                placeholder="选择默认执行主机"
                options={hosts.map((h) => ({ value: h.id, label: `${h.name} (${h.address})` }))}
              />
            </Form.Item>
          </Space>
        </Card>

        <Card title="参数" style={{ marginBottom: 16 }}>
          <Form.List name="params">
            {(fields, { add, remove }) => (
              <>
                {fields.map(({ key, name, ...rest }) => (
                  <Card
                    key={key}
                    size="small"
                    title={`参数 ${name + 1}`}
                    style={{ marginBottom: 12 }}
                    extra={
                      canManage && (
                        <Button
                          size="small"
                          danger
                          onClick={() => {
                            remove(name);
                            setDirty(true);
                          }}
                        >
                          删除
                        </Button>
                      )
                    }
                  >
                    <Form.Item
                      noStyle
                      shouldUpdate={(prev, cur) => {
                        const a = prev.params?.[name];
                        const b = cur.params?.[name];
                        return a?.type !== b?.type || a?.rows !== b?.rows;
                      }}
                    >
                      {({ getFieldValue }) => {
                        const paramType = getFieldValue(["params", name, "type"]) as ParamType | undefined;
                        const rows = (getFieldValue(["params", name, "rows"]) as number | undefined) || 3;
                        const multiline = paramType === "multiline";
                        return (
                          <>
                            <Space wrap align="start">
                              <Form.Item
                                {...rest}
                                name={[name, "name"]}
                                label="变量名"
                                rules={[
                                  { required: true, message: "必填" },
                                  {
                                    validator: (_, value) => {
                                      const name = String(value ?? "");
                                      if (!isValidEnvName(name)) {
                                        return Promise.reject(new Error("必须是合法的环境变量名"));
                                      }
                                      if (hasReservedEnvPrefix(name)) {
                                        return Promise.reject(new Error("不能使用平台保留前缀 SP_ / SPOOL_"));
                                      }
                                      return Promise.resolve();
                                    },
                                  },
                                ]}
                              >
                                <Input style={{ width: 150 }} placeholder="ENV" />
                              </Form.Item>
                              <Form.Item {...rest} name={[name, "label"]} label="显示名">
                                <Input style={{ width: 140 }} />
                              </Form.Item>
                              <Form.Item {...rest} name={[name, "type"]} label="类型" initialValue="string">
                                <Select
                                  style={{ width: 120 }}
                                  options={paramTypeOptions}
                                  onChange={(next: ParamType) => {
                                    if (next === "multiline" && !form.getFieldValue(["params", name, "rows"])) {
                                      form.setFieldValue(["params", name, "rows"], 3);
                                    }
                                    setDirty(true);
                                  }}
                                />
                              </Form.Item>
                              {multiline && (
                                <Form.Item {...rest} name={[name, "rows"]} label="输入框行数" initialValue={3}>
                                  <InputNumber min={1} max={20} precision={0} style={{ width: 110 }} />
                                </Form.Item>
                              )}
                              <Form.Item {...rest} name={[name, "required"]} label="必填" valuePropName="checked">
                                <Switch />
                              </Form.Item>
                              <Form.Item {...rest} name={[name, "sensitive"]} label="敏感" valuePropName="checked">
                                <Switch
                                  onChange={(checked) => {
                                    if (checked) form.setFieldValue(["params", name, "default"], "");
                                    setDirty(true);
                                  }}
                                />
                              </Form.Item>
                            </Space>
                            <Space wrap align="start">
                              <Form.Item {...rest} name={[name, "default"]} label="默认值">
                                {multiline ? (
                                  <Input.TextArea rows={rows} style={{ width: 320 }} />
                                ) : (
                                  <Input style={{ width: 180 }} />
                                )}
                              </Form.Item>
                              <Form.Item {...rest} name={[name, "optionsText"]} label="候选项（逗号分隔）">
                                <Input style={{ width: 240 }} placeholder="prod, staging" />
                              </Form.Item>
                              <Form.Item {...rest} name={[name, "description"]} label="说明">
                                <Input style={{ width: 260 }} />
                              </Form.Item>
                            </Space>
                          </>
                        );
                      }}
                    </Form.Item>
                  </Card>
                ))}
                {canManage && (
                  <Button
                    block
                    onClick={() => {
                      add({ type: "string", required: false, sensitive: false });
                      setDirty(true);
                    }}
                  >
                    添加参数
                  </Button>
                )}
              </>
            )}
          </Form.List>
        </Card>

        {!isNew && (
          <Card title="版本说明">
            <Space wrap align="start">
              <Form.Item name="change_note" label="本次变更说明">
                <Input placeholder="例如：修复日志路径" maxLength={200} style={{ width: 320 }} />
              </Form.Item>
              <Form.Item
                name="version_no"
                label="新版本号（可选）"
                extra={`留空自动递增；填写必须大于当前版本 v${detail?.version_no ?? "?"}`}
                rules={[
                  {
                    validator: (_, value) => {
                      if (value && detail && Number(value) <= detail.version_no) {
                        return Promise.reject(new Error(`必须大于当前版本 v${detail.version_no}`));
                      }
                      return Promise.resolve();
                    },
                  },
                ]}
              >
                <InputNumber
                  min={(detail?.version_no ?? 0) + 1}
                  precision={0}
                  style={{ width: 160 }}
                  placeholder="自动"
                />
              </Form.Item>
            </Space>
          </Card>
        )}
      </Form>
    </div>
  );
}
