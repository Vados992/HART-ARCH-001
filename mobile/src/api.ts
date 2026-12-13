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

export type RecoveryPlan = {
  id: string;
  status: string;
  goals: string[];
  created_at: string;
  updated_at: string;
};

export type SocialApplication = {
  id: string;
  service_code: string;
  status: string;
  created_at: string;
  updated_at: string;
};

export type LegalMatter = {
  id: string;
  matter_code: string;
  status: string;
  created_at: string;
  updated_at: string;
};

export type EmploymentOpportunity = {
  id: string;
  title: string;
  description: string;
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
    request<SupportCase>("/v1/cases", token, { method: "POST", body: JSON.stringify(input) }),

  recoveryPlans: async (token: string) => (await request<{ items: RecoveryPlan[] }>("/v1/recovery/plans", token)).items,
  createRecoveryPlan: (token: string, goals: string[]) =>
    request<RecoveryPlan>("/v1/recovery/plans", token, { method: "POST", body: JSON.stringify({ goals }) }),
  updateRecoveryPlanStatus: (token: string, id: string, status: string) =>
    request<RecoveryPlan>(`/v1/recovery/plans/${id}`, token, { method: "PATCH", body: JSON.stringify({ status }) }),

  socialApplications: async (token: string) => (await request<{ items: SocialApplication[] }>("/v1/social/applications", token)).items,
  createSocialApplication: (token: string, serviceCode: string) =>
    request<SocialApplication>("/v1/social/applications", token, { method: "POST", body: JSON.stringify({ service_code: serviceCode }) }),
  withdrawSocialApplication: (token: string, id: string) =>
    request<SocialApplication>(`/v1/social/applications/${id}`, token, { method: "PATCH", body: JSON.stringify({ status: "withdrawn" }) }),

  legalMatters: async (token: string) => (await request<{ items: LegalMatter[] }>("/v1/legal/matters", token)).items,
  createLegalMatter: (token: string, matterCode: string) =>
    request<LegalMatter>("/v1/legal/matters", token, { method: "POST", body: JSON.stringify({ matter_code: matterCode }) }),
  updateLegalMatterStatus: (token: string, id: string, status: string) =>
    request<LegalMatter>(`/v1/legal/matters/${id}`, token, { method: "PATCH", body: JSON.stringify({ status }) }),

  employmentOpportunities: async (token: string) =>
    (await request<{ items: EmploymentOpportunity[] }>("/v1/employment/opportunities", token)).items
};
