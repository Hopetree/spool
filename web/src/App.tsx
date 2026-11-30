import { Navigate, RouterProvider, createBrowserRouter } from "react-router-dom";
import AppLayout from "./components/AppLayout";
import ProtectedRoute from "./components/ProtectedRoute";
import Adhoc from "./pages/Adhoc";
import Audit from "./pages/Audit";
import Channels from "./pages/Channels";
import Credentials from "./pages/Credentials";
import EnVars from "./pages/EnVars";
import ExecutionDetail from "./pages/ExecutionDetail";
import Files from "./pages/Files";
import FlowDetail from "./pages/FlowDetail";
import FlowEditor from "./pages/FlowEditor";
import FlowExecutions from "./pages/FlowExecutions";
import Flows from "./pages/Flows";
import Groups from "./pages/Groups";
import Home from "./pages/Home";
import Hosts from "./pages/Hosts";
import Login from "./pages/Login";
import Password from "./pages/Password";
import ScheduleDetail from "./pages/ScheduleDetail";
import ScheduleEditor from "./pages/ScheduleEditor";
import ScheduleExecutions from "./pages/ScheduleExecutions";
import Schedules from "./pages/Schedules";
import ToolDetail from "./pages/ToolDetail";
import ToolEditor from "./pages/ToolEditor";
import ToolExecutions from "./pages/ToolExecutions";
import ToolVersionCompare from "./pages/ToolVersionCompare";
import Tools from "./pages/Tools";
import Users from "./pages/Users";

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
          { path: "tools/new", element: <ToolEditor /> },
          { path: "tools/:id/edit", element: <ToolEditor /> },
          { path: "tools/:id/versions/compare", element: <ToolVersionCompare /> },
          { path: "tools/:id", element: <ToolDetail /> },
          { path: "flows", element: <Flows /> },
          { path: "flows/executions", element: <FlowExecutions /> },
          { path: "flows/new", element: <FlowEditor /> },
          { path: "flows/:id/edit", element: <FlowEditor /> },
          { path: "flows/:id", element: <FlowDetail /> },
          { path: "executions", element: <Navigate to="/tools/executions" replace /> },
          { path: "executions/:id", element: <ExecutionDetail /> },
          { path: "schedules", element: <Schedules /> },
          { path: "schedules/executions", element: <ScheduleExecutions /> },
          { path: "schedules/new", element: <ScheduleEditor /> },
          { path: "schedules/:id/edit", element: <ScheduleEditor /> },
          { path: "schedules/:id", element: <ScheduleDetail /> },
          { path: "adhoc", element: <Adhoc /> },
          { path: "adhoc/history", element: <Navigate to="/adhoc" replace /> },
          { path: "channels", element: <Channels /> },
          { path: "files", element: <Files /> },
          { path: "envars", element: <EnVars /> },
          { path: "users", element: <Users /> },
          { path: "audit", element: <Audit /> },
          { path: "password", element: <Password /> },
        ],
      },
    ],
  },
  { path: "*", element: <Navigate to="/" replace /> },
]);

export default function App() {
  return <RouterProvider router={router} />;
}
