import {Phone,Visits,Directory,unbind} from "./src/Support";
import {randomUUID} from "expo-crypto";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  AppState, ActivityIndicator, Alert, Button, SafeAreaView, ScrollView, Switch, Text,
  TextInput, View, StyleSheet
} from "react-native";
import * as AuthSession from "expo-auth-session";
import * as SecureStore from "expo-secure-store";
import * as WebBrowser from "expo-web-browser";
import {
  hartApi, Me, SupportCase, RecoveryPlan, SocialApplication,
  LegalMatter, EmploymentOpportunity, EmploymentApplication, EmploymentConsent,
  PartnerOrganization, PartnerReferral, PartnerReferralConsent
} from "./src/api";

WebBrowser.maybeCompleteAuthSession();

const ISSUER = process.env.EXPO_PUBLIC_OIDC_ISSUER ?? "";
const CLIENT_ID = process.env.EXPO_PUBLIC_OIDC_CLIENT_ID ?? "";
const REDIRECT_URI = AuthSession.makeRedirectUri({ scheme: "hart" });
const TOKEN_KEY = "hart.access_token";

const recoveryGoalLabels: Record<string, string> = {
  mobility: "Mobility",
  daily_living: "Daily living",
  education: "Education",
  employment: "Employment",
  housing: "Housing",
  social_connection: "Social connection",
  legal_support: "Legal support",
  benefits_access: "Benefits access",
  community_participation: "Community participation"
};

const socialServiceLabels: Record<string, string> = {
  benefits_navigation: "Benefits navigation",
  housing_support: "Housing support",
  employment_referral: "Employment referral",
  education_referral: "Education referral",
  transport_assistance: "Transport assistance",
  family_support: "Family support"
};

export default function App() {
  const [generation,reset]=React.useReducer((n:number)=>n+1,0);
  // Remove credentials left by older builds. New tokens never go to disk.
  useEffect(()=>{void SecureStore.deleteItemAsync(TOKEN_KEY).catch(()=>Alert.alert("HART","Не вдалося видалити попередній сеанс. Очистьте дані застосунку."))},[]);
  return <Session key={generation} reset={reset}/>;
}

