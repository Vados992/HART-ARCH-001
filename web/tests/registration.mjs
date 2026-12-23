// Test the compiled portal against the Go server and an isolated PostgreSQL.
// The only session fixture is an existing synthetic IdP login.
import assert from "node:assert/strict"
import {setTimeout as wait} from "node:timers/promises"
import {build} from "vite"
import {JSDOM} from "jsdom"

const api=process.env.HART_WEB_TEST_API
assert.match(api,/^http:\/\/127\.0\.0\.1:\d+$/)
const authority="https://login.invalid"
const result=await build({
 logLevel:"silent",
 define:{
  "import.meta.env.VITE_OIDC_ISSUER":JSON.stringify(authority),
  "import.meta.env.VITE_OIDC_CLIENT_ID":JSON.stringify("test"),
  "import.meta.env.VITE_HART_API_URL":JSON.stringify(api),
  "process.env.NODE_ENV":JSON.stringify("production")
 },
 build:{write:false,minify:false,lib:{entry:"src/main.tsx",formats:["iife"],name:"Portal"}}
})
const code=(Array.isArray(result)?result[0]:result).output.find(v=>v.type==="chunk").code
const tabs=[]
function open(token){
 const {window:w}=new JSDOM('<div id="root"></div>',{url:"https://portal.invalid",runScripts:"outside-only"})
 tabs.push(w)
 Object.assign(w,{TextDecoder,TextEncoder,AbortController,Response,Request,Headers,scrollTo(){}})
 w.fetch=(url,init)=>{
  assert.equal(new URL(url).origin,api)
  return fetch(url,init)
 }
 w.sessionStorage.setItem("oidc.user:"+authority+":test",JSON.stringify({
  access_token:token,token_type:"Bearer",expires_at:Math.floor(Date.now()/1000)+3600,profile:{sub:token}
 }))
 w.eval(code)
 return w.document
}
async function until(doc,fn){
 for(let i=0;i<180;i++){
  const v=fn()
  if(v)return v
  await wait(25)
 }
 throw Error("Portal did not reach expected state: "+doc.body.textContent.slice(0,320))
}
const element=(doc,selector)=>until(doc,()=>doc.querySelector(selector))
const click=async(doc,text)=>(await until(doc,()=>Array.from(doc.querySelectorAll("button")).find(b=>!b.disabled&&b.textContent.trim()===text))).click()
try{
 const applicant=open("web-applicant")
 await click(applicant,"Подати заявку")
 const proof=(await element(applicant,".ticket strong")).textContent
 const staff=open("operator")
 await click(staff,"Розглянути")
 assert(!staff.body.textContent.includes(proof))
 const field=await element(staff,"[name=code]")
 field.value=proof
 staff.querySelector("[name=verified]").click()
 await click(staff,"Надати доступ")
 await element(staff,".notice")
 const vet=open("web-applicant")
 await click(vet,"Заповніть профіль для доступу до планів та заявок")
 const name=await element(vet,"[name=display_name]")
 name.value="Тестовий кабінет"
 await click(vet,"Зберегти")
 await element(vet,".notice")
 await click(vet,"Головна")
 await element(vet,".directions")
 const tiles=()=>[...vet.querySelectorAll(".directions button")]
 assert.equal(tiles().length,12)
 for(let i=0;i<12;i++){
  tiles()[i].click()
  await element(vet,".pageTitle")
  assert.equal(vet.querySelector(".error"),null)
  if(i===0){
   vet.querySelector("[name=title]").value="Навчання онлайн"
   await click(vet,"Створити звернення")
   await until(vet,()=>vet.querySelector(".record b")?.textContent==="Навчання онлайн")
  }
  await click(vet,"Головна")
  await element(vet,".directions")
 }
 assert.match(vet.querySelector(".welcome").textContent,/Активні звернення · 1/)
 assert.equal(staff.querySelector(".directions"),null)
 console.log("Portal registration, staff approval, veteran profile, case and 12 sections passed")
}finally{
 for(const tab of tabs)tab.close()
}
