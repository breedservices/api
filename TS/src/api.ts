let accessToken = "";

export function setAccessToken(tok: string) {
  accessToken = tok;
}

function fail(res: Response, v: any): Error {
  const e = new Error(v?.error || `request failed (${res.status})`) as Error & { status: number };
  e.status = res.status;
  return e;
}

export async function exchange(code: string): Promise<string> {
  const opts: RequestInit = {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ code }),
  };
  let res: Response;
  try {
    res = await fetch("/.proxy/api/token", opts);
  } catch {
    res = await fetch("/api/token", opts);
  }
  const v = await res.json().catch(() => null);
  if (!res.ok || !v?.access_token) throw fail(res, v);
  return v.access_token;
}

export async function apiCall(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<any> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (accessToken) headers.Authorization = `Bearer ${accessToken}`;
  const opts: RequestInit = { method, headers, signal };
  if (body !== undefined) opts.body = JSON.stringify(body);
  let res: Response;
  try {
    res = await fetch("/.proxy" + path, opts);
  } catch (e) {
    if (signal?.aborted) throw e;
    res = await fetch(path, opts);
  }
  const v = await res.json().catch(() => null);
  if (!res.ok || v?.error) throw fail(res, v);
  return v;
}
