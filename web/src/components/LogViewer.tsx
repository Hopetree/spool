import { useEffect, useRef, useState } from "react";
import { App as AntApp, Button, Checkbox, Input, Space } from "antd";
import { CopyOutlined, DownloadOutlined } from "@ant-design/icons";
import { listEvents, logDownloadUrl, type ExecutionEvent } from "../api/executions";
import { logWindow } from "../utils/logWindow";

interface LogLine {
  key: string;
  stream: "stdout" | "stderr";
  text: string;
}

interface ViewerState {
  lines: LogLine[];
  pending: string;
  pendingStream: "stdout" | "stderr";
  pendingSeq: number;
}

const maxLogLines = 20000;
const defaultRenderLimit = 2000;
const renderStep = 2000;
const bidiControlRe = /[\u061C\u200E\u200F\u202A-\u202E\u2066-\u2069]/g;

function sanitizeLogText(text: string): string {
  return text.replace(bidiControlRe, (ch) => `\\u${ch.charCodeAt(0).toString(16).padStart(4, "0")}`);
}

function emptyViewer(): ViewerState {
  return { lines: [], pending: "", pendingStream: "stdout", pendingSeq: 0 };
}

/** Split a streaming chunk into real output lines while keeping a partial tail. */
function appendLog(
  state: ViewerState,
  data: string,
  stream: "stdout" | "stderr",
  seq: number,
): ViewerState {
  if (!data) return state;
  const continuing = state.pending.length > 0;
  const lineStream = continuing ? state.pendingStream : stream;
  const parts = (state.pending + data).split("\n");
  const pending = parts.pop() ?? "";
  const completed: LogLine[] = parts.map((text, index) => ({
    key: `${seq}-${index}`,
    stream: lineStream,
    text,
  }));
  const lines = [...state.lines, ...completed];
  return {
    lines: lines.length > maxLogLines ? lines.slice(lines.length - maxLogLines) : lines,
    pending,
    pendingStream: pending ? lineStream : stream,
    pendingSeq: pending ? (continuing ? state.pendingSeq : seq) : seq,
  };
}

function buildViewer(events: ExecutionEvent[]): ViewerState {
  let state = emptyViewer();
  for (const ev of events) {
    if (ev.type === "log" && ev.data) {
      state = appendLog(state, ev.data, ev.stream ?? "stdout", ev.seq);
    }
  }
  return state;
}

function highlight(text: string, query: string) {
  if (!query) return text;
  const idx = text.toLowerCase().indexOf(query.toLowerCase());
  if (idx < 0) return text;
  return (
    <>
      {text.slice(0, idx)}
      <mark style={{ background: "#ffd666", color: "#111", borderRadius: 2 }}>{text.slice(idx, idx + query.length)}</mark>
      {text.slice(idx + query.length)}
    </>
  );
}

