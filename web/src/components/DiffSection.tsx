import type { ReactNode } from "react";
import { Button, Space, Typography } from "antd";
import type { DiffStats } from "./VersionDiff";

export default function DiffSection({
  title,
  stats,
  open,
  onToggle,
  children,
}: {
  title: string;
  stats: DiffStats;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  return (
    <div style={{ border: "1px solid var(--app-border)", borderRadius: 8, marginBottom: 16, overflow: "hidden" }}>
      <div
        style={{
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
          gap: 12,
          padding: "10px 12px",
          background: "var(--app-surface-muted)",
        }}
      >
        <Space size={10}>
          <Typography.Text strong>{title}</Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {stats.added || stats.deleted ? `新增 ${stats.added} 行 / 删除 ${stats.deleted} 行` : "无变化"}
          </Typography.Text>
        </Space>
        <Button type="link" size="small" onClick={onToggle}>
          {open ? "收起" : "展开"}
        </Button>
      </div>
      {open && children}
    </div>
  );
}
