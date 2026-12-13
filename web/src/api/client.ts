export class ApiError extends Error {
  status: number;
  code: string;
  details?: unknown;

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export async function parseApiError(res: Response): Promise<ApiError> {
  try {
    const body = await res.json();
    return new ApiError(
      res.status,
      body.code ?? `http_${res.status}`,
      body.message ?? `请求失败 (${res.status})`,
      body.details,
    );
  } catch {
    const fallback = res.status === 413 ? "文件过大，超出服务器限制" : `请求失败 (${res.status})`;
    return new ApiError(res.status, `http_${res.status}`, fallback);
  }
}

export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const signal = typeof AbortSignal.timeout === "function" ? AbortSignal.timeout(30000) : undefined;
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, {
      method,
      credentials: "same-origin",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch {
    throw new ApiError(0, "network_error", "请求超时或网络不可用");
  }
  if (res.status === 401 && path !== "/auth/login" && typeof window !== "undefined") {
    window.dispatchEvent(new Event("spool:unauthorized"));
  }
  if (!res.ok) {
    throw await parseApiError(res);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}
