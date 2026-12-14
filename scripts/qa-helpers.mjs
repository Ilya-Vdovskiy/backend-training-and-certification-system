import assert from "node:assert/strict";
import {randomBytes} from "node:crypto";

export const base=new URL(process.env.QA_BASE_URL||"http://127.0.0.1:15082");
if(process.env.QA_ALLOW_WRITES!=="isolated"||!["127.0.0.1","localhost","[::1]"].includes(base.hostname))throw Error("Use an isolated local API with QA_ALLOW_WRITES=isolated");
export const checks=[];
export const password=()=>randomBytes(18).toString("base64url");
export const rows=data=>Array.isArray(data)?data:data.items;
export class Client{
 token="";cookies=new Map();
 constructor(name,cookie=false){this.name=name;this.cookie=cookie}
 async call(method,path,body,expected=200,extra={}){
  const headers={...(this.token?{Authorization:`Bearer ${this.token}`}:{})};
  if(this.cookie){headers.Cookie=[...this.cookies].map(([k,v])=>`${k}=${v}`).join("; ");headers.Origin=base.origin;if(!["GET","HEAD"].includes(method))headers["X-CSRF-Guard"]="1"}
  const form=body instanceof FormData;if(body!==undefined&&!form)headers["Content-Type"]="application/json";
  Object.assign(headers,extra.headers||{});for(const k of extra.omitHeaders||[])delete headers[k];
  const response=await fetch(new URL(`/api/v1${path}`,base),{method,headers,body:body===undefined?undefined:form?body:JSON.stringify(body),signal:AbortSignal.timeout(extra.timeout||30000)});
  for(const c of response.headers.getSetCookie()){const pair=c.split(";",1)[0],index=pair.indexOf("=");this.cookies.set(pair.slice(0,index),pair.slice(index+1))}
  const raw=await response.text(),pass=(Array.isArray(expected)?expected:[expected]).includes(response.status);
  checks.push({actor:this.name,method,path,status:response.status,expected,pass});
  assert.ok(pass,`${this.name} ${method} ${path}: expected ${expected}, got ${response.status}: ${raw.slice(0,400)}`);
  if(extra.response)return{response,raw};
  return raw&&response.headers.get("Content-Type")?.includes("json")?JSON.parse(raw):raw;
 }
 get(path,expected=200){return this.call("GET",path,undefined,expected)}
 post(path,body,expected=200,extra){return this.call("POST",path,body,expected,extra)}
 async login(account,expected=200){
  const auth=await this.post("/auth/login",{login:account.login,password:account.password},expected);if(expected!==200)return this;
  if(!this.cookie){assert.ok(auth.access_token);this.token=auth.access_token}else assert.ok(!auth.access_token&&this.cookies.get(base.protocol === "https:" ? "__Host-lms_session" : "lms_session"));
  const me=await this.get("/auth/me");
  if(me.must_change_password){const next=password();await this.post("/auth/change-password",{current_password:account.password,new_password:next},204);account.password=next;this.token="";await this.login(account)}
  return this;
 }
}
export async function organization(superClient,key){
 const account={login:`qa.${Date.now().toString(36)}.${key}`,password:password()};
 const org=await superClient.post("/platform/organizations",{organization:{name:`QA ${key} ${Date.now()}`,email:`${account.login}@example.test`,city:"Москва",street:"Учебная",house_number:"1",venue_type:"other"},owner:{first_name:"Тест",last_name:"Руководитель",email:`${account.login}@example.test`,...account}},201);
 account.id=org.owner.id;account.organization_id=org.id;
 const client=await new Client(`${key}.owner`).login(account);
 return{org,account,client};
}
export async function user(owner,key,department,role="employee",managed=[]){const account={login:`qa.${Date.now().toString(36)}.${key}`,password:password()};const row=await owner.post("/admin/users",{first_name:"Тест",last_name:key,email:`${account.login}@example.test`,position:"Специалист",status:"active",role,subdivision_id:department, ...(managed.length?{subdivision_ids:managed}:{}),...account},201);Object.assign(account,row);const client=await new Client(key,role==="employee").login(account);return{account,client}}
