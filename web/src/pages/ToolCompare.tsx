import { useMemo, useState } from "react";
import { Button, Card, Empty, Segmented, Select, Space, Tag, Typography } from "antd";
import { useQuery } from "@tanstack/react-query";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import { getTool, listTools, listVersions, type ToolSummary, type ToolVersion } from "../api/tools";
import DiffSection from "../components/DiffSection";
import PageHeader from "../components/PageHeader";
import VersionDiff, { diffStats, mergeDiffStats, type DiffMode } from "../components/VersionDiff";
import { toolCompareInfoText } from "../utils/toolDiff";

function versionOptions(versions: ToolVersion[], current?: number) {
  return versions.map((version) => ({
    value: version.version_no,
    label: `v${version.version_no}${version.version_no === current ? "（当前）" : ""}`,
  }));
}

async function listAllTools() {
  const items: ToolSummary[] = [];
  for (let page = 1; page <= 20; page += 1) {
    const res = await listTools({ page, page_size: 100 });
    items.push(...res.items);
    if (items.length >= res.total || res.items.length === 0) break;
  }
  return items;
}

export default function ToolCompare() {
  const { id } = useParams();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [mode, setMode] = useState<DiffMode>("split");
  const [openBasic, setOpenBasic] = useState(true);
  const [openScript, setOpenScript] = useState(true);

  const { data: detail, isLoading: detailLoading } = useQuery({
    queryKey: ["tool", id],
    queryFn: () => getTool(id!),
    enabled: !!id,
  });
  const { data: versionData = [], isLoading: versionsLoading } = useQuery({
    queryKey: ["tool-versions", id],
    queryFn: () => listVersions(id!),
    enabled: !!id,
  });
  const { data: tools = [] } = useQuery({
    queryKey: ["tools", "compare"],
    queryFn: listAllTools,
  });

  const versions = useMemo(
    () => [...versionData].sort((a, b) => b.version_no - a.version_no),
    [versionData],
  );
  const requestedLeft = Number(searchParams.get("lver"));
  const leftNo = versions.some((v) => v.version_no === requestedLeft)
    ? requestedLeft
    : detail?.version_no ?? versions[0]?.version_no;
  const leftVersion = versions.find((v) => v.version_no === leftNo);

  const requestedRightTool = searchParams.get("rtool") ?? "";
  const rightToolID = requestedRightTool && requestedRightTool !== id ? requestedRightTool : "";

  const {
    data: rightDetail,
    isLoading: rightDetailLoading,
    isError: rightToolMissing,
  } = useQuery({
    queryKey: ["tool", rightToolID],
    queryFn: () => getTool(rightToolID),
    enabled: !!rightToolID,
    retry: false,
  });
  const { data: rightVersionData = [], isLoading: rightVersionsLoading } = useQuery({
    queryKey: ["tool-versions", rightToolID],
    queryFn: () => listVersions(rightToolID),
    enabled: !!rightToolID,
    retry: false,
  });
  const rightVersions = useMemo(
    () => [...rightVersionData].sort((a, b) => b.version_no - a.version_no),
    [rightVersionData],
  );
  const leftType = leftVersion?.type ?? detail?.type;
  const comparableRightVersions = useMemo(
    () => rightVersions.filter((version) => version.type === leftType),
    [rightVersions, leftType],
  );
  const requestedRight = Number(searchParams.get("rver"));
  const rightNo = comparableRightVersions.some((v) => v.version_no === requestedRight)
    ? requestedRight
    : rightDetail?.version_no ?? comparableRightVersions[0]?.version_no;
  const rightVersion = comparableRightVersions.find((v) => v.version_no === rightNo);

  const otherTools = useMemo(
    () =>
      tools
        .filter((tool) => tool.id !== id && tool.type === leftType)
        .sort((a, b) => a.name.localeCompare(b.name, "zh-CN")),
    [tools, id, leftType],
  );

  const basicStats = useMemo(
    () =>
      detail && leftVersion && rightDetail && rightVersion
        ? diffStats(toolCompareInfoText(detail, leftVersion), toolCompareInfoText(rightDetail, rightVersion))
        : { added: 0, deleted: 0 },
    [detail, leftVersion, rightDetail, rightVersion],
  );
  const scriptStats = useMemo(
    () =>
      leftVersion && rightVersion
        ? diffStats(leftVersion.content, rightVersion.content)
        : { added: 0, deleted: 0 },
    [leftVersion, rightVersion],
  );
  const totalStats = mergeDiffStats(basicStats, scriptStats);
  const rightTypeMismatch = !!(leftType && rightDetail && rightDetail.type !== leftType);
  const ready = !!(detail && leftVersion && rightDetail && rightVersion && !rightTypeMismatch);

  const updateParams = (update: (next: URLSearchParams) => void) => {
    const next = new URLSearchParams(searchParams);
    update(next);
    setSearchParams(next, { replace: true });
  };
  const changeLeftVersion = (value: number) => {
    updateParams((next) => next.set("lver", String(value)));
  };
  const changeRightTool = (value?: string) => {
    updateParams((next) => {
      if (value) {
        next.set("rtool", value);
        next.delete("rver");
      } else {
        next.delete("rtool");
        next.delete("rver");
      }
    });
  };
  const changeRightVersion = (value: number) => {
    updateParams((next) => next.set("rver", String(value)));
  };

  const versionsOpen = openBasic && openScript;
  const toggleAll = () => {
    const next = !versionsOpen;
    setOpenBasic(next);
    setOpenScript(next);
  };

  const toolOptions = otherTools.map((tool) => ({
    value: tool.id,
    label: `${tool.name} · ${tool.category || "默认"}${tool.enabled ? "" : " [停用]"}`,
  }));

  const loading = detailLoading || versionsLoading;

  return (
    <div>
      <PageHeader
        back={{ label: "返回工具", onClick: () => navigate(`/tools/${id}`) }}
        title="工具对比"
        subtitle={detail ? (rightDetail ? `${detail.name} vs ${rightDetail.name}` : detail.name) : undefined}
        crumbs={[
          { title: "工具", to: "/tools" },
          { title: detail?.name || "工具详情", to: `/tools/${id}` },
          { title: "工具对比" },
        ]}
      />

      {loading ? (
        <Card loading />
      ) : !detail || versions.length === 0 ? (
        <Card>
          <Empty description="暂无可比较的版本" />
        </Card>
      ) : (
        <>
          <Card size="small" style={{ marginBottom: 16 }} styles={{ body: { padding: 12 } }}>
            <div style={{ display: "flex", gap: 24, flexWrap: "wrap", alignItems: "flex-start" }}>
              <div style={{ flex: "1 1 320px", minWidth: 0 }}>
                <Typography.Text type="secondary">当前工具（固定）</Typography.Text>
                <div style={{ marginTop: 6, display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                  <Typography.Text strong>{detail.name}</Typography.Text>
                  <Tag color="blue">{leftType === "python" ? "Python" : "Shell"}</Tag>
                  <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                    <span>版本</span>
                    <Select
                      size="small"
                      style={{ width: 140 }}
                      value={leftNo}
                      onChange={changeLeftVersion}
                      options={versionOptions(versions, detail.version_no)}
                    />
                  </div>
                </div>
              </div>
              <div style={{ flex: "1 1 360px", minWidth: 0 }}>
                <Typography.Text type="secondary">对比工具</Typography.Text>
                <div style={{ marginTop: 6, display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                  <Select
                    showSearch
                    allowClear
                    size="small"
                    placeholder="选择同类型工具"
                    optionFilterProp="label"
                    style={{ width: 240 }}
                    value={rightTypeMismatch ? undefined : rightToolID || undefined}
                    onChange={changeRightTool}
                    options={toolOptions}
                    notFoundContent="暂无可对比的同类型工具"
                  />
                  <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                    <span>版本</span>
                    <Select
                      size="small"
                      style={{ width: 140 }}
                      disabled={!rightToolID || rightTypeMismatch || comparableRightVersions.length === 0}
                      placeholder="版本"
                      value={rightTypeMismatch ? undefined : rightNo}
                      onChange={changeRightVersion}
                      options={
                        rightTypeMismatch
                          ? []
                          : versionOptions(comparableRightVersions, rightDetail?.version_no)
                      }
                    />
                  </div>
                </div>
              </div>
            </div>
            {ready && (
              <div
                style={{
                  marginTop: 12,
                  paddingTop: 12,
                  borderTop: "1px solid var(--app-border)",
                  display: "flex",
                  justifyContent: "space-between",
                  alignItems: "center",
                  gap: 12,
                  flexWrap: "wrap",
                }}
              >
                <Space wrap size={10}>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {totalStats.added || totalStats.deleted
                      ? `其中 ${totalStats.added} 行新增，${totalStats.deleted} 行删除`
                      : "两个工具当前选择的内容一致"}
                  </Typography.Text>
                  <Button type="link" size="small" onClick={toggleAll} style={{ paddingInline: 0 }}>
                    {versionsOpen ? "收起全部" : "展开全部"}
                  </Button>
                </Space>
                <Segmented
                  value={mode}
                  onChange={(value) => setMode(value as DiffMode)}
                  options={[
                    { value: "unified", label: "统一" },
                    { value: "split", label: "拆分" },
                  ]}
                />
              </div>
            )}
          </Card>

          {!rightToolID ? (
            <Card>
              <Empty description="选择对比工具后自动开始对比" />
            </Card>
          ) : rightToolMissing ? (
            <Card>
              <Empty description="对比工具不存在，请重新选择" />
            </Card>
          ) : rightTypeMismatch ? (
            <Card>
              <Empty description="仅支持同类型工具对比，请重新选择" />
            </Card>
          ) : rightDetailLoading || rightVersionsLoading ? (
            <Card loading />
          ) : !ready ? (
            <Card>
              <Empty description="暂无可比较的版本" />
            </Card>
          ) : (
            <>
              <DiffSection
                title="基本信息"
                stats={basicStats}
                open={openBasic}
                onToggle={() => setOpenBasic((value) => !value)}
              >
                <VersionDiff
                  oldText={toolCompareInfoText(detail, leftVersion)}
                  newText={toolCompareInfoText(rightDetail, rightVersion)}
                  mode={mode}
                />
              </DiffSection>
              <DiffSection
                title="脚本内容"
                stats={scriptStats}
                open={openScript}
                onToggle={() => setOpenScript((value) => !value)}
              >
                <VersionDiff oldText={leftVersion.content} newText={rightVersion.content} mode={mode} />
              </DiffSection>
            </>
          )}
        </>
      )}
    </div>
  );
}
