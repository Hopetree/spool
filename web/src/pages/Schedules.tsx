import { useState } from "react";
import { App as AntApp, Button, Card, Input, Select, Space, Switch, Table, Tag } from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import dayjs from "dayjs";
import { ApiError } from "../api/client";
import {
  deleteSchedule,
  listScheduleCategories,
  listScheduleTargets,
  listSchedules,
  runSchedule,
  setScheduleEnabled,
  type Schedule,
  type TargetKind,
} from "../api/schedules";
import CategoryTree from "../components/CategoryTree";
import PageHeader from "../components/PageHeader";
import { describeCron } from "../utils/cron";
import { relativeFuture } from "../utils/time";
import RowActions from "../components/RowActions";
import { useAuthStore } from "../stores/auth";
import { canManageAssets } from "../utils/permissions";

export default function Schedules() {
  const qc = useQueryClient();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const user = useAuthStore((s) => s.user);
  const canManage = canManageAssets(user?.role);
  const canRun = canManage;

  const [keyword, setKeyword] = useState("");
  const [enabled, setEnabled] = useState<string>();
  const [selected, setSelected] = useState("all");
  const [targetKind, setTargetKind] = useState<TargetKind>();
  const [targetName, setTargetName] = useState<string>();

  const { data: categories = [] } = useQuery({
    queryKey: ["schedule-categories"],
    queryFn: listScheduleCategories,
  });
  const { data: targets } = useQuery({
    queryKey: ["schedule-targets"],
    queryFn: listScheduleTargets,
  });
  const targetNames = (targets?.items ?? [])
    .filter((item) => !targetKind || item.target_kind === targetKind)
    .map((item) => ({ value: item.target_name, label: item.target_name }));

  const { data, isLoading } = useQuery({
    queryKey: ["schedules", { keyword, enabled, selected, targetKind, targetName }],
    queryFn: () =>
      listSchedules({
        keyword,
        enabled: enabled === "true" ? true : enabled === "false" ? false : undefined,
        category: selected !== "all" && selected !== "__default__" ? selected : undefined,
        uncategorized: selected === "__default__",
        target_kind: targetKind,
        target_name: targetName,
      }),
  });
  const items = data?.items ?? [];

  const toggle = useMutation({
    mutationFn: (v: { id: string; value: boolean }) => setScheduleEnabled(v.id, v.value),
    onSuccess: () => {
      message.success("已更新");
      void qc.invalidateQueries({ queryKey: ["schedules"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "更新失败"),
  });

  const run = useMutation({
    mutationFn: runSchedule,
    onSuccess: (ex) => {
      message.success("已触发执行");
      void qc.invalidateQueries({ queryKey: ["schedules"] });
      navigate(`/executions/${ex.id}`);
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "触发失败"),
  });

  const remove = useMutation({
    mutationFn: deleteSchedule,
    onSuccess: () => {
      message.success("已删除");
      void qc.invalidateQueries({ queryKey: ["schedules"] });
      void qc.invalidateQueries({ queryKey: ["schedule-categories"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "删除失败"),
  });

  return (
    <div>
      <PageHeader
        title="定时任务"
        subtitle={`共 ${items.length} 个`}
        extra={
          canManage && (
            <Button type="primary" onClick={() => navigate("/schedules/new")}>
              新建定时任务
            </Button>
          )
        }
      />

      <div className="page-split" style={{ display: "flex", gap: 16, alignItems: "flex-start" }}>
        <CategoryTree allLabel="全部任务" items={categories} selected={selected} onSelect={setSelected} />

        <div style={{ flex: 1, minWidth: 0 }}>
          <Card size="small" style={{ marginBottom: 16 }} styles={{ body: { padding: 12 } }}>
            <Space wrap>
              <Input.Search allowClear placeholder="任务名称" style={{ width: 220 }} onSearch={setKeyword} />
              <Select
                allowClear
                placeholder="类型"
                style={{ width: 130 }}
                value={targetKind}
                onChange={(value) => {
                  setTargetKind(value);
                  setTargetName(undefined);
                }}
                options={[
                  { value: "tool", label: "工具" },
                  { value: "flow", label: "流程" },
                ]}
              />
              <Select
                allowClear
                showSearch
                optionFilterProp="label"
                placeholder="执行对象"
                style={{ width: 220 }}
                value={targetName}
                onChange={setTargetName}
                options={targetNames}
              />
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

          <Table<Schedule>
            rowKey="id"
            size="small"
            loading={isLoading}
            dataSource={items}
            tableLayout="fixed"
            scroll={{ x: 940 }}
            columns={[
              {
                title: "名称",
                width: 165,
                render: (_, r) => (
                  <div style={{ display: "flex", flexDirection: "column", gap: 2, minWidth: 0 }}>
                    <Link
                      to={`/schedules/${r.id}`}
                      style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}
                    >
                      {r.name}
                    </Link>
                    <span
                      style={{
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                        whiteSpace: "nowrap",
                        fontSize: 12,
                        color: "var(--app-text-secondary)",
                      }}
                    >
                      {r.category || "默认"}
                    </span>
                  </div>
                ),
              },
              {
                title: "执行对象",
                width: 180,
                render: (_, r) => (
                  <div style={{ display: "flex", alignItems: "center", gap: 4, minWidth: 0 }}>
                    <Tag color={r.target_kind === "flow" ? "purple" : "geekblue"} style={{ marginInlineEnd: 0 }}>
                      {r.target_kind === "flow" ? "流程" : "工具"}
                    </Tag>
                    <span
                      style={{
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                        whiteSpace: "nowrap",
                        minWidth: 0,
                      }}
                    >
                      {r.target_name || r.target_ref_id}
                    </span>
                  </div>
                ),
              },
              {
                title: "cron",
                dataIndex: "cron_expr",
                width: 160,
                render: (v: string) => (
                  <div>
                    <code style={{ fontSize: 12 }}>{v}</code>
                    <div style={{ fontSize: 11, color: "var(--app-text-secondary)" }}>{describeCron(v)}</div>
                  </div>
                ),
              },
              {
                title: "运行时间",
                width: 180,
                render: (_, r) => (
                  <div style={{ fontSize: 12, lineHeight: 1.7 }}>
                    <div>
                      下次 {r.next_run_at ? dayjs(r.next_run_at).format("MM-DD HH:mm") : "—"}
                      {r.next_run_at && (
                        <span style={{ color: "var(--app-text-secondary)" }}> · {relativeFuture(r.next_run_at)}</span>
                      )}
                    </div>
                    <div style={{ color: "var(--app-text-secondary)" }}>
                      上次 {r.last_run_at ? dayjs(r.last_run_at).format("MM-DD HH:mm") : "—"}
                    </div>
                  </div>
                ),
              },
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
                title: "操作",
                width: 183,
                render: (_, r) => (
                  <RowActions
                    inline={2}
                    actions={[
                      ...(canRun
                        ? [{ key: "run", label: "立即执行", loading: run.isPending, onClick: () => run.mutate(r.id) }]
                        : []),
                      ...(canManage
                        ? [{ key: "edit", label: "编辑", onClick: () => navigate(`/schedules/${r.id}/edit`) }]
                        : []),
                      ...(canManage
                        ? [
                            {
                              key: "delete",
                              label: "删除",
                              danger: true,
                              onClick: () => remove.mutate(r.id),
                              confirm: { title: "确认删除该定时任务？" },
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
    </div>
  );
}
