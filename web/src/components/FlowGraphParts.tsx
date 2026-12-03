import type { CSSProperties } from "react";
import {
  Handle,
  MarkerType,
  Position,
  type Edge,
  type Node,
  type NodeProps,
  type NodeTypes,
} from "@xyflow/react";
import {
  conditionLabel,
  type EdgeCondition,
  type FlowEdge,
  type FlowJoinMode,
  type FlowMapping,
  type FlowNode,
  type FlowNodeType,
} from "../api/flows";
import { statusColors, statusLabel } from "./status";

/** Data carried by an editable flow node. */
export interface FlowNodeData extends Record<string, unknown> {
  kind: FlowNodeType;
  name: string;
  toolID: string;
  toolName: string;
  toolType: string;
  mapping: Record<string, FlowMapping>;
  hostCount?: number;
  timeoutSec: number;
  retryCount: number;
  retryDelaySec: number;
  joinMode: FlowJoinMode;
  /** Execution status; only set when rendering a run graph. */
  status?: string;
}

/** Data carried by an editable flow edge. */
export interface FlowEdgeData extends Record<string, unknown> {
  condition: EdgeCondition;
  value: string;
}

export type FlowRFNode = Node<FlowNodeData, FlowNodeType>;
export type FlowRFEdge = Edge<FlowEdgeData>;

export const edgeColor: Record<string, string> = {
  always: "#8c8c8c",
  success: "#52c41a",
  failure: "#ff4d4f",
  output_contains: "#1677ff",
  output_not_contains: "#fa8c16",
};

export const edgeConditionOptions: { value: EdgeCondition; label: string }[] = (
  Object.keys(conditionLabel) as EdgeCondition[]
).map((c) => ({ value: c, label: conditionLabel[c] }));

function boxStyle(selected: boolean | undefined, start: boolean, status?: string): CSSProperties {
  const statusColor = status ? statusColors[status] : undefined;
  return {
    width: 168,
    padding: "8px 10px",
    borderRadius: 8,
    border: `1px solid ${selected ? "#1677ff" : statusColor ?? (start ? "var(--app-node-start-border)" : "var(--app-node-border)")}`,
    background: start ? "var(--app-node-start-bg)" : "var(--app-node-bg)",
    color: "var(--app-text)",
    boxShadow: selected ? "0 0 0 2px rgba(22,119,255,0.18)" : "0 1px 2px rgba(0,0,0,0.04)",
    fontSize: 12,
    lineHeight: 1.4,
  };
}

function StartNode({ selected }: NodeProps<FlowRFNode>) {
  return (
    <div
      style={{
        ...boxStyle(selected, true),
        width: 96,
        borderRadius: 20,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        gap: 6,
      }}
    >
      <span style={{ width: 8, height: 8, borderRadius: 4, background: "#1677ff", flex: "none" }} />
      <span style={{ fontWeight: 600 }}>开始</span>
      <Handle type="source" position={Position.Right} style={{ width: 8, height: 8, background: "#1677ff" }} />
    </div>
  );
}

function GatewayNode({ data, selected }: NodeProps<FlowRFNode>) {
  const border = selected ? "#1677ff" : "#faad14";
  return (
    <div
      title={data.name || "网关"}
      style={{
        width: 104,
        height: 72,
        position: "relative",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        filter: selected ? "drop-shadow(0 0 2px rgba(22,119,255,0.7))" : "drop-shadow(0 1px 1px rgba(0,0,0,0.08))",
      }}
    >
      <svg width={104} height={72} viewBox="0 0 104 72" style={{ position: "absolute", inset: 0 }}>
        <path
          d="M 60.2 5.7 L 95.8 30.3 Q 104 36 95.8 41.7 L 60.2 66.3 Q 52 72 43.8 66.3 L 8.2 41.7 Q 0 36 8.2 30.3 L 43.8 5.7 Q 52 0 60.2 5.7 Z"
          fill="var(--app-node-bg)"
          stroke={border}
          strokeWidth={2}
          strokeLinejoin="round"
        />
      </svg>
      <div
        style={{
          position: "relative",
          width: 76,
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          gap: 1,
          color: "var(--app-text)",
        }}
      >
        <span
          style={{
            maxWidth: 76,
            overflow: "hidden",
            textOverflow: "ellipsis",
            whiteSpace: "nowrap",
            fontWeight: 600,
            fontSize: 11,
          }}
        >
          {data.name || "网关"}
        </span>
        <span style={{ color: "var(--app-text-secondary)", fontSize: 10, lineHeight: "12px" }}>
          {data.joinMode === "all" ? "等待全部" : "等待任一"}
        </span>
      </div>
      <Handle
        type="target"
        position={Position.Left}
        style={{ width: 8, height: 8, left: 0, top: 36, transform: "translate(-50%, -50%)" }}
      />
      <Handle
        type="source"
        position={Position.Right}
        style={{
          width: 8,
          height: 8,
          left: 104,
          right: "auto",
          top: 36,
          transform: "translate(-50%, -50%)",
        }}
      />
    </div>
  );
}

