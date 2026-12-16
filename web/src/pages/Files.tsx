import { useState } from "react";
import {
  App as AntApp,
  Button,
  Card,
  Col,
  Empty,
  Form,
  Input,
  List,
  Progress,
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  Typography,
  Upload,
} from "antd";
import {
  DownloadOutlined,
  HistoryOutlined,
  InboxOutlined,
  UploadOutlined,
} from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import dayjs from "dayjs";
import { ApiError } from "../api/client";
import PageHeader from "../components/PageHeader";
import { listHosts } from "../api/hosts";
import {
  cancelTransfer,
  getTransfer,
  listTransfers,
  prepareDownload,
  uploadTransfer,
  type Transfer,
  type TransferTarget,
} from "../api/transfers";
import { useAuthStore } from "../stores/auth";

interface UploadForm {
  host_ids: string[];
  remote_dir: string;
  remote_name?: string;
  mode: string;
  overwrite: string;
  create_parents: boolean;
}

function bytes(n: number): string {
  if (n < 1024) return `${n}B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)}KB`;
  return `${(n / 1024 / 1024).toFixed(1)}MB`;
}

const statusColor: Record<string, string> = {
  queued: "default",
  running: "processing",
  success: "green",
  partial: "orange",
  failed: "red",
  cancelled: "default",
};

const statusLabel: Record<string, string> = {
  queued: "排队中",
  running: "进行中",
  success: "成功",
  partial: "部分成功",
  failed: "失败",
  cancelled: "已取消",
};

function targetPercent(transfer: Transfer, target: TransferTarget): number {
  if (target.status === "success") return 100;
  if (transfer.size_bytes <= 0) return 0;
  return Math.min(100, Math.round((target.bytes_done / transfer.size_bytes) * 100));
}

function TransferDetailCard({
  detail,
  cancelling,
  onCancel,
}: {
  detail: { transfer: Transfer; targets: TransferTarget[] };
  cancelling: boolean;
  onCancel: () => void;
}) {
  const { transfer, targets } = detail;
  const running = transfer.status === "queued" || transfer.status === "running";
  return (
    <Card
      title="传输详情"
      style={{ marginBottom: 16 }}
      extra={
        <Space size={8}>
          <Tag color={statusColor[transfer.status] ?? "default"}>
            {statusLabel[transfer.status] ?? transfer.status}
          </Tag>
          {running && (
            <Button size="small" danger loading={cancelling} onClick={onCancel}>
              取消
            </Button>
          )}
        </Space>
      }
    >
      <div style={{ marginBottom: 12 }}>
        <Typography.Text strong ellipsis style={{ display: "block" }} title={transfer.file_name}>
          {transfer.file_name}
        </Typography.Text>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {transfer.direction === "upload" ? "分发" : "下载"} · {bytes(transfer.size_bytes)} ·{" "}
          {transfer.target_total} 台主机
        </Typography.Text>
        {transfer.remote_path && (
          <Typography.Text
            type="secondary"
            ellipsis
            style={{ display: "block", fontSize: 12 }}
            title={transfer.remote_path}
          >
            远端：{transfer.remote_path}
          </Typography.Text>
        )}
      </div>
      <List
        size="small"
        dataSource={targets}
        locale={{ emptyText: "暂无目标主机" }}
        renderItem={(target) => (
          <List.Item style={{ display: "block", paddingInline: 0 }}>
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
              <Typography.Text ellipsis style={{ flex: 1, minWidth: 0 }} title={target.host_name}>
                {target.host_name}
              </Typography.Text>
              <Tag color={statusColor[target.status] ?? "default"} style={{ marginInlineEnd: 0 }}>
                {statusLabel[target.status] ?? target.status}
              </Tag>
            </div>
            <Progress
              percent={targetPercent(transfer, target)}
              size="small"
              showInfo={false}
              status={target.status === "failed" ? "exception" : undefined}
            />
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                gap: 8,
                color: "var(--app-text-secondary)",
                fontSize: 12,
              }}
            >
              <span>
                {bytes(target.bytes_done)} / {bytes(transfer.size_bytes)}
              </span>
              {target.error && (
                <Typography.Text type="danger" ellipsis style={{ maxWidth: 180, fontSize: 12 }} title={target.error}>
                  {target.error}
                </Typography.Text>
              )}
            </div>
          </List.Item>
        )}
      />
    </Card>
  );
}

