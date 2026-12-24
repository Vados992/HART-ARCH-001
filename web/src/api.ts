export type Notice = {cursor:string; case_id:string; event:string; at:string};
export type Attachment = {id:string;media_type:string;size_bytes:number;created_at:string};
export type Me = { subject: string; user_id: string; tenant_id: string; roles: string[]; scopes: string[] };
export type Profile = { id: string; display_name: string; preferred_language: string; [key: string]: unknown };
export type CaseChange = { priority?:string; follow_up_at?:string; outcome?:string; result_note?:string; reason?:string };
export type SupportCase = {
  due_at:string; priority:string; follow_up_at?:string; needs_alternative:boolean;
  outcome?:string; result_note?:string; id: string; title: string; description: string; category: string; status: string; created_by: string; created_at: string; updated_at: string; assigned_to?: string | null };
export type RecoveryPlan = { id: string; status: string; goals: string[]; created_at: string; updated_at: string };
export type SocialApplication = { id: string; service_code: string; status: string; created_at: string; updated_at: string };
export type LegalMatter = { id: string; matter_code: string; status: string; created_at: string; updated_at: string };
export type EmploymentOpportunity = { id: string; title: string; description: string };
export type EmploymentApplication = { id: string; opportunity_id: string; opportunity_title: string; status: string; consent_version: string; consented_at: string };
export type PartnerOrganization = { id: string; name: string; service_types: string[] };
export type PartnerReferral = { id: string; organization_id: string; organization_name: string; service_type: string; status: string; consent_version: string; consented_at: string };
export type Consent = { version: string; text: string; disclosure: string };
export type Collection<T> = { items: T[]; [key: string]: unknown };

