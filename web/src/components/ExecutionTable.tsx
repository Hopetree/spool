import { useState } from "react";
import { Checkbox, Input, Select, Space, Table, Tooltip } from "antd";
import { useQuery, keepPreviousData } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import dayjs from "dayjs";
import { listExecutions, type Execution } from "../api/executions";
import { listSchedules } from "../api/schedules";
import ExecutionStatusTag from "./ExecutionStatusTag";

interface Props {
  kind?: "tool" | "flow" | "adhoc";
  refID?: string;
  scheduleID?: string;
  scheduledOnly?: boolean;
  showSchedule?: boolean;
  showFilters?: boolean;
  showScheduledFilter?: boolean;
  showKind?: boolean;
  showKindFilter?: boolean;
  showVersion?: boolean;
  serverPagination?: boolean;
  pageSize?: number;
}

const statusOptions = [
  { value: "queued", label: "排队中" },
  { value: "running", label: "运行中" },
  { value: "success", label: "成功" },
  { value: "partial", label: "部分成功" },
  { value: "failed", label: "失败" },
  { value: "cancelled", label: "已取消" },
  { value: "interrupted", label: "已中断" },
];

const kindOptions = [
  { value: "tool", label: "工具" },
  { value: "flow", label: "流程" },
  { value: "adhoc", label: "临时命令" },
];

const kindLabels: Record<string, string> = { tool: "工具", flow: "流程", adhoc: "临时命令" };

function duration(ex: Execution): string {
  if (!ex.started_at) return "—";
  const sec = Math.max(0, Math.round(((ex.finished_at ?? Date.now()) - ex.started_at) / 1000));
  if (sec < 60) return `${sec}s`;
  return `${Math.floor(sec / 60)}m ${sec % 60}s`;
}

