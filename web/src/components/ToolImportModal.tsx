import { useEffect, useState } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Descriptions,
  Modal,
  Space,
  Tag,
  Typography,
  Upload,
} from "antd";
import { UploadOutlined } from "@ant-design/icons";
import { ApiError } from "../api/client";
import {
  importToolPackage,
  previewToolImport,
  type ToolImportPreview,
  type ToolImportResult,
} from "../api/tools";

const maxPackageBytes = 10 * 1024 * 1024;

export default function ToolImportModal({
  open,
  onClose,
  onImported,
}: {
  open: boolean;
  onClose: () => void;
  onImported: (toolID: string) => void;
}) {
  const { message } = AntApp.useApp();
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ToolImportPreview | null>(null);
  const [result, setResult] = useState<ToolImportResult | null>(null);
  const [previewing, setPreviewing] = useState(false);
  const [importing, setImporting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setFile(null);
    setPreview(null);
    setResult(null);
    setPreviewing(false);
    setImporting(false);
  }, [open]);

  const chooseFile = async (selected: File) => {
    if (selected.size > maxPackageBytes) {
      message.error("工具包不能超过 10MB");
      return;
    }
    setFile(selected);
    setPreview(null);
    setResult(null);
    setPreviewing(true);
    try {
      setPreview(await previewToolImport(selected));
    } catch (err) {
      setFile(null);
      message.error(err instanceof ApiError ? err.message : "读取工具包失败");
    } finally {
      setPreviewing(false);
    }
  };

  const submit = async () => {
    if (!file || !preview || preview.conflicts.length > 0) return;
    setImporting(true);
    try {
      setResult(await importToolPackage(file));
    } catch (err) {
      message.error(err instanceof ApiError ? err.message : "导入失败");
    } finally {
      setImporting(false);
    }
  };

  const canImport = !!file && !!preview && preview.conflicts.length === 0 && !previewing && !importing;

  return (
    <Modal
      open={open}
      title="导入工具版本"
      width={640}
      onCancel={onClose}
      destroyOnClose
      footer={
        result ? (
          <Space>
            <Button onClick={onClose}>关闭</Button>
            <Button
              type="primary"
              onClick={() => {
                onImported(result.tool_id);
                onClose();
              }}
            >
              查看工具
            </Button>
          </Space>
        ) : (
          <Space>
            <Button onClick={onClose}>取消</Button>
            <Button type="primary" loading={importing} disabled={!canImport} onClick={submit}>
              确认导入
            </Button>
          </Space>
        )
      }
    >
      <Space direction="vertical" size={12} style={{ width: "100%" }}>
        {!result && (
          <div>
            <div style={{ fontSize: 12, color: "var(--app-text-secondary)", marginBottom: 6 }}>
              选择 Spool 导出的工具版本包（.tar.gz），导入前会先校验并预览。
            </div>
            <Space wrap size={8}>
              <Upload
                accept=".tar.gz,.tgz,application/gzip,application/x-gzip"
                showUploadList={false}
                beforeUpload={(selected) => {
                  void chooseFile(selected as File);
                  return false;
                }}
              >
                <Button icon={<UploadOutlined />} loading={previewing}>
                  {file ? "重新选择" : "选择工具包"}
                </Button>
              </Upload>
              {file && (
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {file.name} · {(file.size / 1024).toFixed(1)}KB
                </Typography.Text>
              )}
            </Space>
          </div>
        )}

        {preview && !result && (
          <>
            <Descriptions column={{ xs: 1, sm: 2 }} size="small" bordered>
              <Descriptions.Item label="操作">
                {preview.action === "create" ? (
                  <Tag color="green">新建工具</Tag>
                ) : (
                  <Tag color="blue">新增版本</Tag>
                )}
              </Descriptions.Item>
              <Descriptions.Item label="名称">{preview.name || "—"}</Descriptions.Item>
              <Descriptions.Item label="版本">
                v{preview.version_no}
                {preview.action === "update" ? `（当前 v${preview.current_version_no}）` : ""}
              </Descriptions.Item>
              <Descriptions.Item label="类型">
                {preview.type === "python" ? "Python" : "Shell"}
              </Descriptions.Item>
              <Descriptions.Item label="参数数量">{preview.param_count}</Descriptions.Item>
              <Descriptions.Item label="分类">{preview.category || "默认"}</Descriptions.Item>
            </Descriptions>
            {preview.conflicts.length > 0 && (
              <Alert
                type="error"
                showIcon
                message="导入存在冲突，无法继续"
                description={preview.conflicts.join("；")}
              />
            )}
            {preview.warnings.length > 0 && (
              <Alert
                type="warning"
                showIcon
                message="导入提示"
                description={preview.warnings.join("；")}
              />
            )}
          </>
        )}

        {result && (
          <Alert
            type={result.warnings.length > 0 ? "warning" : "success"}
            showIcon
            message={
              result.action === "created"
                ? `工具已创建：${result.name} v${result.version_no}`
                : `已导入新版本：${result.name} v${result.version_no}`
            }
            description={result.warnings.length > 0 ? result.warnings.join("；") : undefined}
          />
        )}
      </Space>
    </Modal>
  );
}