function ToolNode({ data, selected }: NodeProps<FlowRFNode>) {
  const color = data.status ? statusColors[data.status] : undefined;
  return (
    <div style={boxStyle(selected, false, data.status)}>
      <Handle type="target" position={Position.Left} style={{ width: 8, height: 8 }} />
      <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
        <span
          style={{
            fontWeight: 600,
            overflow: "hidden",
            textOverflow: "ellipsis",
            whiteSpace: "nowrap",
            flex: 1,
          }}
        >
          {data.name || "未命名节点"}
        </span>
        {color && (
          <span
            style={{
              flex: "none",
              fontSize: 10,
              lineHeight: "16px",
              padding: "0 5px",
              borderRadius: 8,
              color,
              background: `${color}1a`,
            }}
          >
            {statusLabel(data.status ?? "")}
          </span>
        )}
      </div>
      <div
        style={{
          fontSize: 11,
          color: "var(--app-text-secondary)",
          overflow: "hidden",
          textOverflow: "ellipsis",
          whiteSpace: "nowrap",
        }}
      >
        {data.toolName ? `工具 · ${data.toolName}` : data.toolID ? `工具 · ${data.toolID}` : "未选择工具"}
      </div>
      {data.hostCount ? (
        <div style={{ fontSize: 11, color: "var(--app-text-secondary)" }}>{data.hostCount} 台执行主机</div>
      ) : null}
      <Handle type="source" position={Position.Right} style={{ width: 8, height: 8 }} />
    </div>
  );
}

export const flowNodeTypes: NodeTypes = { start: StartNode, tool: ToolNode, gateway: GatewayNode };

export function makeRFEdge(input: {
  id: string;
  source: string;
  target: string;
  condition: EdgeCondition;
  value: string;
}): FlowRFEdge {
  const color = edgeColor[input.condition] ?? "#8c8c8c";
  return {
    id: input.id,
    source: input.source,
    target: input.target,
    data: { condition: input.condition, value: input.value },
    label: conditionLabel[input.condition] + (input.value ? `：${input.value}` : ""),
    labelStyle: { fontSize: 11 },
    labelBgPadding: [4, 2],
    style: { stroke: color, strokeWidth: 1.5 },
    markerEnd: { type: MarkerType.ArrowClosed, color },
  };
}

/** Recomputes label/style/marker of an edge from its data. */
export function restyleEdge(edge: FlowRFEdge): FlowRFEdge {
  return makeRFEdge({
    id: edge.id,
    source: edge.source,
    target: edge.target,
    condition: edge.data?.condition ?? "success",
    value: edge.data?.value ?? "",
  });
}

export function flowToRFNodes(nodes: FlowNode[], interactive = false): FlowRFNode[] {
  return nodes.map((n) => ({
    id: n.id,
    type: n.type,
    position: { x: n.x, y: n.y },
    data: {
      kind: n.type,
      name: n.type === "start" ? "开始" : n.name,
      toolID: n.tool_id,
      toolName: n.tool_name,
      toolType: n.tool_type,
      mapping: n.mapping ?? {},
      timeoutSec: n.timeout_sec,
      retryCount: n.retry_count,
      retryDelaySec: n.retry_delay_sec,
      joinMode: n.join_mode ?? "any",
    },
    draggable: interactive,
    connectable: interactive,
    deletable: interactive && n.type !== "start",
  }));
}

export function flowToRFEdges(edges: FlowEdge[]): FlowRFEdge[] {
  return edges.map((e) =>
    makeRFEdge({ id: e.id, source: e.from, target: e.to, condition: e.condition, value: e.value }),
  );
}
