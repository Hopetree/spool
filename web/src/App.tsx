import { lazy, Suspense, type ComponentType } from "react";
import { Spin } from "antd";
import { Navigate, RouterProvider, createBrowserRouter } from "react-router-dom";
import ProtectedRoute from "./components/ProtectedRoute";
import RoleRoute from "./components/RoleRoute";

function PageLoading() {
  return (
    <div style={{ display: "flex", justifyContent: "center", padding: 48 }}>
      <Spin />
    </div>
  );
}

function lazyPage(loader: () => Promise<{ default: ComponentType }>) {
  const Page = lazy(loader);
  return function LazyPage() {
    return (
      <Suspense fallback={<PageLoading />}>
        <Page />
      </Suspense>
    );
  };
}

const AppLayout = lazyPage(() => import("./components/AppLayout"));
const Adhoc = lazyPage(() => import("./pages/Adhoc"));
const Audit = lazyPage(() => import("./pages/Audit"));
const Channels = lazyPage(() => import("./pages/Channels"));
const Credentials = lazyPage(() => import("./pages/Credentials"));
const EnVars = lazyPage(() => import("./pages/EnVars"));
const ExecutionDetail = lazyPage(() => import("./pages/ExecutionDetail"));
const Files = lazyPage(() => import("./pages/Files"));
const FlowDetail = lazyPage(() => import("./pages/FlowDetail"));
const FlowEditor = lazyPage(() => import("./pages/FlowEditor"));
const FlowExecutions = lazyPage(() => import("./pages/FlowExecutions"));
const Flows = lazyPage(() => import("./pages/Flows"));
const Groups = lazyPage(() => import("./pages/Groups"));
const Home = lazyPage(() => import("./pages/Home"));
const Hosts = lazyPage(() => import("./pages/Hosts"));
const Login = lazyPage(() => import("./pages/Login"));
const Mcp = lazyPage(() => import("./pages/Mcp"));
const McpFeedback = lazyPage(() => import("./pages/McpFeedback"));
const Password = lazyPage(() => import("./pages/Password"));
const Profile = lazyPage(() => import("./pages/Profile"));
const ScheduleDetail = lazyPage(() => import("./pages/ScheduleDetail"));
const ScheduleEditor = lazyPage(() => import("./pages/ScheduleEditor"));
const ScheduleExecutions = lazyPage(() => import("./pages/ScheduleExecutions"));
const Schedules = lazyPage(() => import("./pages/Schedules"));
const ToolCompare = lazyPage(() => import("./pages/ToolCompare"));
const ToolDetail = lazyPage(() => import("./pages/ToolDetail"));
const ToolEditor = lazyPage(() => import("./pages/ToolEditor"));
const ToolExecutions = lazyPage(() => import("./pages/ToolExecutions"));
const ToolVersionCompare = lazyPage(() => import("./pages/ToolVersionCompare"));
const Tools = lazyPage(() => import("./pages/Tools"));
const Users = lazyPage(() => import("./pages/Users"));

const router = createBrowserRouter([
  { path: "/login", element: <Login /> },
  {
    element: <ProtectedRoute />,
    children: [
      {
        element: <AppLayout />,
        children: [
          { index: true, element: <Home /> },
          { path: "hosts", element: <Hosts /> },
          { path: "hosts/groups", element: <Groups /> },
          { path: "credentials", element: <Credentials /> },
          { path: "tools", element: <Tools /> },
          { path: "tools/executions", element: <ToolExecutions /> },
          { path: "tools/new", element: <RoleRoute roles={["admin", "operator"]}><ToolEditor /></RoleRoute> },
          { path: "tools/:id/edit", element: <RoleRoute roles={["admin", "operator"]}><ToolEditor /></RoleRoute> },
          { path: "tools/:id/compare", element: <ToolCompare /> },
          { path: "tools/:id/versions/compare", element: <ToolVersionCompare /> },
          { path: "tools/:id", element: <ToolDetail /> },
          { path: "flows", element: <Flows /> },
          { path: "flows/executions", element: <FlowExecutions /> },
          { path: "flows/new", element: <RoleRoute roles={["admin", "operator"]}><FlowEditor /></RoleRoute> },
          { path: "flows/:id/edit", element: <RoleRoute roles={["admin", "operator"]}><FlowEditor /></RoleRoute> },
          { path: "flows/:id", element: <FlowDetail /> },
          { path: "executions/:id", element: <ExecutionDetail /> },
          { path: "schedules", element: <Schedules /> },
          { path: "schedules/executions", element: <ScheduleExecutions /> },
          { path: "schedules/new", element: <RoleRoute roles={["admin", "operator"]}><ScheduleEditor /></RoleRoute> },
          { path: "schedules/:id/edit", element: <RoleRoute roles={["admin", "operator"]}><ScheduleEditor /></RoleRoute> },
          { path: "schedules/:id", element: <ScheduleDetail /> },
          { path: "adhoc", element: <RoleRoute roles={["admin", "operator"]}><Adhoc /></RoleRoute> },
          { path: "channels", element: <RoleRoute roles={["admin"]}><Channels /></RoleRoute> },
          { path: "files", element: <Files /> },
          { path: "envars", element: <RoleRoute roles={["admin"]}><EnVars /></RoleRoute> },
          { path: "mcp", element: <RoleRoute roles={["admin"]}><Mcp /></RoleRoute> },
          { path: "mcp/feedback", element: <RoleRoute roles={["admin"]}><McpFeedback /></RoleRoute> },
          { path: "users", element: <RoleRoute roles={["admin"]}><Users /></RoleRoute> },
          { path: "audit", element: <RoleRoute roles={["admin"]}><Audit /></RoleRoute> },
          { path: "password", element: <Password /> },
          { path: "profile", element: <Profile /> },
        ],
      },
    ],
  },
  { path: "*", element: <Navigate to="/" replace /> },
]);

export default function App() {
  return <RouterProvider router={router} />;
}