function RecentTransfers({
  items,
  loading,
  selectedID,
  onSelect,
  emptyText,
}: {
  items: Transfer[];
  loading: boolean;
  selectedID?: string | null;
  onSelect?: (item: Transfer) => void;
  emptyText: string;
}) {
  return (
    <List
      size="small"
      loading={loading}
      dataSource={items}
      locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={emptyText} /> }}
      renderItem={(item) => (
        <List.Item
          onClick={onSelect ? () => onSelect(item) : undefined}
          style={{
            paddingInline: 8,
            borderRadius: 6,
            cursor: onSelect ? "pointer" : "default",
            background: selectedID === item.id ? "var(--app-hover-bg)" : undefined,
          }}
        >
          <div style={{ width: "100%", minWidth: 0 }}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Typography.Text strong ellipsis style={{ flex: 1, minWidth: 0 }} title={item.file_name}>
                {item.file_name}
              </Typography.Text>
              <Tag color={statusColor[item.status] ?? "default"} style={{ marginInlineEnd: 0 }}>
                {statusLabel[item.status] ?? item.status}
              </Tag>
            </div>
            <div style={{ marginTop: 2, color: "var(--app-text-secondary)", fontSize: 12 }}>
              {bytes(item.size_bytes)} · {item.target_total} 台主机 · {dayjs(item.created_at).format("MM-DD HH:mm")}
            </div>
          </div>
        </List.Item>
      )}
    />
  );
}

function useTransferDetail(id: string | null) {
  return useQuery({
    queryKey: ["transfer", id],
    queryFn: () => getTransfer(id!),
    enabled: !!id,
    refetchInterval: (query) => {
      const status = query.state.data?.transfer.status;
      return status === "queued" || status === "running" ? 1000 : false;
    },
  });
}

