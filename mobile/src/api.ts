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

export type EmploymentApplication = {
  id: string;
  opportunity_id: string;
  opportunity_title: string;
  status: string;
  consent_version: string;
  consented_at: string;
  created_at: string;
  updated_at: string;
};

export type EmploymentConsent = {
  version: string;
  text: string;
  disclosure: string;
};

export type PartnerOrganization = {
  id: string;
  name: string;
  service_types: string[];
};

export type PartnerReferral = {
  id: string;
  organization_id: string;
  organization_name: string;
  service_type: string;
  status: string;
  consent_version: string;
  consented_at: string;
  created_at: string;
  updated_at: string;
};

export type PartnerReferralConsent = {
  version: string;
  text: string;
  disclosure: string;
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
  assignCase: (token: string, id: string, userId: string, relationship: string) =>
    request<{ case_id: string; user_id: string; relationship: string }>(`/v1/cases/${id}/assign`, token, { method: "POST", body: JSON.stringify({ user_id: userId, relationship }) }),
  updateCaseStatus: (token: string, id: string, status: string) =>
    request<SupportCase>(`/v1/cases/${id}/status`, token, { method: "PATCH", body: JSON.stringify({ status }) }),
  assignCase: (token: string, id: string, input: { user_id: string; relationship: string }) =>
    request<{ case_id: string; user_id: string; relationship: string }>(`/v1/cases/${id}/assign`, token, { method: "POST", body: JSON.stringify(input) }),
  updateCaseStatus: (token: string, id: string, status: string) =>
    request<SupportCase>(`/v1/cases/${id}/status`, token, { method: "PATCH", body: JSON.stringify({ status }) }),

  recoveryPlans: async (token: string) => (await request<{ items: RecoveryPlan[] }>("/v1/recovery/plans", token)).items,
  assignedRecoveryPlans: async (token: string) => (await request<{ items: RecoveryPlan[] }>("/v1/recovery/assigned", token)).items,
  reviewAssignedRecoveryPlan: (token: string, id: string, status: string) =>
    request<RecoveryPlan>(`/v1/recovery/assigned/${id}/status`, token, { method: "PATCH", body: JSON.stringify({ status }) }),
  createRecoveryPlan: (token: string, goals: string[]) =>
    request<RecoveryPlan>("/v1/recovery/plans", token, { method: "POST", body: JSON.stringify({ goals }) }),
  updateRecoveryPlanStatus: (token: string, id: string, status: string) =>
    request<RecoveryPlan>(`/v1/recovery/plans/${id}`, token, { method: "PATCH", body: JSON.stringify({ status }) }),

  socialApplications: async (token: string) => (await request<{ items: SocialApplication[] }>("/v1/social/applications", token)).items,
  assignedSocialApplications: async (token: string) => (await request<{ items: SocialApplication[] }>("/v1/social/assigned", token)).items,
  createSocialApplication: (token: string, serviceCode: string) =>
    request<SocialApplication>("/v1/social/applications", token, { method: "POST", body: JSON.stringify({ service_code: serviceCode }) }),
  withdrawSocialApplication: (token: string, id: string) =>
    request<SocialApplication>(`/v1/social/applications/${id}`, token, { method: "PATCH", body: JSON.stringify({ status: "withdrawn" }) }),
  assignedSocialApplications: async (token: string) =>
    (await request<{ items: SocialApplication[] }>("/v1/social/assigned", token)).items,
  reviewSocialApplication: (token: string, id: string, status: string) =>
    request<SocialApplication>(`/v1/social/assigned/${id}/status`, token, { method: "PATCH", body: JSON.stringify({ status }) }),
  updateSocialApplicationStatus: (token: string, id: string, status: string) =>
    request<SocialApplication>(`/v1/social/assigned/${id}/status`, token, { method: "PATCH", body: JSON.stringify({ status }) }),

  legalMatters: async (token: string) => (await request<{ items: LegalMatter[] }>("/v1/legal/matters", token)).items,
  assignedLegalMatters: async (token: string) => (await request<{ items: LegalMatter[] }>("/v1/legal/assigned", token)).items,
  legalAssignmentQueue: async (token: string) => (await request<{ items: LegalMatter[] }>("/v1/legal/assignment-queue", token)).items,
  assignLegalMatter: (token: string, id: string, userID: string) =>
    request<{ matter_id: string; user_id: string }>(`/v1/legal/matters/${id}/assign`, token, { method: "POST", body: JSON.stringify({ user_id: userID }) }),
  assignLegalMatter: (token: string, id: string, userId: string) =>
    request<{ matter_id: string; user_id: string; relationship: string }>(`/v1/legal/matters/${id}/assign`, token, { method: "POST", body: JSON.stringify({ user_id: userId }) }),
  assignedLegalMatters: async (token: string) => (await request<{ items: LegalMatter[] }>("/v1/legal/assigned", token)).items,
  createLegalMatter: (token: string, matterCode: string) =>
    request<LegalMatter>("/v1/legal/matters", token, { method: "POST", body: JSON.stringify({ matter_code: matterCode }) }),
  updateLegalMatterStatus: (token: string, id: string, status: string) =>
    request<LegalMatter>(`/v1/legal/matters/${id}`, token, { method: "PATCH", body: JSON.stringify({ status }) }),

  employmentOpportunities: async (token: string) =>
    (await request<{ items: EmploymentOpportunity[] }>("/v1/employment/opportunities", token)).items,
  employmentConsent: (token: string) => request<EmploymentConsent>("/v1/employment/consent", token),
  employmentApplications: async (token: string) =>
    (await request<{ items: EmploymentApplication[] }>("/v1/employment/applications", token)).items,
  createEmploymentApplication: (token: string, input: { opportunity_id: string; consent_version: string; accepted: boolean }) =>
    request<{ application: EmploymentApplication; external_delivery: boolean }>("/v1/employment/applications", token, { method: "POST", body: JSON.stringify(input) }),
  withdrawEmploymentApplication: (token: string, id: string) =>
    request<EmploymentApplication>(`/v1/employment/applications/${id}`, token, { method: "PATCH", body: JSON.stringify({ status: "withdrawn" }) }),

  partnerReferralConsent: (token: string) =>
    request<PartnerReferralConsent>("/v1/partners/referral-consent", token),
  partnerOrganizations: async (token: string, serviceType?: string) => {
    const query = serviceType ? `?service_type=${encodeURIComponent(serviceType)}` : "";
    return (await request<{ items: PartnerOrganization[] }>(`/v1/partners/organizations${query}`, token)).items;
  },
  partnerReferrals: async (token: string) =>
    (await request<{ items: PartnerReferral[] }>("/v1/partners/referrals", token)).items,
  createPartnerReferral: (token: string, input: { organization_id: string; service_type: string; consent_version: string; accepted: boolean }) =>
    request<{ referral: PartnerReferral; external_delivery: boolean }>("/v1/partners/referrals", token, { method: "POST", body: JSON.stringify(input) }),
  withdrawPartnerReferral: (token: string, id: string) =>
    request<PartnerReferral>(`/v1/partners/referrals/${id}`, token, { method: "PATCH", body: JSON.stringify({ status: "withdrawn" }) })
};
