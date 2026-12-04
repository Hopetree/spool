import CodeMirror from "@uiw/react-codemirror";
import { python } from "@codemirror/lang-python";
import { StreamLanguage, indentUnit } from "@codemirror/language";
import { shell } from "@codemirror/legacy-modes/mode/shell";
import { App as AntApp, Button, Tooltip } from "antd";
import { CopyOutlined, DownloadOutlined } from "@ant-design/icons";
import type { ToolType } from "../api/tools";

interface Props {
  language: ToolType;
  value?: string;
  onChange?: (value: string) => void;
  readOnly?: boolean;
  showActions?: boolean;
  compactGutter?: boolean;
  downloadName?: string;
}

// oneDark at 12px renders lines at 16.8px; 4px content padding top/bottom.
const lineHeight = 16.8;
const contentPadding = 8;
const minEditorHeight = 320;
const maxVisibleLines = 200;

export default function CodeEditor({
  language,
  value,
  onChange,
  readOnly,
  showActions = true,
  compactGutter,
  downloadName,
}: Props) {
  const { message } = AntApp.useApp();
  const extensions = [language === "python" ? python() : StreamLanguage.define(shell), indentUnit.of("    ")];
  const lineCount = Math.max(1, (value ?? "").split("\n").length);
  const visibleLines = Math.min(lineCount, maxVisibleLines);
  const height = `${Math.max(minEditorHeight, Math.ceil(visibleLines * lineHeight + contentPadding))}px`;

  const copyScript = async () => {
    const text = value ?? "";
    try {
      if (!navigator.clipboard?.writeText) throw new Error("clipboard unavailable");
      await navigator.clipboard.writeText(text);
      message.success("已复制脚本内容");
    } catch {
      const textarea = document.createElement("textarea");
      textarea.value = text;
      textarea.style.position = "fixed";
      textarea.style.opacity = "0";
      document.body.appendChild(textarea);
      textarea.select();
      try {
        document.execCommand("copy");
        message.success("已复制脚本内容");
      } catch {
        message.error("复制失败");
      } finally {
        textarea.remove();
      }
    }
  };

  const downloadScript = () => {
    const extension = language === "python" ? "py" : "sh";
    const fallback = `script.${extension}`;
    const name = (downloadName?.trim() || fallback).replace(/[\\/:*?"<>|]+/g, "_");
    const url = URL.createObjectURL(new Blob([value ?? ""], { type: "text/plain;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = name;
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  return (
    <div
      className={`code-editor-shell${compactGutter ? " is-compact-gutter" : ""}`}
      style={{ position: "relative", border: "1px solid #1f2329", borderRadius: 6, overflow: "hidden" }}
    >
      {showActions && (
        <div className="code-editor-actions">
          <Tooltip title="复制内容">
            <Button
              type="text"
              size="small"
              aria-label="复制脚本内容"
              icon={<CopyOutlined />}
              disabled={!value}
              onClick={() => void copyScript()}
            />
          </Tooltip>
          <Tooltip title="下载代码">
            <Button
              type="text"
              size="small"
              aria-label="下载脚本"
              icon={<DownloadOutlined />}
              disabled={!value}
              onClick={downloadScript}
            />
          </Tooltip>
        </div>
      )}
      <CodeMirror
        value={value ?? ""}
        height={height}
        theme="dark"
        extensions={extensions}
        onChange={(v) => onChange?.(v)}
        editable={!readOnly}
        basicSetup={{
          lineNumbers: true,
          foldGutter: false,
          highlightActiveLine: false,
          highlightActiveLineGutter: false,
          autocompletion: false,
        }}
        style={{ fontSize: 12 }}
      />
    </div>
  );
}