function Session({reset}:{reset:()=>void}) {
  const discovery = AuthSession.useAutoDiscovery(ISSUER.startsWith("https://")?ISSUER:null);
  const [request, response, promptAsync] = AuthSession.useAuthRequest({
    clientId: CLIENT_ID,
    redirectUri: REDIRECT_URI,
    responseType: AuthSession.ResponseType.Code,
    scopes: ["openid", "profile"],
    extraParams: {max_age:"0"},
    usePKCE: true
  }, discovery);

  const draft=React.useRef({payload:"",key:""});
  const [profileName,setProfileName]=useState("");
  const [results,setResults]=useState<Record<string,string>>({});
  const [token, setToken] = useState<string | null>(null);
  const [obscured,hide]=useState(false);
  const expiry=React.useRef(0);
  const [profile, setProfile] = useState<Me | null>(null);
  const [notices,setNotices]=useState<Awaited<ReturnType<typeof hartApi.notifications>>>([]);
  const [cases, setCases] = useState<SupportCase[]>([]);
  const [plans, setPlans] = useState<RecoveryPlan[]>([]);
  const [socialApplications, setSocialApplications] = useState<SocialApplication[]>([]);
  const [assignedSocialApplications, setAssignedSocialApplications] = useState<SocialApplication[]>([]);
  const [legalMatters, setLegalMatters] = useState<LegalMatter[]>([]);
  const [assignedLegalMatters, setAssignedLegalMatters] = useState<LegalMatter[]>([]);
  const [opportunities, setOpportunities] = useState<EmploymentOpportunity[]>([]);
  const [employmentApplications, setEmploymentApplications] = useState<EmploymentApplication[]>([]);
  const [employmentConsent, setEmploymentConsent] = useState<EmploymentConsent | null>(null);
  const [selectedOpportunityID, setSelectedOpportunityID] = useState("");
  const [acceptedEmploymentConsent, setAcceptedEmploymentConsent] = useState(false);
  const [partnerOrganizations, setPartnerOrganizations] = useState<PartnerOrganization[]>([]);
  const [partnerReferrals, setPartnerReferrals] = useState<PartnerReferral[]>([]);
  const [referralConsent, setReferralConsent] = useState<PartnerReferralConsent | null>(null);
  const [selectedOrganizationID, setSelectedOrganizationID] = useState("");
  const [selectedServiceType, setSelectedServiceType] = useState("");
  const [acceptedConsent, setAcceptedConsent] = useState(false);
  const [selectedGoals, setSelectedGoals] = useState<string[]>(["mobility", "daily_living"]);
  const [loading, setLoading] = useState(false);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [assigneeUserId, setAssigneeUserId] = useState("");
  const [assignmentRelationship, setAssignmentRelationship] = useState("social_support");

  const configured = Boolean(ISSUER.startsWith("https://") && CLIENT_ID && process.env.EXPO_PUBLIC_HART_API_URL?.startsWith("https://"));
  const isVeteran = Boolean(profile?.roles.includes("veteran"));
  const isCoordinator = Boolean(profile?.roles.includes("coordinator") || profile?.roles.includes("admin"));
  const roleLabel = useMemo(() => {
    if (!profile) return "Not authenticated";
    if (profile.roles.includes("admin")) return "Administrator";
    if (profile.roles.includes("coordinator")) return "Coordinator";
    if (profile.roles.includes("veteran")) return "Veteran";
    return "Registered user";
  }, [profile]);

  const loadWorkspace = useCallback(async (accessToken: string) => {
    setLoading(true);
    try {
      const me = await hartApi.me(accessToken);
      if(me.roles.includes("registration_operator")){setProfile(me);setCases([]);setNotices([]);return}
      const rows = await hartApi.cases(accessToken);
      setProfile(me);
      setCases(rows);
      setNotices(me.roles.some(role=>["veteran","coordinator","admin","social_worker","legal_advisor","employer_partner"].includes(role))?await hartApi.notifications(accessToken):[]);
      if (me.roles.includes("legal_advisor")) {
        setAssignedLegalMatters(await hartApi.assignedLegalMatters(accessToken));
      } else {
        setAssignedLegalMatters([]);
      }
      if (me.roles.includes("social_worker")) {
        setAssignedSocialApplications(await hartApi.assignedSocialApplications(accessToken));
      } else {
        setAssignedSocialApplications([]);
      }

      if (me.roles.includes("veteran")) {
        const [recoveryRows, socialRows, legalRows, opportunityRows, employmentConsentText, employmentRows, consent, organizations, referrals] = await Promise.all([
          hartApi.recoveryPlans(accessToken),
          hartApi.socialApplications(accessToken),
          hartApi.legalMatters(accessToken),
          hartApi.employmentOpportunities(accessToken),
          hartApi.employmentConsent(accessToken),
          hartApi.employmentApplications(accessToken),
          hartApi.partnerReferralConsent(accessToken),
          hartApi.partnerOrganizations(accessToken),
          hartApi.partnerReferrals(accessToken)
        ]);
        setPlans(recoveryRows);
        setSocialApplications(socialRows);
        setLegalMatters(legalRows);
        setOpportunities(opportunityRows);
        setEmploymentConsent(employmentConsentText);
        setEmploymentApplications(employmentRows);
        setReferralConsent(consent);
        setPartnerOrganizations(organizations);
        setPartnerReferrals(referrals);
      } else {
        setPlans([]);
        setSocialApplications([]);
        setLegalMatters([]);
        setAssignedLegalMatters([]);
        setOpportunities([]);
        setEmploymentApplications([]);
        setEmploymentConsent(null);
        setSelectedOpportunityID("");
        setAcceptedEmploymentConsent(false);
        setPartnerOrganizations([]);
        setPartnerReferrals([]);
        setReferralConsent(null);
        setSelectedOrganizationID("");
        setSelectedServiceType("");
        setAcceptedConsent(false);
      }
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unable to load HART";
      Alert.alert("HART", message);
      if (["invalid_access_token","identity_not_provisioned","interactive_role_required"].includes(message)) {
        setNotices([]);setCases([]);setPlans([]);setResults({});setProfileName("");draft.current={payload:"",key:""};
        reset();
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if(!token) return;
    const sync=(state:string)=>{
      hide(state!=="active");
      if(state==="background" || Date.now()>=expiry.current)reset();
    };
    const sub=AppState.addEventListener("change",sync);
    const timer=setTimeout(reset,Math.max(0,expiry.current-Date.now()));
    sync(AppState.currentState);
    return ()=>{sub.remove();clearTimeout(timer)};
  },[token,reset]);

  useEffect(() => {
    if (token) void loadWorkspace(token);
  }, [token, loadWorkspace]);

  useEffect(() => {
    if (opportunities.length === 0) {
      setSelectedOpportunityID("");
      return;
    }
    if (!opportunities.some(item => item.id === selectedOpportunityID)) {
      setSelectedOpportunityID(opportunities[0].id);
    }
  }, [opportunities, selectedOpportunityID]);

  useEffect(() => {
    if (partnerOrganizations.length === 0) {
      setSelectedOrganizationID("");
      setSelectedServiceType("");
      return;
    }
    const selected = partnerOrganizations.find(item => item.id === selectedOrganizationID);
    const safeTypes = (item: PartnerOrganization) => item.service_types.filter(type => !["medical", "psychological", "rehabilitation"].includes(type));
    if (!selected) {
      setSelectedOrganizationID(partnerOrganizations[0].id);
      setSelectedServiceType(safeTypes(partnerOrganizations[0])[0] ?? "");
      return;
    }
    if (!safeTypes(selected).includes(selectedServiceType)) {
      setSelectedServiceType(safeTypes(selected)[0] ?? "");
    }
  }, [partnerOrganizations, selectedOrganizationID, selectedServiceType]);

  useEffect(() => {
    if (response?.type !== "success" || !request?.codeVerifier || !discovery) return;
    const code = response.params.code;
    if (!code) return;
    let cancelled = false;
    AuthSession.exchangeCodeAsync({
      clientId: CLIENT_ID,
      code,
      redirectUri: REDIRECT_URI,
      extraParams: { code_verifier: request.codeVerifier }
    }, discovery).then(async result => {
      if (!result.accessToken || cancelled) return;
      expiry.current=Date.now()+1000*Math.min(300,result.expiresIn??300);
      setToken(result.accessToken);
    }).catch(error => {
      Alert.alert("Sign-in failed", error instanceof Error ? error.message : "Token exchange failed");
    });
    return () => { cancelled = true; };
  }, [response, request, discovery]);

  const runAction = async (action: () => Promise<unknown>, successMessage?: string) => {
    if (!token) return;
    setLoading(true);
    try {
      await action();
      if (successMessage) Alert.alert("HART", successMessage);
      await loadWorkspace(token);
    } catch (error) {
      Alert.alert("HART", error instanceof Error ? error.message : "Request failed");
    } finally {
      setLoading(false);
    }
  };

  const createCase = async () => {
    if (!token || title.trim().length < 3) {
      Alert.alert("Validation", "Enter a title with at least three characters.");
      return;
    }
    await runAction(async () => {
      const input={title:title.trim(),description:description.trim(),category:"navigation"};
      const payload=JSON.stringify(input);
      if(draft.current.payload!==payload) draft.current={key:randomUUID(),payload};
      await hartApi.createCase(token,draft.current.key,input);
      draft.current={key:"",payload:""};
      setTitle("");
      setDescription("");
    }, "Support request submitted.");
  };

  const createRecoveryPlan = async () => {
    if (selectedGoals.length === 0) {
      Alert.alert("Recovery plan", "Select at least one recovery goal.");
      return;
    }
    await runAction(() => hartApi.createRecoveryPlan(token!, selectedGoals), "Recovery plan created.");
  };

  const createEmploymentApplication = async () => {
    if (!token || !selectedOpportunityID || !employmentConsent || !acceptedEmploymentConsent) {
      Alert.alert("Employment application", "Select an active opportunity and accept the current consent statement.");
      return;
    }
    await runAction(async () => {
      await hartApi.createEmploymentApplication(token, {
        opportunity_id: selectedOpportunityID,
        consent_version: employmentConsent.version,
        accepted: true
      });
      setAcceptedEmploymentConsent(false);
    }, "Employment interest recorded inside HART. It has not been sent to the employer.");
  };

  const createPartnerReferral = async () => {
    if (!token || !selectedOrganizationID || !selectedServiceType || !referralConsent || !acceptedConsent) {
      Alert.alert("Partner referral", "Select a verified organization and service, then accept the current consent statement.");
      return;
    }
    await runAction(async () => {
      await hartApi.createPartnerReferral(token, {
        organization_id: selectedOrganizationID,
        service_type: selectedServiceType,
        consent_version: referralConsent.version,
        accepted: true
      });
      setAcceptedConsent(false);
    }, "Referral recorded in HART. It has not been sent to the organization.");
  };

  const toggleGoal = (goal: string) => {
    setSelectedGoals(current => current.includes(goal)
      ? current.filter(item => item !== goal)
      : [...current, goal]);
  };

  const signOut = async () => {
    reset();
    if(token&&(isVeteran||profile?.roles.includes("registration_operator")))try{await unbind(token)}catch{Alert.alert("HART","Відключення сповіщень не підтверджено. За потреби вимкніть їх у налаштуваннях телефону.")}

  };

  if(token && obscured) return <SafeAreaView style={styles.container}/>;
  if (!configured) {
    return <SafeAreaView style={styles.container}>
      <Text style={styles.heading}>HART mobile</Text>
      <Text>Configure EXPO_PUBLIC_OIDC_ISSUER, EXPO_PUBLIC_OIDC_CLIENT_ID and EXPO_PUBLIC_HART_API_URL. Authentication is disabled until configuration is complete.</Text>
    </SafeAreaView>;
  }

  if (!token) {
    return <SafeAreaView style={styles.container}>
      <Text style={styles.heading}>HART</Text>
      <Text style={styles.subtitle}>Veteran support, recovery and reintegration</Text>
      <Text style={styles.body}>Sign in through the configured identity provider. HART does not collect or store passwords.</Text>
      <Button title="Sign in securely" disabled={!request || !discovery || loading} onPress={() => promptAsync()} />
    </SafeAreaView>;
  }

  if(profile?.roles.includes("registration_operator"))return <SafeAreaView style={styles.container}>
    <ScrollView contentContainerStyle={styles.content}>
     <Text style={styles.heading}>HART · Оператор</Text>
     <Text>Сповіщення про прострочені перевірки. Опрацюйте заявку у вебкабінеті.</Text>
     <Phone token={token}/>
     <Button title="Вийти" onPress={signOut}/>
    </ScrollView>
  </SafeAreaView>
  return <SafeAreaView style={styles.container}>
    <ScrollView contentContainerStyle={styles.content}>
      <Text style={styles.heading}>HART</Text>
      <Text style={styles.subtitle}>{roleLabel}</Text>
      {loading ? <ActivityIndicator /> : null}
      {isVeteran&&<View style={styles.card}><Phone token={token}/><Visits token={token} zone="clinical"/><Visits token={token} zone="psychological"/><Directory token={token}/></View>}

      <View style={styles.card}>
        <Text style={styles.section}>My workspace</Text>
        <Text style={styles.body}>Account: {profile?.subject ?? "Loading"}</Text>
        <Text style={styles.body}>Organization: {profile?.tenant_id ?? "Loading"}</Text>
        <Text style={styles.body}>Roles: {profile?.roles.join(", ") || "No roles assigned"}</Text>
      </View>

      <View style={styles.card}>
        <Text style={styles.section}>Latest updates</Text>
        {notices.slice(0,5).map(n=><Text key={n.cursor}>{new Date(n.at).toLocaleString()} · {n.event} · {n.case_id.slice(0,8)}</Text>)}
        <Text style={styles.section}>Support requests</Text>
        {cases.length === 0 ? <Text style={styles.body}>No requests are currently visible.</Text> : cases.map(item =>
          <View key={item.id} style={styles.caseRow}>
            <Text style={styles.caseTitle}>{item.title} · {item.id.slice(0,8)}</Text>
            <Text style={styles.body}>{item.category} · {item.status}</Text>
            <Text>{item.priority} · {new Date(item.follow_up_at||item.due_at).toLocaleString()}</Text>
            {item.needs_alternative && <Text>Alternative service required</Text>}
            {item.outcome && <Text>{item.outcome} · {item.result_note}</Text>}
            {isCoordinator && item.status==="open" && <Button title="Review (standard priority)" onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"review",{priority:"P3"}))} disabled={loading}/>}
            {isCoordinator && ["review","assigned","in_progress","waiting"].includes(item.status) ? <>
              <TextInput style={styles.input} placeholder="Staff user UUID" value={assigneeUserId} onChangeText={setAssigneeUserId} autoCapitalize="none" />
              <Text style={styles.caption}>Assignment relationship: {assignmentRelationship}</Text>
              <View style={styles.assignmentButtons}>
                <Button title="Coordinator" onPress={()=>setAssignmentRelationship("case_management")}/>
                <Button title="Social" onPress={() => setAssignmentRelationship("social_support")} />
                <Button title="Legal" onPress={() => setAssignmentRelationship("legal_assistance")} />
                <Button title="Employment" onPress={() => setAssignmentRelationship("employment_support")} />
              </View>
              <Button title="Assign staff member" onPress={() => runAction(() => hartApi.assignCase(token, item.id, assigneeUserId.trim(), assignmentRelationship))} disabled={loading || assigneeUserId.trim().length === 0} />
            </> : null}
            {item.status==="assigned" && item.assigned_to===profile?.subject && <Button title="Accept assignment" disabled={loading} onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"in_progress"))}/>}
            {item.status==="resolved" && item.created_by===profile?.subject && <>
              <Button title="Confirm outcome and close" disabled={loading} onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"closed"))}/>
              <Button title="Return for further support" disabled={loading} onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"in_progress"))}/>
            </>}
            {isCoordinator || item.assigned_to===profile?.subject ? <>
              {item.status==="waiting" && <>
               <Button title="Resume work" disabled={loading} onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"in_progress"))}/>
               <Button title="Partner declined" disabled={loading} onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"in_progress",{reason:"partner_declined"}))}/>
              </>}
              {item.status==="in_progress" && !item.needs_alternative && <>
                <Button title="Wait for reply · follow up in 24 h" disabled={loading} onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"waiting",{follow_up_at:new Date(Date.now()+86400000).toISOString()}))}/>
                <TextInput style={styles.input} placeholder="Outcome without sensitive details" value={results[item.id]||""} maxLength={1000} onChangeText={value=>setResults(prev=>({...prev,[item.id]:value}))}/>
                {["achieved","partial","not_achieved"].map(outcome=><Button key={outcome} title={outcome.replace("_"," ")} disabled={loading||!results[item.id]?.trim()} onPress={()=>runAction(()=>hartApi.updateCaseStatus(token,item.id,"resolved",{outcome,result_note:results[item.id]}))}/>)}
              </>}
            </>:null}
          </View>
        )}
        {isVeteran && <>
        <TextInput style={styles.input} placeholder="Profile display name" value={profileName} onChangeText={setProfileName} maxLength={120}/>
        <Button title="Save profile (Ukrainian)" disabled={loading||profileName.trim().length<2} onPress={()=>runAction(()=>hartApi.saveProfile(token,profileName.trim()))}/>
        <TextInput style={styles.input} placeholder="Request title" value={title} onChangeText={setTitle} maxLength={180} />
        <TextInput style={[styles.input, styles.multiline]} placeholder="Describe the non-clinical support needed" value={description} onChangeText={setDescription} multiline maxLength={2000} />
        <Text style={styles.caption}>Do not enter medical or psychological records in this general support request.</Text>
        <Button title="Submit support request" onPress={createCase} disabled={loading} /></>}
      </View>

      {profile?.roles.includes("legal_advisor") ? <View style={styles.card}>
        <Text style={styles.section}>Assigned legal adviser queue</Text>
        {assignedLegalMatters.length === 0 ? <Text style={styles.body}>No assigned legal matters.</Text> : assignedLegalMatters.map(matter =>
          <View key={matter.id} style={styles.caseRow}>
            <Text style={styles.caseTitle}>{matter.matter_code.replaceAll("_", " ")}</Text>
            <Text style={styles.body}>{matter.status}</Text>
            {matter.status === "submitted" ? <>
              <Button title="Start review" onPress={() => runAction(() => hartApi.updateLegalMatterStatus(token, matter.id, "under_review"))} disabled={loading} />
              <Button title="Request information" onPress={() => runAction(() => hartApi.updateLegalMatterStatus(token, matter.id, "awaiting_information"))} disabled={loading} />
            </> : null}
            {matter.status === "under_review" || matter.status === "awaiting_information" ? <>
              <Button title="Resolve" onPress={() => runAction(() => hartApi.updateLegalMatterStatus(token, matter.id, "resolved"))} disabled={loading} />
              <Button title="Close" onPress={() => runAction(() => hartApi.updateLegalMatterStatus(token, matter.id, "closed"))} disabled={loading} />
            </> : null}
          </View>
        )}
      </View> : null}

      {profile?.roles.includes("social_worker") ? <View style={styles.card}>
        <Text style={styles.section}>Assigned social support queue</Text>
        {assignedSocialApplications.length === 0 ? <Text style={styles.body}>No assigned applications.</Text> : assignedSocialApplications.map(application =>
          <View key={application.id} style={styles.caseRow}>
            <Text style={styles.caseTitle}>{socialServiceLabels[application.service_code] ?? application.service_code}</Text>
            <Text style={styles.body}>{application.status}</Text>
            {application.status === "submitted" ? <>
              <Button title="Start review" onPress={() => runAction(() => hartApi.updateSocialApplicationStatus(token, application.id, "under_review"))} disabled={loading} />
              <Button title="Request information" onPress={() => runAction(() => hartApi.updateSocialApplicationStatus(token, application.id, "awaiting_information"))} disabled={loading} />
            </> : null}
            {application.status === "under_review" || application.status === "awaiting_information" ? <>
              <Button title="Approve" onPress={() => runAction(() => hartApi.updateSocialApplicationStatus(token, application.id, "approved"))} disabled={loading} />
              <Button title="Reject" onPress={() => runAction(() => hartApi.updateSocialApplicationStatus(token, application.id, "rejected"))} disabled={loading} />
            </> : null}
          </View>
        )}
      </View> : null}

      {isVeteran ? <>
        <View style={styles.card}>
          <Text style={styles.section}>Recovery plans</Text>
          {plans.length === 0 ? <Text style={styles.body}>No recovery plans have been created.</Text> : plans.map(plan =>
            <View key={plan.id} style={styles.caseRow}>
              <Text style={styles.caseTitle}>{plan.status.toUpperCase()}</Text>
              <Text style={styles.body}>{plan.goals.map(goal => recoveryGoalLabels[goal] ?? goal).join(" · ")}</Text>
              {plan.status === "draft" ? <Button title="Activate plan" onPress={() => runAction(() => hartApi.updateRecoveryPlanStatus(token, plan.id, "active"))} disabled={loading} /> : null}
              {plan.status === "active" ? <Button title="Pause plan" onPress={() => runAction(() => hartApi.updateRecoveryPlanStatus(token, plan.id, "paused"))} disabled={loading} /> : null}
              {plan.status === "paused" ? <Button title="Resume plan" onPress={() => runAction(() => hartApi.updateRecoveryPlanStatus(token, plan.id, "active"))} disabled={loading} /> : null}
            </View>
          )}
          <Text style={styles.body}>Choose non-clinical goals for a new plan:</Text>
          {Object.entries(recoveryGoalLabels).map(([code, label]) =>
            <Button key={code} title={`${selectedGoals.includes(code) ? "✓ " : "+ "}${label}`} onPress={() => toggleGoal(code)} disabled={loading} />
          )}
          <Button title="Create recovery plan" onPress={createRecoveryPlan} disabled={loading || selectedGoals.length === 0} />
        </View>

        <View style={styles.card}>
          <Text style={styles.section}>Social support</Text>
          {socialApplications.length === 0 ? <Text style={styles.body}>No social support applications.</Text> : socialApplications.map(application =>
            <View key={application.id} style={styles.caseRow}>
              <Text style={styles.caseTitle}>{socialServiceLabels[application.service_code] ?? application.service_code}</Text>
              <Text style={styles.body}>{application.status}</Text>
              {["submitted", "under_review", "awaiting_information"].includes(application.status)
                ? <Button title="Withdraw request" onPress={() => runAction(() => hartApi.withdrawSocialApplication(token, application.id))} disabled={loading} />
                : null}
            </View>
          )}
          <Text style={styles.body}>Create a request:</Text>
          {Object.entries(socialServiceLabels).map(([code, label]) =>
            <Button key={code} title={label} onPress={() => runAction(() => hartApi.createSocialApplication(token, code))} disabled={loading} />
          )}
        </View>

        <View style={styles.card}>
          <Text style={styles.section}>Legal assistance</Text>
          {legalMatters.length === 0 ? <Text style={styles.body}>No legal assistance requests.</Text> : legalMatters.map(matter =>
            <View key={matter.id} style={styles.caseRow}>
              <Text style={styles.caseTitle}>{matter.matter_code.replaceAll("_", " ")}</Text>
              <Text style={styles.body}>{matter.status}</Text>
              {["submitted", "awaiting_information"].includes(matter.status)
                ? <Button title="Withdraw request" onPress={() => runAction(() => hartApi.updateLegalMatterStatus(token, matter.id, "withdrawn"))} disabled={loading} />
                : null}
            </View>
          )}
          <Button title="Request benefits appeal assistance" onPress={() => runAction(() => hartApi.createLegalMatter(token, "benefits_appeal"))} disabled={loading} />
        </View>

        <View style={styles.card}>
          <Text style={styles.section}>Verified partner services</Text>
          <Text style={styles.body}>Referral requests are stored in HART only. They are not transmitted to external organizations in this release.</Text>
          {partnerOrganizations.length === 0 ? <Text style={styles.body}>No verified partner organizations are currently listed.</Text> : partnerOrganizations.map(org =>
            <View key={org.id} style={styles.caseRow}>
              <Button title={`${selectedOrganizationID === org.id ? "Selected: " : "Select: "}${org.name}`} onPress={() => {
                setSelectedOrganizationID(org.id);
                setSelectedServiceType(org.service_types.filter(type => !["medical", "psychological", "rehabilitation"].includes(type))[0] ?? "");
                setAcceptedConsent(false);
              }} disabled={loading} />
              <Text style={styles.caption}>{org.service_types.filter(type => !["medical", "psychological", "rehabilitation"].includes(type)).join(" · ")}</Text>
            </View>
          )}
          {selectedOrganizationID ? <View style={styles.caseRow}>
            <Text style={styles.body}>Service type</Text>
            {partnerOrganizations.find(org => org.id === selectedOrganizationID)?.service_types.filter(type => !["medical", "psychological", "rehabilitation"].includes(type)).map(type =>
              <Button key={type} title={`${selectedServiceType === type ? "✓ " : ""}${type}`} onPress={() => setSelectedServiceType(type)} disabled={loading} />
            )}
          </View> : null}
          {referralConsent ? <>
            <Text style={styles.body}>{referralConsent.text}</Text>
            <Text style={styles.caption}>{referralConsent.disclosure}</Text>
            <View style={styles.row}>
              <Switch value={acceptedConsent} onValueChange={setAcceptedConsent} disabled={loading} />
              <Text style={styles.body}>I accept the current referral consent statement.</Text>
            </View>
            <Button title="Create internal referral" onPress={createPartnerReferral} disabled={loading || !acceptedConsent || !selectedOrganizationID || !selectedServiceType} />
          </> : null}
          <Text style={styles.section}>My referrals</Text>
          {partnerReferrals.length === 0 ? <Text style={styles.body}>No partner referrals have been created.</Text> : partnerReferrals.map(referral =>
            <View key={referral.id} style={styles.caseRow}>
              <Text style={styles.caseTitle}>{referral.organization_name}</Text>
              <Text style={styles.body}>{referral.service_type} · {referral.status}</Text>
              {referral.status === "submitted" ? <Button title="Withdraw referral" onPress={() => runAction(() => hartApi.withdrawPartnerReferral(token, referral.id))} disabled={loading} /> : null}
            </View>
          )}
        </View>


        <View style={styles.card}>
          <Text style={styles.section}>Employment opportunities</Text>
          <Text style={styles.body}>Applications are recorded inside HART only. They are not sent to employers in this release.</Text>
          {opportunities.length === 0 ? <Text style={styles.body}>No published opportunities are currently available.</Text> : opportunities.map(item =>
            <View key={item.id} style={styles.caseRow}>
              <Button title={`${selectedOpportunityID === item.id ? "Selected: " : "Select: "}${item.title}`} onPress={() => {
                setSelectedOpportunityID(item.id);
                setAcceptedEmploymentConsent(false);
              }} disabled={loading} />
              <Text style={styles.body}>{item.description}</Text>
            </View>
          )}
          {employmentConsent ? <>
            <Text style={styles.body}>{employmentConsent.text}</Text>
            <Text style={styles.caption}>{employmentConsent.disclosure}</Text>
            <View style={styles.row}>
              <Switch value={acceptedEmploymentConsent} onValueChange={setAcceptedEmploymentConsent} disabled={loading} />
              <Text style={styles.body}>I accept the current employment consent statement.</Text>
            </View>
            <Button title="Record internal application" onPress={createEmploymentApplication} disabled={loading || !selectedOpportunityID || !acceptedEmploymentConsent} />
          </> : null}
          <Text style={styles.section}>My employment applications</Text>
          {employmentApplications.length === 0 ? <Text style={styles.body}>No employment applications have been recorded.</Text> : employmentApplications.map(application =>
            <View key={application.id} style={styles.caseRow}>
              <Text style={styles.caseTitle}>{application.opportunity_title}</Text>
              <Text style={styles.body}>{application.status}</Text>
              {application.status === "submitted" ? <Button title="Withdraw application" onPress={() => runAction(() => hartApi.withdrawEmploymentApplication(token, application.id))} disabled={loading} /> : null}
            </View>
          )}
          <Text style={styles.caption}>Employer-side review, matching and external delivery are not implemented.</Text>
        </View>
      </> : null}

      <Button title="Refresh" onPress={() => loadWorkspace(token)} disabled={loading} />
      <Button title="Sign out" color="#555" onPress={signOut} />
    </ScrollView>
  </SafeAreaView>;
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: "#f5f7fa", padding: 20, justifyContent: "center" },
  content: { paddingBottom: 32, gap: 14 },
  heading: { fontSize: 30, fontWeight: "700", color: "#14243a", marginBottom: 4 },
  subtitle: { fontSize: 17, color: "#41556e", marginBottom: 12 },
  body: { fontSize: 14, color: "#34465b", marginVertical: 4 },
  caption: { fontSize: 12, color: "#64748b", marginVertical: 4 },
  card: { backgroundColor: "#fff", borderRadius: 12, padding: 16, gap: 8 },
  section: { fontSize: 18, fontWeight: "600", color: "#172b45" },
  input: { borderWidth: 1, borderColor: "#cbd5e1", borderRadius: 8, padding: 12, backgroundColor: "#fff" },
  multiline: { minHeight: 90, textAlignVertical: "top" },
  caseRow: { borderTopWidth: 1, borderTopColor: "#e5eaf0", paddingTop: 10, gap: 4 },
  assignmentButtons: { flexDirection: "row", justifyContent: "space-between", gap: 4 },
  row: { flexDirection: "row", alignItems: "center", gap: 10 },
  caseTitle: { fontWeight: "600", color: "#172b45" }
});