const base = (import.meta.env.VITE_HART_API_URL as string | undefined)?.replace(/\/$/, "");
export async function apiRequest<T>(path: string, token: string, init: RequestInit = {}): Promise<T> {
  if (!base) throw new Error("HART API URL is not configured");
  const response = await fetch(`${base}${path}`, {
    ...init, cache:"no-store", redirect:"error",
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
    throw new Error(`${code} (HTTP ${response.status})`);
  }
  return payload as T;
}

const json = (method: string, body: unknown): RequestInit => ({ method, body: JSON.stringify(body) });
const items = async <T>(path: string, token: string) => (await apiRequest<Collection<T>>(path, token)).items;

export const hartApi = {
  me: (token: string) => apiRequest<Me>("/v1/me", token),
  profile: (token: string) => apiRequest<Profile>("/v1/profile", token),
  updateProfile: (token: string, input: { display_name: string; preferred_language: string }) =>
    apiRequest<Profile>("/v1/profile", token, json("PUT", input)),

  notifications:(token:string)=>items<Notice>("/v1/notifications",token),
  documents:(token:string,id:string)=>items<Attachment>(`/v1/cases/${id}/documents`,token),
  upload:(token:string,id:string,file:File)=>apiRequest<{id:string}>(`/v1/cases/${id}/documents`,token,{method:"POST",headers:{"Content-Type":file.type},body:file}),
  download:async(token:string,doc:Attachment)=>{
    if(!base) throw new Error("HART API URL is not configured");
    const res=await fetch(`${base}/v1/documents/${doc.id}`,{headers:{Authorization:`Bearer ${token}`},cache:"no-store",redirect:"error"});
    if(!res.ok)throw new Error("Документ недоступний");
    const url=URL.createObjectURL(await res.blob());
    const a=document.createElement("a");
    a.href=url;
    a.download=doc.id+({"application/pdf":".pdf","image/jpeg":".jpg","image/png":".png"}[doc.media_type]||".bin");
    a.click();
    setTimeout(()=>URL.revokeObjectURL(url),10000);
  },
  history: (token:string,id:string) => apiRequest<{events:Array<{reason:string;at:string}>}>(`/v1/cases/${id}`,token),
  cases: (token: string) => items<SupportCase>("/v1/cases", token),
  createCase: (token: string, key: string, input: { title: string; description: string; category: string }) =>
    apiRequest<SupportCase>("/v1/cases", token, {method: "POST",headers: {"Idempotency-Key": key},body:JSON.stringify(input)}),
  assignCase: (token: string, id: string, user_id: string, relationship: string) =>
    apiRequest<{ case_id: string; user_id: string; relationship: string }>(`/v1/cases/${id}/assign`, token, json("POST", { user_id, relationship })),
  updateCaseStatus: (token: string, id: string, status: string, details:CaseChange={}) =>
    apiRequest<SupportCase>(`/v1/cases/${id}/status`, token, json("PATCH", { status, ...details })),

  recoveryPlans: (token: string) => items<RecoveryPlan>("/v1/recovery/plans", token),
  createRecoveryPlan: (token: string, goals: string[]) => apiRequest<RecoveryPlan>("/v1/recovery/plans", token, json("POST", { goals })),
  updateRecoveryPlan: (token: string, id: string, status: string) => apiRequest<RecoveryPlan>(`/v1/recovery/plans/${id}`, token, json("PATCH", { status })),
  assignedRecoveryPlans: (token: string) => items<RecoveryPlan>("/v1/recovery/assigned", token),
  reviewRecoveryPlan: (token: string, id: string, status: string) => apiRequest<RecoveryPlan>(`/v1/recovery/assigned/${id}/status`, token, json("PATCH", { status })),

  socialApplications: (token: string) => items<SocialApplication>("/v1/social/applications", token),
  createSocialApplication: (token: string, service_code: string) => apiRequest<SocialApplication>("/v1/social/applications", token, json("POST", { service_code })),
  withdrawSocialApplication: (token: string, id: string) => apiRequest<SocialApplication>(`/v1/social/applications/${id}`, token, json("PATCH", { status: "withdrawn" })),
  assignedSocialApplications: (token: string) => items<SocialApplication>("/v1/social/assigned", token),
  reviewSocialApplication: (token: string, id: string, status: string) => apiRequest<SocialApplication>(`/v1/social/assigned/${id}/status`, token, json("PATCH", { status })),

  legalMatters: (token: string) => items<LegalMatter>("/v1/legal/matters", token),
  createLegalMatter: (token: string, matter_code: string) => apiRequest<LegalMatter>("/v1/legal/matters", token, json("POST", { matter_code })),
  updateLegalMatter: (token: string, id: string, status: string) => apiRequest<LegalMatter>(`/v1/legal/matters/${id}`, token, json("PATCH", { status })),
  assignedLegalMatters: (token: string) => items<LegalMatter>("/v1/legal/assigned", token),
  legalAssignmentQueue: (token: string) => items<LegalMatter>("/v1/legal/assignment-queue", token),
  assignLegalMatter: (token: string, id: string, user_id: string) => apiRequest<{ id:string; assigned_to:string; status:string }>(`/v1/legal/matters/${id}/assign`, token, json("POST", { user_id })),

  employmentOpportunities: (token: string) => items<EmploymentOpportunity>("/v1/employment/opportunities", token),
  employmentConsent: (token: string) => apiRequest<Consent>("/v1/employment/consent", token),
  employmentApplications: (token: string) => items<EmploymentApplication>("/v1/employment/applications", token),
  createEmploymentApplication: (token: string, opportunity_id: string, consent_version: string) =>
    apiRequest<{ application: EmploymentApplication; external_delivery: boolean }>("/v1/employment/applications", token, json("POST", { opportunity_id, consent_version, accepted: true })),
  withdrawEmploymentApplication: (token: string, id: string) => apiRequest<EmploymentApplication>(`/v1/employment/applications/${id}`, token, json("PATCH", { status: "withdrawn" })),

  partnerReferralConsent: (token: string) => apiRequest<Consent>("/v1/partners/referral-consent", token),
  partnerOrganizations: (token: string) => items<PartnerOrganization>("/v1/partners/organizations", token),
  partnerReferrals: (token: string) => items<PartnerReferral>("/v1/partners/referrals", token),
  createPartnerReferral: (token: string, organization_id: string, service_type: string, consent_version: string) =>
    apiRequest<{ referral: PartnerReferral; external_delivery: boolean }>("/v1/partners/referrals", token, json("POST", { organization_id, service_type, consent_version, accepted: true })),
  withdrawPartnerReferral: (token: string, id: string) => apiRequest<PartnerReferral>(`/v1/partners/referrals/${id}`, token, json("PATCH", { status: "withdrawn" })),

  analyticsSummary: (token: string) => apiRequest<{items:{date:string;code:string;dimension:Record<string,string>;value:number}[]}>("/v1/analytics/summary", token),
  connectorsStatus: (token: string) => apiRequest<{items:{name:string;configured:boolean;ready:boolean}[]}>("/v1/connectors/status", token)
};
