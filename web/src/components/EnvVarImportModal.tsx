import { useEffect, useMemo, useState } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Modal,
  Space,
  Table,
  Tag,
  Typography,
  Upload,
} from "antd";
import { DownloadOutlined, UploadOutlined } from "@ant-design/icons";
import { importEnvVars, type EnvVarImportResult } from "../api/envars";
import { parseEnvVarImport, type EnvVarImportRow } from "../utils/envVarImport";

const templateContent = `\uFEFF变量名,值,说明,敏感
SP_APP_URL,http://demo,应用地址,否
SP_API_TOKEN,change-me,接口令牌,是
`;

export default function EnvVarImportModal({
  open,
  onClose,
  existingNames,
  onImported,
}: {
  open: boolean;
  onClose: () => void;
  existingNames: string[];
  onImported: () => void;
}) {
  const { message } = AntApp.useApp();
  const [rows, setRows] = useState<EnvVarImportRow[]>([]);
  const [fileName, setFileName] = useState("");
  const [result, setResult] = useState<EnvVarImportResult>();
  const [importing, setImporting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setRows([]);
    setFileName("");
    setResult(undefined);
  }, [open]);

  const invalidCount = useMemo(() => rows.filter((row) => row.error).length, [rows]);
  const canImport = rows.length > 0 && invalidCount === 0 && !importing;

  const downloadTemplate = () => {
    const url = URL.createObjectURL(new Blob([templateContent], { type: "text/csv;charset=utf-8" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = "环境变量导入模板.csv";
    a.click();
    URL.revokeObjectURL(url);
  };

  const loadFile = async (file: File) => {
    setResult(undefined);
    setFileName(file.name);
    const text = await file.text();
    const parsed = parseEnvVarImport(text, existingNames);
    if (parsed.length === 0) {
      setRows([]);
      message.error("文件内容为空");
      return;
    }
    setRows(parsed);
  };

  const submit = async () => {
    setImporting(true);
    try {
      const res = await importEnvVars(
        rows.map(({ name, value, description, sensitive }) => ({ name, value, description, sensitive })),
      );
      setResult(res);
      onImported();
      message.success(`导入完成：成功 ${res.created} 个，失败 ${res.failed} 个`);
      if (res.failed === 0) onClose();
    } catch {
      message.error("导入失败，请稍后重试");
    } finally {
      setImporting(false);
    }
  };

  return (
    <Modal
      open={open}
      title="批量导入环境变量"
      width={760}
      onCancel={onClose}
      footer={
        <Space>
          <Button onClick={onClose}>取消</Button>
          <Button type="primary" loading={importing} disabled={!canImport} onClick={submit}>
            导入变量
          </Button>
        </Space>
      }
      destroyOnClose
    >
      <Space direction="vertical" size={12} style={{ width: "100%" }}>
        <div>
          <Typography.Text strong>模板下载：</Typography.Text>
          <Button type="link" icon={<DownloadOutlined />} style={{ padding: 0 }} onClick={downloadTemplate}>
            环境变量导入模板.csv
          </Button>
          <div style={{ fontSize: 12, color: "var(--app-text-secondary)" }}>
            列：变量名、值、说明、敏感；变量名必须以 SP_ 开头且只含大写字母和下划线，敏感列填“是/否”，默认否。
          </div>
        </div>

        <div>
          <div style={{ fontSize: 12, color: "var(--app-text-secondary)", marginBottom: 4 }}>
            <span style={{ color: "#ff4d4f" }}>* </span>导入数据
          </div>
          <Upload
            accept=".csv,text/csv"
            showUploadList={false}
            beforeUpload={(file) => {
              void loadFile(file as File);
              return false;
            }}
          >
            <Button icon={<UploadOutlined />}>{fileName ? "重新上传" : "点击上传"}</Button>
          </Upload>
        </div>

        {fileName && (
          <div style={{ fontSize: 12, color: "var(--app-text-tertiary)" }}>
            已解析 {fileName}：共 {rows.length} 行
            {invalidCount > 0 && <Tag color="red" style={{ marginLeft: 8 }}>{invalidCount} 行有误</Tag>}
          </div>
        )}

        {rows.length > 0 && (
          <Table<EnvVarImportRow>
            rowKey="key"
            size="small"
            dataSource={rows}
            pagination={false}
            scroll={{ y: 260 }}
            columns={[
              { title: "行", dataIndex: "line", width: 48 },
              { title: "变量名", dataIndex: "name", width: 160, ellipsis: true },
              {
                title: "值",
                dataIndex: "value",
                ellipsis: true,
                render: (value: string, row) => (row.sensitive ? "******" : value),
              },
              { title: "说明", dataIndex: "description", ellipsis: true },
              {
                title: "敏感",
                dataIndex: "sensitive",
                width: 70,
                render: (value: boolean) => (value ? <Tag color="red">敏感</Tag> : "否"),
              },
              {
                title: "校验",
                width: 150,
                render: (_, row) =>
                  row.error ? (
                    <Typography.Text type="danger" style={{ fontSize: 12 }}>
                      {row.error}
                    </Typography.Text>
                  ) : (
                    <Tag color="green">正常</Tag>
                  ),
              },
            ]}
          />
        )}

        {result && (
          <Alert
            type={result.failed > 0 ? "warning" : "success"}
            showIcon
            message={`导入完成：成功 ${result.created} 个，失败 ${result.failed} 个`}
            description={
              result.errors.length > 0 && (
                <div style={{ maxHeight: 120, overflow: "auto", fontSize: 12 }}>
                  {result.errors.map((error, index) => (
                    <div key={`${error.row}-${index}`}>
                      第 {error.row} 行：{error.message}
                    </div>
                  ))}
                </div>
              )
            }
          />
        )}
      </Space>
    </Modal>
  );
}
