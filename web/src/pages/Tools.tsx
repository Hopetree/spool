import { useEffect, useMemo, useState } from "react";
import { AppstoreOutlined, ImportOutlined, UnorderedListOutlined } from "@ant-design/icons";
import { App as AntApp, Button, Card, Checkbox, Col, Empty, Input, Pagination, Row, Segmented, Select, Space, Switch, Table, Tag, Tooltip } from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import dayjs from "dayjs";
import { ApiError } from "../api/client";
import {
  copyTool,
  deleteTool,
  getTool,
  listToolCategories,
  listTools,
  setToolEnabled,
  type ToolSummary,
} from "../api/tools";
import CategoryTree from "../components/CategoryTree";
import ExecuteToolModal from "../components/ExecuteToolModal";
import ToolTypeIcon from "../components/ToolTypeIcon";
import PageHeader from "../components/PageHeader";
import RecentAccess from "../components/RecentAccess";
import RowActions from "../components/RowActions";
import ToolImportModal from "../components/ToolImportModal";
import { loadRecentItems } from "../utils/recent";
import { useAuthStore } from "../stores/auth";
import { canManageAssets } from "../utils/permissions";
import { useWideLayout } from "../hooks/useWideLayout";

export default function Tools() {
  const qc = useQueryClient();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const user = useAuthStore((s) => s.user);
  const canManage = canManageAssets(user?.role);
  const canRun = canManage;
  const wideLayout = useWideLayout();

  const [keyword, setKeyword] = useState("");
  const [includeDisabled, setIncludeDisabled] = useState(false);
  const [toolType, setToolType] = useState<string>();
  const [selected, setSelected] = useState<string>("all");
  const [view, setView] = useState<"list" | "card">(() =>
    localStorage.getItem("spool.tools.view") === "card" ? "card" : "list",
  );
  const [execTool, setExecTool] = useState<ToolSummary | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [cardPage, setCardPage] = useState(1);
  const cardPageSize = 9;

  const recent = useMemo(() => loadRecentItems("tools", user?.id), [user?.id]);
  const recentIds = recent.map((tool) => tool.id);
  const enabledFilter = includeDisabled ? undefined : true;

  const { data: categories = [] } = useQuery({ queryKey: ["tool-categories"], queryFn: listToolCategories });

  // Refresh names and drop entries whose tool no longer exists.
  const { data: recentTools } = useQuery({
    queryKey: ["tools", "recent", user?.id, recentIds.join(",")],
    enabled: recentIds.length > 0,
    queryFn: async () => {
      const results = await Promise.allSettled(recentIds.map((toolID) => getTool(toolID)));
      const byID = new Map<string, ToolSummary>();
      results.forEach((result, index) => {
        if (result.status === "fulfilled") byID.set(recentIds[index], result.value);
      });
      return recentIds.map((toolID) => byID.get(toolID)).filter((tool): tool is ToolSummary => !!tool);
    },
  });
  const recentItems = recentTools ?? recent;

  const filtered = {
    category: selected !== "all" && selected !== "__default__" ? selected : undefined,
    uncategorized: selected === "__default__" ? true : undefined,
  };
  const { data, isLoading } = useQuery({
    queryKey: ["tools", { keyword, includeDisabled, selected, toolType }],
    queryFn: () =>
      listTools({
        keyword,
        enabled: enabledFilter,
        type: toolType,
        ...filtered,
        page: 1,
        page_size: 100,
      }),
  });
  const tools = data?.items ?? [];
  const loading = isLoading;
  const pagedTools = tools.slice((cardPage - 1) * cardPageSize, cardPage * cardPageSize);

  useEffect(() => {
    setCardPage(1);
  }, [keyword, includeDisabled, selected, toolType]);

  const toggle = useMutation({
    mutationFn: (v: { id: string; value: boolean }) => setToolEnabled(v.id, v.value),
    onSuccess: () => {
      message.success("已更新");
      void qc.invalidateQueries({ queryKey: ["tools"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "更新失败"),
  });

  const copy = useMutation({
    mutationFn: copyTool,
    onSuccess: (created) => {
      message.success("已克隆");
      void qc.invalidateQueries({ queryKey: ["tools"] });
      void qc.invalidateQueries({ queryKey: ["tool-categories"] });
      navigate(`/tools/${created.id}`);
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "克隆失败"),
  });

  const remove = useMutation({
    mutationFn: deleteTool,
    onSuccess: () => {
      message.success("已删除");
      void qc.invalidateQueries({ queryKey: ["tools"] });
      void qc.invalidateQueries({ queryKey: ["tool-categories"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  return (
    <div>
      <PageHeader
        title="工具列表"
        subtitle={`共 ${tools.length} 个`}
        extra={
          canManage && (
            <Space>
              <Button icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>
                导入工具
              </Button>
              <Button type="primary" onClick={() => navigate("/tools/new")}>
                新建工具
              </Button>
            </Space>
          )
        }
      />

      <div className="page-split" style={{ display: "flex", gap: 16, alignItems: "flex-start" }}>
        <CategoryTree
          allLabel="全部工具"
          items={categories}
          selected={selected}
          onSelect={setSelected}
        />

        <div style={{ flex: 1, minWidth: 0 }}>
          <Card size="small" style={{ marginBottom: 16 }} styles={{ body: { padding: 12 } }}>
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12, flexWrap: "wrap" }}>
              <Space wrap>
                <Input.Search allowClear placeholder="名称/描述/脚本内容" style={{ width: 220 }} onSearch={setKeyword} />
                <Select
                  allowClear
                  placeholder="类型"
                  style={{ width: 110 }}
                  value={toolType}
                  onChange={setToolType}
                  options={[
                    { value: "shell", label: "Shell" },
                    { value: "python", label: "Python" },
                  ]}
                />
                <Tooltip title="勾选后显示已停用工具">
                  <Checkbox
                    checked={includeDisabled}
                    onChange={(e) => setIncludeDisabled(e.target.checked)}
                  >
                    停用
                  </Checkbox>
                </Tooltip>
              </Space>
              <Segmented
                value={view}
                onChange={(value) => {
                  const next = value as "list" | "card";
                  setView(next);
                  localStorage.setItem("spool.tools.view", next);
                }}
                options={[
                  { value: "list", label: "列表", icon: <UnorderedListOutlined /> },
                  { value: "card", label: "卡片", icon: <AppstoreOutlined /> },
                ]}
              />
            </div>
          </Card>

          <RecentAccess items={recentItems} to={(tool) => `/tools/${tool.id}`} />

          {view === "list" ? (
          <Table<ToolSummary>
          rowKey="id"
          size="small"
          loading={loading}
          dataSource={tools}
          tableLayout="fixed"
          scroll={{ x: 740 }}
          locale={{ emptyText: "没有匹配的工具" }}
          columns={[
            {
              title: "名称",
              ellipsis: true,
              render: (_, r) => <Link to={`/tools/${r.id}`}>{r.name}</Link>,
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
              width: 110,
              ellipsis: true,
              render: (v: string) => (v ? <Tag>{v}</Tag> : <Tag>默认</Tag>),
            },
            {
              title: "类型",
              dataIndex: "type",
              width: 80,
              render: (v: string) => (
                <Tag color={v === "python" ? "blue" : "geekblue"}>{v === "python" ? "Python" : "Shell"}</Tag>
              ),
            },
            { title: "版本", dataIndex: "version_no", width: 60, render: (v: number) => `v${v}` },
            {
              title: "状态",
              dataIndex: "enabled",
              width: 70,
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
                    ...(canRun ? [{ key: "run", label: "执行", onClick: () => setExecTool(r) }] : []),
                    ...(canManage
                      ? [{ key: "edit", label: "编辑", onClick: () => navigate(`/tools/${r.id}/edit`) }]
                      : []),
                    ...(canManage
                      ? [
                          {
                            key: "copy",
                            label: "克隆",
                            loading: copy.isPending,
                            onClick: () => copy.mutate(r.id),
                          },
                          {
                            key: "delete",
                            label: "删除",
                            danger: true,
                            onClick: () => remove.mutate(r.id),
                            confirm: {
                              title: "确认删除该工具？",
                              description: "已被流程、定时任务或执行历史使用时无法删除，只能停用。",
                            },
                          },
                        ]
                      : []),
                  ]}
                />
              ),
            },
          ]}
          />
          ) : (
            <Row gutter={[12, 12]}>
              {pagedTools.map((tool) => (
                <Col key={tool.id} xs={24} sm={12} xl={8}>
                  <Card
                    size="small"
                    hoverable
                    onClick={() => navigate(`/tools/${tool.id}`)}
                    style={{ cursor: "pointer" }}
                    styles={{
                      body: {
                        padding: 16,
                        display: "flex",
                        flexDirection: "column",
                        height: "100%",
                        boxSizing: "border-box",
                      },
                    }}
                  >
                    <div style={{ display: "flex", alignItems: "flex-start", gap: 12 }}>
                      <span
                        style={{
                          width: 38,
                          height: 38,
                          borderRadius: 10,
                          flex: "none",
                          display: "inline-flex",
                          alignItems: "center",
                          justifyContent: "center",
                          fontSize: 18,
                          color: tool.type === "python" ? "#1677ff" : "#52c41a",
                          background: tool.type === "python" ? "rgba(22,119,255,0.15)" : "rgba(82,196,26,0.15)",
                        }}
                      >
                        <ToolTypeIcon type={tool.type} />
                      </span>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <Link
                          to={`/tools/${tool.id}`}
                          style={{ fontWeight: 600 }}
                          onClick={(event) => event.stopPropagation()}
                        >
                          {tool.name}
                        </Link>
                        <div
                          style={{
                            fontSize: 12,
                            color: "var(--app-text-secondary)",
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                          }}
                        >
                          v{tool.version_no} · {tool.category || "默认"}
                        </div>
                      </div>
                      {!tool.enabled && <Tag>停用</Tag>}
                    </div>
                    <div
                      style={{
                        fontSize: 12,
                        color: "var(--app-text-tertiary)",
                        marginTop: 10,
                        lineHeight: 1.6,
                        height: 38,
                        overflow: "hidden",
                      }}
                    >
                      {tool.description || "—"}
                    </div>
                    <div
                      style={{
                        display: "flex",
                        justifyContent: "space-between",
                        alignItems: "center",
                        marginTop: 12,
                      }}
                    >
                      <Tag color={tool.type === "python" ? "blue" : "geekblue"}>
                        {tool.type === "python" ? "Python" : "Shell"}
                      </Tag>
                      {canRun && (
                        <Button
                          size="small"
                          onClick={(event) => {
                            event.stopPropagation();
                            setExecTool(tool);
                          }}
                        >
                          执行
                        </Button>
                      )}
                    </div>
                  </Card>
                </Col>
              ))}
              {tools.length === 0 && !loading && (
                <Col span={24}>
                  <Empty description="没有匹配的工具" />
                </Col>
              )}
            </Row>
          )}
          {view === "card" && tools.length > cardPageSize && (
            <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 12 }}>
              <Pagination
                size="small"
                current={cardPage}
                pageSize={cardPageSize}
                total={tools.length}
                showSizeChanger={false}
                onChange={setCardPage}
              />
            </div>
          )}
        </div>
      </div>

      <ToolImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onImported={(toolID) => {
          void qc.invalidateQueries({ queryKey: ["tools"] });
          void qc.invalidateQueries({ queryKey: ["tool-categories"] });
          void qc.invalidateQueries({ queryKey: ["tool", toolID] });
          navigate(`/tools/${toolID}`);
        }}
      />
      <ExecuteToolModal toolID={execTool?.id ?? null} open={!!execTool} onClose={() => setExecTool(null)} />
    </div>
  );
}
