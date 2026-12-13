import React from "react";
import ReactDOM from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { App as AntApp, ConfigProvider, theme as antdTheme } from "antd";
import zhCN from "antd/locale/zh_CN";
import dayjs from "dayjs";
import relativeTime from "dayjs/plugin/relativeTime";
import "dayjs/locale/zh-cn";
import App from "./App";
import { queryClient } from "./queryClient";
import { useThemeStore } from "./stores/theme";
import "./index.css";

dayjs.extend(relativeTime);
dayjs.locale("zh-cn");

// Guard against pathological URLs hitting the client router (react-router ReDoS).
if (window.location.pathname.length > 2048) {
  window.history.replaceState(null, "", "/");
}

function Root() {
  const mode = useThemeStore((state) => state.theme);
  const dark = mode === "dark";
  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        algorithm: dark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
        token: {
          colorPrimary: "#1677ff",
          colorBgLayout: dark ? "#0b1120" : "#f0f2f5",
          ...(dark
            ? {
                colorBgContainer: "#111827",
                colorBgElevated: "#172033",
                colorBorder: "#263244",
                colorBorderSecondary: "#1f2937",
                colorText: "#e2e8f0",
                colorTextSecondary: "#94a3b8",
              }
            : {}),
        },
        components: {
          Layout: { bodyBg: dark ? "#0b1120" : "#f0f2f5" },
          Table: { headerBg: dark ? "#162033" : "#fafafa" },
        },
      }}
      button={{ autoInsertSpace: false }}
    >
      <AntApp>
        <QueryClientProvider client={queryClient}>
          <App />
        </QueryClientProvider>
      </AntApp>
    </ConfigProvider>
  );
}

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <Root />
  </React.StrictMode>,
);