export default function LogViewer({
  executionId,
  active,
  hostRunID,
  stepRunID,
  heading,
  showJumpControls,
}: {
  executionId: string;
  active: boolean;
  hostRunID?: string;
  stepRunID?: string;
  heading?: string;
  showJumpControls?: boolean;
}) {
  const { message } = AntApp.useApp();
  const [viewer, setViewer] = useState<ViewerState>(emptyViewer);
  const [follow, setFollow] = useState(true);
  const [wrap, setWrap] = useState(true);
  const [lineNumbers, setLineNumbers] = useState(true);
  const [query, setQuery] = useState("");
  const [renderLimit, setRenderLimit] = useState(defaultRenderLimit);
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let cancelled = false;
    let source: EventSource | undefined;
    setViewer(emptyViewer());
    setRenderLimit(defaultRenderLimit);

    const append = (ev: ExecutionEvent) => {
      if (cancelled || ev.type !== "log" || !ev.data) return;
      const data = ev.data;
      setViewer((prev) => appendLog(prev, data, ev.stream ?? "stdout", ev.seq));
    };

    const load = async () => {
      try {
        const res = await listEvents(executionId, 0, 2000, hostRunID, stepRunID);
        if (cancelled) return;
        setViewer(buildViewer(res.items));
        if (!active) return;
        const last = res.items.length ? res.items[res.items.length - 1].seq : 0;
        const suffix = hostRunID ? `&host_run=${hostRunID}` : "";
        const stepSuffix = stepRunID ? `&step_run=${stepRunID}` : "";
        source = new EventSource(`/api/v1/executions/${executionId}/stream?after_seq=${last}${suffix}${stepSuffix}`);
        source.addEventListener("log", (e) => append(JSON.parse((e as MessageEvent).data) as ExecutionEvent));
        source.addEventListener("end", () => source?.close());
      } catch {
        // keep the viewer empty; the page shows request errors elsewhere
      }
    };
    void load();
    return () => {
      cancelled = true;
      source?.close();
    };
  }, [executionId, active, hostRunID, stepRunID]);

  useEffect(() => {
    if (follow && boxRef.current) {
      boxRef.current.scrollTop = boxRef.current.scrollHeight;
    }
  }, [viewer, follow, renderLimit]);

  useEffect(() => {
    setRenderLimit(defaultRenderLimit);
  }, [query]);

  const displayLines: LogLine[] = (
    viewer.pending
      ? [
          ...viewer.lines,
          { key: `pending-${viewer.pendingSeq}`, stream: viewer.pendingStream, text: viewer.pending },
        ]
      : viewer.lines
  ).map((line) => ({ ...line, text: sanitizeLogText(line.text) }));
  const visible = displayLines
    .map((line, idx) => ({ ...line, no: idx + 1 }))
    .filter((line) => !query || line.text.toLowerCase().includes(query.toLowerCase()));
  const { items: rendered, hidden: hiddenCount } = logWindow(visible, renderLimit);

  const copyAll = async () => {
    try {
      await navigator.clipboard.writeText(
        displayLines.length ? `${displayLines.map((l) => l.text).join("\n")}\n` : "",
      );
      message.success("已复制全部日志");
    } catch {
      message.error("复制失败");
    }
  };

  const scrollToStart = () => {
    setRenderLimit(Math.max(defaultRenderLimit, visible.length));
    setFollow(false);
    requestAnimationFrame(() => {
      if (boxRef.current) boxRef.current.scrollTop = 0;
    });
  };

  const loadEarlier = () => {
    setFollow(false);
    setRenderLimit((value) => value + renderStep);
  };

  const scrollToEnd = () => {
    if (boxRef.current) boxRef.current.scrollTop = boxRef.current.scrollHeight;
    setFollow(true);
  };

  return (
    <div>
      {(heading || showJumpControls) && (
        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            alignItems: "center",
            gap: 8,
            marginBottom: 8,
          }}
        >
          <span style={{ fontSize: 13, fontWeight: 600, color: "var(--app-text)" }}>{heading}</span>
          {showJumpControls && (
            <Button type="link" size="small" style={{ paddingInline: 0 }} onClick={scrollToEnd}>
              回到结尾
            </Button>
          )}
        </div>
      )}
      <Space style={{ marginBottom: 8 }} wrap size={8}>
        <Input
          size="small"
          allowClear
          placeholder="搜索日志"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          style={{ width: 180 }}
        />
        <Button size="small" icon={<CopyOutlined />} onClick={copyAll}>
          复制
        </Button>
        <Button
          size="small"
          icon={<DownloadOutlined />}
          href={logDownloadUrl(executionId, hostRunID, stepRunID)}
          target="_blank"
          rel="noopener noreferrer"
        >
          下载
        </Button>
        <Checkbox checked={lineNumbers} onChange={(e) => setLineNumbers(e.target.checked)}>
          行号
        </Checkbox>
        <Checkbox checked={wrap} onChange={(e) => setWrap(e.target.checked)}>
          换行
        </Checkbox>
        <Checkbox checked={follow} onChange={(e) => setFollow(e.target.checked)}>
          自动滚动
        </Checkbox>
        <span style={{ color: "var(--app-text-secondary)" }}>
          {query ? `${visible.length} / ${displayLines.length} 行` : `${displayLines.length} 行输出`}
        </span>
      </Space>
      {hiddenCount > 0 && (
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 8,
            marginBottom: 6,
            fontSize: 12,
            color: "var(--app-text-secondary)",
          }}
        >
          <span>
            仅显示最近 {renderLimit} 行，已隐藏更早的 {hiddenCount} 行
          </span>
          <Button type="link" size="small" style={{ paddingInline: 0 }} onClick={loadEarlier}>
            加载更早
          </Button>
          <Button type="link" size="small" style={{ paddingInline: 0 }} onClick={() => setRenderLimit(visible.length)}>
            加载全部
          </Button>
        </div>
      )}
      <div
        ref={boxRef}
        className="log-viewer"
        style={{
          maxHeight: 520,
          overflow: "auto",
          background: "#0b1020",
          color: "#d7e3f4",
          fontFamily: "Menlo, Consolas, monospace",
          fontSize: 12,
          lineHeight: 1.5,
          borderRadius: 6,
          padding: "6px 0",
        }}
      >
        {displayLines.length === 0 ? (
          <div style={{ padding: 12, color: "#6b7a90" }}>暂无输出</div>
        ) : visible.length === 0 ? (
          <div style={{ padding: 12, color: "#6b7a90" }}>没有匹配的日志</div>
        ) : (
          rendered.map((line) => (
            <div key={line.key} className="log-line" style={{ display: "flex", alignItems: "stretch" }}>
              {lineNumbers && (
                <span
                  className="log-gutter"
                  style={{
                    width: 35,
                    minWidth: 35,
                    flex: "none",
                    alignSelf: "stretch",
                    padding: "2px 2.5px",
                    borderRight: "1px solid #263552",
                    background: "#152036",
                    color: "#7d92b3",
                    textAlign: "right",
                    userSelect: "none",
                  }}
                >
                  {line.no}
                </span>
              )}
              <span
                className="log-text"
                style={{
                  flex: 1,
                  minWidth: 0,
                  padding: "2px 12px",
                  whiteSpace: wrap ? "pre-wrap" : "pre",
                  wordBreak: wrap ? "break-all" : "normal",
                  color: line.stream === "stderr" ? "#ff9e9e" : "#d7e3f4",
                }}
              >
                {highlight(line.text, query)}
              </span>
            </div>
          ))
        )}
      </div>
      {showJumpControls && (
        <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 4 }}>
          <Button type="link" size="small" style={{ paddingInline: 0 }} onClick={scrollToStart}>
            回到开头
          </Button>
        </div>
      )}
    </div>
  );
}
