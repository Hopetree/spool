import { useEffect, useState, type ReactNode } from "react";
import {
  ApiOutlined,
  ApartmentOutlined,
  BellOutlined,
  ClockCircleOutlined,
  ClusterOutlined,
  CodeOutlined,
  DownOutlined,
  FileSearchOutlined,
  FolderOpenOutlined,
  HistoryOutlined,
  HomeOutlined,
  IdcardOutlined,
  KeyOutlined,
  LockOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuOutlined,
  MessageOutlined,
  MoonOutlined,
  SettingOutlined,
  SunOutlined,
  TagOutlined,
  TeamOutlined,
  ToolOutlined,
  UserOutlined,
} from "@ant-design/icons";
import { Avatar, Dropdown, Layout, Tooltip } from "antd";
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useLocation, useNavigate } from "react-router-dom";
import { getVersion } from "../api/version";
import { useMobileLayout } from "../hooks/useWideLayout";
import { useAuthStore, type Role } from "../stores/auth";
import { useThemeStore } from "../stores/theme";

const { Sider, Content } = Layout;

interface NavItem {
  to: string;
  label: string;
  icon: ReactNode;
}

interface NavSection {
  key: string;
  label: string;
  items: NavItem[];
}

function selectedKey(pathname: string): string {
  if (pathname === "/") return "/";
  const exact = [
    "/tools/executions",
    "/tools",
    "/flows/executions",
    "/flows",
    "/adhoc",
    "/hosts",
    "/credentials",
    "/schedules/executions",
    "/schedules",
    "/files",
    "/users",
    "/envars",
    "/mcp",
    "/mcp/feedback",
    "/channels",
    "/audit",
    "/password",
  ];
  if (exact.includes(pathname)) return pathname;
  if (pathname.startsWith("/tools")) return "/tools";
  if (pathname.startsWith("/flows")) return "/flows";
  if (pathname.startsWith("/hosts")) return "/hosts";
  if (pathname.startsWith("/adhoc")) return "/adhoc";
  if (pathname.startsWith("/schedules")) return "/schedules";
  return "";
}

const roleLabels: Record<Role, string> = {
  admin: "管理员",
  operator: "操作员",
  viewer: "只读",
};

function NavLink({
  item,
  active,
  collapsed,
}: {
  item: NavItem;
  active: boolean;
  collapsed: boolean;
}) {
  const link = (
    <Link
      to={item.to}
      className={`sidebar-nav-item${active ? " is-active" : ""}`}
      aria-label={item.label}
      aria-current={active ? "page" : undefined}
    >
      <span className="sidebar-nav-icon">{item.icon}</span>
      {!collapsed && <span className="sidebar-nav-label">{item.label}</span>}
    </Link>
  );
  return collapsed ? (
    <Tooltip title={item.label} placement="right">
      {link}
    </Tooltip>
  ) : (
    link
  );
}

