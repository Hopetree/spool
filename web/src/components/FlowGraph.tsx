import { useMemo } from "react";
import { Background, Controls, ReactFlow } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import type { FlowEdge, FlowNode } from "../api/flows";
import { flowNodeTypes, flowToRFEdges, flowToRFNodes } from "./FlowGraphParts";

export default function FlowGraph({
  nodes,
  edges,
  height = 320,
  interactive = false,
}: {
  nodes: FlowNode[];
  edges: FlowEdge[];
  height?: number;
  interactive?: boolean;
}) {
  const rfNodes = useMemo(() => flowToRFNodes(nodes, interactive), [nodes, interactive]);
  const rfEdges = useMemo(() => flowToRFEdges(edges), [edges]);

  return (
    <div style={{ height }}>
      <ReactFlow
        className="light"
        nodes={rfNodes}
        edges={rfEdges}
        nodeTypes={flowNodeTypes}
        fitView
        fitViewOptions={{ padding: 0.2, maxZoom: 0.8 }}
        nodesDraggable={interactive}
        nodesConnectable={interactive}
        elementsSelectable={interactive}
        proOptions={{ hideAttribution: true }}
      >
        <Background />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}