export default function ExecutionTable({
  kind,
  refID,
  scheduleID,
  scheduledOnly,
  showSchedule,
  showFilters,
  showScheduledFilter,
  showKind,
  showKindFilter,
  showVersion,
  serverPagination,
  pageSize = 20,
}: Props) {
  const navigate = useNavigate();
  const withVersion = showVersion ?? kind === "tool";
  const [status, setStatus] = useState<string>();
  const [kindFilter, setKindFilter] = useState<string>();
  const [includeScheduled, setIncludeScheduled] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [range, setRange] = useState("all");
  const [page, setPage] = useState(1);
  const effectiveKind = kind ?? kindFilter;

  const { data: schedulePage } = useQuery({
    queryKey: ["schedules", "names"],
    queryFn: () => listSchedules(),
    enabled: !!showSchedule,
  });
  const scheduleName = (id: string) => schedulePage?.items.find((s) => s.id === id)?.name ?? id;

  const { data, isLoading } = useQuery({
    queryKey: [
      "executions",
      effectiveKind ?? "",
      refID ?? "",
      scheduleID ?? "",
      scheduledOnly ? "scheduled" : showScheduledFilter ? (includeScheduled ? "include-scheduled" : "exclude-scheduled") : "",
      status,
      keyword,
      range,
      serverPagination ? page : 1,
    ],
    queryFn: () =>
      listExecutions({
        kind: effectiveKind,
        ref_id: refID,
        schedule_id: scheduleID,
        scheduled: scheduledOnly ? true : showScheduledFilter ? (includeScheduled ? undefined : false) : undefined,
        status,
        keyword,
        from: range === "all" ? undefined : dayjs().subtract(Number(range), "hour").valueOf(),
        page: serverPagination ? page : 1,
        page_size: serverPagination ? pageSize : 100,
      }),
    placeholderData: keepPreviousData,
    refetchInterval: (query) => {
      const items = query.state.data?.items ?? [];
      return items.some((item) => item.status === "queued" || item.status === "running") ? 3000 : false;
    },
  });

  const resetPage = () => setPage(1);

  return (
    <div>
      {(showFilters || showKindFilter) && (
        <Space style={{ marginBottom: 16 }} wrap>
          {showKindFilter && (
            <Select
              allowClear
              placeholder="全部类型"
              style={{ width: 130 }}
              value={kindFilter}
              onChange={(v) => {
                setKindFilter(v);
                resetPage();
              }}
              options={kindOptions}
            />
          )}
          {showFilters && (
            <>
              <Select
                allowClear
                placeholder="状态"
                style={{ width: 130 }}
                value={status}
                onChange={(v) => {
                  setStatus(v);
                  resetPage();
                }}
                options={statusOptions}
              />
              <Select
                style={{ width: 130 }}
                value={range}
                onChange={(v) => {
                  setRange(v);
                  resetPage();
                }}
                options={[
                  { value: "all", label: "全部时间" },
                  { value: "24", label: "近 24 小时" },
                  { value: "168", label: "近 7 天" },
                  { value: "720", label: "近 30 天" },
                ]}
              />
              <Input.Search
                allowClear
                placeholder="名称关键字"
                style={{ width: 240 }}
                onSearch={(v) => {
                  setKeyword(v);
                  resetPage();
                }}
              />
              {showScheduledFilter && (
                <Tooltip title="勾选后显示定时任务触发的执行记录">
                  <Checkbox
                    checked={includeScheduled}
                    onChange={(e) => {
                      setIncludeScheduled(e.target.checked);
                      resetPage();
                    }}
                  >
                    定时任务
                  </Checkbox>
                </Tooltip>
              )}
            </>
          )}
        </Space>
      )}
      <Table<Execution>
        rowKey="id"
        size="small"
        loading={isLoading}
        dataSource={data?.items ?? []}
        pagination={
          serverPagination
            ? {
                current: page,
                pageSize,
                total: data?.total ?? 0,
                showSizeChanger: false,
                showTotal: (total) => `共 ${total} 条`,
                onChange: setPage,
              }
            : { pageSize, showSizeChanger: false }
        }
        onRow={(r) => ({ onClick: () => navigate(`/executions/${r.id}`), style: { cursor: "pointer" } })}
        columns={[
          ...(showSchedule
            ? [
                {
                  title: "定时任务",
                  width: 295,
                  ellipsis: true,
                  render: (_: unknown, r: Execution) =>
                    r.schedule_id ? (
                      <Link to={`/executions/${r.id}`} onClick={(e) => e.stopPropagation()}>
                        {scheduleName(r.schedule_id)}
                      </Link>
                    ) : (
                      "—"
                    ),
                },
              ]
            : []),
          {
            title: showSchedule ? "执行对象" : "执行",
            width: showSchedule ? 215 : undefined,
            ellipsis: true,
            render: (_, r) => {
              if (showSchedule) {
                const target =
                  r.kind === "tool" && r.ref_id
                    ? `/tools/${r.ref_id}`
                    : r.kind === "flow" && r.ref_id
                      ? `/flows/${r.ref_id}`
                      : null;
                if (target) {
                  return (
                    <Link to={target} onClick={(e) => e.stopPropagation()}>
                      {r.name || r.id}
                    </Link>
                  );
                }
                return r.name || r.id;
              }
              return (
                <Link to={`/executions/${r.id}`} onClick={(e) => e.stopPropagation()}>
                  {r.name || r.id}
                </Link>
              );
            },
          },
          ...(showSchedule
            ? [
                {
                  title: "触发",
                  dataIndex: "source",
                  width: 56,
                  render: (v: string) => (v === "schedule" ? "定时" : "手动"),
                },
              ]
            : []),
          ...(showKind
            ? [
                {
                  title: "类型",
                  dataIndex: "kind",
                  width: showSchedule ? 60 : 80,
                  render: (v: string) => kindLabels[v] ?? v,
                },
              ]
            : []),
          ...(withVersion
            ? [
                {
                  title: "版本",
                  dataIndex: "tool_version_no",
                  width: 70,
                  render: (v?: number) => (v ? `v${v}` : "—"),
                },
              ]
            : []),
          {
            title: "状态",
            dataIndex: "status",
            width: showSchedule ? 74 : 90,
            render: (v: string) => <ExecutionStatusTag status={v} />,
          },
          {
            title: "主机",
            width: showSchedule ? 60 : 70,
            render: (_, r) => `${r.host_success}/${r.host_total}`,
          },
          {
            title: "操作人",
            width: showSchedule ? 90 : 120,
            render: (_, r) => r.created_by_name || r.created_by || "—",
          },
          {
            title: "开始时间",
            dataIndex: "created_at",
            width: 160,
            render: (v: number) => dayjs(v).format("YYYY-MM-DD HH:mm:ss"),
          },
          { title: "耗时", width: 70, render: (_, r) => duration(r) },
          { title: "摘要", dataIndex: "error_summary", ellipsis: true },
        ]}
      />
    </div>
  );
}
