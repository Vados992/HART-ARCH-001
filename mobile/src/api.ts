export type Me = {
  subject: string;
  user_id: string;
  tenant_id: string;
  roles: string[];
  scopes: string[];
};

export type SupportCase = {
  id: string;
  title: string;
  description: string;
  category: string;
  status: string;
  created_at: string;
  updated_at: string;
};

const API_URL = (process.env.EXPO_PUBLIC_HART_API_URL ?? "").replace(/\/$/, "");

async function request<T>(path: string, token: string, init: RequestInit = {}): Promise<T> {
  if (!API_URL) throw new Error("HART API URL is not configured");
  const response = await fetch(`${API_URL}${path}`, {
    ...init,
    headers: {
      Accept: "application/json",
      Authorization: `Bearer ${token}`,
      ...(init.body ? { "Content-Type": "application/json" } : {}),
      ...init.headers
    }
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    const code = typeof payload.error === "string" ? payload.error : "request_failed";
    throw new Error(code);
  }
  return payload as T;
}

export const hartApi = {
  me: (token: string) => request<Me>("/v1/me", token),
  cases: async (token: string) => (await request<{ items: SupportCase[] }>("/v1/cases", token)).items,
  createCase: (token: string, input: { title: string; description: string; category: string }) =>
    request<SupportCase>("/v1/cases", token, { method: "POST", body: JSON.stringify(input) })
};