export default function AppLayout() {
  const user = useAuthStore((s) => s.user);
  const logout = useAuthStore((s) => s.logout);
  const themeMode = useThemeStore((s) => s.theme);
  const toggleTheme = useThemeStore((s) => s.toggle);
  const navigate = useNavigate();
  const location = useLocation();
  const isAdmin = user?.role === "admin";
  const { data: versionInfo } = useQuery({
    queryKey: ["version"],
    queryFn: getVersion,
    staleTime: Infinity,
  });
  const versionLabel = versionInfo?.version
    ? versionInfo.version === "dev"
      ? "dev"
      : `v${versionInfo.version}`
    : "—";

  const [collapsedState, setCollapsedState] = useState(() => localStorage.getItem("spool.sidebar.collapsed") === "true");
  const mobile = useMobileLayout();
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const collapsed = mobile ? false : collapsedState;
  const current = selectedKey(location.pathname);
  const systemActive = ["/users", "/envars", "/mcp", "/mcp/feedback", "/channels", "/audit"].includes(current);
  const [systemOpen, setSystemOpen] = useState(systemActive);

  useEffect(() => {
    if (systemActive) setSystemOpen(true);
  }, [systemActive]);

  useEffect(() => {
    setMobileNavOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    if (!mobile) setMobileNavOpen(false);
  }, [mobile]);

  useEffect(() => {
    document.body.classList.toggle("mobile-nav-open", mobileNavOpen);
    return () => {
      document.body.classList.remove("mobile-nav-open");
    };
  }, [mobileNavOpen]);

  const toggleSidebar = () => {
    setCollapsedState((value) => {
      const next = !value;
      localStorage.setItem("spool.sidebar.collapsed", String(next));
      return next;
    });
  };

  const homeItem: NavItem = {
    to: "/",
    label: "工作台",
    icon: <HomeOutlined style={{ color: "#60a5fa" }} />,
  };

  const hostItems: NavItem[] = [
    { to: "/hosts", label: "主机列表", icon: <ClusterOutlined style={{ color: "#22d3ee" }} /> },
  ];
  if (isAdmin || user?.role === "operator") {
    hostItems.push({ to: "/credentials", label: "凭据", icon: <KeyOutlined style={{ color: "#fbbf24" }} /> });
  }

  const sections: NavSection[] = [
    { key: "hosts", label: "主机与凭据", items: hostItems },
    {
      key: "tools",
      label: "工具",
      items: [
        { to: "/tools", label: "工具列表", icon: <ToolOutlined style={{ color: "#4ade80" }} /> },
        { to: "/tools/executions", label: "工具历史", icon: <HistoryOutlined style={{ color: "#4ade80" }} /> },
      ],
    },
    {
      key: "flows",
      label: "流程",
      items: [
        { to: "/flows", label: "流程列表", icon: <ApartmentOutlined style={{ color: "#c084fc" }} /> },
        { to: "/flows/executions", label: "流程历史", icon: <HistoryOutlined style={{ color: "#c084fc" }} /> },
      ],
    },
    {
      key: "automation",
      label: "自动化",
      items: [
        { to: "/schedules", label: "定时任务", icon: <ClockCircleOutlined style={{ color: "#fb923c" }} /> },
        { to: "/schedules/executions", label: "任务历史", icon: <HistoryOutlined style={{ color: "#fb923c" }} /> },
        { to: "/adhoc", label: "临时命令", icon: <CodeOutlined style={{ color: "#f472b6" }} /> },
      ],
    },
  ];

  const filesItem: NavItem = {
    to: "/files",
    label: "文件分发",
    icon: <FolderOpenOutlined style={{ color: "#facc15" }} />,
  };

  const systemSection: NavSection = {
    key: "system",
    label: "系统配置",
    items: [
      { to: "/users", label: "用户", icon: <TeamOutlined style={{ color: "#a5b4fc" }} /> },
      { to: "/envars", label: "环境变量", icon: <SettingOutlined style={{ color: "#67e8f9" }} /> },
      { to: "/mcp", label: "MCP 接入", icon: <ApiOutlined style={{ color: "#38bdf8" }} /> },
      { to: "/mcp/feedback", label: "MCP 反馈", icon: <MessageOutlined style={{ color: "#fbbf24" }} /> },
      { to: "/channels", label: "通知渠道", icon: <BellOutlined style={{ color: "#fda4af" }} /> },
      { to: "/audit", label: "审计日志", icon: <FileSearchOutlined style={{ color: "#cbd5e1" }} /> },
    ],
  };

  const renderSection = (section: NavSection, showDivider: boolean) => {
    const isSystem = section.key === "system";
    const open = !isSystem || systemOpen;
    return (
      <div key={section.key} className="sidebar-section">
        {collapsed && showDivider && <div className="sidebar-divider" />}
        {!collapsed &&
          (isSystem ? (
            <button
              type="button"
              className="sidebar-section-toggle"
              aria-expanded={systemOpen}
              onClick={() => setSystemOpen((value) => !value)}
            >
              <span>{section.label}</span>
              <DownOutlined
                className="sidebar-section-chevron"
                style={{ transform: systemOpen ? "rotate(0deg)" : "rotate(-90deg)" }}
              />
            </button>
          ) : (
            <div className="sidebar-section-label">{section.label}</div>
          ))}
        {open && (
          <div className="sidebar-nav-items">
            {section.items.map((item) => (
              <NavLink
                key={item.to}
                item={item}
                active={current === item.to}
                collapsed={collapsed}
              />
            ))}
          </div>
        )}
      </div>
    );
  };

  const brandContent = (
    <>
      <span className="sidebar-brand-mark">S</span>
      {!collapsed && (
        <span className="sidebar-brand-copy">
          <span className="sidebar-brand-name">SPOOL</span>
          <span className="sidebar-brand-subtitle">内网运维平台</span>
        </span>
      )}
    </>
  );

  return (
    <Layout style={{ minHeight: "100vh" }}>
      <Sider
        className={`app-sider${mobileNavOpen ? " mobile-open" : ""}`}
        theme="dark"
        width={220}
        collapsedWidth={64}
        collapsed={collapsed}
        trigger={null}
        style={{ height: "100vh", position: "sticky", top: 0, overflow: "hidden", background: "#111827" }}
      >
        <div className="sidebar-shell">
          <div className="sidebar-header">
            {collapsed ? (
              <Tooltip title="展开菜单" placement="right">
                <button
                  type="button"
                  className="sidebar-brand sidebar-brand-button"
                  aria-label="展开菜单"
                  onClick={toggleSidebar}
                >
                  {brandContent}
                </button>
              </Tooltip>
            ) : (
              <>
                <Link to="/" className="sidebar-brand" aria-label="返回工作台">
                  {brandContent}
                </Link>
                <Tooltip title="收起菜单" placement="right">
                  <button
                    type="button"
                    className="sidebar-collapse"
                    aria-label="收起菜单"
                    onClick={toggleSidebar}
                  >
                    <MenuFoldOutlined />
                  </button>
                </Tooltip>
              </>
            )}
          </div>

          <nav className="sidebar-nav" aria-label="主导航">
            <NavLink item={homeItem} active={current === "/"} collapsed={collapsed} />
            {sections.map((section, index) => renderSection(section, index > 0))}
            {collapsed && <div className="sidebar-divider" />}
            <div className="sidebar-standalone">
              <NavLink item={filesItem} active={current === filesItem.to} collapsed={collapsed} />
            </div>
            {isAdmin && renderSection(systemSection, true)}
          </nav>

          <div className="sidebar-footer">
            <Dropdown
              placement={collapsed ? "top" : "topLeft"}
              trigger={["click"]}
              menu={{
                items: [
                  {
                    key: "theme",
                    icon: themeMode === "dark" ? <SunOutlined /> : <MoonOutlined />,
                    label: themeMode === "dark" ? "切换到亮色主题" : "切换到暗色主题",
                    onClick: toggleTheme,
                  },
                  {
                    key: "version",
                    className: "menu-version",
                    icon: <TagOutlined />,
                    label: `版本 ${versionLabel}`,
                    disabled: true,
                  },
                  { type: "divider" },
                  {
                    key: "profile",
                    icon: <IdcardOutlined />,
                    label: "个人信息",
                    onClick: () => navigate("/profile"),
                  },
                  {
                    key: "password",
                    icon: <LockOutlined />,
                    label: "修改密码",
                    onClick: () => navigate("/password"),
                  },
                  {
                    key: "logout",
                    icon: <LogoutOutlined />,
                    label: "退出登录",
                    onClick: async () => {
                      await logout();
                      navigate("/login", { replace: true });
                    },
                  },
                ],
              }}
            >
              <div
                className="sidebar-user"
                title={collapsed ? `${user?.display_name || user?.username || ""} · ${roleLabels[user?.role ?? "viewer"]}` : undefined}
              >
                <Avatar className="sidebar-avatar" size={30} icon={<UserOutlined />} />
                {!collapsed && (
                  <div className="sidebar-user-copy">
                    <div className="sidebar-user-name">{user?.display_name || user?.username}</div>
                    <div className="sidebar-user-role">{roleLabels[user?.role ?? "viewer"]}</div>
                  </div>
                )}
                {!collapsed && <DownOutlined className="sidebar-user-arrow" />}
              </div>
            </Dropdown>
          </div>
        </div>
      </Sider>
      {mobile && mobileNavOpen && (
        <div className="mobile-nav-backdrop" onClick={() => setMobileNavOpen(false)} />
      )}
      <Layout>
        <div className="mobile-topbar">
          <button
            type="button"
            className="mobile-menu-button"
            aria-label="打开菜单"
            onClick={() => setMobileNavOpen(true)}
          >
            <MenuOutlined />
          </button>
          <span className="mobile-topbar-title">SPOOL</span>
        </div>
        <Content style={{ padding: 16 }}>
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
}