export default function Files() {
  const qc = useQueryClient();
  const { message } = AntApp.useApp();
  const user = useAuthStore((s) => s.user);
  const canOperate = user?.role === "admin" || user?.role === "operator";

  const [file, setFile] = useState<File | null>(null);
  const [uploadProgress, setUploadProgress] = useState<{ loaded: number; total: number } | null>(null);
  const [activeTab, setActiveTab] = useState("upload");
  const [uploadDetailID, setUploadDetailID] = useState<string | null>(null);
  const [downloadDetailID, setDownloadDetailID] = useState<string | null>(null);
  const [downloadHost, setDownloadHost] = useState<string>();
  const [downloadPath, setDownloadPath] = useState("");
  const [historyKeywordInput, setHistoryKeywordInput] = useState("");
  const [historyKeyword, setHistoryKeyword] = useState("");
  const [historyDirection, setHistoryDirection] = useState<"upload" | "download">();
  const [historyStatus, setHistoryStatus] = useState<string>();
  const [historyRange, setHistoryRange] = useState("all");
  const [historyPage, setHistoryPage] = useState(1);
  const [form] = Form.useForm<UploadForm>();

  const { data: hostPage } = useQuery({
    queryKey: ["hosts", "files"],
    queryFn: () => listHosts({ page: 1, page_size: 100 }),
  });
  const hosts = (hostPage?.items ?? []).filter((h) => h.enabled);

  const { data: recentUploadsPage } = useQuery({
    queryKey: ["transfers", "recent", "upload"],
    queryFn: () => listTransfers({ direction: "upload", page_size: 5 }),
    refetchInterval: (query) =>
      (query.state.data?.items ?? []).some((t) => t.status === "queued" || t.status === "running") ? 2000 : false,
  });
  const { data: recentDownloadsPage } = useQuery({
    queryKey: ["transfers", "recent", "download"],
    queryFn: () => listTransfers({ direction: "download", page_size: 5 }),
    refetchInterval: (query) =>
      (query.state.data?.items ?? []).some((t) => t.status === "queued" || t.status === "running") ? 2000 : false,
  });
  const recentUploads = recentUploadsPage?.items ?? [];
  const recentDownloads = recentDownloadsPage?.items ?? [];

  const { data: historyData, isLoading: historyLoading } = useQuery({
    queryKey: ["transfers", "history", { historyKeyword, historyDirection, historyStatus, historyRange, historyPage }],
    enabled: activeTab === "history",
    queryFn: () => {
      const hours = historyRange === "all" ? 0 : Number(historyRange);
      return listTransfers({
        keyword: historyKeyword,
        direction: historyDirection,
        status: historyStatus,
        from: hours > 0 ? Date.now() - hours * 60 * 60 * 1000 : undefined,
        page: historyPage,
        page_size: 20,
      });
    },
    refetchInterval: (query) =>
      (query.state.data?.items ?? []).some((t) => t.status === "queued" || t.status === "running") ? 2000 : false,
  });

  const { data: uploadDetail } = useTransferDetail(uploadDetailID);
  const { data: downloadDetail } = useTransferDetail(downloadDetailID);

  const upload = useMutation({
    mutationFn: (fd: FormData) =>
      uploadTransfer(fd, (loaded, total) => {
        setUploadProgress((prev) => ({ loaded, total: total || prev?.total || 0 }));
      }),
    onSuccess: (tr) => {
      message.success("已开始分发");
      setUploadDetailID(tr.id);
      setFile(null);
      form.resetFields();
      void qc.invalidateQueries({ queryKey: ["transfers"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "上传失败，请稍后重试"),
    onSettled: () => setUploadProgress(null),
  });

  const download = useMutation({
    mutationFn: () => prepareDownload(downloadHost!, downloadPath.trim()),
    onSuccess: ({ transfer, download_url }) => {
      setDownloadDetailID(transfer.id);
      void qc.invalidateQueries({ queryKey: ["transfers"] });
      const a = document.createElement("a");
      a.href = download_url;
      a.download = transfer.file_name;
      a.style.display = "none";
      document.body.appendChild(a);
      a.click();
      a.remove();
      message.success("已开始下载，请在浏览器下载中查看进度");
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "下载失败，请稍后重试"),
  });

  const cancel = useMutation({
    mutationFn: cancelTransfer,
    onSuccess: () => {
      message.success("已请求取消");
      void qc.invalidateQueries({ queryKey: ["transfer"] });
      void qc.invalidateQueries({ queryKey: ["transfers"] });
    },
    onError: (err) => message.error(err instanceof ApiError ? err.message : "取消失败"),
  });

  const openHistory = (direction: "upload" | "download") => {
    setHistoryKeywordInput("");
    setHistoryKeyword("");
    setHistoryStatus(undefined);
    setHistoryRange("all");
    setHistoryDirection(direction);
    setHistoryPage(1);
    setActiveTab("history");
  };

  const doUpload = (values: UploadForm) => {
    if (!file) {
      message.error("请选择文件");
      return;
    }
    if (file.size === 0) {
      message.error("不能上传空文件");
      return;
    }
    const fd = new FormData();
    fd.append("file", file);
    fd.append("host_ids", JSON.stringify(values.host_ids));
    fd.append("remote_dir", values.remote_dir);
    if (values.remote_name) fd.append("remote_name", values.remote_name);
    fd.append("mode", values.mode);
    fd.append("overwrite", values.overwrite);
    fd.append("create_parents", String(values.create_parents));
    setUploadProgress({ loaded: 0, total: file.size });
    upload.mutate(fd);
  };

  const uploadTab = canOperate ? (
    <div className="page-split-mobile" style={{ display: "flex", gap: 16, alignItems: "flex-start", flexWrap: "wrap" }}>
      <Card title="新建分发" style={{ flex: "1 1 560px", minWidth: 0 }}>
        <Form<UploadForm>
          form={form}
          layout="vertical"
          initialValues={{ mode: "0644", overwrite: "overwrite", create_parents: true }}
          onFinish={doUpload}
        >
          <Form.Item label="文件">
            <Upload.Dragger
              showUploadList={false}
              beforeUpload={(f) => {
                if (f.size === 0) {
                  message.error("不能上传空文件");
                  setFile(null);
                  return Upload.LIST_IGNORE;
                }
                setFile(f);
                return false;
              }}
              onRemove={() => setFile(null)}
              maxCount={1}
            >
              <p className="ant-upload-drag-icon" style={{ marginBottom: 8 }}>
                <InboxOutlined style={{ color: "#1677ff", fontSize: 32 }} />
              </p>
              <p style={{ margin: 0 }}>点击或拖拽文件到此处</p>
              <p style={{ margin: "4px 0 0", color: "var(--app-text-secondary)", fontSize: 12 }}>
                选择文件后可配置分发目标和远端路径
              </p>
              {file && (
                <Tag color="blue" style={{ marginTop: 10 }}>
                  {file.name} · {bytes(file.size)}
                </Tag>
              )}
            </Upload.Dragger>
          </Form.Item>

          <Form.Item name="host_ids" label="目标主机" rules={[{ required: true, message: "请选择主机" }]}>
            <Select
              mode="multiple"
              optionFilterProp="label"
              placeholder="选择一台或多台主机"
              options={hosts.map((h) => ({ value: h.id, label: `${h.name} (${h.address})` }))}
            />
          </Form.Item>

          <Row gutter={16}>
            <Col xs={24} md={12}>
              <Form.Item
                name="remote_dir"
                label="远端目录"
                rules={[
                  { required: true, message: "请输入远端目录" },
                  { pattern: /^\//, message: "远端目录必须是绝对路径，如 /tmp" },
                ]}
              >
                <Input placeholder="/tmp" />
              </Form.Item>
            </Col>
            <Col xs={24} md={12}>
              <Form.Item
                name="remote_name"
                label="远端文件名"
                rules={[
                  {
                    validator: (_, value: string | undefined) =>
                      !value || (!value.includes("/") && !value.includes("\\"))
                        ? Promise.resolve()
                        : Promise.reject(new Error("文件名不能包含斜杠")),
                  },
                ]}
              >
                <Input placeholder="默认使用原文件名" />
              </Form.Item>
            </Col>
            <Col xs={24} sm={8}>
              <Form.Item
                name="mode"
                label="权限"
                rules={[
                  { required: true, message: "请输入权限" },
                  { pattern: /^[0-7]{3,4}$/, message: "请输入 3-4 位八进制，如 0644" },
                ]}
              >
                <Input placeholder="0644" />
              </Form.Item>
            </Col>
            <Col xs={24} sm={8}>
              <Form.Item name="overwrite" label="覆盖策略">
                <Select
                  options={[
                    { value: "overwrite", label: "覆盖" },
                    { value: "fail_if_exists", label: "已存在则失败" },
                  ]}
                />
              </Form.Item>
            </Col>
            <Col xs={24} sm={8}>
              <Form.Item name="create_parents" label="自动创建目录" valuePropName="checked">
                <Switch />
              </Form.Item>
            </Col>
          </Row>

          {upload.isPending && uploadProgress && (
            <div style={{ marginBottom: 12 }}>
              <div
                style={{
                  display: "flex",
                  justifyContent: "space-between",
                  gap: 8,
                  marginBottom: 4,
                  fontSize: 12,
                  color: "var(--app-text-secondary)",
                }}
              >
                <span>正在上传文件</span>
                <span>
                  {bytes(uploadProgress.loaded)} / {bytes(uploadProgress.total || file?.size || 0)}
                </span>
              </div>
              <Progress
                percent={
                  uploadProgress.total > 0
                    ? Math.min(100, Math.round((uploadProgress.loaded / uploadProgress.total) * 100))
                    : 0
                }
                status="active"
                size="small"
              />
            </div>
          )}

          <div style={{ display: "flex", justifyContent: "flex-end" }}>
            <Button type="primary" htmlType="submit" loading={upload.isPending}>
              {upload.isPending ? "上传中" : "开始分发"}
            </Button>
          </div>
        </Form>
      </Card>

      <div style={{ flex: "0 0 380px", maxWidth: "100%", minWidth: 0 }}>
        {uploadDetailID &&
          (uploadDetail ? (
            <TransferDetailCard
              detail={uploadDetail}
              cancelling={cancel.isPending}
              onCancel={() => cancel.mutate(uploadDetail.transfer.id)}
            />
          ) : (
            <Card title="传输详情" loading style={{ marginBottom: 16 }} />
          ))}
        <Card
          title="最近分发"
          extra={
            <Button type="link" size="small" onClick={() => openHistory("upload")}>
              全部
            </Button>
          }
        >
          <RecentTransfers
            items={recentUploads}
            loading={!recentUploadsPage}
            selectedID={uploadDetailID}
            onSelect={(item) => setUploadDetailID(item.id)}
            emptyText="暂无分发记录"
          />
        </Card>
      </div>
    </div>
  ) : (
    <Card>
      <Empty description="无操作权限" />
    </Card>
  );

  const downloadTab = canOperate ? (
    <div className="page-split-mobile" style={{ display: "flex", gap: 16, alignItems: "flex-start", flexWrap: "wrap" }}>
      <Card title="从主机下载" style={{ flex: "1 1 560px", minWidth: 0 }}>
        <Typography.Paragraph type="secondary" style={{ marginBottom: 20 }}>
          从一台主机下载文件到本地，单文件上限由服务端配置；文件由浏览器直接下载并显示进度，每次下载都会记录传输历史。
        </Typography.Paragraph>
        <Form layout="vertical" style={{ maxWidth: 560 }}>
          <Form.Item label="主机">
            <Select
              showSearch
              optionFilterProp="label"
              placeholder="选择主机"
              style={{ width: "100%" }}
              value={downloadHost}
              onChange={setDownloadHost}
              options={hosts.map((h) => ({ value: h.id, label: `${h.name} (${h.address})` }))}
            />
          </Form.Item>
          <Form.Item
            label="远端文件路径"
            validateStatus={downloadPath && !downloadPath.trim().startsWith("/") ? "error" : undefined}
            help={downloadPath && !downloadPath.trim().startsWith("/") ? "路径必须是绝对路径" : undefined}
          >
            <Input
              placeholder="/var/log/nginx/access.log"
              value={downloadPath}
              onChange={(e) => setDownloadPath(e.target.value)}
            />
          </Form.Item>
          <div style={{ display: "flex", justifyContent: "flex-end" }}>
            <Button
              type="primary"
              loading={download.isPending}
              disabled={!downloadHost || !downloadPath.trim().startsWith("/")}
              onClick={() => download.mutate()}
            >
              下载文件
            </Button>
          </div>
        </Form>
      </Card>

      <div style={{ flex: "0 0 380px", maxWidth: "100%", minWidth: 0 }}>
        {downloadDetailID &&
          (downloadDetail ? (
            <TransferDetailCard
              detail={downloadDetail}
              cancelling={cancel.isPending}
              onCancel={() => cancel.mutate(downloadDetail.transfer.id)}
            />
          ) : (
            <Card title="传输详情" loading style={{ marginBottom: 16 }} />
          ))}
        <Card
          title="最近下载"
          extra={
            <Button type="link" size="small" onClick={() => openHistory("download")}>
              全部
            </Button>
          }
        >
          <RecentTransfers
            items={recentDownloads}
            loading={!recentDownloadsPage}
            selectedID={downloadDetailID}
            onSelect={(item) => setDownloadDetailID(item.id)}
            emptyText="暂无下载记录"
          />
        </Card>
      </div>
    </div>
  ) : (
    <Card>
      <Empty description="无操作权限" />
    </Card>
  );

  const resetHistoryPage = () => setHistoryPage(1);

  const historyTab = (
    <Card>
      <Space wrap style={{ marginBottom: 16 }}>
        <Input.Search
          allowClear
          placeholder="文件 / 路径 / 主机 / 操作人"
          style={{ width: 260 }}
          value={historyKeywordInput}
          onChange={(event) => {
            setHistoryKeywordInput(event.target.value);
            if (!event.target.value) {
              setHistoryKeyword("");
              resetHistoryPage();
            }
          }}
          onSearch={(value) => {
            setHistoryKeyword(value.trim());
            resetHistoryPage();
          }}
        />
        <Select
          allowClear
          placeholder="方向"
          style={{ width: 110 }}
          value={historyDirection}
          onChange={(value) => {
            setHistoryDirection(value);
            resetHistoryPage();
          }}
          options={[
            { value: "upload", label: "分发" },
            { value: "download", label: "下载" },
          ]}
        />
        <Select
          allowClear
          placeholder="状态"
          style={{ width: 130 }}
          value={historyStatus}
          onChange={(value) => {
            setHistoryStatus(value);
            resetHistoryPage();
          }}
          options={[
            { value: "queued", label: "排队中" },
            { value: "running", label: "进行中" },
            { value: "success", label: "成功" },
            { value: "partial", label: "部分成功" },
            { value: "failed", label: "失败" },
            { value: "cancelled", label: "已取消" },
          ]}
        />
        <Select
          style={{ width: 130 }}
          value={historyRange}
          onChange={(value) => {
            setHistoryRange(value);
            resetHistoryPage();
          }}
          options={[
            { value: "all", label: "全部时间" },
            { value: "24", label: "近 24 小时" },
            { value: "168", label: "近 7 天" },
            { value: "720", label: "近 30 天" },
          ]}
        />
      </Space>
      <Table<Transfer>
        rowKey="id"
        dataSource={historyData?.items ?? []}
        size="small"
        loading={historyLoading}
        pagination={{
          current: historyPage,
          pageSize: 20,
          total: historyData?.total ?? 0,
          showSizeChanger: false,
          showTotal: (total) => `共 ${total} 条`,
          onChange: setHistoryPage,
        }}
        scroll={{ x: 1100 }}
        locale={{ emptyText: "没有匹配的传输记录" }}
        columns={[
          { title: "文件", dataIndex: "file_name", ellipsis: true },
          {
            title: "远端路径",
            dataIndex: "remote_path",
            width: 300,
            ellipsis: true,
            render: (v: string) => v || "—",
          },
          {
            title: "方向",
            dataIndex: "direction",
            width: 90,
            render: (v: string) => <Tag>{v === "upload" ? "分发" : "下载"}</Tag>,
          },
          {
            title: "状态",
            dataIndex: "status",
            width: 110,
            render: (v: string) => <Tag color={statusColor[v] ?? "default"}>{statusLabel[v] ?? v}</Tag>,
          },
          { title: "大小", dataIndex: "size_bytes", width: 100, render: (v: number) => bytes(v) },
          { title: "主机数", dataIndex: "target_total", width: 90 },
          {
            title: "操作人",
            width: 160,
            render: (_, r) => r.created_by_name || r.created_by || "—",
          },
          {
            title: "时间",
            dataIndex: "created_at",
            width: 170,
            render: (v: number) => dayjs(v).format("YYYY-MM-DD HH:mm:ss"),
          },
        ]}
      />
    </Card>
  );

  return (
    <div>
      <PageHeader title="文件分发" subtitle="上传文件到多台主机，或从主机下载文件" />
      <Tabs
        activeKey={activeTab}
        onChange={setActiveTab}
        items={[
          {
            key: "upload",
            label: (
              <Space size={6}>
                <UploadOutlined />
                上传分发
              </Space>
            ),
            children: uploadTab,
          },
          {
            key: "download",
            label: (
              <Space size={6}>
                <DownloadOutlined />
                从主机下载
              </Space>
            ),
            children: downloadTab,
          },
          {
            key: "history",
            label: (
              <Space size={6}>
                <HistoryOutlined />
                传输历史
              </Space>
            ),
            children: historyTab,
          },
        ]}
      />
    </div>
  );
}
