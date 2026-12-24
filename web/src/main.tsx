import {SearchServices,Visits} from "./support"
import React, { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { createRoot } from "react-dom/client";
import { loadAuthenticatedUser, signIn, signOut, watchSession } from "./auth";
import {
  hartApi, Notice, Attachment, Me, Profile, SupportCase, RecoveryPlan, SocialApplication,
  LegalMatter, EmploymentOpportunity, EmploymentApplication,
  PartnerOrganization, PartnerReferral, Consent
} from "./api";
import "@fontsource-variable/manrope/index.css";
import "./style.css";
import "./portal.css";
import {Home,Guidance,titles} from "./home"
import {Operator,Registration,Integrations} from "./operator"
import {ChevronLeft} from "lucide-react"

type Workspace = {
  notices:Notice[];
  profile?: Profile;
  cases: SupportCase[];
  recovery: RecoveryPlan[];
  assignedRecovery: RecoveryPlan[];
  social: SocialApplication[];
  assignedSocial: SocialApplication[];
  legal: LegalMatter[];
  assignedLegal: LegalMatter[];
  legalQueue: LegalMatter[];
  opportunities: EmploymentOpportunity[];
  employment: EmploymentApplication[];
  employmentConsent?: Consent;
  partners: PartnerOrganization[];
  referrals: PartnerReferral[];
  partnerConsent?: Consent;
  analytics?: Awaited<ReturnType<typeof hartApi.analyticsSummary>>;

};
const emptyWorkspace: Workspace = {
  notices:[], cases: [], recovery: [], assignedRecovery: [], social: [], assignedSocial: [],
  legal: [], assignedLegal: [], legalQueue: [], opportunities: [], employment: [],
  partners: [], referrals: []
};

async function loadWorkspace(token: string, roles: string[], page:number): Promise<Workspace> {
  const data: Workspace = { ...emptyWorkspace };
  const has = (role: string) => roles.includes(role);
  const jobs: Promise<void>[] = [];
  if (has("veteran")) {
    if (page===0||page===11) jobs.push(hartApi.profile(token).then(v=>{data.profile=v}).catch(e=>{if(e.message!=="profile_not_found (HTTP 404)")throw e}))
    if ([0,1,3,4].includes(page)&&!has("coordinator")) jobs.push(hartApi.cases(token).then(v=>{data.cases=v}))
    if (page===2) jobs.push(hartApi.recoveryPlans(token).then(v=>{data.recovery=v}))
    if (page===7) jobs.push(hartApi.socialApplications(token).then(v=>{data.social=v}))
    if (page===8) jobs.push(hartApi.legalMatters(token).then(v=>{data.legal=v}))
    if (page===9) jobs.push(Promise.all([hartApi.employmentOpportunities(token),hartApi.employmentApplications(token),hartApi.employmentConsent(token)])
      .then(([opportunities,employment,employmentConsent])=>{Object.assign(data,{opportunities,employment,employmentConsent})}))
    if (page===10) jobs.push(Promise.all([hartApi.partnerOrganizations(token),hartApi.partnerReferrals(token),hartApi.partnerReferralConsent(token)])
      .then(([partners,referrals,partnerConsent])=>{Object.assign(data,{partners,referrals,partnerConsent})}))
  }
  if (has("coordinator")) {
    jobs.push((async () => {
      const [cases,assignedRecovery,legalQueue] = await Promise.all([
        hartApi.cases(token), hartApi.assignedRecoveryPlans(token), hartApi.legalAssignmentQueue(token)
      ]);
      Object.assign(data,{cases,assignedRecovery,legalQueue});
    })());
  }
  if (!has("veteran") && !has("coordinator") && (has("social_worker")||has("legal_advisor")||has("employer_partner"))) jobs.push(hartApi.cases(token).then(c=>{data.cases=c}));
  if (has("social_worker")) jobs.push((async () => { data.assignedSocial = await hartApi.assignedSocialApplications(token); })());
  if (has("legal_advisor")) jobs.push((async () => { data.assignedLegal = await hartApi.assignedLegalMatters(token); })());
  if (has("admin") || has("auditor") || has("coordinator")) {
    jobs.push((async () => { data.analytics = await hartApi.analyticsSummary(token); })());
  }

  if((!has("veteran")||page===1)&&["veteran","coordinator","social_worker","legal_advisor","employer_partner"].some(has))
    jobs.push(hartApi.notifications(token).then(rows=>{data.notices=rows}));
  await Promise.all(jobs);
  return data;
}

function App() {
  const [page,showPage]=useState(0)
  const [applicant,enrol]=useState(false)
  const [switching,switchPage]=useState(false)
  const version=React.useRef(0)
  const [accessToken,setAccessToken] = useState("");
  const [me,setMe] = useState<Me|null>(null);
  const [workspace,setWorkspace] = useState<Workspace>(emptyWorkspace);
  const [loading,setLoading] = useState(true);
  const draft = React.useRef({payload:"",key:""});
  const [files,setFiles]=useState<Record<string,Attachment[]>>({});
  const [history,setHistory]=useState<Record<string,string[]>>({});
  const [busy,setBusy] = useState(false);
  const [error,setError] = useState("");
  const [notice,setNotice] = useState("");
  const [employmentConsentAccepted,setEmploymentConsentAccepted] = useState(false);
  const [partnerConsentAccepted,setPartnerConsentAccepted] = useState(false);

  const refresh = async (token=accessToken, roles=me?.roles ?? []) => {
    if (!token || !roles.length) return;
    const n=++version.current
    const data=await loadWorkspace(token,roles,page)
    if(n===version.current)setWorkspace(data)
  };

  useEffect(() => {
    let active=true;
    let cleanup:(()=>void)|undefined;
    (async () => {
      try {
        const user=await loadAuthenticatedUser();
        if (!active) return;
        if (user?.access_token) {
          cleanup=watchSession(user);
          setAccessToken(user.access_token);
          const principal=await hartApi.me(user.access_token);
          if (!active) return;
          setMe(principal);
          const data=await loadWorkspace(user.access_token,principal.roles,0)
          if(active)setWorkspace(data)
        }
      } catch (e) {
        if (!active)return
        if(e instanceof Error&&e.message.startsWith("identity_not_provisioned"))enrol(true)
        else setError("Не вдалося завантажити кабінет. Перевірте вхід і налаштування доступу.")
      } finally {
        if (active) setLoading(false);
      }
    })();
    return () => { active=false; cleanup?.(); };
  },[]);

  const run = async (action:()=>Promise<unknown>,success="Зміни збережено") => {
    setBusy(true);setError("");setNotice("");
    try { await action(); await refresh(); setNotice(success); }
    catch(e){
      const message=e instanceof Error?e.message:"Request failed";
      if(/invalid_access_token|identity_not_provisioned|interactive_role_required/.test(message)){
        setWorkspace(emptyWorkspace);setHistory({});setFiles({});setMe(null);setAccessToken("");
      }
      setError(message);
    }
    finally{setBusy(false);}
  };
  async function go(target:number){
    if (!me||busy||switching) return
    const n=++version.current
    switchPage(true);setError("");setNotice("")
    setEmploymentConsentAccepted(false);setPartnerConsentAccepted(false)
    setFiles({});setHistory({})
    try{
      const data=await loadWorkspace(accessToken,me.roles,target)
      if(n!==version.current)return
      setWorkspace(data);showPage(target)
      window.scrollTo(0,0)
    }catch(e){
      if(n!==version.current)return
      setWorkspace(emptyWorkspace)
      showPage(0)
      if (e instanceof Error && /invalid_access_token|identity_not_provisioned|interactive_role_required/.test(e.message)) {
        setMe(null);setAccessToken("")
      }
      setError("Не вдалося завантажити розділ. Перевірте сеанс і повторіть спробу.")
    }finally{if(n===version.current)switchPage(false)}
  }
  const operator=me?.roles.includes("registration_operator")??false
  const veteran=me?.roles.includes("veteran")??false;
  const coordinator=me?.roles.includes("coordinator")??false;
  const socialWorker=me?.roles.includes("social_worker")??false;
  const legalAdvisor=me?.roles.includes("legal_advisor")??false;
  const admin=me?.roles.includes("admin")??false;
  const auditor=me?.roles.includes("auditor")??false;

  if (loading) return <main className="shell"><div className="loading">Завантаження HART…</div></main>;
  if(applicant&&accessToken)return <Registration token={accessToken}/>
  if (!accessToken || !me) return <main className="shell login">
    <header className="topbar"><b className="brand">HART<span>UA</span></b><small>Національна платформа підтримки ветеранів</small></header>
    <section className="hero"><small>ЄДИНА ТОЧКА ДОСТУПУ ДО ПІДТРИМКИ</small><h1>Підтримка ветерана має бути скоординованою.</h1><p>Захищений доступ до звернень, відновлення, соціальних і правових послуг. Доступні функції визначаються серверними ролями та призначеннями.</p><button className="primary" onClick={()=>signIn().catch(e=>setError(String(e)))}>Увійти або зареєструватися</button></section>
    {error&&<p className="error">{error}</p>}
    <footer>HART-ARCH-001 · Не вводьте реальні медичні або психологічні дані до завершення всіх правових та безпекових перевірок.</footer>
  </main>;

  return <main className="shell">
    <header className="topbar">
      <div><b className="brand">HART<span>UA</span></b><small>Платформа підтримки, відновлення та реінтеграції</small></div>
      <div className="account"><span>{operator?"Оператор реєстрації":veteran?"Ветеран":admin?"Адміністратор":coordinator?"Координатор":me.roles.join(" · ")}</span><button className="secondary" onClick={()=>signOut().catch(e=>setError(String(e)))}>Вийти</button></div>
    </header>
    {operator&&<Operator token={accessToken}/>}
    {veteran&&page>0&&<div className="pageTitle"><button className="secondary" disabled={busy||switching} onClick={()=>go(0)}><ChevronLeft size={18}/> Головна</button><h1>{titles[page]}</h1></div>}
    {!veteran&&!operator&&<section className="hero compact"><h1>{coordinator?"Робоче місце координатора":socialWorker?"Соціальна підтримка":legalAdvisor?"Правова допомога":admin?"Адміністративна панель":"Робочий простір HART"}</h1></section>}
    {error&&<p className="error">{error}</p>}{notice&&<p className="notice">{notice}</p>}
    {switching?<p role="status">Завантажуємо розділ…</p>:<>
    {veteran&&page===0&&<Home cases={workspace.cases} name={workspace.profile?.display_name} go={go}/>}
    {veteran&&page===0&&<SearchServices token={accessToken}/>}
    {veteran&&(page===5||page===6)&&<Visits key={page} token={accessToken} zone={page===5?"clinical":"psychological"}/>}
    {me.roles.includes("clinician")&&<Visits token={accessToken} zone="clinical" staff/>}
    {me.roles.includes("psychologist")&&<Visits token={accessToken} zone="psychological" staff/>}
    {veteran&&<Guidance cases={workspace.cases} page={page} go={go}/>}
    {workspace.notices.length>0&&<section className="panel"><details>
      <summary>Останні оновлення · {workspace.notices.length}</summary>
      <ul>{workspace.notices.map(n=><li key={n.cursor}>{new Date(n.at).toLocaleString("uk-UA")} · {n.event} · <a href={"#case-"+n.case_id}>Звернення {n.case_id.slice(0,8)}</a></li>)}</ul>
    </details></section>}
    {veteran&&page===11&&<section className="panel">
      <h2>Профіль ветерана</h2>
      <p><b>{workspace.profile?.display_name||"Профіль"}</b> · Мова: {workspace.profile?.preferred_language||"не вказана"}</p>
      <form className="inline-form" onSubmit={(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();const f=new FormData(e.currentTarget);void run(()=>hartApi.updateProfile(accessToken,{display_name:String(f.get("display_name")),preferred_language:String(f.get("language"))}),"Профіль оновлено");}}>
        <input name="display_name" defaultValue={workspace.profile?.display_name||""} aria-label="Ім'я для відображення" placeholder="Ім'я для відображення" maxLength={120}/>
        <select name="language" defaultValue={workspace.profile?.preferred_language||"uk"}><option value="uk">Українська</option><option value="en">English</option></select>
        <button disabled={busy}>Зберегти</button>
      </form>
    </section>}

    {((veteran&&(page===1||page===3))||coordinator||socialWorker||legalAdvisor||me.roles.includes("employer_partner"))&&<section className="panel">
      <h2>{coordinator?"Черга справ і супровід":"Мої звернення"}</h2>
      {veteran&&page===1&&<form className="form-grid" onSubmit={(e:FormEvent<HTMLFormElement>)=>{
        e.preventDefault();
        const form=e.currentTarget, f=new FormData(form);
        const input={title:String(f.get("title")),description:String(f.get("description")),category:String(f.get("category"))};
        const payload=JSON.stringify(input);
        if(draft.current.payload!==payload)draft.current={payload,key:crypto.randomUUID()};
        void run(async()=>{await hartApi.createCase(accessToken,draft.current.key,input);draft.current={payload:"",key:""};form.reset()},"Звернення створено");
      }}>
        <input name="title" required minLength={3} maxLength={180} placeholder="Тема звернення"/>
        <select name="category"><option value="social">Соціальна підтримка</option><option value="legal">Правова допомога</option><option value="employment">Працевлаштування</option><option value="navigation">Навігація послугами</option></select>
        <textarea name="description" placeholder="Короткий опис потреби" maxLength={5000}/>
        <button disabled={busy}>Створити звернення</button>
      </form>}
      {workspace.cases.length===0&&<p>Звернень ще немає. Документи можна додати до створеного звернення.</p>}
      <div className="records">{workspace.cases.map(item=><article id={"case-"+item.id} className="record" key={item.id}>
        <div><b>{item.title}</b><p>{item.category} · {item.status} · {item.priority}</p>
          <small>Строк {new Date(item.follow_up_at || item.due_at).toLocaleString("uk-UA")}</small>
          {item.needs_alternative&&<p role="alert">Потрібно знайти альтернативну послугу та перепризначити справу.</p>}
          {item.outcome&&<p>{item.outcome} · {item.result_note}</p>}
          <button disabled={busy} onClick={()=>void run(async()=>{
            const detail=await hartApi.history(accessToken,item.id);
            setHistory(prev=>({...prev,[item.id]:detail.events.map(ev=>new Date(ev.at).toLocaleString("uk-UA")+" · "+ev.reason)}));
          },"Історію оновлено")}>Історія</button>
          {(item.created_by===me.subject || (coordinator&&item.assigned_to===me.subject))&&<details open={page===3||undefined}>
            <summary>Документи звернення</summary>
            <p>Лише загальні документи, без медичних, психологічних і юридичних записів. Потрібна MFA.</p>
            {item.created_by===me.subject && !["closed","resolved"].includes(item.status) && <form onSubmit={e=>{
              e.preventDefault();const form=e.currentTarget;const f=new FormData(form).get("attachment");
              if(!(f instanceof File)||!f.size||f.size>5242880){setError("Оберіть файл розміром до 5 МіБ");return}
              void run(async()=>{await hartApi.upload(accessToken,item.id,f);form.reset();const rows=await hartApi.documents(accessToken,item.id);setFiles(prev=>({...prev,[item.id]:rows}))},"Документ збережено");
            }}><input aria-label="Документ" type="file" name="attachment" required accept="application/pdf,image/jpeg,image/png"/>
              <button disabled={busy}>Додати файл до 5 МіБ</button></form>}
            <button disabled={busy} onClick={()=>void run(async()=>{const rows=await hartApi.documents(accessToken,item.id);setFiles(prev=>({...prev,[item.id]:rows}))},"Список оновлено")}>Показати документи</button>
            {files[item.id]?.map(doc=><button key={doc.id} disabled={busy} onClick={()=>void run(()=>hartApi.download(accessToken,doc),"Завантаження розпочато")}>{new Date(doc.created_at).toLocaleString("uk-UA")} · {doc.media_type} · {doc.size_bytes} Б</button>)}
          </details>}
          {history[item.id]?.map((entry,i)=><p key={i}>{entry}</p>)}
        </div>
        <div className="record-actions">
        {coordinator && item.status==="open" && <form onSubmit={e=>{e.preventDefault(); const priority=String(new FormData(e.currentTarget).get("priority"));void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"review",{priority}))}}>
          <select aria-label="Пріоритет" name="priority" defaultValue="P3">{["P1","P2","P3","P4"].map(v=><option key={v}>{v}</option>)}</select><button disabled={busy}>Розглянути</button></form>}
        {item.assigned_to===me.subject && item.status==="assigned" && <button disabled={busy} onClick={()=>void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"in_progress"))}>Прийняти в роботу</button>}
        {(coordinator||item.assigned_to===me.subject) && item.status==="in_progress" && <>
          <form onSubmit={e=>{e.preventDefault(); const follow_up_at=new Date(String(new FormData(e.currentTarget).get("when"))).toISOString();void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"waiting",{follow_up_at}))}}>
            <input required type="datetime-local" name="when" aria-label="Контрольна дата"/><button disabled={busy}>Очікувати відповідь</button></form>
          {!item.needs_alternative&&<form onSubmit={e=>{e.preventDefault();const f=new FormData(e.currentTarget);void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"resolved",{outcome:String(f.get("outcome")),result_note:String(f.get("note"))}))}}>
            <select name="outcome" aria-label="Результат"><option value="achieved">Досягнуто</option><option value="partial">Частково</option><option value="not_achieved">Не досягнуто</option></select>
            <input required name="note" maxLength={1000} placeholder="Підсумок без чутливих даних"/><button disabled={busy}>Надіслати результат</button></form>}
        </>}
        {(coordinator||item.assigned_to===me.subject) && item.status==="waiting" && <>
          <button disabled={busy} onClick={()=>void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"in_progress"))}>Продовжити</button>
          <button disabled={busy} onClick={()=>void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"in_progress",{reason:"partner_declined"}))}>Партнер відмовив</button></>}
        {item.status==="resolved" && item.created_by===me.subject && <>
          <button disabled={busy} onClick={()=>void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"closed"))}>Підтвердити результат і закрити</button>
          <button disabled={busy} onClick={()=>void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"in_progress"))}>Повернути в роботу</button></>}
        {item.status==="closed" && coordinator && me.roles.includes("senior_coordinator") && <button disabled={busy} onClick={()=>void run(()=>hartApi.updateCaseStatus(accessToken,item.id,"in_progress",{reason:"appeal"}))}>Відкрити за зверненням</button>}
        </div>
        {coordinator&&["review","assigned","in_progress","waiting"].includes(item.status)&&<form className="assign-form" onSubmit={(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();const f=new FormData(e.currentTarget);void run(()=>hartApi.assignCase(accessToken,item.id,String(f.get("user_id")),String(f.get("relationship"))),"Відповідального призначено");}}>
          <input name="user_id" required placeholder="UUID відповідального працівника"/>
          <select name="relationship"><option value="case_management">Координатор</option><option value="social_support">Соціальний працівник</option><option value="legal_assistance">Правовий радник</option><option value="employment_support">Партнер з працевлаштування</option></select>
          <button disabled={busy}>Призначити</button>
        </form>}
      </article>)}</div>
    </section>}

    {veteran&&page===2&&<section className="panel">
      <h2>План відновлення</h2>
      <form className="inline-form" onSubmit={(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();const f=new FormData(e.currentTarget);const goals=String(f.get("goals")).split(",").map(x=>x.trim()).filter(Boolean);void run(()=>hartApi.createRecoveryPlan(accessToken,goals),"План створено");}}>
        <input name="goals" required placeholder="Цілі через кому: mobility, housing, education"/>
        <button disabled={busy}>Створити план</button>
      </form>
      <div className="records">{workspace.recovery.map(plan=><article className="record" key={plan.id}><div><b>{plan.status}</b><p>{plan.goals.join(" · ")}</p><small>{plan.id}</small></div><select defaultValue={plan.status} onChange={e=>void run(()=>hartApi.updateRecoveryPlan(accessToken,plan.id,e.target.value))}><option value={plan.status}>{plan.status}</option><option value="active">active</option><option value="paused">paused</option><option value="completed">completed</option><option value="cancelled">cancelled</option></select></article>)}</div>
    </section>}
    {coordinator&&<section className="panel"><h2>Призначені плани відновлення</h2><div className="records">{workspace.assignedRecovery.map(plan=><article className="record" key={plan.id}><div><b>{plan.status}</b><p>{plan.goals.join(" · ")}</p><small>{plan.id}</small></div><select defaultValue={plan.status} onChange={e=>void run(()=>hartApi.reviewRecoveryPlan(accessToken,plan.id,e.target.value))}><option value={plan.status}>{plan.status}</option><option value="active">active</option><option value="paused">paused</option><option value="completed">completed</option></select></article>)}</div></section>}

    {veteran&&page===7&&<section className="panel">
      <h2>Соціальна підтримка</h2>
      <form className="inline-form" onSubmit={(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();const f=new FormData(e.currentTarget);void run(()=>hartApi.createSocialApplication(accessToken,String(f.get("service_code"))),"Заявку створено");}}>
        <select name="service_code"><option value="benefits_navigation">Навігація пільгами</option><option value="housing_support">Житлова підтримка</option><option value="social_services">Соціальні послуги</option></select><button disabled={busy}>Подати заявку</button>
      </form>
      <div className="records">{workspace.social.map(item=><article className="record" key={item.id}><div><b>{item.service_code}</b><p>{item.status}</p></div>{item.status!=="withdrawn"&&<button className="secondary" onClick={()=>void run(()=>hartApi.withdrawSocialApplication(accessToken,item.id))}>Відкликати</button>}</article>)}</div>
    </section>}
    {socialWorker&&<section className="panel"><h2>Призначені соціальні заявки</h2><div className="records">{workspace.assignedSocial.map(item=><article className="record" key={item.id}><div><b>{item.service_code}</b><p>{item.status}</p><small>{item.id}</small></div><select defaultValue={item.status} onChange={e=>void run(()=>hartApi.reviewSocialApplication(accessToken,item.id,e.target.value))}><option value={item.status}>{item.status}</option><option value="under_review">under_review</option><option value="awaiting_information">awaiting_information</option><option value="approved">approved</option><option value="rejected">rejected</option></select></article>)}</div></section>}

    {veteran&&page===8&&<section className="panel">
      <h2>Правова допомога</h2>
      <form className="inline-form" onSubmit={(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();const f=new FormData(e.currentTarget);void run(()=>hartApi.createLegalMatter(accessToken,String(f.get("matter_code"))),"Звернення передано до внутрішньої черги");}}>
        <select name="matter_code"><option value="benefits_appeal">Оскарження пільг</option><option value="housing_dispute">Житлове питання</option><option value="employment_rights">Трудові права</option><option value="compensation_claim">Компенсація</option><option value="document_assistance">Документи</option><option value="family_law_referral">Сімейне право</option><option value="other">Інше</option></select><button disabled={busy}>Створити звернення</button>
      </form>
      <div className="records">{workspace.legal.map(item=><article className="record" key={item.id}><div><b>{item.matter_code}</b><p>{item.status}</p></div>{["submitted","awaiting_information"].includes(item.status)&&<button className="secondary" onClick={()=>void run(()=>hartApi.updateLegalMatter(accessToken,item.id,"withdrawn"))}>Відкликати</button>}</article>)}</div>
    </section>}
    {coordinator&&<section className="panel"><h2>Нерозподілені правові звернення</h2><div className="records">{workspace.legalQueue.map(item=><article className="record" key={item.id}><div><b>{item.matter_code}</b><p>{item.status}</p><small>{item.id}</small></div><form className="assign-form" onSubmit={(e:FormEvent<HTMLFormElement>)=>{e.preventDefault();const f=new FormData(e.currentTarget);void run(()=>hartApi.assignLegalMatter(accessToken,item.id,String(f.get("user_id"))),"Правового радника призначено");}}><input name="user_id" required placeholder="UUID правового радника"/><button disabled={busy}>Призначити</button></form></article>)}</div></section>}
    {legalAdvisor&&<section className="panel"><h2>Призначені правові справи</h2><div className="records">{workspace.assignedLegal.map(item=><article className="record" key={item.id}><div><b>{item.matter_code}</b><p>{item.status}</p></div><select defaultValue={item.status} onChange={e=>void run(()=>hartApi.updateLegalMatter(accessToken,item.id,e.target.value))}><option value={item.status}>{item.status}</option><option value="under_review">under_review</option><option value="awaiting_information">awaiting_information</option><option value="resolved">resolved</option><option value="rejected">rejected</option></select></article>)}</div></section>}

    {veteran&&page===9&&<section className="panel">
      <h2>Працевлаштування</h2>
      {workspace.employmentConsent&&<div className="consent"><p>{workspace.employmentConsent.text}</p><small>{workspace.employmentConsent.disclosure} · Версія {workspace.employmentConsent.version}</small><label><input type="checkbox" checked={employmentConsentAccepted} onChange={e=>setEmploymentConsentAccepted(e.target.checked)}/> Я погоджуюся з умовами фіксації внутрішньої заявки.</label></div>}
      <div className="records">{workspace.opportunities.map(item=><article className="record" key={item.id}><div><b>{item.title}</b><p>{item.description}</p></div><button disabled={busy||!employmentConsentAccepted} onClick={()=>{const consent=workspace.employmentConsent;if(!consent)return;void run(async()=>{await hartApi.createEmploymentApplication(accessToken,item.id,consent.version);setEmploymentConsentAccepted(false);},"Інтерес до вакансії зафіксовано всередині HART; роботодавцю його не надіслано.");}}>Зафіксувати інтерес</button></article>)}</div>
      <small>Заявки зберігаються всередині HART і не передаються роботодавцям. Текст згоди потребує юридичного погодження.</small>
      <div className="records">{workspace.employment.map(item=><article className="record" key={item.id}><div><b>{item.opportunity_title}</b><p>{item.status}</p></div>{item.status==="submitted"&&<button className="secondary" onClick={()=>void run(()=>hartApi.withdrawEmploymentApplication(accessToken,item.id))}>Відкликати</button>}</article>)}</div>
    </section>}

    {veteran&&page===10&&<section className="panel">
      <h2>Перевірені партнери</h2>
      {workspace.partnerConsent&&<div className="consent"><p>{workspace.partnerConsent.text}</p><small>{workspace.partnerConsent.disclosure} · Версія {workspace.partnerConsent.version}</small><label><input type="checkbox" checked={partnerConsentAccepted} onChange={e=>setPartnerConsentAccepted(e.target.checked)}/> Я погоджуюся з умовами внутрішнього запиту.</label></div>}
      <div className="records">{workspace.partners.map(org=><article className="record" key={org.id}><div><b>{org.name}</b><p>{org.service_types.join(" · ")}</p></div>{org.service_types.map(type=><button key={type} className="secondary" disabled={busy||!partnerConsentAccepted} onClick={()=>{const consent=workspace.partnerConsent;if(!consent)return;void run(async()=>{await hartApi.createPartnerReferral(accessToken,org.id,type,consent.version);setPartnerConsentAccepted(false);},"Запит зафіксовано всередині HART; партнеру його не надіслано.");}}>Запит: {type}</button>)}</article>)}</div>
      <small>Направлення не передаються зовнішнім організаціям у цій версії. Текст згоди потребує юридичного погодження.</small>
      <div className="records">{workspace.referrals.map(item=><article className="record" key={item.id}><div><b>{item.organization_name}</b><p>{item.service_type} · {item.status}</p></div>{item.status==="submitted"&&<button className="secondary" onClick={()=>void run(()=>hartApi.withdrawPartnerReferral(accessToken,item.id))}>Відкликати</button>}</article>)}</div>
    </section>}

    {(admin||auditor||coordinator)&&<section className="panel"><h2>Агрегована аналітика</h2>{workspace.analytics?.items?.length?<div className="records">{workspace.analytics.items.map((row,i)=><div key={i} className="record"><span>{row.code==="open_case_mean_hours"?"Середній час від відкриття, год":"Кількість звернень"} · {row.date} · {Object.values(row.dimension).join(" · ")}</span><b>{row.value}</b></div>)}</div>:<p>Немає даних для показу.</p>}<small>Показуються лише агрегати з порогом мінімальної когорти. Це не формальна гарантія диференційної приватності.</small></section>}
    {(operator||admin||auditor)&&<Integrations token={accessToken}/>}
    </>}
    <footer>HART-ARCH-001 · Доступ визначається серверними ролями та RLS. Працюйте лише з вигаданими даними.</footer>
  </main>;
}

createRoot(document.getElementById("root")!).render(<React.StrictMode><App/></React.StrictMode>);
