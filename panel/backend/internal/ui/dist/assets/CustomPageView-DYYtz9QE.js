import{r as Z,j as T,R as Ee}from"./react-CQbZUORi.js";import{bc as Re,u as Ye,bd as J,be as ct}from"./index-CLPs1Uxk.js";import{a as dt,u as pt}from"./router-CncShCvU.js";const ut=2048;function ft(t,o){if(!Number.isSafeInteger(t)||t<=0||typeof o!="string"||o.length>ut||/[\u0000-\u001f\u007f]/.test(o)||o.includes("#"))return null;const e=`/api/instances/${t}`;if(o==="")return e;if(!o.startsWith("/")||o.startsWith("//"))return null;const n=o.indexOf("?"),s=n===-1?o:o.slice(0,n);if(s.includes("\\"))return null;const a=s.toLowerCase();if(/%(2e|2f|5c)/.test(a)||s.split("/").some(d=>d===".."))return null;let r;try{r=new URL(s+(n===-1?"":o.slice(n)),"https://panel.invalid")}catch{return null}if(r.origin!=="https://panel.invalid")return null;const l=r.pathname;return l===e||l.startsWith(e+"/")?l+r.search:l==="/api"||l.startsWith("/api/")?null:e+l+r.search}function Xe(t,o,e,n,s){const r=`${o==="https:"?"wss:":"ws:"}//${t}/api/instances/${e}/${n==="startup"?"startup":n==="workflow"?"workflow":"terminal"}`,l=[],d=String((s==null?void 0:s.terminal)??"").trim().toLowerCase().replace(/\s+/g,"_").replace(/[^a-z0-9_-]/g,"").slice(0,64);d&&l.push(`terminal=${encodeURIComponent(d)}`);const c=String((s==null?void 0:s.timeout)??"").trim().replace(/[^0-9]/g,"").slice(0,6);return c&&c!=="0"&&l.push(`timeout=${encodeURIComponent(c)}`),l.length>0?`${r}?${l.join("&")}`:r}function bt(t){const o=String(t??"").replace(/\s+/g,"");if(!/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(o)||o.length%4!==0)throw new Error("uploadFile: invalid base64 payload");const e=atob(o),n=new Uint8Array(e.length);for(let s=0;s<e.length;s++)n[s]=e.charCodeAt(s);return n}function mt(t){const o=new Uint8Array(t),e=32768;let n="";for(let s=0;s<o.length;s+=e)n+=String.fromCharCode.apply(null,Array.from(o.subarray(s,s+e)));return btoa(n)}window.KSPageSDK=null;function kt(t,o){if(typeof o!="string")return null;const e=o.trim();if(!e||e.length>2048||/^[a-z][a-z0-9+.-]*:/i.test(e)||e.startsWith("//"))return null;const n=e.indexOf("?");if((n>=0?e.slice(0,n):e).split("/").some(r=>r==="."||r===".."))return null;const a=`/instances/${t}`;return e===a||e.startsWith(a+"/")||e.startsWith(a+"?")?e:null}const gt=/^[a-z0-9_-]{1,64}$/;function Te(t){return typeof t=="string"&&gt.test(t)}function Ce(t,o,e){try{const n=String(t??""),s=n.startsWith("#")?n.slice(1):n;if(!s)return e;const r=new URLSearchParams(s).get("tab");if(r!==null&&Te(r)&&o.includes(r))return r}catch{}return e}function ht(t){return`#tab=${t}`}function vt(t){if(!Te(t))return!1;try{if(typeof window>"u")return!1;if(window.history&&typeof window.history.replaceState=="function")window.history.replaceState(null,"",ht(t));else if(window.location)window.location.hash=`tab=${t}`;else return!1;return!0}catch{return!1}}function xt(t,o){const[e,n]=Z.useState(()=>typeof window>"u"||typeof window.location>"u"?o:Ce(window.location.hash,t,o)),s=Z.useRef(t);s.current=t;const a=Z.useRef(o);a.current=o,Z.useEffect(()=>{if(typeof window>"u"||typeof window.addEventListener>"u")return;const l=()=>{try{n(Ce(window.location.hash,s.current,a.current))}catch{}};return window.addEventListener("hashchange",l),()=>{try{window.removeEventListener("hashchange",l)}catch{}}},[]);const r=Z.useCallback(l=>{!s.current.includes(l)||!Te(l)||(n(l),vt(l))},[]);return[e,r]}function ke(t,o){const e=(t||"").trim();return e?e.startsWith("<")?`Panel unreachable (HTTP ${o})`:e.length>300?e.slice(0,300)+"…":e:`HTTP ${o}`}function Me(t){return"'"+String(t).replace(/'/g,"'\\''")+"'"}function ge(t,o,e){try{return getComputedStyle(t).getPropertyValue(o).trim()||e}catch{return e}}function yt(t){return(Array.isArray(t)?t:[]).slice(-120).map(e=>{if(typeof e=="number")return{label:"",value:Number.isFinite(e)?e:0};const n=Number(e==null?void 0:e.value);return{label:String((e==null?void 0:e.label)??""),value:Number.isFinite(n)?n:0}})}function wt(t,o,e){if(!t||typeof t.appendChild!="function")throw new Error("sdk.chart: el must be an HTMLElement");const n=t,s=(e==null?void 0:e.kind)==="line"?"line":"bars",a=document.createElement("canvas");a.style.width="100%",n.appendChild(a);function r(){const l=yt(o),d=Math.min(3,Math.max(1,Math.floor(window.devicePixelRatio||1))),c=Math.max(80,Math.floor(n.clientWidth||300)),b=120;a.style.height=`${b}px`,a.width=Math.floor(c*d),a.height=Math.floor(b*d);const i=a.getContext("2d");if(!i)return;i.setTransform(d,0,0,d,0,0),i.clearRect(0,0,c,b);const p=String((e==null?void 0:e.color)||"").trim()||ge(n,"--ks-info","#38bdf8"),g=ge(n,"--ks-card-border","rgba(255,255,255,0.10)"),$=ge(n,"--ks-muted","#9ca3af");if(l.length===0){i.fillStyle=$,i.font="12px sans-serif",i.textAlign="center",i.fillText("No data yet",c/2,b/2);return}i.fillStyle=g,i.fillRect(0,b-17,c,1);const m=Math.max(1e-9,...l.map(I=>Math.max(0,I.value))),_=8,z=20,N=b-_-z,C=I=>l.length===1?c/2:4+I*(c-8)/(l.length-1),k=I=>b-z-Math.max(0,I)/m*N;if(s==="line")i.strokeStyle=p,i.lineWidth=2,i.beginPath(),l.forEach((I,B)=>{B===0?i.moveTo(C(B),k(I.value)):i.lineTo(C(B),k(I.value))}),i.stroke();else{const I=c/l.length;l.forEach((B,S)=>{const A=Math.max(2,Math.max(0,B.value)/m*N);i.fillStyle=p,i.globalAlpha=S===l.length-1?1:.45,i.fillRect(S*I+1,b-z-A,Math.max(1,I-2),A)}),i.globalAlpha=1}i.fillStyle=$,i.font="10px sans-serif",i.textAlign="center";const P=Math.max(1,Math.ceil(l.length/6));for(let I=0;I<l.length;I+=P){const B=l[I].label;B&&i.fillText(B.slice(0,12),C(I),b-4)}}return r(),window.addEventListener("resize",r),()=>{window.removeEventListener("resize",r);try{a.remove()}catch{}}}function ae(t){return t.replace(/&/g,"&amp;").replace(/</g,"&lt;").replace(/>/g,"&gt;").replace(/"/g,"&quot;").replace(/'/g,"&#39;")}function $t(t){const o=(t??"").trim();return o?/^(https?:|mailto:)/i.test(o)?o:/^[a-z][a-z0-9+.-]*:/i.test(o)?"#":o:"#"}function _t(t){const o=String(t??"").split(`
`),e=[];let n=[],s=null;const a=()=>{if(n.length===0){s=null;return}const l=s==="ol"?"ol":"ul";e.push(`<${l}>${n.join("")}</${l}>`),n=[],s=null},r=l=>{const d=[],c=/(\*\*([^*]+)\*\*|\*([^*]+)\*|`([^`]+)`|\[([^\]]+)\]\(([^)]+)\))/g;let b=0,i;for(;(i=c.exec(l))!==null;)d.push(ae(l.slice(b,i.index))),i[2]!==void 0?d.push(`<strong>${ae(i[2])}</strong>`):i[3]!==void 0?d.push(`<em>${ae(i[3])}</em>`):i[4]!==void 0?d.push(`<code>${ae(i[4])}</code>`):d.push(`<a href="${ae($t(i[6]))}" target="_blank" rel="noreferrer">${ae(i[5])}</a>`),b=i.index+i[0].length;return d.push(ae(l.slice(b))),d.join("")};for(const l of o){const d=l.trim();if(/^#{1,3}\s/.test(d)){a();const c=d.match(/^#+/)[0].length,b=r(d.replace(/^#+\s/,""));e.push(c===1?`<h1>${b}</h1>`:c===2?`<h2>${b}</h2>`:`<h3>${b}</h3>`)}else/^---\s*$/.test(d)?(a(),e.push("<hr />")):/^[-*]\s/.test(d)?(s==="ol"&&a(),s="ul",n.push(`<li>${r(d.replace(/^[-*]\s/,""))}</li>`)):/^\d+\.\s/.test(d)?(s==="ul"&&a(),s="ol",n.push(`<li>${r(d.replace(/^\d+\.\s/,""))}</li>`)):d===""?a():(a(),e.push(`<p>${r(d)}</p>`))}return a(),e.join(`
`)}let pe=null,fe=null;function Le(t){return t.includes("/api/csrf-token")||t.includes("/api/auth/")||t.includes("/api/nodes/heartbeat")||t.includes("/api/edge/tunnel")}async function Ie(){return pe||(fe||(fe=fetch("/api/csrf-token",{credentials:"include"}).then(t=>t.ok?t.json():null).then(t=>(pe=t&&typeof t.csrf_token=="string"?t.csrf_token:null,pe)).catch(()=>null).finally(()=>{fe=null})),fe)}function St(){pe=null}function Et(t,o=[],e="",n={}){const s=`/api/instances/${t.id}`,a=new Map,r=3e4;function l(u,f){if(f!=null&&f.signal)return fetch(u,{...f,credentials:"include"});const h=new AbortController,x=setTimeout(()=>h.abort(),r);return fetch(u,{...f,signal:h.signal,credentials:"include"}).finally(()=>{clearTimeout(x)})}function d(u){return u instanceof DOMException&&u.name==="AbortError"?new Error("request timed out after 30s"):u}function c(u,f){const h=String((f==null?void 0:f.method)||"GET").toUpperCase();return h!=="POST"&&h!=="PUT"&&h!=="PATCH"&&h!=="DELETE"?!1:!Le(u)}async function b(u,f){if(!c(u,f))return f;const h=await Ie();return h?{...f,headers:{...(f==null?void 0:f.headers)||{},"X-CSRF-Token":h}}:f}async function i(u,f,h=!1){let x;try{x=await l(u,await b(u,f))}catch(M){throw d(M)}if(!h&&x.status===403&&!Le(u)){const M=await x.text();if(M.toLowerCase().includes("csrf")){St();const w=await Ie();if(w)return i(u,{...f,headers:{...(f==null?void 0:f.headers)||{},"X-CSRF-Token":w}},!0)}throw new Error(ke(M,x.status))}return x}async function p(u,f){const h=f==null?void 0:f.body,x=typeof FormData<"u"&&h instanceof FormData,M={};h!=null&&!x&&(M["Content-Type"]="application/json");const w=await i(u,{...f,headers:{...M,...(f==null?void 0:f.headers)||{}}});if(!w.ok){const ie=await w.text();throw new Error(ke(ie,w.status))}const D=w.headers.get("content-type")||"",Y=await w.text();if(D.includes("json"))try{return JSON.parse(Y)}catch{}return Y}async function g(u){return p("/api/instance-pages/execute-action",{method:"POST",body:JSON.stringify({instance_id:t.id,page_slug:e,...u})})}async function $(u,f){const h=o.find(x=>x.name===u);return h?g({type:h.type,command:h.command,path:h.path,content:h.content,args:h.args?[...h.args]:void 0,env:h.env?{...h.env}:void 0,timeout:h.timeout,mode:h.mode,names:h.names?[...h.names]:void 0,dest:h.dest,...f}):{ok:!1,error:`No saved action named "${u}" on this page`}}async function m(u,f){const h=ft(t.id,u);if(h==null)throw new Error(`fetchPanel: only /api/instances/${t.id}/… paths are allowed`);return p(h,f)}function _(u,f){return a.has(u)||a.set(u,new Set),a.get(u).add(f),()=>{var h;return(h=a.get(u))==null?void 0:h.delete(f)}}function z(u,f){var h;(h=a.get(u))==null||h.forEach(x=>{try{x(f)}catch(M){console.error("Event callback error:",M)}})}function N(u,f){const h=_(u,x=>{h(),f(x)});return h}const C=`ks_page_${t.id}_`,k={get:u=>Promise.resolve(localStorage.getItem(C+u)),set:(u,f)=>Promise.resolve(localStorage.setItem(C+u,f)),delete:u=>Promise.resolve(localStorage.removeItem(C+u)),clear:()=>Promise.resolve(Object.keys(localStorage).filter(u=>u.startsWith(C)).forEach(u=>localStorage.removeItem(u))),keys:()=>Promise.resolve(Object.keys(localStorage).filter(u=>u.startsWith(C)).map(u=>u.slice(C.length)))};function P(){return`instance_id=${encodeURIComponent(String(t.id))}&page_slug=${encodeURIComponent(e)}`}const I={get:async u=>{const f=await p(`/api/instance-pages/kv?${P()}`,{method:"GET"}),h=Array.isArray(f==null?void 0:f.entries)?f.entries.find(x=>(x==null?void 0:x.k)===u):void 0;return h?String(h.v):null},set:async(u,f)=>{if(typeof f!="string")return Promise.reject(new Error("kv.set: value must be a string"));await p(`/api/instance-pages/kv?${P()}`,{method:"PUT",body:JSON.stringify({k:u,v:f})})},delete:async u=>{await p(`/api/instance-pages/kv?${P()}&k=${encodeURIComponent(u)}`,{method:"DELETE"})},keys:async()=>{const u=await p(`/api/instance-pages/kv?${P()}`,{method:"GET"});return Array.isArray(u==null?void 0:u.entries)?u.entries.map(f=>String((f==null?void 0:f.k)??"")).filter(f=>f!==""):[]}};function B(u,f,h){return new WebSocket(Xe(window.location.host,window.location.protocol,t.id,f,h),u)}const S=encodeURIComponent;async function A(u,f){const h=await i(u,f);if(!h.ok)throw new Error(ke(await h.text(),h.status));return{base64:mt(await h.arrayBuffer()),contentType:h.headers.get("content-type")||"application/octet-stream"}}async function O(u,f,h){const x=bt(f);await p(`${s}/files?op=upload&path=${S(u)}`,{method:"POST",headers:{"Content-Type":h||"application/octet-stream"},body:x})}async function j(u){const f=await A(`${s}/files/read?path=${S(u)}`);return{name:String(u).split("/").pop()||"download",...f}}function H(u,f="info"){window.dispatchEvent(new CustomEvent("ks-toast",{detail:{message:u,type:f}}))}function E(u){window.dispatchEvent(new CustomEvent("ks-modal",{detail:u}))}function R(u,f,h){const x=String(u||"download.txt").split("/").pop()||"download.txt",M=new Blob([String(f??"")],{type:h||"text/plain;charset=utf-8"}),w=URL.createObjectURL(M),D=document.createElement("a");D.href=w,D.download=x,document.body.appendChild(D),D.click(),setTimeout(()=>{try{document.body.removeChild(D)}catch{}URL.revokeObjectURL(w)},100)}async function v(u){const f=String(u??"");try{await navigator.clipboard.writeText(f);return}catch{}const h=document.createElement("textarea");h.value=f,h.setAttribute("readonly",""),h.style.position="fixed",h.style.opacity="0",document.body.appendChild(h),h.select();try{document.execCommand("copy")}finally{try{document.body.removeChild(h)}catch{}}}function L(u){const f=Number(u);if(!Number.isFinite(f)||f<0)return"—";if(f<1024)return`${Math.floor(f)} B`;const h=["KB","MB","GB","TB"];let x=f/1024,M=0;for(;x>=1024&&M<h.length-1;)x/=1024,M++;return`${x>=100?Math.round(x):Math.round(x*10)/10} ${h[M]}`}function q(u){const f=typeof u=="string"?Date.parse(u):Number(u);if(!Number.isFinite(f))return"—";const h=f>1e12?f:f*1e3,x=Math.max(0,Math.floor((Date.now()-h)/1e3));if(x<5)return"just now";if(x<60)return`${x}s ago`;const M=Math.floor(x/60);if(M<60)return`${M}m ago`;const w=Math.floor(M/60);if(w<24)return`${w}h ago`;const D=Math.floor(w/24);return D<30?`${D}d ago`:new Date(h).toLocaleDateString()}function W(u,f=250){let h=null;return(...x)=>{h&&clearTimeout(h),h=setTimeout(()=>{h=null,u(...x)},Math.max(0,f))}}function U(u,f,h=5e3){let x=!1;async function M(){if(!x){try{const w=await g(u);x||f(w)}catch(w){x||f({ok:!1,error:w instanceof Error?w.message:String(w)})}x||setTimeout(M,h)}}return M(),()=>{x=!0}}return{instance:t,pageSlug:e,actions:o,runAction:$,config:n,executeAction:g,fetchPanel:m,shell:(u,f,h,x)=>g({type:"shell",command:u,args:f,env:h,timeout:x}),readFile:u=>g({type:"read_file",path:u}).then(f=>f.ok?f.data??f.stdout??"":Promise.reject(new Error(f.error??f.stderr??"Read failed"))),writeFile:(u,f)=>g({type:"write_file",path:u,content:f}),listFiles:u=>g({type:"list_files",path:u}).then(f=>f.ok?f.data??[]:Promise.reject(new Error(f.error??f.stderr??"List failed"))),deleteFile:u=>g({type:"shell",command:`rm -rf -- ${Me(u)}`}),createDirectory:u=>g({type:"shell",command:`mkdir -p -- ${Me(u)}`}),docker:(u,f)=>g({type:"docker",command:u,args:f}),kvm:(u,f)=>g({type:"kvm",command:u,args:f}),lxd:(u,f)=>g({type:"lxd",command:u,args:f}),subscribe:U,navigate:u=>{window.dispatchEvent(new CustomEvent("ks-navigate",{detail:{to:u}}))},useHashRoute:xt,toast:H,confirm:u=>Re({title:"Please confirm",message:u}),prompt:(u,f="")=>Promise.resolve(window.prompt(u,f)),modal:E,downloadText:R,copyText:v,formatBytes:L,timeAgo:q,debounce:W,chart:(u,f,h)=>wt(u,f,h),markdown:u=>_t(u),on:_,emit:z,once:N,storage:k,kv:I,connectWS:B,statPath:u=>m(`/files?op=stat&path=${S(u)}`),renamePath:(u,f)=>m(`/files?op=rename&path=${S(u)}&to=${S(f)}`,{method:"POST"}).then(()=>{}),copyPath:(u,f)=>m(`/files?op=copy&path=${S(u)}&to=${S(f)}`,{method:"POST"}).then(()=>{}),chmodPath:(u,f)=>m(`/files?op=chmod&path=${S(u)}&mode=${S(f)}`,{method:"POST"}).then(()=>{}),archivePaths:(u,f,h)=>m(`/files?op=archive&path=${S(u)}&to=${S(h)}`,{method:"POST",body:JSON.stringify({names:f})}),extractArchive:(u,f)=>m(`/files?op=extract&path=${S(u)}${f?`&to=${S(f)}`:""}`,{method:"POST"}).then(()=>{}),searchFiles:(u,f,h=100)=>m(`/files?op=search&path=${S(u)}&q=${S(f)}&limit=${h}`),uploadFromUrl:(u,f)=>m("/files/url",{method:"POST",body:JSON.stringify({url:f,path:u.endsWith("/")?u:`${u}/`})}).then(()=>{}),uploadFile:O,downloadFile:j,listPorts:async()=>{const u=await m("/ports");return Array.isArray(u)?u:u&&Array.isArray(u.allocations)?u.allocations:[]},savePorts:u=>m("/ports",{method:"PUT",body:JSON.stringify({ports:u})}).then(()=>{}),listAutomation:()=>m("/automation/"),listAutomationRuns:(u=50)=>m(`/automation/runs?limit=${u}`),runAutomationJob:u=>m(`/automation/${u}/run`,{method:"POST"}),deleteAutomationJob:u=>m(`/automation/${u}`,{method:"DELETE"}).then(()=>{}),createAutomationJob:u=>m("/automation/",{method:"POST",body:JSON.stringify(u)}),updateAutomationJob:(u,f)=>m(`/automation/${u}`,{method:"PUT",body:JSON.stringify(f)}).then(()=>{}),downloadAutomation:u=>A(`${s}/automation/${u}/download`).then(f=>({base64:f.base64})),importAutomationURL:u=>m("/automation/import/url",{method:"POST",body:JSON.stringify({url:u})}),listSecrets:()=>m("/secrets/"),setSecret:(u,f)=>m("/secrets/",{method:"POST",body:JSON.stringify({key:u,value:f})}).then(()=>{}),deleteSecret:u=>m(`/secrets/${S(u)}`,{method:"DELETE"}).then(()=>{}),revealSecret:u=>m(`/secrets/${S(u)}`),saveEnv:u=>m("",{method:"PUT",body:JSON.stringify({config:{env:u}})}),power:u=>["start","stop","restart","kill"].includes(u)?m(`/${u}`,{method:"POST"}).then(()=>{}):Promise.reject(new Error(`power: unknown action "${u}"`)),reinstall:()=>m("/reinstall",{method:"POST"}),updateIdentity:u=>m("/identity",{method:"PUT",body:JSON.stringify(u)}).then(()=>{}),getMetrics:()=>m("/metrics"),listProcesses:async()=>{const u=await m("/processes");return Array.isArray(u)?u:[]},killProcess:(u,f)=>{const h=`pid=${S(String(u))}${f?`&signal=${S(f)}`:""}`;return m(`/processes/kill?${h}`,{method:"POST"})},listAudit:async(u=100)=>{const f=await m(`/audit?limit=${u}`);return Array.isArray(f)?f:Array.isArray(f==null?void 0:f.rows)?f.rows:[]},getSftp:()=>m("/sftp"),enableSftp:()=>m("/sftp/enable",{method:"POST"}),rotateSftp:()=>m("/sftp/rotate",{method:"POST"}),disableSftp:()=>m("/sftp/disable",{method:"POST"}),revealSftp:()=>m("/sftp?reveal=1"),sendActionStdin:(u,f)=>m(`/actions/${S(u)}/stdin`,{method:"POST",body:JSON.stringify({data:f})}),sendInstallStdin:u=>m("/install/stdin",{method:"POST",body:JSON.stringify({data:u})})}}function At(t){return/[A-Za-z_$]/.test(t)}function te(t){return/[A-Za-z0-9_$]/.test(t)}function Rt(t){const o=t.split(`
`),e=[];let n=!1;const s=/^\s*import\s+(.+?)\s+from\s+['"]react['"]\s*;?\s*$/,a=/^\s*import\s+['"]react['"]\s*;?\s*$/;for(const c of o){const b=c.trim();if(a.test(b)){n=!0,e.push("// (dropped side-effect import of react: runtime already in scope)");continue}const i=b.match(s);if(i){n=!0;const p=i[1].trim(),g=p.match(/^\*\s+as\s+([A-Za-z_$][A-Za-z0-9_$]*)$/);if(g){e.push(`const ${g[1]} = React;`);continue}const $=p.match(/^([A-Za-z_$][A-Za-z0-9_$]*)?\s*,?\s*(\{[^}]*\})?$/);if($){const m=$[2];if(m){const _=m.slice(1,-1).split(",").map(z=>z.trim()).filter(Boolean).map(z=>{const N=z.match(/^([A-Za-z_$][A-Za-z0-9_$]*)\s+as\s+([A-Za-z_$][A-Za-z0-9_$]*)$/);return N?`${N[1]}: ${N[2]}`:z}).join(", ");e.push(_?`const {${_}} = React;`:"// (react import: nothing to bind)")}else e.push("// (dropped default react import: React already in scope)");continue}throw new Error(`unsupported react import shape: ${b.slice(0,80)} — use \`import { useState } from 'react'\` or plain script`)}e.push(c)}const r=ne(e.join(`
`)),l=/(^|[^A-Za-z0-9_$])((import|export)\b[^\n]{0,60})/g;let d;for(;(d=l.exec(r))!==null;){const c=d[2].trim();if(!/^export\s+(const|let|var|async|function|class|enum|namespace|interface|type|declare)\b/.test(c))throw new Error(`import/export is not supported here (${c.slice(0,60)}) — pages are private scripts (end with \`return Page;\`), React and sdk are already in scope; use sdk.* helpers instead`)}return{code:e.join(`
`),hadImport:n}}function ne(t){let o="",e=0;const n=t.length;let s="code",a=0;for(;e<n;){const r=t[e],l=e+1<n?t[e+1]:"";if(s==="code"){if(r==="/"&&l==="/"){s="line",o+="  ",e+=2;continue}if(r==="/"&&l==="*"){s="block",o+="  ",e+=2;continue}if(r==="'"){s="sq",o+=" ",e++;continue}if(r==='"'){s="dq",o+=" ",e++;continue}if(r==="`"){s="tpl",o+=" ",e++;continue}o+=r,e++;continue}if(s==="line"){r===`
`?(s="code",o+=`
`):o+=" ",e++;continue}if(s==="block"){r==="*"&&l==="/"?(s="code",o+="  ",e+=2):(o+=r===`
`?`
`:" ",e++);continue}if(s==="sq"){if(r==="\\"){o+="  ",e+=2;continue}if(r==="'"){s="code",o+=" ",e++;continue}o+=r===`
`?`
`:" ",e++;continue}if(s==="dq"){if(r==="\\"){o+="  ",e+=2;continue}if(r==='"'){s="code",o+=" ",e++;continue}o+=r===`
`?`
`:" ",e++;continue}if(r==="\\"){o+="  ",e+=2;continue}if(r==="`"&&a===0){s="code",o+=" ",e++;continue}if(r==="$"&&l==="{"){a++,o+="  ",e+=2;continue}if(r==="{"&&a>0||r==="}"&&a>0){r==="{"?a++:a--,o+=" ",e++;continue}o+=r===`
`?`
`:" ",e++}return o}function Tt(t){let o=!1,e=t;return e=et(e,()=>{o=!0}).code,e=jt(e,()=>{o=!0}),e=Ct(e,()=>{o=!0}),e=e.replace(/^[ \t]*type\s+[A-Za-z_$][A-Za-z0-9_$.]*[\s\S]*?;[ \t]*(?:\n|$)/gm,n=>n.includes("=")?(o=!0,`
`):n),e=Mt(e,()=>{o=!0}),e=Lt(e,()=>{o=!0}),{code:e,hadTS:o}}function He(t,o,e){let n=e;const s=t.length;let a="code";for(;n<s;){const r=t[n];if(a==="code"){if(r==="/"&&t[n+1]==="/"){a="line",n+=2;continue}if(r==="/"&&t[n+1]==="*"){a="block",n+=2;continue}if(r==="'"){a="sq",n++;continue}if(r==='"'){a="dq",n++;continue}if(r==="`"){a="tpl",n++;continue}if(t.startsWith(o,n)&&!te(t[n-1]??"")&&t[n-1]!=="."&&!te(t[n+o.length]??""))return n;n++;continue}if(a==="line"){r===`
`&&(a="code"),n++;continue}if(a==="block"){if(r==="*"&&t[n+1]==="/"){a="code",n+=2;continue}n++;continue}if(r==="\\"){n+=2;continue}(a==="sq"&&r==="'"||a==="dq"&&r==='"'||a==="tpl"&&r==="`")&&(a="code"),n++}return-1}function Qe(t,o){let e=0,n=o;const s=t.length;let a="code";for(;n<s;){const r=t[n];if(a==="code"){if(r==="/"&&t[n+1]==="/"){a="line",n+=2;continue}if(r==="/"&&t[n+1]==="*"){a="block",n+=2;continue}if(r==="'"){a="sq",n++;continue}if(r==='"'){a="dq",n++;continue}if(r==="`"){a="tpl",n++;continue}if(r==="{"&&e++,r==="}"&&(e--,e===0))return n+1;n++;continue}if(a==="line"){r===`
`&&(a="code"),n++;continue}if(a==="block"){if(r==="*"&&t[n+1]==="/"){a="code",n+=2;continue}n++;continue}if(r==="\\"){n+=2;continue}(a==="sq"&&r==="'"||a==="dq"&&r==='"'||a==="tpl"&&r==="`")&&(a="code"),n++}return-1}const zt=/^[+-]?(?:0[xX][\da-fA-F]+|0[oO][0-7]+|0[bB][01]+|(?:\d+(?:\.\d+)?|\.\d+)(?:[eE][+-]?\d+)?)$/;function qe(t){let o="",e=0;const n=t.length;let s="code";for(;e<n;){const a=t[e];if(s==="code"){if(a==="/"&&t[e+1]==="/"){s="line",e+=2;continue}if(a==="/"&&t[e+1]==="*"){s="block",e+=2;continue}if(a==="'"){s="sq",o+=a,e++;continue}if(a==='"'){s="dq",o+=a,e++;continue}if(a==="`"){s="tpl",o+=a,e++;continue}o+=a,e++;continue}if(s==="line"){a===`
`&&(s="code",o+=`
`),e++;continue}if(s==="block"){if(a==="*"&&t[e+1]==="/"){s="code",e+=2;continue}a===`
`&&(o+=`
`),e++;continue}if(o+=a,a==="\\"){o+=t[e+1]??"",e+=2;continue}(s==="sq"&&a==="'"||s==="dq"&&a==='"'||s==="tpl"&&a==="`")&&(s="code"),e++}return o}function Pt(t,o){let e=o;const n=[];for(;;){let s=e;for(;s>0&&(t[s-1]===" "||t[s-1]==="	"||t[s-1]===`
`||t[s-1]==="\r");)s--;let a=s;for(;a>0&&te(t[a-1]);)a--;const r=t.slice(a,s);if(r!=="export"&&r!=="const"&&r!=="declare")return{start:e,words:n};n.unshift(r),e=a}}function Ot(t,o,e){const n=ne(o),s=[];{let d=0,c=0,b=0;for(let i=0;i<=n.length;i++){const p=n[i]??"";p==="("||p==="["||p==="{"?d++:p===")"||p==="]"||p==="}"?d=Math.max(0,d-1):p==="<"&&/[A-Za-z0-9_$\]>)\]?]/.test(n[i-1]??"")?c++:p===">"&&c>0&&c--,(p===","||i===n.length)&&d===0&&c===0&&(s.push({from:b,to:i}),b=i+1)}}const a=[`const ${t} = {};`];let r=0,l=!0;for(const{from:d,to:c}of s){const b=o.slice(d,c),i=qe(b).trim();if(i==="")continue;const p=/^([A-Za-z_$][A-Za-z0-9_$]*)\s*(?:=\s*([\s\S]+))?$/.exec(i);if(!p)throw new Error(`invalid enum member: ${i.slice(0,40)} — expected Name or Name = value`);const g=p[1];let $="";if(p[2]!==void 0){const m=b.search(/=/),_=qe(b.slice(m+1)).trim();_!==""&&($=_)}if($===""){if(!l)throw new Error(`enum member ${g} needs an initializer because the previous member is not a number — same rule as TypeScript`);a.push(`${t}[${JSON.stringify(g)}] = ${r}; ${t}[${r}] = ${JSON.stringify(g)};`),r++}else if(zt.test($)){const m=Number($);a.push(`${t}[${JSON.stringify(g)}] = (${$}); ${t}[${m}] = ${JSON.stringify(g)};`),r=m+1,l=!0}else a.push(`${t}[${JSON.stringify(g)}] = (${$});`),l=!1}return e(),a.join(`
`)}function Nt(t,o){let e="",n=0;const s=t.length,a=[];let r=0,l="code";const d=()=>{if(!t.startsWith("export",n)||te(t[n-1]??"")||!/\s/.test(t[n+6]??"")||r!==0)return!1;const c=t.slice(n+6),b=/^\s+(default\b|[{*=]|\bfrom\b|declare\b|const\b|let\b|var\b|async\s+function\b|function\b|class\b|enum\b|namespace\b|interface\b|type\b)/.exec(c);if(!b)return!1;const i=b[1].replace(/\s+/g," ");if(i==="default"||i==="{"||i==="*"||i==="="||i==="from"||i==="declare")throw new Error(`export ${i} is not supported inside namespace ${o} — export plain declarations (const, function, class, enum, namespace) instead`);if(i==="interface"||i==="type")return n+=6,!0;let p=n+6+b[0].length-i.length;for(p+=(i==="async function"?"async function":i).length;p<s&&(t[p]===" "||t[p]==="	"||t[p]===`
`||t[p]==="\r");)p++;const $=/^[A-Za-z_$][A-Za-z0-9_$]*/.exec(t.slice(p,p+64));if(!$)throw new Error(`exported member in namespace ${o} needs a name — anonymous defaults are not supported`);return a.push($[0]),n+=6,!0};for(;n<s;){const c=t[n];if(l==="code"){if(c==="/"&&t[n+1]==="/"){l="line",e+="//",n+=2;continue}if(c==="/"&&t[n+1]==="*"){l="block",e+="/*",n+=2;continue}if(c==="'"){l="sq",e+=c,n++;continue}if(c==='"'){l="dq",e+=c,n++;continue}if(c==="`"){l="tpl",e+=c,n++;continue}if((c==="("||c==="["||c==="{")&&r++,(c===")"||c==="]"||c==="}")&&(r=Math.max(0,r-1)),c==="e"&&d())continue;e+=c,n++;continue}if(l==="line"){e+=c,c===`
`&&(l="code"),n++;continue}if(l==="block"){if(e+=c,c==="*"&&t[n+1]==="/"){e+="/",n+=2,l="code";continue}n++;continue}if(e+=c,c==="\\"){e+=t[n+1]??"",n+=2;continue}(l==="sq"&&c==="'"||l==="dq"&&c==='"'||l==="tpl"&&c==="`")&&(l="code"),n++}return{body:e,names:a}}function et(t,o){let e=t;for(;;){const n=He(e,"enum",0),s=He(e,"namespace",0);if(n===-1&&s===-1)break;const a=n!==-1&&(s===-1||n<s),r=a?n:s,l=a?4:9,{start:d,words:c}=Pt(e,r),b=c.includes("export"),i=c.includes("const"),p=c.includes("declare");if(c.some(k=>k!=="export"&&k!=="const"&&k!=="declare")||!a&&i||i&&p||b&&p)throw new Error(`invalid ${a?"enum":"namespace"} declaration (${c.join(" ")}) — use [export] [const] enum / [export] namespace`);let $=r+l;for(;$<e.length&&(e[$]===" "||e[$]==="	"||e[$]===`
`||e[$]==="\r");)$++;if(e.startsWith("//",$)){const k=e.indexOf(`
`,$);for($=k===-1?e.length:k+1;$<e.length&&(e[$]===" "||e[$]==="	"||e[$]===`
`||e[$]==="\r");)$++}const m=/^[A-Za-z_$][A-Za-z0-9_$]*/.exec(e.slice($,$+64));if(!m)throw new Error(`invalid ${a?"enum":"namespace"} declaration — a name must follow the keyword`);let _=$+m[0].length;for(;_<e.length&&(e[_]===" "||e[_]==="	"||e[_]===`
`||e[_]==="\r");)_++;if(e[_]!=="{")throw new Error(`invalid ${a?"enum":"namespace"} ${m[0]} — expected { but found ${JSON.stringify(e[_]??"end of input")}`);const z=Qe(e,_);if(z===-1)throw new Error(`unbalanced { in ${a?"enum":"namespace"} ${m[0]} — a closing } is missing`);if(p){o(),e=`${e.slice(0,d)}
${e.slice(z)}`;continue}const N=e.slice(_+1,z-1);let C;if(a){const k=Ot(m[0],N,o);C=`${b?"export ":""}${k}`}else{const k=et(N,o),P=Nt(k.code,m[0]);o(),C=`${b?"export ":""}const ${m[0]} = (() => {
${P.body}
return { ${P.names.join(", ")} };
})();`}e=`${e.slice(0,d)}${C}${e.slice(z)}`}return{code:e}}function jt(t,o){let e="",n=0;const s=t.length;let a="code",r=!0;for(;n<s;){const l=t[n];if(a==="code"){if(l==="/"&&t[n+1]==="/"){a="line",e+="//",r=!1,n+=2;continue}if(l==="/"&&t[n+1]==="*"){a="block",e+="/*",r=!1,n+=2;continue}if(l==="'"){a="sq",e+=l,r=!1,n++;continue}if(l==='"'){a="dq",e+=l,r=!1,n++;continue}if(l==="`"){a="tpl",e+=l,r=!1,n++;continue}if((l===" "||l==="	")&&r){e+=l,n++;continue}if(r){const d=t.slice(n,n+80);if(/^export\s+(const|let|var|async\s+function|function|class|enum|namespace|interface|type)\b/.exec(d)){o(),n+=6,r=!1;continue}const b=/^(?:export\s+)?declare\b/.exec(d);if(b){o();let i=n+b[0].length,p="code";for(;i<s;){const g=t[i];if(p==="code"){if(g==="/"&&t[i+1]==="/"){p="line",i+=2;continue}if(g==="/"&&t[i+1]==="*"){p="block",i+=2;continue}if(g==="'"){p="sq",i++;continue}if(g==='"'){p="dq",i++;continue}if(g==="`"){p="tpl",i++;continue}if(g==="{"){const $=Qe(t,i);i=$===-1?s:$;break}if(g===";"||g===`
`){i=g===";"?i+1:i;break}i++;continue}if(p==="line"){if(g===`
`){i++;break}i++;continue}if(p==="block"){if(g==="*"&&t[i+1]==="/"){p="code",i+=2;continue}i++;continue}if(g==="\\"){i+=2;continue}(p==="sq"&&g==="'"||p==="dq"&&g==='"'||p==="tpl"&&g==="`")&&(p="code"),i++}e+=`
`,n=i,r=!0;continue}}l===`
`?r=!0:l!==" "&&l!=="	"&&l!=="\r"&&(r=!1),e+=l,n++;continue}if(a==="line"){e+=l,l===`
`&&(a="code",r=!0),n++;continue}if(a==="block"){if(e+=l,l==="*"&&t[n+1]==="/"){e+="/",n+=2,a="code";continue}n++;continue}if(e+=l,l==="\\"){e+=t[n+1]??"",n+=2;continue}(a==="sq"&&l==="'"||a==="dq"&&l==='"'||a==="tpl"&&l==="`")&&(a="code"),n++}return e}function Ct(t,o){let e="",n=0;const s=t.length;for(;n<s;){if(t.startsWith("interface",n)&&!te(t[n-1]??"")&&!te(t[n+9]??"")){let a=n+9;for(;a<s&&t[a]!=="{"&&t[a]!==`
`;)a++;for(;a<s&&t[a]!=="{";)a++;if(a<s&&t[a]==="{"){let r=0,l=a,d=null;for(;l<s;){const c=t[l];if(d){if(c==="\\"){l+=2;continue}c===d&&(d=null),l++;continue}if(c==="'"||c==='"'||c==="`"){d=c,l++;continue}if(c==="{"&&r++,c==="}"&&(r--,r===0)){l++;break}l++}o(),e+=`
`,n=l;continue}}e+=t[n],n++}return e}function Mt(t,o){let e="",n=0;const s=t.length;let a="code";for(;n<s;){const r=t[n];if(a==="code"){if(r==="/"&&t[n+1]==="/"){a="line",e+=r+t[n+1],n+=2;continue}if(r==="/"&&t[n+1]==="*"){a="block",e+=r+t[n+1],n+=2;continue}if(r==="'"){a="sq",e+=r,n++;continue}if(r==='"'){a="dq",e+=r,n++;continue}if(r==="`"){a="tpl",e+=r,n++;continue}if(r==="a"&&t.startsWith("as",n)&&!te(t[n-1]??"")&&!te(t[n+2]??"")){let l=n+2;for(;l<s&&/[ \t]/.test(t[l]);)l++;if(l<s&&(At(t[l])||t[l]==="{"||t[l]==='"'||t[l]==="'")){let d=l,c=0,b="code",i=-1;for(;d<s;){const p=t[d];if(b!=="code"){if(p==="\\"){d+=2;continue}(b==="sq"&&p==="'"||b==="dq"&&p==='"'||b==="tpl"&&p==="`")&&(b="code"),d++;continue}if(p==="'"||p==='"'||p==="`"){b=p==="'"?"sq":p==='"'?"dq":"tpl",d++;continue}if(p==="<"||p==="("||p==="["||p==="{"){c++,d++;continue}if(p===">"||p===")"||p==="]"||p==="}"){if(c===0){i=d;break}c--,d++;continue}if(c===0&&/[,;=[&|?:+\-*/!%\n]/.test(p)){i=d;break}d++}if(i===-1&&(i=d),i>l){o(),n=i;continue}}}if(r==="!"&&t[n+1]!=="="&&t[n+1]!=="!"){const l=e.length?e[e.length-1]:"";if(/[A-Za-z0-9_$\]\)'"]/.test(l)){o(),n++;continue}}e+=r,n++;continue}if(a==="line"){e+=r,r===`
`&&(a="code"),n++;continue}if(a==="block"){if(e+=r,r==="*"&&t[n+1]==="/"){e+="/",n+=2,a="code";continue}n++;continue}if(a==="sq"){if(e+=r,r==="\\"){e+=t[n+1]??"",n+=2;continue}r==="'"&&(a="code"),n++;continue}if(a==="dq"){if(e+=r,r==="\\"){e+=t[n+1]??"",n+=2;continue}r==='"'&&(a="code"),n++;continue}if(e+=r,r==="\\"){e+=t[n+1]??"",n+=2;continue}r==="`"&&(a="code"),n++}return e.replace(/([A-Za-z_$][A-Za-z0-9_$.]*)\s*<[A-Za-z_$][A-Za-z0-9_$.<>\[\],\s|&?]*>\s*\(/g,(r,l)=>{o();const d=r.slice(r.lastIndexOf("("));return`${l}${d}`})}function Lt(t,o){let e="",n=0;const s=t.length;let a="code";const r=[],l=()=>{for(let i=e.length-1;i>=0;i--){const p=e[i];if(!(p===" "||p==="	"||p===`
`||p==="\r"))return p}return""},d=()=>{const i=e.lastIndexOf(`
`);return e.slice(i+1).trimStart()},c=()=>{let i=0,p=0,g=0,$=null,m=e.length-1;for(;m>=0;){const _=e[m];if($){if(_===$){let z=0,N=m-1;for(;N>=0&&e[N]==="\\";)z++,N--;z%2===0&&($=null)}m--;continue}if(_==='"'||_==="'"||_==="`"){$=_,m--;continue}if(_===")"||_==="]"||_==="}"){_===")"?i++:_==="]"?p++:g++,m--;continue}if(_==="("||_==="["||_==="{"){if(_==="("){if(i===0)return{kind:"top",stmt:e.slice(m+1)};i--,m--;continue}if(_==="["){if(p===0)return{kind:"top",stmt:e.slice(m+1)};p--,m--;continue}if(g>0){g--,m--;continue}let z=m-1;for(;z>=0&&(e[z]===" "||e[z]==="	"||e[z]===`
`||e[z]==="\r");)z--;const N=z>=0?e[z]:"",C=e.slice(Math.max(0,z-7),z+1),k=N==="("||N===","||N==="="||N===":"||N==="["||N==="?"||N==="."||/return\b/.test(C)||/=>$/.test(e.slice(Math.max(0,z-1),z+1));return/=>$/.test(e.slice(Math.max(0,z-1),z+1))?{kind:"block",stmt:e.slice(m+1)}:k?{kind:"object",stmt:""}:{kind:"block",stmt:e.slice(m+1)}}if(_===";"&&i===0&&p===0&&g===0)return{kind:"block",stmt:e.slice(m+1)};m--}return{kind:"top",stmt:e}},b=i=>/^\s*(export\s+default\s+|export\s+)?(async\s+function\*?\s|function\*?\s|const\s|let\s|var\s|class\s)/.test(i);for(;n<s;){const i=t[n];if(a==="code"){if(i==="/"&&t[n+1]==="/"){a="line",e+="//",n+=2;continue}if(i==="/"&&t[n+1]==="*"){a="block",e+="/*",n+=2;continue}if(i==="'"){a="sq",e+=i,n++;continue}if(i==='"'){a="dq",e+=i,n++;continue}if(i==="`"){a="tpl",e+=i,n++;continue}if(i==="("||i==="["||i==="{"){r.push(i),e+=i,n++;continue}if(i===")"||i==="]"||i==="}"){const p=i===")"?"(":i==="]"?"[":"{";r.length&&r[r.length-1]===p&&r.pop(),e+=i,n++;continue}if(i===":"&&t[n+1]!==":"){const p=r.length?r[r.length-1]:"",g=l();if(!(/[A-Za-z0-9_$\])}]/.test(g)||g==="?"||g==='"'||g==="'")){e+=i,n++;continue}let _=p==="("||g===")";if(!_){const E=c();_=E.kind!=="object"&&b(E.stmt)}if(!_){e+=i,n++;continue}const z=d();if(/^(case|default)\b/.test(z)){e+=i,n++;continue}let N=n+1;for(;N<s&&(t[N]===" "||t[N]==="	"||t[N]===`
`||t[N]==="\r");)N++;const C=/^[A-Za-z_]+/.exec(t.slice(N,N+16));if(/^[A-Za-z_$][A-Za-z0-9_$]*\s*:$/.test(z+" ")&&C&&/^(for|while|switch|do)$/.test(C[0])){e+=i,n++;continue}if(It(t,n)){e+=i,n++;continue}if(N>=s||!/[A-Za-z_{(['"<|!?]/.test(t[N])){e+=i,n++;continue}let k=N,P=0,I=0,B=0,S=0,A=!1,O=!1,j="code",H=-1;for(;k<s;){const E=t[k];if(j==="code"){if(E==="'"||E==='"'||E==="`"){j=E==="'"?"sq":E==='"'?"dq":"tpl",A=!0,k++;continue}if(E==="<"&&/[A-Za-z0-9_$\]>)\]?]/.test(t[k-1]??"")){S++,A=!0,k++;continue}if(E===">"&&S>0&&t[k+1]!=="="){S--,k++;continue}if(E==="="&&t[k+1]===">"){if(P===0&&I===0&&B===0&&S===0&&!O){H=k;break}A=!0,k+=2;continue}if(E==="("||E==="["){E==="("?(P++,O=!0):I++,A=!0,k++;continue}if(E==="{"){if(P===0&&I===0&&B===0&&S===0&&A){H=k;break}B++,A=!0,k++;continue}if(E===")"||E==="]"||E==="}"){if(P===0&&I===0&&B===0){H=k;break}E===")"?P--:E==="]"?I--:B--,k++;continue}if((E===","||E===";"||E==="=")&&P===0&&I===0&&B===0&&S===0){H=k;break}E!==" "&&E!=="	"&&E!==`
`&&E!=="\r"&&(A=!0),k++;continue}if(E==="\\"){k+=2;continue}(j==="sq"&&E==="'"||j==="dq"&&E==='"'||j==="tpl"&&E==="`")&&(j="code"),k++}if(H===-1||H<=N){e+=i,n++;continue}g==="?"&&(e=e.slice(0,-1)),o(),n=H;continue}e+=i,n++;continue}if(a==="line"){e+=i,i===`
`&&(a="code"),n++;continue}if(a==="block"){if(e+=i,i==="*"&&t[n+1]==="/"){e+="/",n+=2,a="code";continue}n++;continue}if(a==="sq"||a==="dq"){const p=a==="sq"?"'":'"';if(e+=i,i==="\\"){e+=t[n+1]??"",n+=2;continue}i===p&&(a="code"),n++;continue}if(e+=i,i==="\\"){e+=t[n+1]??"",n+=2;continue}i==="`"&&(a="code"),n++}return e}function It(t,o){let e=0,n=0,s=0;for(let a=o-1;a>=0;a--){const r=t[a];if(r===";")return!1;if(r===")"||r==="]"||r==="}"){r===")"?e++:r==="]"?n++:s++;continue}if(r==="("||r==="["||r==="{"){if(r==="("){if(e===0)return!1;e--}else if(r==="["){if(n===0)return!1;n--}else{if(s===0)return!1;s--}continue}if(r==="?"&&e===0&&n===0&&s===0){if(t[a+1]==="."||a>0&&/[A-Za-z0-9_$]/.test(t[a-1])&&t[a+1]==="?")continue;let l=a+1;for(;l<t.length&&(t[l]===" "||t[l]==="	"||t[l]===`
`||t[l]==="\r");)l++;if(l<t.length&&(t[l]===":"||t[l]===","||t[l]===")"))continue;return!0}if(r===":"&&e===0&&n===0&&s===0)return!1}return!1}function Be(t){let o="",e=0;const n=t.length;let s="code",a=0;for(;e<n;){const r=t[e];if(s==="code"){if(r==="/"&&t[e+1]==="/"){s="line",o+="//",e+=2;continue}if(r==="/"&&t[e+1]==="*"){s="block",o+="/*",e+=2;continue}if(r==="'"){s="sq",o+=r,e++;continue}if(r==='"'){s="dq",o+=r,e++;continue}if(r==="`"){s="tpl",o+=r,e++;continue}if(r==="<"){const l=t[e+1]??"";if(/[A-Za-z_>/]/.test(l)||l==="/"&&/[A-Za-z_>]/.test(t[e+2]??"")){const d=ze(t,e);if(d){o+=Pe(d.node),e=d.end;continue}}o+=r,e++;continue}o+=r,e++;continue}if(s==="line"){o+=r,r===`
`&&(s="code"),e++;continue}if(s==="block"){if(o+=r,r==="*"&&t[e+1]==="/"){o+="/",e+=2,s="code";continue}e++;continue}if(s==="sq"||s==="dq"){const l=s==="sq"?"'":'"';if(o+=r,r==="\\"){o+=t[e+1]??"",e+=2;continue}r===l&&(s="code"),e++;continue}if(o+=r,r==="\\"){o+=t[e+1]??"",e+=2;continue}if(r==="$"&&t[e+1]==="{"){a++,o+="{",e+=2;continue}if(r==="{"&&a>0){a++,e++;continue}if(r==="}"&&a>0){a--,e++;continue}r==="`"&&a===0&&(s="code"),e++}return o}function Ht(t){let o=!1,e="",n=0;const s=t.length;let a="code";for(;n<s;){const r=t[n];if(a==="code"){if(r==="/"&&t[n+1]==="/"){a="line",e+="//",n+=2;continue}if(r==="/"&&t[n+1]==="*"){a="block",e+="/*",n+=2;continue}if(r==="'"){a="sq",e+=r,n++;continue}if(r==='"'){a="dq",e+=r,n++;continue}if(r==="`"){a="tpl",e+=r,n++;continue}if(r==="<"){const l=t[n+1]??"";if(/[A-Za-z_>/]/.test(l)||l==="/"&&/[A-Za-z_>]/.test(t[n+2]??"")){const d=ze(t,n);if(d){o=!0,e+=Pe(d.node),n=d.end;continue}}e+=r,n++;continue}e+=r,n++;continue}if(a==="line"){e+=r,r===`
`&&(a="code"),n++;continue}if(a==="block"){if(e+=r,r==="*"&&t[n+1]==="/"){e+="/",n+=2,a="code";continue}n++;continue}if(a==="sq"||a==="dq"){const l=a==="sq"?"'":'"';if(e+=r,r==="\\"){e+=t[n+1]??"",n+=2;continue}r===l&&(a="code"),n++;continue}if(e+=r,r==="\\"){e+=t[n+1]??"",n+=2;continue}r==="`"&&(a="code"),n++}return{code:e,hadJSX:o}}function oe(t,o){for(;o<t.length&&/\s/.test(t[o]);)o++;return o}function Fe(t,o){if(t[o]===">")return{name:"",end:o};const e=/^[A-Za-z_][A-Za-z0-9_.-]*/.exec(t.slice(o,o+64));return e?{name:e[0],end:o+e[0].length}:null}function qt(t,o){const e=t[o];if(e!=='"'&&e!=="'")return null;let n=o+1;for(;n<t.length;){if(t[n]==="\\"){n+=2;continue}if(t[n]===e)return{end:n+1};if(t[n]===`
`)return null;n++}return null}function he(t,o,e,n){let s=0,a=o,r="code";for(;a<t.length;){const l=t[a],d=t[a+1]??"";if(r==="code"){if(l==="/"&&d==="/"){r="line",a+=2;continue}if(l==="/"&&d==="*"){r="block",a+=2;continue}if(l==="'"){r="sq",a++;continue}if(l==='"'){r="dq",a++;continue}if(l==="`"){r="tpl",a++;continue}if(l===e&&s++,l===n&&(s--,s===0))return{end:a+1};a++;continue}if(r==="line"){l===`
`&&(r="code"),a++;continue}if(r==="block"){if(l==="*"&&d==="/"){r="code",a+=2;continue}a++;continue}if(r==="sq"||r==="dq"){const c=r==="sq"?"'":'"';if(l==="\\"){a+=2;continue}l===c&&(r="code"),a++;continue}if(l==="\\"){a+=2;continue}l==="`"&&(r="code"),a++}return null}function ze(t,o){let e=o+1,n=!1;t[e]==="/"&&(n=!0,e++);const s=Fe(t,e);if(!s||(e=oe(t,s.end),n))return null;const a=[];let r=!1;for(;e<t.length;){if(e=oe(t,e),t[e]==="/"&&t[e+1]===">"){r=!0,e+=2;break}if(t[e]===">"){e++;break}if(t[e]==="{"){const b=he(t,e,"{","}");if(!b)return null;const i=t.slice(e+1,b.end-1).trim();if(!i.startsWith("..."))return null;a.push(`...(${i.slice(3).trim()||"{}"})`),e=b.end;continue}const d=/^[A-Za-z_][A-Za-z0-9_.:-]*/.exec(t.slice(e,e+64));if(!d)return null;const c=d[0];if(e+=c.length,e=oe(t,e),t[e]!=="="){a.push(`${JSON.stringify(c)}: true`);continue}if(e++,e=oe(t,e),t[e]==='"'||t[e]==="'"){const b=qt(t,e);if(!b)return null;a.push(`${JSON.stringify(c)}: ${t.slice(e,b.end)}`),e=b.end;continue}if(t[e]==="{"){const b=he(t,e,"{","}");if(!b)return null;const i=t.slice(e+1,b.end-1).trim();a.push(`${JSON.stringify(c)}: (${Be(i)||"undefined"})`),e=b.end;continue}return null}const l={tag:s.name,props:a.length?`{${a.join(", ")}}`:"null",children:[]};if(r)return{node:l,end:e};for(;e<t.length;){if(t[e]==="<"&&t[e+1]==="/"){let i=e+2;if(i=oe(t,i),s.name==="")return i=oe(t,i),t[i]!==">"?null:{node:l,end:i+1};const p=Fe(t,i);if(!p||p.name!==s.name)return null;let g=oe(t,p.end);return t[g]!==">"?null:{node:l,end:g+1}}if(t[e]==="<"){const i=t[e+1]??"";if(/[A-Za-z_>/]/.test(i)||i==="/"&&/[A-Za-z_>]/.test(t[e+2]??"")){const p=ze(t,e);if(!p)return null;l.children.push(Pe(p.node)),e=p.end;continue}l.children.push(JSON.stringify("<")),e++;continue}if(t[e]==="{"){const i=he(t,e,"{","}");if(!i)return null;const p=t.slice(e+1,i.end-1);p.trim()===""||/^\/\*[\s\S]*\*\/$/.test(p.trim())||l.children.push(`(${Be(p.trim())||"undefined"})`),e=i.end;continue}let d=e;for(;d<t.length&&t[d]!=="<"&&t[d]!=="{";)d++;const c=t.slice(e,d),b=c.replace(/\s+/g," ");if(b.trim()!==""){const i=/^\s/.test(c)?" ":"",p=/\s$/.test(c)?" ":"";l.children.push(JSON.stringify(`${i}${b.trim()}${p}`))}e=d}return null}function Pe(t){const o=t.tag===""?"React.Fragment":/^[A-Z]/.test(t.tag)||t.tag.includes(".")?t.tag:JSON.stringify(t.tag),e=t.children.length?`, ${t.children.join(", ")}`:"";return`React.createElement(${o}, ${t.props}${e})`}const ve=20,be=100,Bt=/\.(js|jsx|ts|tsx|mjs|cjs)$/,Ft=/^[A-Za-z0-9_][A-Za-z0-9_-]*$/,Zt=/^[A-Za-z0-9_][A-Za-z0-9_.-]*$/;function Ze(t){return t.replace(Bt,"")}function Ue(t){const o=t.lastIndexOf("/");return o===-1?"":t.slice(0,o)}function de(t){const o=t.replace(/[^A-Za-z0-9_$]/g,"_");return/^[0-9]/.test(o)?`_${o}`:o}function Ut(t,o){if(t==="react")return"react";if(t.includes("\\"))throw new Error(`import '${t.slice(0,80)}' must use '/' separators (found '\\') — use './name' instead`);if(t.includes("%"))throw new Error(`import '${t.slice(0,80)}' must not contain URL-encoded characters ('%') — use './name' instead`);if(t.includes("?")||t.includes("#"))throw new Error(`import '${t.slice(0,80)}' must not contain '?' or '#' — use './name' instead`);if(!t.startsWith("./")&&!t.startsWith("../"))throw new Error(`import '${t.slice(0,80)}' is not allowed — only relative './...'/'../...' staying inside the page root and 'react' are allowed; React and sdk are already in scope`);if(t.includes("//"))throw new Error(`import '${t.slice(0,80)}' contains an empty path segment ('//') — use './name' instead`);const e=o?o.split("/"):[];for(const n of t.split("/")){if(n===""||n==="."){if(n==="")throw new Error(`import '${t.slice(0,80)}' contains an empty path segment — use './name' instead`);continue}if(n===".."){if(e.length===0)throw new Error(`import '${t.slice(0,80)}' escapes the page root (.. beyond root) — keep files at the page root and import with './name'`);e.pop();continue}if(!Zt.test(n))throw new Error(`import '${t.slice(0,80)}' has an unsupported path segment '${n.slice(0,40)}' — use letters, numbers, '_', '-' or '.'`);e.push(n)}if(e.length===0)throw new Error(`import '${t.slice(0,80)}' points at the page root — import a file (e.g. './util') instead`);return e.join("/")}function Wt(t){if(t.length===0||t.length>64||!Ft.test(t))throw new Error(`module name '${t.slice(0,64)}' is not allowed — keep files at the page root (start with a letter, number or underscore; letters, numbers, '_' or '-' only; max 64 chars)`)}function tt(t){const o=[];for(const e of t.split(`
`)){if(!/^\s*import\b/.test(ne(e)))continue;let n=e.match(/^\s*import\s+['"]([^'"]+)['"]\s*;?\s*$/);if(n){o.push({spec:n[1],kind:"side"});continue}n=e.match(/^\s*import\s+(.+?)\s+from\s+['"]([^'"]+)['"]\s*;?\s*$/),n&&o.push({...nt(n[1]),spec:n[2]})}return o}function nt(t){const o=t.trim(),e=o.match(/^\*\s+as\s+([A-Za-z_$][A-Za-z0-9_$]*)$/);if(e)return{kind:"namespace",namespace:e[1]};const n=/^[A-Za-z_$][A-Za-z0-9_$]*$/;if(o.startsWith("{")){const a=We(o);return a?{kind:"named",named:a}:{kind:"odd"}}const s=o.indexOf("{");if(s!==-1){const a=o.slice(0,s).trim().replace(/,$/,"").trim(),r=We(o.slice(s));return r&&n.test(a)?{kind:"mixed",defaultName:a,named:r}:{kind:"odd"}}return n.test(o)?{kind:"default",defaultName:o}:{kind:"odd"}}function We(t){const o=t.trim().match(/^\{([^}]*)\}$/);if(!o)return null;const e=[];for(const n of o[1].split(",")){const s=n.trim();if(!s)continue;const a=s.match(/^([A-Za-z_$][A-Za-z0-9_$]*)\s+as\s+([A-Za-z_$][A-Za-z0-9_$]*)$/);if(a){e.push({imported:a[1],local:a[2]});continue}if(/^[A-Za-z_$][A-Za-z0-9_$]*$/.test(s)){e.push({imported:s,local:s});continue}return null}return e}function Dt(t){const o=[],e=[];let n=!1;for(const s of t.split(`
`)){const r=ne(s).trim();if(/^export\s+default\b/.test(r)){n=!0;continue}let l=r.match(/^export\s+(?:async\s+function\s+|function\s+|class\s+|enum\s+|namespace\s+)([A-Za-z_$][A-Za-z0-9_$]*)/);if(l){o.push(l[1]);continue}if(l=r.match(/^export\s+(?:const|let|var)\s+([A-Za-z_$][A-Za-z0-9_$]*)/),l){o.push(l[1]);continue}if(l=r.match(/^export\s+(interface|type)\s+([A-Za-z_$][A-Za-z0-9_$]*)/),l){e.push(l[2]);continue}if(l=r.match(/^export\s*\{([^}]*)\}\s*;?\s*$/),l&&!/\bfrom\b/.test(r))for(const d of l[1].split(",")){const c=d.trim();if(!c)continue;const b=c.match(/^([A-Za-z_$][A-Za-z0-9_$]*)\s+as\s+([A-Za-z_$][A-Za-z0-9_$]*)$/);b?o.push(b[2]):/^[A-Za-z_$][A-Za-z0-9_$]*$/.test(c)&&o.push(c)}}return{values:o,types:e,hasDefault:n}}function Jt(t,o){var B;const e=Object.keys(o);if(e.length>ve)throw new Error(`too many modules (${e.length}, max ${ve}) — merge small helpers into fewer files`);const n=new Map;for(const S of e){Wt(S);const A=Ze(S),O=n.get(A);if(O)throw new Error(`duplicate module '${A}' ('${O.name}' vs '${S}') — Files names must be unique ignoring extensions`);n.set(A,{name:S,content:o[S]??""})}const s=[...n.keys()].sort(),a=new Map,r=(S,A,O)=>{if(S==="react")return null;const j=Ze(Ut(S,O));if(!n.has(j)){const H=A==="index"?"index":`'${A}'`,E=s.length?s.join(", "):"(no modules)";throw new Error(`unknown module '${S.slice(0,80)}' (imported by ${H}) — available modules: ${E} — add a Files entry or fix the path`)}return j},l=[{key:"index",dir:"",src:t},...[...n].map(([S,A])=>({key:S,dir:Ue(S),src:A.content}))];for(const S of l){const A=[];for(const O of tt(S.src)){if(O.kind==="odd")continue;const j=r(O.spec,S.key==="index"?"index":((B=n.get(S.key))==null?void 0:B.name)??S.key,S.dir);j!==null&&!A.includes(j)&&A.push(j)}a.set(S.key,A)}const d=new Set(["index"]),c=["index"];let b=0;for(;c.length;){if(++b>be*20)throw new Error(`module graph too large — check for runaway imports (max ${ve} modules)`);const S=c.pop();for(const A of a.get(S)??[])d.has(A)||(d.add(A),c.push(A))}{const S=A=>{let O=0,j=A;const H=new Set;for(;j!=="index"&&!H.has(j);){H.add(j);let E=null;for(const[R,v]of a)if(d.has(R)&&v.includes(j)){E=R;break}if(!E||(j=E,++O>be))break}return O};for(const A of d)if(A!=="index"&&S(A)>be)throw new Error(`module graph too deep (>${be}) — flatten the import chain`)}const i=[],p=new Map,g=[];(S=>{const A=[{key:S,i:0}];for(;A.length;){const O=A[A.length-1];(p.get(O.key)??0)===0&&(p.set(O.key,1),g.push(O.key));const H=(a.get(O.key)??[]).filter(E=>d.has(E));if(O.i<H.length){const E=H[O.i++],R=p.get(E)??0;if(R===1){const v=[...g.slice(g.indexOf(E)),E].map(L=>{var q;return L==="index"?"index":`'${((q=n.get(L))==null?void 0:q.name)??L}'`});throw new Error(`circular import detected: ${v.join(" -> ")} — break the cycle by moving shared code into a leaf module`)}R===0&&A.push({key:E,i:0});continue}p.set(O.key,2),g.pop(),O.key!=="index"&&i.push(O.key),A.pop()}})("index");const m=new Map;for(const S of i)m.set(S,Dt(n.get(S).content));const _=new Map,z=new Map;let N=!1;const C=S=>{for(const A of S.split(`
`)){if(!/^\s*import\b/.test(ne(A)))continue;if(/^\s*import\s+['"]react['"]\s*;?\s*$/.test(A)){N=!0;continue}const O=A.match(/^\s*import\s+(.+?)\s+from\s+['"]react['"]\s*;?\s*$/);if(!O)continue;const j=O[1].trim(),H=j.match(/^\*\s+as\s+([A-Za-z_$][A-Za-z0-9_$]*)$/);if(H){z.set(H[1],!0);continue}const E=j.match(/^([A-Za-z_$][A-Za-z0-9_$]*)?\s*,?\s*(\{[^}]*\})?$/);if(E&&E[2])for(const R of E[2].slice(1,-1).split(",")){const v=R.trim();if(!v)continue;const L=v.match(/^([A-Za-z_$][A-Za-z0-9_$]*)\s+as\s+([A-Za-z_$][A-Za-z0-9_$]*)$/);L?_.has(L[2])||_.set(L[2],L[1]):/^[A-Za-z_$][A-Za-z0-9_$]*$/.test(v)&&(_.has(v)||_.set(v,v))}}};C(t);for(const S of i)C(n.get(S).content);const k=(S,A,O)=>{var R,v,L,q,W;const j=`__ks_default_${de(A==="index"?"index":((R=n.get(A))==null?void 0:R.name)??A)}`,H=S.split(`
`),E=[];for(const U of H){const Q=ne(U);if(A!=="index"&&/^\s*export\s+default\b/.test(Q)){E.push(U.replace(/export\s+default/,`const ${j} =`));continue}if(A!=="index"&&/^\s*export\s*\{[^}]*\}\s*;?\s*$/.test(Q)&&!/\bfrom\b/.test(Q)){E.push("// (bundled export list: names are top-level after inlining)");continue}if(!/^\s*import\b/.test(Q)){E.push(U);continue}if(/^\s*import\s+['"]react['"]\s*;?\s*$/.test(U)||U.match(/^\s*import\s+(.+?)\s+from\s+['"]react['"]\s*;?\s*$/))continue;const u=U.match(/^\s*import\s+['"]([^'"]+)['"]\s*;?\s*$/);if(u){const K=u[1];if(K==="react")continue;r(K,A==="index"?"index":((v=n.get(A))==null?void 0:v.name)??A,O),E.push(`// (bundled import '${K.slice(0,60)}')`);continue}const f=U.match(/^\s*import\s+(.+?)\s+from\s+['"]([^'"]+)['"]\s*;?\s*$/);if(!f){E.push(U);continue}const h=nt(f[1]),x=f[2];if(x==="react"||h.kind==="odd"){E.push(U);continue}const M=r(x,A==="index"?"index":((L=n.get(A))==null?void 0:L.name)??A,O),w=m.get(M)??{values:[],types:[],hasDefault:!1},D=`'${((q=n.get(M))==null?void 0:q.name)??M}'`,Y=[],ie=K=>{for(const{imported:G,local:X}of K){if(G==="default"){if(!w.hasDefault){const F=w.values.length?w.values.slice().sort().join(", "):"(no value exports)";throw new Error(`module ${D} has no default export — available: ${F} — add 'export default ...' or use a named import`)}Y.push(`const ${X} = __ks_default_${de(n.get(M).name)};`);continue}if(w.types.includes(G)&&!w.values.includes(G))throw new Error(`module ${D} export '${G}' is a type (interface/type) and cannot be imported as a value — import a function, const or component instead`);if(!w.values.includes(G)){const F=w.values.length?w.values.slice().sort().join(", "):"(no value exports)";throw new Error(`module ${D} has no export '${G}' — available: ${F}`)}X!==G&&Y.push(`const ${X} = ${G};`)}};if(h.kind==="namespace"){const K=w.values.map(G=>`${G}: ${G}`);w.hasDefault&&K.push(`default: ${`__ks_default_${de(n.get(M).name)}`}`),Y.push(`const ${h.namespace} = { ${K.join(", ")} };`)}else if(h.kind==="default"){if(!w.hasDefault){const K=w.values.length?w.values.slice().sort().join(", "):"(no value exports)";throw new Error(`module ${D} has no default export (imported by ${A==="index"?"index":`'${((W=n.get(A))==null?void 0:W.name)??A}'`}) — available: ${K} — add 'export default ...' or use a named import`)}Y.push(`const ${h.defaultName} = __ks_default_${de(n.get(M).name)};`)}else if(h.kind==="named"&&h.named)ie(h.named);else if(h.kind==="mixed"&&h.named&&h.defaultName){if(!w.hasDefault){const K=w.values.length?w.values.slice().sort().join(", "):"(no value exports)";throw new Error(`module ${D} has no default export — available: ${K} — add 'export default ...' or use a named import`)}Y.push(`const ${h.defaultName} = __ks_default_${de(n.get(M).name)};`),ie(h.named)}else{E.push(U);continue}E.push(`// (bundled import from '${x.slice(0,60)}')`);for(const K of Y)E.push(K)}return E.join(`
`)},P=[];if(N||_.size>0||z.size>0){P.push("// (bundled react imports: runtime already in scope)"),N&&P.push("// (dropped side-effect import of react: runtime already in scope)");for(const S of[...z.keys()].sort())P.push(`const ${S} = React;`);if(_.size>0){const S=[..._.entries()].sort((A,O)=>A[0]<O[0]?-1:1).map(([A,O])=>A===O?A:`${O}: ${A}`).join(", ");P.push(`const {${S}} = React;`)}}for(const S of i){const A=n.get(S);P.push(`// ---- module: ${A.name} (bundled) ----`),P.push(k(A.content,S,Ue(S)))}P.push("// ---- entry (index) ----"),P.push(k(t,"index",""));const I=P.join(`
`);if(I.length>512*1024)throw new Error(`combined page source too large (${I.length} bytes including ${i.length} module(s), max 524288) — split the page or shrink modules (components budget is 512KiB total)`);return I}function Kt(t,o){const e=o??{},s=tt(t).some(d=>d.spec!=="react")?Jt(t,e):t,a=Rt(s),r=Ht(a.code),l=Tt(r.code);return{code:l.code,hadJSX:r.hadJSX,hadTS:l.hadTS,hadImport:a.hadImport}}const Gt=["actions","archivePaths","chart","chmodPath","config","confirm","connectWS","copyPath","copyText","createAutomationJob","createDirectory","debounce","deleteAutomationJob","deleteFile","deleteSecret","disableSftp","docker","downloadAutomation","downloadFile","downloadText","emit","enableSftp","executeAction","extractArchive","fetchPanel","formatBytes","getMetrics","getSftp","importAutomationURL","instance","killProcess","kv","kvm","listAudit","listAutomation","listAutomationRuns","listFiles","listPorts","listProcesses","listSecrets","lxd","markdown","modal","navigate","on","once","pageSlug","power","prompt","readFile","reinstall","renamePath","revealSecret","revealSftp","rotateSftp","runAction","runAutomationJob","saveEnv","savePorts","searchFiles","sendActionStdin","sendInstallStdin","setSecret","shell","statPath","storage","subscribe","timeAgo","toast","updateAutomationJob","updateIdentity","uploadFile","uploadFromUrl","useHashRoute","writeFile"],Vt=new Set(Gt),Yt=[{needle:"eval(",message:"Build will reject `eval(` — pages must use sdk.* helpers instead (no dynamic code execution)"},{needle:"new function",message:"Build will reject the `Function` constructor (`new function`) — pages must use sdk.* helpers instead"},{needle:"__proto__",message:"Build will reject `__proto__` — prototype pollution is not allowed in page sources"},{needle:"xmlhttprequest",message:"Build will reject `XMLHttpRequest` — use `sdk.fetchPanel` instead"},{needle:"document.cookie",message:"Build will reject `document.cookie` — pages must not touch cookies directly"},{needle:"localstorage",message:"Build will reject `localStorage` — use `sdk.storage` instead"},{needle:"sessionstorage",message:"Build will reject `sessionStorage` — use `sdk.storage` instead"},{needle:"child_process",message:"Build will reject `child_process` — pages must use saved actions via `sdk.runAction`"},{needle:"require(",message:"Build will reject `require(` — only `import ... from 'react'` and relative `./...` modules are allowed"}];function Ln(t){const o=[],e=ne(t),n=e.split(`
`).length,s=[0];for(let r=0;r<e.length;r++)e[r]===`
`&&s.push(r+1);const a=r=>{let l=0,d=s.length-1;for(;l<d;){const c=l+d+1>>1;s[c]<=r?l=c:d=c-1}return l+1};{const r=[],l={")":"(","]":"[","}":"{"},d={"(":")","[":"]","{":"}"};let c=1;for(let b=0;b<e.length;b++){const i=e[b];if(i===`
`){c++;continue}if(i==="("||i==="["||i==="{")r.push({ch:i,line:c});else if(i===")"||i==="]"||i==="}"){const p=r.pop();p?p.ch!==l[i]&&o.push({line:c,message:`mismatched brackets — \`${p.ch}\` opened on line ${p.line} closed by \`${i}\` here`,severity:"warn"}):o.push({line:c,message:`unbalanced \`${i}\` — no matching \`${l[i]}\` (Build will fail)`,severity:"warn"})}}for(const b of r)o.push({line:b.line,message:`unclosed \`${b.ch}\` — missing \`${d[b.ch]}\` (Build will fail)`,severity:"warn"})}/(^|[^A-Za-z0-9_$])return\s+Page\b/.test(e)||o.push({line:Math.max(1,n),message:"missing `return Page;` — pages must define `function Page()` and end with `return Page;`",severity:"warn"});{const r=/(^|[^A-Za-z0-9_$])sdk\.([A-Za-z_$][A-Za-z0-9_$]*)/g,l=new Set;let d;for(;(d=r.exec(e))!==null;){const c=d[2];if(Vt.has(c))continue;const b=a(d.index+d[1].length),i=`${b}:${c}`;l.has(i)||(l.add(i),o.push({line:b,message:`unknown sdk.${c} — not on CustomPageAPI (typo? check the SDK method name)`,severity:"warn"}))}}{const r=e.toLowerCase();for(const{needle:b,message:i}of Yt){let p=0;for(;;){const g=r.indexOf(b,p);if(g===-1)break;o.push({line:a(g),message:i,severity:"warn"}),p=g+b.length}}const l=e.split("sdk.fetchPanel").join(" ".repeat(14)),d=/(^|[^A-Za-z0-9_$])fetch\s*\(/g;let c;for(;(c=d.exec(l))!==null;)o.push({line:a(c.index+c[1].length),message:"Build will reject raw `fetch(` — use `sdk.fetchPanel` instead",severity:"warn"})}{const r=t.split(`
`);for(let l=0;l<r.length;l++){const d=r[l];if(!/^\s*import\b/.test(ne(d)))continue;let c=null;const b=d.match(/^\s*import\s+['"]([^'"]+)['"]\s*;?\s*$/);if(b)c=b[1];else{const i=d.match(/^\s*import\s+(.+?)\s+from\s+['"]([^'"]+)['"]\s*;?\s*$/);i&&(c=i[2])}c!==null&&c!=="react"&&(c.startsWith("./")||c.startsWith("../")||o.push({line:l+1,message:`import from '${c.slice(0,60)}' will fail Build — only \`from 'react'\` and relative \`./...\` staying inside the page root are allowed; React and sdk are already in scope`,severity:"warn"}))}}return o.sort((r,l)=>r.line-l.line),o}const xe='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" style="width:16px;height:16px" aria-hidden="true"><polyline points="15 18 9 12 15 6"/></svg>',ye='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" style="width:16px;height:16px" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>',De='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" style="width:16px;height:16px" aria-hidden="true"><polyline points="18 15 12 9 6 15"/></svg>',Je='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" style="width:16px;height:16px" aria-hidden="true"><polyline points="6 9 12 15 18 15"/></svg>',Ke="var p=this.closest('.ks-actions-pill,.ks-form-actions-pill');var c=p.querySelector('.ks-pill-content');var off=p.classList.toggle('ks-pill-collapsed');if(c){c.style.maxWidth=off?'0':'800px';c.style.opacity=off?'0':'1';c.style.transform=off?'translateX(8px)':'none';c.style.pointerEvents=off?'none':'auto';c.style.visibility=off?'hidden':'visible';c.style.overflow='hidden';if(!off){c.style.overflow='visible';}c.setAttribute('aria-hidden',off?'true':'false');}var a=this.querySelector('[data-chev=open]'),b=this.querySelector('[data-chev=shut]');if(a)a.style.display=off?'none':'';if(b)b.style.display=off?'':'none';this.setAttribute('aria-label',off?'Show actions':'Hide actions');this.setAttribute('aria-expanded',off?'false':'true');this.setAttribute('title',off?'Show actions':'Hide actions');if(off){this.style.setProperty('--ks-tab-px','4px');}else{this.style.setProperty('--ks-tab-px','var(--ks-pill-tab-px,10px)');}",Xt="var p=this.closest('.ks-tabs-pill');var c=p.querySelector('.ks-pill-content');var off=p.classList.toggle('ks-pill-collapsed');if(c){c.style.maxHeight=off?'0':'50vh';c.style.opacity=off?'0':'1';c.style.transform=off?'translateY(8px)':'none';c.style.pointerEvents=off?'none':'auto';c.style.visibility=off?'hidden':'visible';c.style.overflow='hidden';if(!off){c.style.overflowY='auto';}c.setAttribute('aria-hidden',off?'true':'false');p.setAttribute('data-open',off?'false':'true');}var a=this.querySelector('[data-chev=open]'),b=this.querySelector('[data-chev=shut]');if(a)a.style.display=off?'none':'';if(b)b.style.display=off?'':'none';this.setAttribute('aria-expanded',off?'false':'true');if(off){this.style.setProperty('--ks-tab-px','4px');}else{this.style.setProperty('--ks-tab-px','var(--ks-pill-tab-px,10px)');}",we="var g=this.parentElement;g.querySelectorAll('.ks-tab').forEach(function(b){b.classList.remove('ks-tab-active');b.setAttribute('aria-selected','false');});this.classList.add('ks-tab-active');this.setAttribute('aria-selected','true');",$e="--ks-tab-px:var(--ks-pill-tab-px,10px);--ks-tab-py:var(--ks-pill-tab-py,5px);--ks-tab-font:var(--ks-pill-tab-font,13px);display:inline-flex;align-items:center;justify-content:center;flex-shrink:0",Qt=`<style id="ks-instance-theme-support">/* Instance pages — unified panel design system
   Mirrors panel main pages (panel/frontend/src/index.css + shared/stores/themeStore buildVars
   + shared/components/ui/CustomPageView customPageThemeCss) using --ks-* tokens so the
   active Theme Studio theme applies 1:1. Every card, button, tab, form, badge, table,
   dropdown, modal, and skeleton follows the host theme exactly. */
.ks-page{color:var(--ks-body, #e5e7eb);font-family:var(--ks-font-family, -apple-system, BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif);line-height:1.6}
::selection{background:var(--ks-accent-primary, #38bdf8);color:#fff}
::-webkit-scrollbar{width:8px;height:8px}
::-webkit-scrollbar-thumb{background:var(--ks-card-border, rgba(255,255,255,0.15));border-radius:9999px}
::-webkit-scrollbar-track{background:transparent}
a{color:var(--ks-link, #7dd3fc);text-decoration:none}
a:hover{color:var(--ks-info, #38bdf8);text-decoration:underline}
pre,code{font-family:ui-monospace,SFMono-Regular,Menlo,monospace}
table{border-collapse:collapse;width:100%}
table th{background:var(--ks-input-bg, rgba(0,0,0,0.30));color:var(--ks-muted, #9ca3af);text-transform:uppercase;font-size:11px;letter-spacing:.05em;padding:8px 12px;text-align:left;border-bottom:1px solid var(--ks-card-border, rgba(255,255,255,0.10))}
table td{padding:8px 12px;text-align:left;font-size:13px;border-bottom:1px solid var(--ks-card-border, rgba(255,255,255,0.08));color:var(--ks-body, #d1d5db)}
hr{border:none;border-top:1px solid var(--ks-card-border, rgba(255,255,255,0.10));margin:1rem 0}

/* ── Glass / Cards (panel's glass-card → ks-card) ── */
.glass,.glass-strong,.glass-chrome{border:1px solid rgba(255,255,255,0.10)}
.glass{background:rgba(255,255,255,0.04);backdrop-filter:blur(16px);-webkit-backdrop-filter:blur(16px);box-shadow:0 8px 32px rgba(0,0,0,0.5)}
.glass-strong{background:rgba(255,255,255,0.07);backdrop-filter:blur(24px);-webkit-backdrop-filter:blur(24px);border-color:rgba(255,255,255,0.15);box-shadow:0 8px 32px rgba(0,0,0,0.6)}
.glass-chrome{background:rgba(0,0,0,0.40);backdrop-filter:blur(20px);-webkit-backdrop-filter:blur(20px)}
.glass-card,.ks-card,.ks-list-card,.ks-stat-card,.ks-form-card,.ks-modal-card{position:relative;border-radius:var(--ks-card-radius,12px) !important;transition:border-color .2s ease, box-shadow .2s ease}
.glass-card,.ks-card{background-color:var(--ks-card-bg, rgba(255,255,255,0.04)) !important;background-image:var(--ks-card-bg-layer, none) !important;background-size:var(--ks-card-bg-size, cover);background-position:var(--ks-card-bg-position, center);background-repeat:var(--ks-card-bg-repeat, no-repeat);border:var(--ks-card-border-width,1px) solid var(--ks-card-border, rgba(255,255,255,0.10)) !important;box-shadow:var(--ks-card-shadow, 0 8px 32px rgba(0,0,0,0.45)) !important;backdrop-filter:blur(var(--ks-card-blur, 8px));-webkit-backdrop-filter:blur(var(--ks-card-blur, 8px));padding:var(--ks-card-padding,16px) !important}
.glass-card:hover,.ks-card:hover{border-color:var(--ks-card-hover-border, rgba(255,255,255,0.20)) !important}
.ks-list-card{background:var(--ks-listcard-bg, var(--ks-card-bg, rgba(255,255,255,0.04))) !important;border-color:var(--ks-listcard-border, var(--ks-card-border, rgba(255,255,255,0.10))) !important;box-shadow:var(--ks-listcard-shadow, var(--ks-card-shadow, 0 8px 32px rgba(0,0,0,0.45))) !important}
.ks-list-card:hover{border-color:var(--ks-listcard-hover, var(--ks-card-hover-border, rgba(255,255,255,0.20))) !important}
.ks-stat-card{background:var(--ks-statcard-bg, var(--ks-card-bg, rgba(255,255,255,0.04))) !important;border-color:var(--ks-statcard-border, var(--ks-card-border, rgba(255,255,255,0.10))) !important}
.ks-form-card{background:var(--ks-formcard-bg, var(--ks-card-bg, rgba(255,255,255,0.04))) !important;border-color:var(--ks-formcard-border, var(--ks-card-border, rgba(255,255,255,0.10))) !important}
.ks-modal-card{background:var(--ks-modal-bg, var(--ks-card-bg, rgba(255,255,255,0.04))) !important;border-color:var(--ks-modal-border, var(--ks-card-border, rgba(255,255,255,0.10))) !important;box-shadow:var(--ks-modal-shadow, 0 8px 32px rgba(0,0,0,0.6)) !important;backdrop-filter:blur(var(--ks-modal-blur, 16px)) saturate(180%);-webkit-backdrop-filter:blur(var(--ks-modal-blur, 16px)) saturate(180%)}
.ks-card h1,.ks-card h2,.ks-card h3{color:var(--ks-heading, #fff);margin:0 0 .5rem;font-weight:600}

/* ── Page header (title left, icon buttons right) — matches panel main pages ── */
.ks-page-header{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:0.75rem}
.ks-page-header-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap}

/* ── Buttons — panel's ks-btn family, themed via --ks-btn-* (Theme Studio → Button) ── */
.ks-btn{display:inline-flex;align-items:center;justify-content:center;gap:6px;font-weight:500;transition:background .15s ease, border-color .15s ease, opacity .15s ease, filter .15s ease;cursor:pointer;font-family:inherit;line-height:1;white-space:nowrap;user-select:none}
.ks-btn:disabled,.ks-btn-primary:disabled,.ks-btn-secondary:disabled,.ks-btn-ghost:disabled,.ks-btn-danger:disabled,.ks-btn-icon:disabled,.ks-btn-header:disabled{opacity:.5;cursor:not-allowed !important}
.ks-btn-primary,.ks-btn{background:var(--ks-btn-bg, #fff) !important;color:var(--ks-btn-text, #000) !important;border:var(--ks-btn-border, none) !important;border-radius:var(--ks-btn-radius, 6px) !important;padding:var(--ks-btn-py, 8px) var(--ks-btn-px, 19px) !important;font-size:var(--ks-btn-font, 14px) !important}
.ks-btn-primary:hover,.ks-btn:hover{background:var(--ks-btn-hover, #e5e7eb) !important;filter:none}
.ks-btn-secondary,.ks-btn-ghost,.ks-btn-cancel{background:var(--ks-btn-ghost-bg, transparent) !important;color:var(--ks-btn-ghost-text, #e5e7eb) !important;border:var(--ks-btn-ghost-border, 1px solid rgba(255,255,255,0.10)) !important;border-radius:var(--ks-btn-ghost-radius, 6px) !important;padding:var(--ks-btn-ghost-py, 8px) var(--ks-btn-ghost-px, 12px) !important;font-size:var(--ks-btn-ghost-font, 14px) !important}
.ks-btn-secondary:hover,.ks-btn-ghost:hover,.ks-btn-cancel:hover{background:var(--ks-btn-ghost-hover, rgba(255,255,255,0.10)) !important;color:#fff !important}
.ks-btn-danger,.ks-btn-danger-sm{background:var(--ks-accent-danger, #b91c1c) !important;color:#fff !important;border:1px solid var(--ks-bad-line, rgba(185,28,28,0.5)) !important;border-radius:6px !important;padding:8px 14px !important;font-size:13px !important}
.ks-btn-danger:hover,.ks-btn-danger-sm:hover{background:var(--ks-accent-danger, #dc2626) !important;filter:brightness(1.1)}
.ks-btn-icon,.ks-btn-header,.ks-icon-btn,.ks-iconbtn{display:inline-flex;align-items:center;justify-content:center;gap:6px;background:var(--ks-btn-icon-bg, rgba(255,255,255,0.10)) !important;color:var(--ks-btn-icon-text, #fff) !important;border:var(--ks-btn-icon-border, none) !important;border-radius:var(--ks-btn-icon-radius, 8px) !important;padding:7px 10px !important;font-size:12px !important;font-weight:500 !important;cursor:pointer;transition:background .15s ease !important;line-height:1;min-height:32px;min-width:32px}
.ks-btn-icon:hover,.ks-btn-header:hover,.ks-icon-btn:hover,.ks-iconbtn:hover{background:var(--ks-btn-icon-hover, rgba(255,255,255,0.20)) !important}
.ks-btn-icon svg,.ks-btn-header svg,.ks-icon-btn svg,.ks-iconbtn svg{width:var(--ks-btn-icon-size, 14px);height:var(--ks-btn-icon-size, 14px)}
.ks-btn-header.is-open,.ks-btn-icon.is-open{background:var(--ks-btn-icon-hover, rgba(255,255,255,0.20)) !important}
.ks-btn-sm{padding:4px 10px !important;font-size:12px !important;border-radius:4px !important}
.ks-btn-lg{padding:12px 24px !important;font-size:16px !important;border-radius:8px !important}
.ks-btn-outline{background:transparent !important;color:var(--ks-btn-ghost-text, #e5e7eb) !important;border:1px solid rgba(255,255,255,0.30) !important}
.ks-btn-outline:hover{background:rgba(255,255,255,0.10) !important}
.ks-btn-form{padding:10px 18px !important;font-size:14px !important;border-radius:6px !important}
/* Compat: legacy ks-btn-blue/green/red used in dashboard examples */
.ks-btn-blue{background:var(--ks-info, #0284c7) !important;color:#fff !important;border:none !important}
.ks-btn-blue:hover{background:var(--ks-info, #0ea5e9) !important;filter:brightness(1.1)}
.ks-btn-green{background:var(--ks-accent-success, #059669) !important;color:#0b0d10 !important;border:none !important}
.ks-btn-green:hover{background:var(--ks-accent-success, #10b981) !important;filter:brightness(1.08)}
.ks-btn-red{background:var(--ks-accent-danger, #b91c1c) !important;color:#fff !important;border:none !important}
.ks-btn-red:hover{background:var(--ks-accent-danger, #dc2626) !important;filter:brightness(1.08)}
/* Instance-page aliases keep old templates working */
.ks-ip-btn{display:inline-flex;align-items:center;justify-content:center;gap:6px;font-weight:500;font-size:13px;padding:8px 16px;border-radius:6px;cursor:pointer;transition:all .15s ease;border:none;font-family:inherit;line-height:1}
.ks-ip-btn-ghost{background:var(--ks-btn-ghost-bg, transparent) !important;color:var(--ks-btn-ghost-text, #e5e7eb) !important;border:var(--ks-btn-ghost-border, 1px solid rgba(255,255,255,0.10)) !important}
.ks-ip-btn-ghost:hover{background:var(--ks-btn-ghost-hover, rgba(255,255,255,0.10)) !important;color:#fff !important}
.ks-ip-btn-primary{background:var(--ks-btn-bg, #fff) !important;color:var(--ks-btn-text, #000) !important;border:var(--ks-btn-border, none) !important}
.ks-ip-btn-primary:hover{background:var(--ks-btn-hover, #e5e7eb) !important}
.ks-ip-btn:disabled{opacity:0.5;cursor:not-allowed}

/* ── Tabs — panel's pill bar (Templates/Nodes/Security pages) ── */
.ks-tabs{display:flex;gap:4px;align-items:center;flex-wrap:wrap}
.ks-tab{display:inline-flex;align-items:center;justify-content:center;gap:6px;padding:var(--ks-tab-py, 8px) var(--ks-tab-px, 12px);border-radius:var(--ks-tab-radius, 6px);font-size:var(--ks-tab-font, 14px);font-weight:500;border:var(--ks-tab-border, none);cursor:pointer;transition:all .15s ease;background:var(--ks-tab-inactive-bg, transparent);color:var(--ks-tab-inactive-text, #d1d5db);font-family:inherit;line-height:1;white-space:nowrap}
.ks-tab:hover{background:var(--ks-tab-hover-bg, rgba(255,255,255,0.08)) !important;color:var(--ks-tab-hover-text, #fff) !important}
.ks-tab-active,.ks-tab[aria-selected="true"],.ks-tab.is-active{background:var(--ks-tab-active-bg, #fff) !important;color:var(--ks-tab-active-text, #000) !important;box-shadow:0 1px 3px rgba(0,0,0,0.2)}
/* Instance compat */
.ks-ip-tabs{display:flex;gap:4px;background:rgba(0,0,0,0.30);border:1px solid rgba(255,255,255,0.10);border-radius:8px;padding:4px}
.ks-ip-tab{flex:1;padding:8px 12px;border-radius:6px;font-size:13px;font-weight:500;border:none;cursor:pointer;display:flex;align-items:center;justify-content:center;gap:6px;transition:all .15s ease;background:transparent;color:var(--ks-muted, #9ca3af);font-family:inherit;line-height:1}
.ks-ip-tab-active{background:var(--ks-tab-active-bg, #fff) !important;color:var(--ks-tab-active-text, #000) !important;box-shadow:0 1px 3px rgba(0,0,0,0.2) !important}
.ks-ip-tab:hover:not(.ks-ip-tab-active){background:var(--ks-tab-hover-bg, rgba(255,255,255,0.08)) !important;color:var(--ks-tab-hover-text, #fff) !important}

/* ── Forms — panel's ks-input / ks-select / ks-textarea / ks-label / ks-toggle etc ── */
/* Generic element reset so bare <input> inside any template matches panel */
.ks-page input:not([type="checkbox"]):not([type="radio"]):not([type="range"]):not([type="color"]):not(.ks-btn):not(.ks-tab):not(.ks-btn-header):not(.ks-btn-icon),
.ks-page textarea,
.ks-page select,
input:not([type="checkbox"]):not([type="radio"]):not([type="range"]):not([type="color"]):not(.ks-btn):not(.ks-tab):not(.ks-btn-header):not(.ks-btn-icon),
textarea,
select{box-sizing:border-box;background:var(--ks-input-bg, rgba(0,0,0,0.30)) !important;border:1px solid var(--ks-input-border, rgba(255,255,255,0.10)) !important;border-radius:var(--ks-input-radius, 6px) !important;color:var(--ks-input-text, #fff) !important;padding:var(--ks-input-py, 8px) var(--ks-input-px, 12px) !important;font-size:var(--ks-input-font, 14px) !important;transition:border-color .15s ease, box-shadow .15s ease !important;font-family:inherit;outline:none}
.ks-page input::placeholder,.ks-page textarea::placeholder,input::placeholder,textarea::placeholder{color:var(--ks-input-placeholder, #6b7280) !important;opacity:1}
.ks-page input:focus,.ks-page textarea:focus,.ks-page select:focus,input:focus,textarea:focus,select:focus{border-color:var(--ks-input-focus-border, rgba(255,255,255,0.40)) !important;box-shadow:0 0 0 var(--ks-focus-ring-width, 2px) var(--ks-input-focus-ring, rgba(255,255,255,0.15)) !important}
.ks-input,.ks-ip-input{width:100%;box-sizing:border-box;background:var(--ks-input-bg, rgba(0,0,0,0.30)) !important;border:1px solid var(--ks-input-border, rgba(255,255,255,0.10)) !important;border-radius:var(--ks-input-radius, 6px) !important;color:var(--ks-input-text, #fff) !important;padding:var(--ks-input-py, 8px) var(--ks-input-px, 12px) !important;font-size:var(--ks-input-font, 14px) !important;transition:border-color .15s ease, box-shadow .15s ease !important;font-family:inherit}
.ks-input::placeholder,.ks-ip-input::placeholder{color:var(--ks-input-placeholder, #6b7280) !important;opacity:1}
.ks-input:focus,.ks-ip-input:focus{border-color:var(--ks-input-focus-border, rgba(255,255,255,0.40)) !important;box-shadow:0 0 0 2px var(--ks-input-focus-ring, rgba(255,255,255,0.15)) !important;outline:none !important}
.ks-input-sm{padding:6px 10px !important;font-size:12px !important}
.ks-input-lg{padding:12px 16px !important;font-size:16px !important}
.ks-input-error{border-color:var(--ks-bad, #ef4444) !important;box-shadow:0 0 0 2px rgba(239,68,68,0.2) !important}
.ks-input-success{border-color:var(--ks-ok, #22c55e) !important}
.ks-input-disabled{opacity:.5;cursor:not-allowed;background:rgba(0,0,0,0.20) !important}
.ks-input-mono{font-family:ui-monospace,SFMono-Regular,Menlo,monospace !important;font-size:12px !important}
.ks-select{width:100%;box-sizing:border-box;appearance:none;background-color:var(--ks-select-bg, var(--ks-input-bg, rgba(0,0,0,0.30))) !important;border:1px solid var(--ks-select-border, var(--ks-input-border, rgba(255,255,255,0.10))) !important;border-radius:var(--ks-select-radius, 6px) !important;color:var(--ks-select-text, var(--ks-input-text, #fff)) !important;padding:var(--ks-select-py, 8px) var(--ks-select-px, 12px) !important;padding-right:32px !important;font-size:var(--ks-select-font, 14px) !important;background-image:url("data:image/svg+xml;charset=utf-8,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='white' stroke-width='2'%3E%3Cpolyline points='6 9 12 15 18 9'%3E%3C/polyline%3E%3C/svg%3E");background-repeat:no-repeat;background-position:right 10px center;background-size:16px;cursor:pointer}
.ks-select-sm{padding:6px 10px !important;padding-right:28px !important;font-size:12px !important}
.ks-select-lg{padding:12px 16px !important;padding-right:36px !important;font-size:16px !important}
.ks-textarea{width:100%;box-sizing:border-box;background:var(--ks-textarea-bg, var(--ks-input-bg, rgba(0,0,0,0.30))) !important;border:1px solid var(--ks-textarea-border, var(--ks-input-border, rgba(255,255,255,0.10))) !important;border-radius:var(--ks-textarea-radius, 6px) !important;color:var(--ks-textarea-text, var(--ks-input-text, #fff)) !important;padding:var(--ks-textarea-py, 8px) var(--ks-textarea-px, 12px) !important;font-size:var(--ks-textarea-font, 14px) !important;resize:vertical;min-height:6rem;line-height:1.5}
.ks-textarea-sm{min-height:4rem !important}
.ks-textarea-lg{min-height:10rem !important}
.ks-checkbox{width:var(--ks-checkbox-size, 16px);height:var(--ks-checkbox-size, 16px);accent-color:var(--ks-checkbox-bg-checked, #10b981);border-radius:var(--ks-checkbox-radius, 4px);cursor:pointer}
.ks-checkbox-sm{width:14px;height:14px}
.ks-checkbox-lg{width:20px;height:20px}
.ks-radio{width:var(--ks-radio-size, 16px);height:var(--ks-radio-size, 16px);accent-color:var(--ks-radio-bg-checked, #10b981);cursor:pointer}
.ks-radio-sm{width:14px;height:14px}
.ks-radio-lg{width:20px;height:20px}
.ks-toggle{position:relative;display:inline-flex;align-items:center;height:var(--ks-toggle-height, 24px);width:44px;border-radius:var(--ks-toggle-radius, 9999px);background:var(--ks-toggle-off, rgba(255,255,255,0.10));border:1px solid rgba(255,255,255,0.10);cursor:pointer;transition:background .15s ease}
.ks-toggle.is-on,.ks-toggle:has(input:checked){background:var(--ks-toggle-on, #10b981) !important;border-color:var(--ks-toggle-on, #10b981) !important}
.ks-toggle input{position:absolute;opacity:0;width:0;height:0}
.ks-toggle__thumb,.ks-toggle-thumb{position:absolute;left:2px;top:2px;width:var(--ks-toggle-thumb, 20px);height:var(--ks-toggle-thumb, 20px);border-radius:9999px;background:var(--ks-toggle-thumb-color, #fff);box-shadow:0 1px 3px rgba(0,0,0,0.45);transition:transform .15s cubic-bezier(0.22,1,0.36,1)}
.ks-toggle.is-on .ks-toggle__thumb,.ks-toggle.is-on .ks-toggle-thumb,.ks-toggle:has(input:checked) .ks-toggle__thumb{transform:translateX(20px)}
.ks-label,.ks-page label:not(.ks-toggle):not(.ks-checkbox):not(.ks-radio){display:block;font-size:14px;font-weight:500;color:var(--ks-label-text, #e5e7eb);margin-bottom:4px}
.ks-label-sm{font-size:12px !important}
.ks-label-lg{font-size:16px !important}
.ks-label-required::after{content:' *';color:var(--ks-bad, #f87171)}
.ks-hint{font-size:12px;color:var(--ks-hint-text, #6b7280);margin-top:4px;line-height:1.4}
.ks-hint-error{color:var(--ks-hint-error, #f87171) !important}
.ks-hint-success{color:var(--ks-hint-success, #34d399) !important}
.ks-field{display:flex;flex-direction:column;gap:6px}
.ks-field-inline{display:flex;flex-direction:row;align-items:center;gap:12px}
.ks-field-inline .ks-label{margin-bottom:0 !important}
.ks-form-group{display:flex;flex-direction:column;gap:16px}
.ks-form-row{display:flex;flex-wrap:wrap;gap:16px}
.ks-form-row > .ks-field{flex:1;min-width:200px}
.ks-file-input{width:100%;font-size:14px;color:var(--ks-body, #d1d5db)}
.ks-file-input::file-selector-button{margin-right:12px;padding:6px 14px;border-radius:6px;border:0;background:var(--ks-btn-icon-bg, rgba(255,255,255,0.10));color:var(--ks-btn-icon-text, #fff);font-size:13px;cursor:pointer}
.ks-color-input{width:40px;height:40px;border-radius:6px;border:1px solid var(--ks-card-border, rgba(255,255,255,0.10));padding:0;background:transparent;cursor:pointer}
.ks-range{width:100%;height:6px;background:rgba(255,255,255,0.10);border-radius:9999px;appearance:none;cursor:pointer;accent-color:var(--ks-accent-success, #10b981)}
.ks-range::-webkit-slider-thumb{appearance:none;width:16px;height:16px;background:var(--ks-accent-success, #10b981);border-radius:9999px;border:2px solid #fff}
.ks-search-input{padding-left:36px !important;background-image:url("data:image/svg+xml;charset=utf-8,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='white' stroke-width='1.7' opacity='0.7'%3E%3Ccircle cx='11' cy='11' r='7'%3E%3C/circle%3E%3Cpath d='M20 20L16 16'%3E%3C/path%3E%3C/svg%3E") !important;background-repeat:no-repeat !important;background-position:10px center !important;background-size:16px !important}

/* ── Badges / Bars / Utilities — panel's .ks-badge / .ks-bar / .ks-row etc ── */
.ks-badge{display:inline-flex;align-items:center;gap:4px;padding:2px 8px;border-radius:9999px;font-size:11px;border:1px solid var(--ks-card-border, rgba(255,255,255,0.15));background:var(--ks-input-bg, rgba(0,0,0,0.30));color:var(--ks-body, #d1d5db)}
.ks-bar{position:relative;background:var(--ks-input-bg, rgba(0,0,0,0.30));border-radius:9999px;height:8px;overflow:hidden;min-width:80px}
.ks-bar > span{position:absolute;inset:0 auto 0 0;background:var(--ks-info, #38bdf8);border-radius:9999px;transition:width .3s ease}
.ks-row{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.ks-muted{color:var(--ks-muted, #9ca3af) !important}
.ks-faint{color:var(--ks-faint, #6b7280) !important}
.ks-ok{color:var(--ks-ok, #34d399) !important}
.ks-bad{color:var(--ks-bad, #fca5a5) !important}
.ks-warn{color:var(--ks-warn, #fcd34d) !important}
.ks-info{color:var(--ks-info, #38bdf8) !important}
.ks-mono{font-family:ui-monospace,SFMono-Regular,Menlo,monospace}
.ks-heading{color:var(--ks-heading, #fff)}
.ks-body{color:var(--ks-body, #e5e7eb)}

/* ── Dropdowns / Menus — matches panel's .glass-dropdown / .ks-dropdown ── */
.ks-dropdown,.ks-menu,.glass-dropdown{position:relative;background:var(--ks-dropdown-bg, rgba(12,14,18,0.22)) !important;backdrop-filter:blur(var(--ks-dropdown-blur, 28px)) saturate(180%) !important;-webkit-backdrop-filter:blur(var(--ks-dropdown-blur, 28px)) saturate(180%) !important;border:var(--ks-dropdown-border-width,1px) solid var(--ks-dropdown-border, rgba(255,255,255,0.10)) !important;border-radius:var(--ks-dropdown-radius, 10px) !important;box-shadow:var(--ks-dropdown-shadow, 0 12px 40px rgba(0,0,0,0.55)) !important;color:var(--ks-dropdown-item-text, #e5e7eb) !important}
.ks-dropdown::before,.glass-dropdown::before{content:'';position:absolute;inset:0;border-radius:inherit;pointer-events:none;z-index:-1;background-image:var(--ks-dropdown-bg-image-layer, none);background-size:cover;background-position:center;filter:blur(var(--ks-dropdown-bg-blur, 0px))}
.ks-menu button,.ks-dropdown button{color:var(--ks-dropdown-item-text, #e5e7eb);background:transparent;border:none;cursor:pointer}
.ks-menu button:hover,.ks-dropdown button:hover{background:var(--ks-dropdown-item-hover, rgba(255,255,255,0.08)) !important}
.ks-menu{position:absolute;min-width:var(--ks-dropdown-min-width, 180px);padding:var(--ks-dropdown-padding, 4px);z-index:var(--ks-z-dropdown, 50)}
.ks-menu button{display:flex;align-items:center;gap:10px;width:100%;text-align:left;padding:var(--ks-dropdown-item-py, 8px) var(--ks-dropdown-item-px, 12px);border-radius:6px;font-size:var(--ks-dropdown-font, 13px)}
.rich-check{display:inline-flex;align-items:center;justify-content:center;width:16px;height:16px;border-radius:4px;border:1px solid rgba(255,255,255,0.28);background:rgba(0,0,0,0.25);flex-shrink:0}
.rich-check.is-on{background:#fff;border-color:#fff;color:#0b0d10}
.rich-toggle{position:relative;display:inline-block;width:34px;height:18px;border-radius:9999px;background:rgba(255,255,255,0.16);border:1px solid rgba(255,255,255,0.18);flex-shrink:0}
.rich-toggle.is-on{background:#38bdf8;border-color:rgba(56,189,248,0.55)}
.rich-toggle__knob{position:absolute;top:1px;left:1px;width:14px;height:14px;border-radius:9999px;background:#f8fafc;box-shadow:0 1px 3px rgba(0,0,0,0.45);transition:transform .14s ease}
.rich-toggle.is-on .rich-toggle__knob{transform:translateX(16px)}
.rich-separator{height:1px;margin:4px 6px;background:var(--ks-dropdown-header-sep, rgba(255,255,255,0.10))}
.glass-dropdown{}

/* ── Modal — panel's dialog surface ── */
@keyframes ks-overlay-in{from{opacity:0}to{opacity:1}}
@keyframes ks-modal-in{from{opacity:0;transform:translateY(8px) scale(0.98)}to{opacity:1;transform:translateY(0) scale(1)}}
.ks-ip-modal-overlay{position:fixed;inset:0;z-index:var(--ks-z-modal,60);display:flex;align-items:center;justify-content:center;background:var(--ks-modal-overlay, rgba(0,0,0,0.60));backdrop-filter:blur(4px);-webkit-backdrop-filter:blur(4px);padding:16px;animation:ks-overlay-in .18s ease}
.ks-ip-modal-panel{background:var(--ks-modal-bg, var(--ks-card-bg, rgba(255,255,255,0.07)));border:1px solid var(--ks-modal-border, var(--ks-card-border, rgba(255,255,255,0.10)));box-shadow:var(--ks-modal-shadow, var(--ks-card-shadow, 0 8px 32px rgba(0,0,0,0.6)));border-radius:var(--ks-modal-radius, 12px);backdrop-filter:blur(var(--ks-modal-blur, 16px)) saturate(180%);-webkit-backdrop-filter:blur(var(--ks-modal-blur, 16px)) saturate(180%);width:100%;max-width:512px;max-height:90vh;max-height:90dvh;overflow-y:auto;animation:ks-modal-in .22s cubic-bezier(0.22,1,0.36,1);display:flex;flex-direction:column}
.ks-ip-modal-header{display:flex;align-items:center;justify-content:space-between;padding:16px 24px;border-bottom:1px solid rgba(255,255,255,0.10);position:sticky;top:0;background:rgba(255,255,255,0.05);backdrop-filter:blur(16px);-webkit-backdrop-filter:blur(16px);z-index:10;border-radius:var(--ks-modal-radius,12px) var(--ks-modal-radius,12px) 0 0}
.ks-ip-modal-title{font-size:18px;font-weight:600;color:var(--ks-heading, #fff);margin:0;line-height:1.2}
.ks-ip-modal-close{border:none;background:transparent;color:var(--ks-muted, #9ca3af);cursor:pointer;padding:4px;border-radius:6px;display:inline-flex;align-items:center;justify-content:center;transition:color .15s ease, background .15s ease}
.ks-ip-modal-close:hover{color:var(--ks-heading, #fff);background:rgba(255,255,255,0.08)}
.ks-ip-modal-body{padding:20px 24px;display:flex;flex-direction:column;gap:16px;flex:1}
.ks-ip-modal-footer{display:flex;justify-content:flex-end;gap:8px;padding:16px 24px;border-top:1px solid rgba(255,255,255,0.10);flex-wrap:wrap;background:rgba(255,255,255,0.02);border-radius:0 0 var(--ks-modal-radius,12px) var(--ks-modal-radius,12px)}
@media(max-width:640px){.ks-ip-modal-panel{width:96vw;margin:8px;max-height:92vh}}
@media(prefers-reduced-motion:reduce){.ks-ip-modal-overlay,.ks-ip-modal-panel{animation:none !important}}
.ks-ip-modal-overlay{overscroll-behavior:contain}
html[data-ks-reduced-motion='1'] .ks-ip-modal-overlay,html[data-ks-reduced-motion='1'] .ks-ip-modal-panel{animation:none !important}

/* ── Skeletons — matches panel's Loading skeleton tokens ── */
@keyframes ks-skeleton-p{0%,100%{opacity:1}50%{opacity:.45}}
.ks-skeleton{background:var(--ks-skeleton-base, rgba(255,255,255,0.06)) !important;border-radius:var(--ks-skeleton-radius,6px) !important;animation:ks-skeleton-p 1.45s ease-in-out infinite}
.ks-skeleton-bar{background:var(--ks-skeleton-shimmer, rgba(255,255,255,0.13)) !important;border-radius:var(--ks-skeleton-radius,6px) !important;animation:ks-skeleton-p 1.45s ease-in-out infinite}
.ks-skeleton-avatar{width:32px;height:32px;border-radius:9999px;background:var(--ks-skeleton-shimmer, rgba(255,255,255,0.13)) !important;animation:ks-skeleton-p 1.45s ease-in-out infinite;flex-shrink:0}
.ks-skeleton-table th .ks-skeleton-bar,.ks-skeleton-table td .ks-skeleton-bar{height:10px}
@media(prefers-reduced-motion:reduce){.ks-skeleton,.ks-skeleton-bar,.ks-skeleton-avatar,.ks-skeleton-card{animation:none !important}}
html[data-ks-reduced-motion='1'] .ks-skeleton,html[data-ks-reduced-motion='1'] .ks-skeleton-bar,html[data-ks-reduced-motion='1'] .ks-skeleton-avatar,html[data-ks-reduced-motion='1'] .ks-skeleton-card{animation:none !important}

/* ── Scroll / Layout helpers ── */
.ks-ip-scroll-area{max-height:calc(100vh - 240px);max-height:calc(100dvh - 240px);overflow:auto}
.ks-page [style*="grid-template-columns:repeat(auto-fill"]{max-height:calc(100vh - 260px);max-height:calc(100dvh - 260px);overflow:auto;padding-right:4px}
.ks-hidden-sm{display:contents}
@media(max-width:640px){.ks-hidden-sm{display:none !important}}
@media(min-width:641px){.ks-only-sm{display:none !important}}
/* Terminal */
.ks-term-bg{background:var(--ks-term-bg, #1e1e1e) !important;color:var(--ks-term-text, #d4d4d4) !important;border-color:var(--ks-term-border, rgba(255,255,255,0.10)) !important}
</style>
`,en=[{name:"ks_theme_head",label:"Theme head",description:"Global theme header: panel design-system CSS using var(--ks-*) tokens. Include once at the top of every html page via {{component:ks_theme_head}}.",content:Qt},{name:"panel_action_pill",label:"Action pill",description:"Functional top-right actions cluster mirroring PageActionsPill (role=toolbar, ks-pill-content, slide+fade collapse, slim 4px chevron toggle, aria-expanded/hidden). Demo Refresh/Run buttons — replace the content row with your own actions; the toggle works as-is.",content:`<div style="position:fixed;top:12px;right:12px;z-index:40"><div class="ks-card ks-pill-anim ks-actions-pill" role="toolbar" aria-label="Page actions" style="display:flex;align-items:center;gap:4px;padding:6px;border-radius:8px;box-shadow:0 8px 32px rgba(0,0,0,0.40);--ks-card-padding:6px"><div class="ks-pill-content" style="display:flex;align-items:center;gap:4px" aria-hidden="false"><button type="button" class="ks-tab" style="padding:5px 10px;font-size:13px" onclick="location.reload()" title="Refresh">Refresh</button><button type="button" class="ks-tab ks-tab-active" style="padding:5px 10px;font-size:13px" onclick="KSPageSDK.toast('Action pill ready','success')" title="Primary action">Run</button></div><button type="button" class="ks-tab ks-pill-toggle" style="${$e}" aria-label="Hide actions" aria-expanded="true" title="Hide actions" onclick="${Ke}"><span data-chev="open">${ye}</span><span data-chev="shut" style="display:none">${xe}</span></button></div></div>`},{name:"panel_tabs_pill",label:"Tabs pill",description:"Functional phone tab bar mirroring PageTabsPill (ks-tabs-pill shell, tablist semantics, rise+fade menu, ^/v toggle, aria-selected updates on select). Tab clicks also collapse back to ^ like the panel.",content:`<nav class="ks-tabs-pill-wrap" aria-label="Page tabs" style="position:fixed;left:12px;right:12px;bottom:12px;z-index:30;display:flex;justify-content:flex-start;pointer-events:none"><div style="pointer-events:auto;max-width:100%"><div class="ks-card ks-pill-anim ks-tabs-pill" style="display:inline-flex;flex-direction:column;align-items:stretch;gap:4px;padding:6px;border-radius:8px;max-width:calc(100vw - 24px);--ks-card-padding:6px" data-open="true"><div class="ks-pill-content" role="tablist" aria-label="Page tabs" onclick="if(event.target&&event.target.closest&&event.target.closest('button')){var p=this.closest('.ks-tabs-pill');var c=this;var t=p.querySelector('.ks-pill-toggle');c.style.maxHeight='0';c.style.opacity='0';c.style.transform='translateY(8px)';c.style.pointerEvents='none';c.style.visibility='hidden';c.style.overflow='hidden';c.setAttribute('aria-hidden','true');p.classList.add('ks-pill-collapsed');p.setAttribute('data-open','false');if(t){var a=t.querySelector('[data-chev=open]'),b=t.querySelector('[data-chev=shut]');if(a)a.style.display='none';if(b)b.style.display='';t.setAttribute('aria-expanded','false');t.style.setProperty('--ks-tab-px','4px');}}" style="display:flex;flex-direction:column;gap:4px;max-height:50vh;overflow-y:auto" aria-hidden="false" data-open="true"><button type="button" class="ks-tab ks-tab-active" role="tab" aria-selected="true" style="justify-content:flex-start" onclick="${we}">Overview</button><button type="button" class="ks-tab" role="tab" aria-selected="false" style="justify-content:flex-start" onclick="${we}">Details</button><button type="button" class="ks-tab" role="tab" aria-selected="false" style="justify-content:flex-start" onclick="${we}">Settings</button></div><button type="button" class="ks-tab ks-pill-toggle" style="${$e};width:100%" aria-label="Hide tabs" aria-expanded="true" title="Hide tabs" onclick="${Xt}"><span data-chev="open">${Je}</span><span data-chev="shut" style="display:none">${De}</span></button></div></div></nav>`},{name:"panel_form_actions_pill",label:"Form actions pill",description:"Bottom-right Save/Cancel bar mirroring PageFormActionsPill (ks-form-actions-pill, wrap-friendly, same slide+fade toggle as the actions pill). Always visible by default; auto-hide is opt-in per page.",content:`<div style="position:fixed;left:12px;right:12px;bottom:12px;z-index:40;display:flex;justify-content:flex-end;pointer-events:none"><div style="pointer-events:auto"><div class="ks-card ks-pill-anim ks-form-actions-pill" role="toolbar" aria-label="Form actions" style="display:flex;align-items:center;justify-content:flex-end;flex-wrap:wrap;gap:4px;padding:6px;border-radius:8px;box-shadow:0 8px 32px rgba(0,0,0,0.40);--ks-card-padding:6px"><div class="ks-pill-content" style="display:flex;align-items:center;gap:4px;flex-wrap:wrap" aria-hidden="false"><button type="button" class="ks-btn" title="Cancel">Cancel</button><button type="button" class="ks-btn ks-btn-blue" title="Save">Save</button></div><button type="button" class="ks-tab ks-pill-toggle" style="${$e}" aria-label="Hide form actions" aria-expanded="true" title="Hide form actions" onclick="${Ke}"><span data-chev="open">${ye}</span><span data-chev="shut" style="display:none">${xe}</span></button></div></div></div>`},{name:"panel_page_header",label:"Page header",description:"Panel page header: title left, icon buttons right (Templates/Nodes pattern).",content:'<div class="ks-page-header"><h2 style="margin:0;font-size:1.3rem;color:var(--ks-heading)">Title</h2><div class="ks-page-header-actions"><button type="button" class="ks-btn-header ks-icon-btn" title="Refresh" aria-label="Refresh" onclick="location.reload()"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="1 4 1 10 7 10"/><path d="M3.51 15a9 9 0 1 0 2.13-9.36L1 10"/></svg></button></div></div>'},{name:"panel_glass_card",label:"Glass card",description:"Baseline panel surface (.ks-card / .glass-card) with heading + body.",content:'<div class="ks-card"><h3 style="margin:0 0 .5rem;font-size:.95rem;color:var(--ks-heading)">Card title</h3><p class="ks-muted" style="margin:0;font-size:13px">Body text follows the active theme automatically.</p></div>'},{name:"panel_stat_card",label:"Stat card",description:"Panel stat card with label, big value and unit.",content:'<div class="ks-card ks-stat-card" role="group" aria-label="Statistic"><p class="ks-muted" style="margin:0 0 4px;font-size:11px;text-transform:uppercase;letter-spacing:.05em">Containers</p><p style="margin:0;font-size:1.5rem;font-weight:600;color:var(--ks-heading)">42<span class="ks-muted" style="font-size:.85rem;margin-left:4px">up</span></p></div>'},{name:"panel_badge",label:"Badge",description:"Status pills (.ks-badge) with ok/warn/bad tones — one per state.",content:'<span role="group" aria-label="Badge examples"><span class="ks-badge">default</span> <span class="ks-badge ks-ok">running</span> <span class="ks-badge ks-warn">paused</span> <span class="ks-badge ks-bad">stopped</span></span>'},{name:"panel_alert",label:"Alert",description:"Inline notice using panel wash tokens. Announced to screen readers.",content:'<div class="ks-card" role="alert" style="border-color:var(--ks-info-line,rgba(7,89,133,.45));background:var(--ks-info-wash,rgba(2,132,199,.3));color:var(--ks-body)">Heads up — this uses the active theme colors.</div>'},{name:"panel_progress",label:"Progress bar",description:"Panel progress bar (.ks-bar). Set width % on the inner span and keep aria-valuenow in sync.",content:'<div class="ks-bar" role="progressbar" aria-label="Progress" aria-valuenow="62" aria-valuemin="0" aria-valuemax="100"><span style="width:62%"></span></div>'},{name:"panel_table",label:"Table",description:"Panel table shell (thead + body) with theme borders.",content:'<div class="ks-card" style="padding:0;overflow:hidden"><div style="overflow-x:auto"><table><thead><tr><th scope="col">Name</th><th scope="col">Status</th></tr></thead><tbody><tr><td>web</td><td class="ks-ok">Running</td></tr><tr><td>db</td><td class="ks-muted">Stopped</td></tr></tbody></table></div></div>'},{name:"panel_buttons",label:"Buttons",description:"Panel button family (.ks-btn / .ks-btn-blue / .ks-btn-green / .ks-btn-red).",content:'<div class="ks-row"><button type="button" class="ks-btn">Default</button><button type="button" class="ks-btn ks-btn-blue">Primary</button><button type="button" class="ks-btn ks-btn-green">Success</button><button type="button" class="ks-btn ks-btn-red">Danger</button></div>'},{name:"panel_skeleton",label:"Skeleton",description:"Loading shimmer used while KSPageSDK data loads. Hidden from screen readers.",content:'<div class="ks-card" aria-hidden="true"><div class="ks-skeleton-bar" style="height:10px;width:40%;margin-bottom:8px"></div><div class="ks-skeleton" style="height:10px;width:70%"></div></div>'},{name:"panel_modal",label:"Modal",description:"Panel modal shell (.ks-ip-modal-*). Static preview — wire your own open/close; the ✕ hides this demo copy.",content:`<div class="ks-ip-modal-overlay" style="position:static;padding:0;background:transparent"><div class="ks-ip-modal-panel" role="dialog" aria-modal="true" aria-label="Dialog" style="max-width:420px;margin:0 auto"><div class="ks-ip-modal-header"><h3 class="ks-ip-modal-title">Dialog</h3><button type="button" class="ks-ip-modal-close" aria-label="Close dialog" onclick="this.closest('.ks-ip-modal-panel').style.display='none'">✕</button></div><div class="ks-ip-modal-body"><p class="ks-muted" style="margin:0;font-size:13px">Modal body text.</p></div><div class="ks-ip-modal-footer"><button type="button" class="ks-btn">Cancel</button><button type="button" class="ks-btn ks-btn-blue">Confirm</button></div></div></div>`},{name:"panel_empty_state",label:"Empty state",description:'Centered empty-state card from panel primitives (mirrors host "no content yet" blocks).',content:'<div class="ks-card" role="status" style="text-align:center;padding:2rem 1rem"><h3 style="margin:0 0 .5rem;font-size:.95rem;color:var(--ks-heading)">Nothing here yet</h3><p class="ks-muted" style="margin:0;font-size:13px">Items you create will appear here.</p></div>'},{name:"icon_chev_left",label:"Chevron left",description:"Pill toggle glyph: show actions (collapsed pill).",content:xe},{name:"icon_chev_right",label:"Chevron right",description:"Pill toggle glyph: hide actions (expanded pill).",content:ye},{name:"icon_chev_up",label:"Chevron up",description:"Tabs-pill toggle glyph: collapsed menu (show tabs).",content:De},{name:"icon_chev_down",label:"Chevron down",description:"Tabs-pill toggle glyph: open menu (hide tabs).",content:Je}],tn=new Map(en.map(t=>[t.name,t]));function Ae(t){var o;return((o=tn.get(t))==null?void 0:o.content)??""}const Oe="{ padding: '5px 10px', fontSize: '13px', display: 'inline-flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0, '--ks-tab-px': 'var(--ks-pill-tab-px,10px)', '--ks-tab-py': 'var(--ks-pill-tab-py,5px)', '--ks-tab-font': 'var(--ks-pill-tab-font,13px)' }",Ne="{ padding: '5px 4px', fontSize: '13px', display: 'inline-flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0, '--ks-tab-px': '4px', '--ks-tab-py': 'var(--ks-pill-tab-py,5px)', '--ks-tab-font': 'var(--ks-pill-tab-font,13px)' }",rt="React.createElement('svg', { xmlns: 'http://www.w3.org/2000/svg', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2.2, strokeLinecap: 'round', strokeLinejoin: 'round', style: { width: '16px', height: '16px' }, 'aria-hidden': 'true' }, React.createElement('polyline', { points: '15 18 9 12 15 6' }))",at="React.createElement('svg', { xmlns: 'http://www.w3.org/2000/svg', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2.2, strokeLinecap: 'round', strokeLinejoin: 'round', style: { width: '16px', height: '16px' }, 'aria-hidden': 'true' }, React.createElement('polyline', { points: '9 18 15 12 9 6' }))",nn="React.createElement('svg', { xmlns: 'http://www.w3.org/2000/svg', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2.2, strokeLinecap: 'round', strokeLinejoin: 'round', style: { width: '16px', height: '16px' }, 'aria-hidden': 'true' }, React.createElement('polyline', { points: '18 15 12 9 6 15' }))",rn="React.createElement('svg', { xmlns: 'http://www.w3.org/2000/svg', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2.2, strokeLinecap: 'round', strokeLinejoin: 'round', style: { width: '16px', height: '16px' }, 'aria-hidden': 'true' }, React.createElement('polyline', { points: '6 9 12 15 18 15' }))",an=`function ActionPill(props) {
  props = props || {};
  var collapsed = !!props.collapsed;
  var animation = props.animation || 'slide';
  var hiddenTransform = animation === 'fade' ? 'none' : animation === 'scale' ? 'scale(0.92)' : animation === 'none' ? 'none' : 'translateX(8px)';
  var refreshLabel = props.refreshLabel != null ? String(props.refreshLabel) : 'Refresh';
  var primaryLabel = props.primaryLabel != null ? String(props.primaryLabel) : 'Run';
  var extra = Array.isArray(props.actions) ? props.actions : [];
  function handleRefresh(e) { if (typeof props.onRefresh === 'function') props.onRefresh(e); }
  function handlePrimary(e) { if (typeof props.onPrimary === 'function') props.onPrimary(e); }
  function handleToggle(e) { if (typeof props.onToggleCollapse === 'function') props.onToggleCollapse(!collapsed, e); }
  var content = [];
  content.push(React.createElement('button', { key: 'refresh', type: 'button', className: 'ks-tab', style: { padding: '5px 10px', fontSize: '13px' }, title: 'Refresh', 'aria-label': 'Refresh', onClick: handleRefresh }, refreshLabel));
  content.push(React.createElement('button', { key: 'primary', type: 'button', className: 'ks-tab ks-tab-active', style: { padding: '5px 10px', fontSize: '13px' }, title: primaryLabel, 'aria-label': primaryLabel, onClick: handlePrimary }, primaryLabel));
  extra.forEach(function (a, i) {
    if (!a) return;
    var label = a.label != null ? String(a.label) : ('Action ' + (i + 1));
    content.push(React.createElement('button', { key: 'x' + i, type: 'button', className: a.primary ? 'ks-tab ks-tab-active' : 'ks-tab', style: { padding: '5px 10px', fontSize: '13px' }, title: a.title || label, 'aria-label': label, onClick: a.onClick }, label));
  });
  var contentStyle = collapsed
    ? { display: 'flex', alignItems: 'center', gap: '4px', maxWidth: 0, opacity: 0, transform: hiddenTransform, transformOrigin: animation === 'scale' ? 'right center' : undefined, transition: animation === 'none' ? 'none' : undefined, pointerEvents: 'none', visibility: 'hidden', overflow: 'hidden', padding: 0, margin: 0 }
    : { display: 'flex', alignItems: 'center', gap: '4px', maxWidth: 800, opacity: 1, transform: 'none', padding: 0, margin: 0, overflow: 'visible' };
  return React.createElement('div', { style: { position: 'fixed', top: '12px', right: '12px', zIndex: 40 } },
    React.createElement('div', { className: 'ks-card ks-pill-anim ks-actions-pill' + (collapsed ? ' ks-pill-collapsed' : '') + (animation === 'none' ? ' ks-pill-instant' : ''), role: 'toolbar', 'aria-label': props.ariaLabel || 'Page actions', style: { display: 'flex', alignItems: 'center', gap: '4px', padding: '6px', borderRadius: '8px', boxShadow: '0 8px 32px rgba(0,0,0,0.40)', '--ks-card-padding': '6px' } },
      React.createElement('div', { key: 'c', className: 'ks-pill-content', style: contentStyle, 'aria-hidden': collapsed }, content),
      React.createElement('button', { key: 't', type: 'button', className: 'ks-tab ks-pill-toggle', style: collapsed ? ${Ne} : ${Oe}, title: collapsed ? 'Show actions' : 'Hide actions', 'aria-label': collapsed ? 'Show actions' : 'Hide actions', 'aria-expanded': !collapsed, onClick: handleToggle }, collapsed ? ${rt} : ${at})));
}`,on=`function TabsPill(props) {
  props = props || {};
  var raw = Array.isArray(props.tabs) && props.tabs.length ? props.tabs : ['Overview', 'Details', 'Settings'];
  var tabs = raw.map(function (t, i) {
    if (t && typeof t === 'object') return { id: String(t.id != null ? t.id : (t.label != null ? t.label : i)), label: String(t.label != null ? t.label : t.id) };
    return { id: String(t), label: String(t) };
  });
  var active = props.active != null ? String(props.active) : tabs[0].id;
  function select(id, e) { if (typeof props.onSelect === 'function') props.onSelect(id, e); }
  return React.createElement('div', { className: 'ks-tabs', role: 'tablist', 'aria-label': props.ariaLabel || 'Page tabs', style: { display: 'flex', gap: '4px', alignItems: 'center', flexWrap: 'wrap' } }, tabs.map(function (t) {
    var isActive = t.id === active;
    return React.createElement('button', { key: t.id, type: 'button', role: 'tab', 'aria-selected': isActive ? 'true' : 'false', className: isActive ? 'ks-tab ks-tab-active' : 'ks-tab', onClick: function (e) { select(t.id, e); } }, t.label);
  }));
}`,sn=`function TabsDropdown(props) {
  props = props || {};
  var raw = Array.isArray(props.tabs) && props.tabs.length ? props.tabs : ['Overview', 'Details', 'Settings'];
  var tabs = raw.map(function (t, i) {
    if (t && typeof t === 'object') return { id: String(t.id != null ? t.id : (t.label != null ? t.label : i)), label: String(t.label != null ? t.label : t.id) };
    return { id: String(t), label: String(t) };
  });
  var animation = props.animation || 'slide';
  var hiddenTransform = animation === 'fade' ? 'none' : animation === 'scale' ? 'scale(0.95)' : animation === 'none' ? 'none' : 'translateY(8px)';
  var useState = React.useState;
  var openState = useState(props.defaultOpen === true);
  var open = props.open !== undefined ? !!props.open : openState[0];
  var setOpen = openState[1];
  var active = props.active != null ? String(props.active) : tabs[0].id;
  var activeLabel = (tabs.filter(function (t) { return t.id === active; })[0] || {}).label || active;
  function toggle() {
    var next = !open;
    if (props.open === undefined) setOpen(next);
    if (typeof props.onToggle === 'function') props.onToggle(next);
  }
  function select(id, e) {
    if (props.open === undefined) setOpen(false);
    if (typeof props.onToggle === 'function') props.onToggle(false);
    if (typeof props.onSelect === 'function') props.onSelect(id, e);
  }
  function onKeyDown(e) { if (e && e.key === 'Escape' && open) toggle(); }
  var isOff = !open;
  var menuStyle = isOff
    ? { display: 'flex', flexDirection: 'column', gap: '4px', width: '100%', minWidth: 0, maxHeight: 0, opacity: 0, transform: hiddenTransform, transformOrigin: animation === 'scale' ? 'center bottom' : undefined, transition: animation === 'none' ? 'none' : undefined, pointerEvents: 'none', visibility: 'hidden', overflow: 'hidden', paddingTop: 0, paddingBottom: 0, marginTop: 0, marginBottom: 0 }
    : { display: 'flex', flexDirection: 'column', gap: '4px', width: '100%', minWidth: 0, maxHeight: '50vh', overflowY: 'auto', opacity: 1, transform: 'none', transition: animation === 'none' ? 'none' : undefined, paddingBottom: '4px', marginBottom: '4px', borderBottom: '1px solid rgba(255,255,255,0.10)' };
  return React.createElement('nav', { 'aria-label': props.ariaLabel || 'Page tabs', onKeyDown: onKeyDown, style: { position: 'fixed', left: '12px', right: '12px', bottom: '12px', zIndex: 30, display: 'flex', justifyContent: 'flex-start', pointerEvents: 'none' } },
    React.createElement('div', { style: { pointerEvents: 'auto', maxWidth: '100%' } },
      React.createElement('div', { className: 'ks-card ks-pill-anim ks-tabs-pill' + (isOff ? ' ks-pill-collapsed' : '') + (animation === 'none' ? ' ks-pill-instant' : ''), style: { display: 'inline-flex', flexDirection: 'column', alignItems: 'stretch', gap: '4px', padding: '6px', borderRadius: '8px', maxWidth: 'calc(100vw - 24px)', '--ks-card-padding': '6px' } },
        React.createElement('div', { key: 'm', className: 'ks-pill-content', role: 'tablist', 'aria-label': props.ariaLabel || 'Page tabs', style: menuStyle, 'aria-hidden': isOff, 'data-open': open },
          tabs.map(function (t) {
            var isActive = t.id === active;
            return React.createElement('button', { key: t.id, type: 'button', role: 'tab', 'aria-selected': isActive ? 'true' : 'false', className: isActive ? 'ks-tab ks-tab-active' : 'ks-tab', style: { justifyContent: 'flex-start' }, onClick: function (e) { select(t.id, e); } }, t.label);
          })),
        React.createElement('button', { key: 't', type: 'button', className: 'ks-tab ks-pill-toggle', style: isOff ? ${Ne} : Object.assign(${Oe}, { width: '100%' }), title: isOff ? ('Show tabs' + (activeLabel ? ' (currently: ' + activeLabel + ')' : '')) : 'Hide tabs', 'aria-label': isOff ? ('Show tabs' + (activeLabel ? ' — ' + activeLabel : '')) : 'Hide tabs', 'aria-expanded': open, onClick: toggle }, isOff ? ${nn} : ${rn}))));
}`,ln=`function FormActions(props) {
  props = props || {};
  var collapsed = !!props.collapsed;
  var animation = props.animation || 'slide';
  var hiddenTransform = animation === 'fade' ? 'none' : animation === 'scale' ? 'scale(0.92)' : animation === 'none' ? 'none' : 'translateX(8px)';
  function handleToggle(e) { if (typeof props.onToggleCollapse === 'function') props.onToggleCollapse(!collapsed, e); }
  var contentStyle = collapsed
    ? { display: 'flex', alignItems: 'center', gap: '4px', flexWrap: 'wrap', maxWidth: 0, opacity: 0, transform: hiddenTransform, transformOrigin: animation === 'scale' ? 'right center' : undefined, transition: animation === 'none' ? 'none' : undefined, pointerEvents: 'none', visibility: 'hidden', overflow: 'hidden', padding: 0, margin: 0 }
    : { display: 'flex', alignItems: 'center', gap: '4px', flexWrap: 'wrap', maxWidth: 800, opacity: 1, transform: 'none', padding: 0, margin: 0, overflow: 'visible' };
  return React.createElement('div', { style: { position: 'fixed', left: '12px', right: '12px', bottom: '12px', zIndex: 40, display: 'flex', justifyContent: 'flex-end', pointerEvents: 'none' } },
    React.createElement('div', { style: { pointerEvents: 'auto' } },
      React.createElement('div', { className: 'ks-card ks-pill-anim ks-form-actions-pill' + (collapsed ? ' ks-pill-collapsed' : '') + (animation === 'none' ? ' ks-pill-instant' : ''), role: 'toolbar', 'aria-label': props.ariaLabel || 'Form actions', style: { display: 'flex', alignItems: 'center', justifyContent: 'flex-end', flexWrap: 'wrap', gap: '4px', padding: '6px', borderRadius: '8px', boxShadow: '0 8px 32px rgba(0,0,0,0.40)', '--ks-card-padding': '6px' } },
        React.createElement('div', { key: 'c', className: 'ks-pill-content', style: contentStyle, 'aria-hidden': collapsed }, props.children || null),
        React.createElement('button', { key: 't', type: 'button', className: 'ks-tab ks-pill-toggle', style: collapsed ? ${Ne} : ${Oe}, title: collapsed ? 'Show form actions' : 'Hide form actions', 'aria-label': collapsed ? 'Show form actions' : 'Hide form actions', 'aria-expanded': !collapsed, onClick: handleToggle }, collapsed ? ${rt} : ${at}))));
}`,cn=`function StatCard(props) {
  props = props || {};
  var tones = { good: 'var(--ks-accent-success, #4ade80)', warn: 'var(--ks-accent-warning, #fbbf24)', bad: 'var(--ks-accent-danger, #ef4444)' };
  var valueColor = tones[props.tone] || 'var(--ks-heading)';
  return React.createElement('div', { className: 'ks-card ks-stat-card', role: 'group', 'aria-label': props.label != null ? String(props.label) : 'Statistic' },
    props.label != null ? React.createElement('p', { className: 'ks-muted', style: { margin: '0 0 4px', fontSize: '11px', textTransform: 'uppercase', letterSpacing: '.05em', color: 'var(--ks-muted, #9ca3af)' } }, String(props.label)) : null,
    React.createElement('p', { style: { margin: 0, fontSize: '1.5rem', fontWeight: 600, color: valueColor } },
      props.value != null ? String(props.value) : '',
      props.unit != null ? React.createElement('span', { className: 'ks-muted', style: { fontSize: '.85rem', marginLeft: '4px', color: 'var(--ks-muted, #9ca3af)' } }, String(props.unit)) : null));
}`,dn=`function Badge(props) {
  props = props || {};
  var tone = props.tone === 'ok' || props.tone === 'warn' || props.tone === 'bad' ? ' ks-' + props.tone : '';
  var kids = props.text != null ? String(props.text) : (props.children !== undefined ? props.children : '');
  return React.createElement('span', { className: 'ks-badge' + tone, title: props.title }, kids);
}`,pn=`function PageHeader(props) {
  props = props || {};
  var title = props.title != null ? String(props.title) : 'Title';
  var actions = Array.isArray(props.actions) ? props.actions : [];
  var btns = [];
  if (typeof props.onRefresh === 'function') {
    btns.push(React.createElement('button', { key: '__refresh', type: 'button', className: 'ks-btn-header ks-icon-btn', title: 'Refresh', 'aria-label': 'Refresh', onClick: props.onRefresh },
      React.createElement('svg', { xmlns: 'http://www.w3.org/2000/svg', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2, strokeLinecap: 'round', strokeLinejoin: 'round' },
        React.createElement('polyline', { points: '1 4 1 10 7 10' }),
        React.createElement('path', { d: 'M3.51 15a9 9 0 1 0 2.13-9.36L1 10' }))));
  }
  actions.forEach(function (a, i) {
    if (!a) return;
    var label = a.label != null ? String(a.label) : ('Action ' + (i + 1));
    btns.push(React.createElement('button', { key: 'a' + i, type: 'button', className: 'ks-btn-header ks-icon-btn', title: a.title || label, 'aria-label': label, onClick: a.onClick }, label));
  });
  return React.createElement('div', { className: 'ks-page-header', style: { display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px', flexWrap: 'wrap', marginBottom: '0.75rem' } },
    React.createElement('h2', { style: { margin: 0, fontSize: '1.3rem', color: 'var(--ks-heading)' } }, title),
    React.createElement('div', { className: 'ks-page-header-actions', style: { display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' } }, btns));
}`,un=`function EmptyState(props) {
  props = props || {};
  function handleAction(e) { if (typeof props.onAction === 'function') props.onAction(e); }
  return React.createElement('div', { className: 'ks-card', role: 'status', style: { textAlign: 'center', padding: '2rem 1rem' } },
    React.createElement('h3', { style: { margin: '0 0 .5rem', fontSize: '.95rem', color: 'var(--ks-heading)' } }, props.title != null ? String(props.title) : 'Nothing here yet'),
    props.hint != null ? React.createElement('p', { className: 'ks-muted', style: { margin: '0 0 1rem', fontSize: '13px', color: 'var(--ks-muted, #9ca3af)' } }, String(props.hint)) : null,
    props.actionLabel != null ? React.createElement('button', { type: 'button', className: 'ks-btn ks-btn-blue', onClick: handleAction }, String(props.actionLabel)) : null);
}`,me=[{name:"page_action_pill",ksuiKey:"ActionPill",label:"Action pill (React)",description:'Live React clone of PageActionsPill (ks-pill-content, slide/fade/scale/none collapse, slim 4px chevron toggle, aria-expanded/hidden). CONTROLLED — pass `collapsed` + `onToggleCollapse`; buttons call YOUR callbacks. Auto-hide recipe: const [off, setOff] = React.useState(false); React.useEffect(() => { const on = () => { setOff(true); const t = setTimeout(() => setOff(false), 2500); return () => clearTimeout(t); }; document.addEventListener("scroll", on, true); return () => document.removeEventListener("scroll", on, true); }, []); then <KSUI.ActionPill collapsed={off} onToggleCollapse={setOff} .../>.',props:'refreshLabel?: string (default "Refresh"); primaryLabel?: string (default "Run"); onRefresh?(e): void; onPrimary?(e): void; actions?: Array<{label, primary?, title?, onClick?}>; collapsed?: boolean; onToggleCollapse?(next: boolean, e): void; animation?: "slide" | "fade" | "scale" | "none" (default "slide"); ariaLabel?: string.',source:an},{name:"page_tabs_pill",ksuiKey:"TabsPill",label:"Tabs pill (React)",description:"Inline tab strip (desktop ks-tabs pattern with tablist semantics and truthful aria-selected). CONTROLLED — pass `active` + `onSelect`. For the phone dropdown pill use page_tabs_dropdown instead.",props:'tabs?: Array<string | {id, label}> (default ["Overview","Details","Settings"]); active?: string (tab id, defaults to first); onSelect?(id: string, e): void; ariaLabel?: string.',source:on},{name:"page_tabs_dropdown",ksuiKey:"TabsDropdown",label:"Tabs dropdown (React)",description:"Live React clone of PageTabsPill (fixed bottom dropdown, starts closed, ^/v toggle, select/Escape closes, rise+fade menu, 50vh scroll). Uncontrolled by default (internal open state); pass `open` + `onToggle` to control it. Never auto-opens — exactly like the panel.",props:'tabs?: Array<string | {id, label}>; active?: string; onSelect?(id: string, e): void; open?: boolean; defaultOpen?: boolean (default false); onToggle?(open: boolean): void; animation?: "slide" | "fade" | "scale" | "none"; ariaLabel?: string.',source:sn},{name:"page_form_actions",ksuiKey:"FormActions",label:"Form actions (React)",description:"Live React clone of PageFormActionsPill (bottom-right Save/Cancel bar, wrap-friendly, same slide+fade toggle). CONTROLLED — pass `collapsed` + `onToggleCollapse`; render your buttons as children.",props:'children?: React.ReactNode (your Cancel/Save buttons); collapsed?: boolean; onToggleCollapse?(next: boolean, e): void; animation?: "slide" | "fade" | "scale" | "none"; ariaLabel?: string.',source:ln},{name:"page_stat_card",ksuiKey:"StatCard",label:"Stat card (React)",description:"Live React clone of the panel stat card (same ks-card ks-stat-card classes + label/value/unit styles). Adds an optional `tone` (good/warn/bad tinting the value via --ks-accent-* tokens with the same fallbacks CustomPageView uses); omit it for the pixel-identical default.",props:'label?: string; value?: string | number; unit?: string; tone?: "default" | "good" | "warn" | "bad".',source:cn},{name:"page_badge",ksuiKey:"Badge",label:"Badge (React)",description:"Live React clone of the panel badge (same ks-badge + ks-ok/ks-warn/ks-bad classes). Renders ONE badge (text + tone props); paint comes from the host theme, no inline duplicates.",props:'text?: string; children?: React.ReactNode (used when text omitted); tone?: "default" | "ok" | "warn" | "bad"; title?: string.',source:dn},{name:"page_page_header",ksuiKey:"PageHeader",label:"Page header (React)",description:"Live React clone of the panel page header (same ks-page-header / ks-page-header-actions / ks-btn-header ks-icon-btn classes + identical refresh SVG). Differs from panel_page_header on purpose: the refresh icon renders ONLY when `onRefresh` is wired (no dead buttons), and extra text `actions` may follow it. SVG attrs are the React camelCase equivalents of the original.",props:'title?: string (default "Title"); onRefresh?(e): void; actions?: Array<{label, title?, onClick?}>.',source:pn},{name:"page_empty_state",ksuiKey:"EmptyState",label:"Empty state (React)",description:'Centered empty-state card composed from panel primitives (ks-card / ks-muted / ks-btn ks-btn-blue, role=status). No single panel_* original — it mirrors the host empty patterns (e.g. "no content yet" blocks). The action button renders only when `actionLabel` is set and calls `onAction`.',props:'title?: string (default "Nothing here yet"); hint?: string; actionLabel?: string; onAction?(e): void.',source:un}];new Map(me.map(t=>[t.name,t]));new Map(me.map(t=>[t.name,t.ksuiKey]));function fn(t){const o=me.map(n=>n.source).join(`
`),e=me.map(n=>`O[${JSON.stringify(n.ksuiKey)}]=${n.ksuiKey};`).join("");return`(function(React){var O={};
${o}
${e}return O;})(${t})`}const bn=8*1024*1024;function ot(){const t=new Uint8Array(16),o=typeof globalThis<"u"?globalThis.crypto:void 0;if(o&&typeof o.getRandomValues=="function")o.getRandomValues(t);else for(let e=0;e<t.length;e++)t[e]=Math.floor(Math.random()*256);return Array.from(t,e=>e.toString(16).padStart(2,"0")).join("")}function mn(t){var o;try{return((o=JSON.stringify(t))==null?void 0:o.length)??0}catch{return Number.POSITIVE_INFINITY}}function kn(t){let o=5381;for(let e=0;e<t.length;e++)o=(o<<5)+o+t.charCodeAt(e)|0;return(o>>>0).toString(36)}class gn extends Ee.Component{constructor(o){super(o),this.state={error:null}}static getDerivedStateFromError(o){return{error:o instanceof Error?o.message:String(o)}}componentDidUpdate(o){o.resetKey!==this.props.resetKey&&this.state.error&&this.setState({error:null})}render(){return this.state.error?T.jsxs("div",{className:"ks-card ks-form-card rounded-xl text-center text-gray-400",children:[T.jsx("p",{className:"text-sm",children:"This React page threw an error."}),T.jsx("p",{className:"text-xs text-gray-500 mt-1 font-mono break-words",children:this.state.error.slice(0,300)}),T.jsx("p",{className:"text-xs text-gray-500 mt-1",children:"Fix the source in the Instance Page Studio and rebuild."})]}):this.props.children}}const _e=new Map;let hn=0;function vn(){const t=window;let o=t.__ksReactSlots;return o||(o={},t.__ksReactSlots=o),o}const xn=fn("slot.react"),yn=({bundle:t,bundleCss:o,sdk:e,sdkKey:n,resetKey:s,modules:a})=>{const[r,l]=Z.useState(null),[d,c]=Z.useState(null),b=Z.useMemo(()=>{try{return{code:Kt(t,a??{}).code,error:null}}catch(g){return{code:"",error:g instanceof Error?g.message:String(g)}}},[t,a]);Z.useEffect(()=>{let g=!1;if(l(null),c(null),b.error){c(`This React page has a syntax error: ${b.error}`);return}const $=`r${++hn}_${Date.now().toString(36)}`,m=vn();let _=null;const z=()=>{window.removeEventListener("error",N),delete m[$],_e.delete($),_&&_.parentNode&&_.parentNode.removeChild(_),_=null},N=k=>{k.filename||g||(c(k.message||"bundle failed to execute"),z())};_e.set($,{sdk:e,react:Ee,done:k=>{if(!g){if(typeof k=="function")l(()=>k);else if(k&&typeof k=="object"&&k.$$typeof){const P=k;l(()=>()=>P)}else c("bundle must return a component (end the source with `return Page;`)");z()}},fail:k=>{g||(c(k),z())}}),m[$]=_e.get($),window.addEventListener("error",N),_=document.createElement("script");const C=b.code;return _.textContent=`"use strict";(function(){
var slot=window.__ksReactSlots[${JSON.stringify($)}];
try{var Page=(function(sdk,React,KSUI){
${C}
})(slot.sdk,slot.react,${xn});slot.done(Page);}catch(e){slot.fail((e&&(e.message||e.stack))||String(e));}
})();`,document.head.appendChild(_),()=>{g=!0,z()}},[t,b.code,b.error,n]);const i=Z.useMemo(()=>kn(t),[t]),p=Z.useMemo(()=>Object.keys(a??{}).sort().join(","),[a]);return T.jsx(gn,{resetKey:`${s}:${t.length}:${i}:${p}`,children:T.jsxs("div",{className:"ks-react-page animate-fade-in",children:[o&&o.trim()!==""?T.jsx("style",{children:`/* react page css (scope selectors under .ks-react-page) */
${o}`}):null,d?T.jsxs("div",{className:"ks-card ks-form-card rounded-xl text-center text-gray-400",children:[T.jsx("p",{className:"text-sm",children:"This React page failed to load."}),T.jsx("p",{className:"text-xs text-gray-500 mt-1 font-mono break-words",children:d.slice(0,300)}),T.jsx("p",{className:"text-xs text-gray-500 mt-1",children:"Fix the source in the Instance Page Studio and rebuild."})]}):r?Ee.createElement(r):T.jsxs("div",{className:"glass-card rounded-xl flex items-center gap-4 animate-pulse",children:[T.jsx("div",{className:"w-9 h-9 rounded-lg bg-neutral-800 shrink-0"}),T.jsx("div",{className:"h-5 w-1/3 bg-neutral-800 rounded"})]})]})})},Ge={default:{color:"var(--ks-text-heading, var(--ks-heading, #fff))"},good:{color:"var(--ks-accent-success, #4ade80)"},warn:{color:"var(--ks-accent-warning, #fbbf24)"},bad:{color:"var(--ks-accent-danger, #ef4444)"}};function ue(t){const o=(t??"").trim();return o?/^(https?:|mailto:)/i.test(o)?o:/^[a-z][a-z0-9+.-]*:/i.test(o)?"#":o:"#"}function st(t){const o=(t??"").trim();return/^data:image\//i.test(o)?o:ue(o)}const Se=/\{\{\s*component:([A-Za-z0-9_][A-Za-z0-9_-]*)\s*\}\}/g,wn=/\{\{\s*config:([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g;function $n(t){const o={};for(const e of t??[])!e||e.type!=="module"||typeof e.name!="string"||!e.name||Object.prototype.hasOwnProperty.call(o,e.name)||(o[e.name]=typeof e.content=="string"?e.content:"");return o}function _n(t,o){if(!t||t.indexOf("{{component:")===-1)return t;const e=new Map((o||[]).filter(s=>s&&s.type!=="module").map(s=>[s.name,s]));let n=t;for(let s=0;s<5;s++){let a=!1;if(n=n.replace(Se,(l,d)=>{const c=e.get(d);if(c)return a=!0,En(c);const b=Ae(d);return b?(a=!0,b):l}),!a)break;Se.lastIndex=0}return Se.lastIndex=0,n}function Sn(t,o){const e={};if(t)for(const n of t)n.name&&(e[n.name]=n.default??"");if(o)for(const[n,s]of Object.entries(o))e[n]=String(s??"");return e}function Ve(t,o,e){if(!t)return t;const n=Sn(o,e);return Object.keys(n).length===0?t:t.replace(wn,(s,a)=>Object.prototype.hasOwnProperty.call(n,a)?String(n[a]??""):s)}function je(t,o,e,n){let s=t;return s&&s.indexOf("{{component:")!==-1&&(s=_n(s,o??[])),(e||n)&&(s=Ve(s,e,n)),(e||n)&&(s=Ve(s,e,n)),s}function En(t){if(t.editable===!1){const o=(t.shared||t.name||"").trim(),e=Ae(o);return e||t.type==="shared"?e:e||""}if(t.type==="shared"&&t.editable!==!1&&typeof t.content=="string"&&t.content.trim()!=="")return t.content;switch(t.type){case"html":return t.content;case"markdown":return An(t.content);case"block":return Rn(t.content);case"shared":{const o=(t.shared||t.name||"").trim();return Ae(o)}case"module":return"";default:return t.content}}function se(t){return t.replace(/&/g,"&amp;").replace(/</g,"&lt;").replace(/>/g,"&gt;").replace(/"/g,"&quot;").replace(/'/g,"&#39;")}function le(t){const o=[],e=/(\*\*([^*]+)\*\*|\*([^*]+)\*|`([^`]+)`|\[([^\]]+)\]\(([^)]+)\))/g;let n=0,s;for(;(s=e.exec(t))!==null;)o.push(se(t.slice(n,s.index))),s[2]!==void 0?o.push(`<strong>${se(s[2])}</strong>`):s[3]!==void 0?o.push(`<em>${se(s[3])}</em>`):s[4]!==void 0?o.push(`<code>${se(s[4])}</code>`):o.push(`<a href="${se(ue(s[6]))}" target="_blank" rel="noreferrer">${se(s[5])}</a>`),n=s.index+s[0].length;return o.push(se(t.slice(n))),o.join("")}function An(t){return t.trim()?t.split(`
`).map(o=>{const e=o.trim();return/^###\s/.test(e)?`<h3>${le(e.replace(/^###\s/,""))}</h3>`:/^##\s/.test(e)?`<h2>${le(e.replace(/^##\s/,""))}</h2>`:/^#\s/.test(e)?`<h1>${le(e.replace(/^#\s/,""))}</h1>`:/^[-*]\s/.test(e)?`<li>${le(e.replace(/^[-*]\s/,""))}</li>`:/^\d+\.\s/.test(e)?`<li>${le(e.replace(/^\d+\.\s/,""))}</li>`:e===""?"":`<p>${le(e)}</p>`}).join(`
`).replace(/(<li>.*<\/li>)/g,"<ul>$1</ul>").replace(/(<ul>.*<\/ul>)/g,"$1"):""}function Rn(t){let o=[];try{const e=JSON.parse(t);Array.isArray(e)&&(o=e)}catch{return""}return o.length===0?"":o.map(e=>{switch(e.type){case"heading":{const n=e.level??2;return`<h${n}>${e.value}</h${n}>`}case"text":return`<p>${e.value}</p>`;case"image":{const n=st(e.value);return n!=="#"?`<img src="${n}" alt="" />`:""}case"button":return e.href?`<a href="${ue(e.href)}" target="_blank" rel="noreferrer">${e.value}</a>`:`<span>${e.value}</span>`;case"code":return`<pre><code>${e.value}</code></pre>`;case"spacer":return'<div style="height: 1.5rem"></div>';case"divider":return"<hr />";case"stat":{const n=e.value;return`<div class="stat">${e.label?`<div class="stat-label">${e.label}</div>`:""}<div class="stat-value">${n}${e.unit||""}</div></div>`}case"table":{let n=[];try{const r=JSON.parse(e.value);Array.isArray(r)&&(n=r.map(l=>Array.isArray(l)?l.map(d=>String(d??"")):[]))}catch{}if(n.length===0)return"<p>[empty table]</p>";const[s,...a]=n;return`<table><thead><tr>${s.map(r=>`<th>${r}</th>`).join("")}</tr></thead><tbody>${a.map(r=>`<tr>${s.map((l,d)=>`<td>${r[d]||""}</td>`).join("")}</tr>`).join("")}</tbody></table>`}case"list":{let n=[];try{const s=JSON.parse(e.value);Array.isArray(s)&&(n=s.map(a=>String(a??"")))}catch{n=e.value.split(`
`).filter(Boolean)}return`<ul>${n.map(s=>`<li>${s}</li>`).join("")}</ul>`}case"html":return e.value;case"action":return`<button class="action-btn" disabled>${e.label||e.value||"Run"}</button>`;default:return""}}).join(`
`)}function Tn(t,o,e,n){let s=[];try{const d=JSON.parse(t);Array.isArray(d)&&(s=d)}catch{}if(s.length===0)return T.jsx("p",{className:"text-sm",style:{color:"var(--ks-text-body, var(--ks-muted, #9ca3af))"},children:"This page has no content yet."});const a=d=>je(d,o??[],e,n),r=d=>d==="center"?"text-center":d==="right"?"text-right":"",l=async(d,c)=>{if(!d)return;const b=window.KSPageSDK,i=(p,g="error")=>{var $;try{($=b==null?void 0:b.toast)==null||$.call(b,p,g)}catch{}};if(!(b!=null&&b.runAction)){i("Actions are unavailable on this page view.");return}if(!(c&&!await Re({title:"Please confirm",message:c})))try{const p=await b.runAction(d);p&&p.ok===!1&&(p.error||p.stderr)?i(String(p.error||p.stderr)):i(`${d} finished`,"info")}catch(p){i((p==null?void 0:p.message)||String(p))}};return T.jsx("div",{className:"space-y-4",children:s.map((d,c)=>{const b=r(d.align);switch(d.type){case"heading":{const i=d.level??2,p=`font-semibold ${b} ${i===1?"text-2xl":i===2?"text-xl":"text-lg"}`,g={color:"var(--ks-text-heading, var(--ks-heading, #fff))"};return i===1?T.jsx("h1",{className:p,style:g,children:a(d.value)},c):i===2?T.jsx("h2",{className:p,style:g,children:a(d.value)},c):T.jsx("h3",{className:p,style:g,children:a(d.value)},c)}case"text":return T.jsx("p",{className:`text-sm leading-relaxed whitespace-pre-wrap ${b}`,style:{color:"var(--ks-text-body, var(--ks-body, #d1d5db))"},children:a(d.value)},c);case"image":{const i=st(a(d.value));return i!=="#"?T.jsx("img",{src:i,alt:"",className:`max-w-full rounded-lg ${b}`,style:{border:"1px solid var(--ks-card-border, rgba(255,255,255,0.10))"}},c):T.jsx("div",{className:"text-xs",style:{color:"var(--ks-text-body, #9ca3af)"},children:"[no image url]"},c)}case"button":return T.jsx("div",{className:`${b}`,children:T.jsx("a",{href:ue(a(d.href??"")),target:"_blank",rel:"noreferrer",className:"ks-primary-btn inline-flex items-center px-4 py-2 rounded text-sm font-medium transition",children:a(d.value)})},c);case"code":return T.jsx("pre",{className:"rounded-lg p-3 overflow-auto text-xs font-mono",style:{background:"var(--ks-card-bg, rgba(255,255,255,0.04))",border:"1px solid var(--ks-card-border, rgba(255,255,255,0.10))",color:"var(--ks-text-body, #e5e7eb)"},children:a(d.value)},c);case"spacer":return T.jsx("div",{className:"h-6"},c);case"divider":return T.jsx("hr",{style:{borderColor:"var(--ks-card-border, rgba(255,255,255,0.10))"}},c);case"stat":{const i=Ge[d.tone??"default"]??Ge.default;return T.jsxs("div",{className:`glass-card ks-stat-card rounded-xl p-4 ${b}`,children:[d.label&&T.jsx("p",{className:"text-xs uppercase tracking-wide mb-1",style:{color:"var(--ks-text-body, #9ca3af)"},children:a(d.label)}),T.jsxs("p",{className:"text-2xl font-semibold tabular-nums",style:i,children:[a(d.value),T.jsx("span",{className:"text-sm ml-1",style:{color:"var(--ks-text-body, #9ca3af)"},children:a(d.unit??"")})]})]},c)}case"table":{let i=[];try{const $=JSON.parse(d.value);Array.isArray($)&&(i=$.map(m=>Array.isArray(m)?m.map(_=>String(_??"")):[]))}catch{}i=i.map($=>$.map(m=>a(m)));const[p,...g]=i;return p?T.jsx("div",{className:"overflow-x-auto rounded-lg",style:{border:"1px solid var(--ks-card-border, rgba(255,255,255,0.10))"},children:T.jsxs("table",{className:"w-full text-xs",children:[T.jsx("thead",{children:T.jsx("tr",{style:{background:"var(--ks-card-bg, rgba(0,0,0,0.35))"},children:p.map(($,m)=>T.jsx("th",{className:"text-left px-3 py-2 font-semibold",style:{color:"var(--ks-text-body, #d1d5db)",borderBottom:"1px solid var(--ks-card-border, rgba(255,255,255,0.10))"},children:$},m))})}),T.jsxs("tbody",{children:[g.map(($,m)=>T.jsx("tr",{style:{borderTop:"1px solid var(--ks-card-border, rgba(255,255,255,0.06))"},children:p.map((_,z)=>T.jsx("td",{className:"px-3 py-1.5 font-mono break-all",style:{color:"var(--ks-text-body, #e5e7eb)"},children:$[z]??""},z))},m)),g.length===0&&T.jsx("tr",{children:T.jsx("td",{colSpan:p.length,className:"px-3 py-2 text-center",style:{color:"var(--ks-text-body, #9ca3af)"},children:"No rows"})})]})]})},c):T.jsx("div",{className:"text-xs",style:{color:"var(--ks-text-body, #9ca3af)"},children:"[table needs a JSON array of row arrays]"},c)}case"list":{let i=[];try{const p=JSON.parse(d.value);Array.isArray(p)&&(i=p.map(g=>String(g??"")))}catch{i=d.value.split(`
`).filter(Boolean)}return i=i.map(p=>a(p)),T.jsx("ul",{className:`list-disc pl-5 space-y-1 text-sm ${b}`,style:{color:"var(--ks-text-body, #d1d5db)"},children:i.length===0?T.jsx("li",{style:{color:"var(--ks-text-body, #6b7280)"},children:"[empty list]"}):i.map((p,g)=>T.jsx("li",{children:p},g))},c)}case"html":return d.value?T.jsx("div",{className:b,children:T.jsx(zn,{html:a(d.value)})},c):null;case"action":return T.jsxs("div",{className:`${b}`,children:[T.jsx("button",{type:"button",onClick:()=>l(d.action||d.value,d.confirmText),disabled:!d.action&&!d.value,className:"ks-primary-btn px-4 py-2 disabled:opacity-50 rounded text-sm font-medium transition",style:{background:"var(--ks-btn-bg, var(--ks-accent-primary, #0ea5e9))",color:"var(--ks-btn-text, #fff)",border:"none"},children:a(d.label||d.value||d.action||"Run")}),d.action&&d.label&&T.jsx("span",{className:"ml-2 text-[11px] font-mono",style:{color:"var(--ks-text-body, #6b7280)"},children:d.action})]},c);default:return null}})})}function zn({html:t}){const o=Z.useRef(null),e=Z.useMemo(()=>ot(),[]),[n,s]=Z.useState(160);Z.useEffect(()=>{const r=l=>{var c;if(l.source!==((c=o.current)==null?void 0:c.contentWindow))return;const d=l.data;!d||d.channel!==e||d.type==="ks-block-resize"&&typeof d.height=="number"&&s(Math.min(Math.max(Math.ceil(d.height),40),2e4))};return window.addEventListener("message",r),()=>window.removeEventListener("message",r)},[e]);const a=`<!DOCTYPE html><html><head><meta charset="utf-8"><style>
*{box-sizing:border-box}
body{margin:0;padding:.25rem;color:var(--ks-body,#e5e7eb);background:transparent;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;line-height:1.6;overflow-x:hidden}
img{max-width:100%}table{border-collapse:collapse;width:100%}
a{color:var(--ks-link,#7dd3fc)}
${Nn()}
</style></head><body>${t}<script>
(function(){var last=0,raf=false;function r(){raf=false;var h=Math.ceil(document.documentElement.getBoundingClientRect().height);if(h!==last){last=h;try{window.parent.postMessage({type:'ks-block-resize',height:h,channel:'${e}'},'*')}catch(e){}}}function s(){if(raf)return;raf=true;requestAnimationFrame(r)}if(window.ResizeObserver){var ro=new ResizeObserver(s);ro.observe(document.documentElement);if(document.body)ro.observe(document.body);}if(window.MutationObserver){new MutationObserver(s).observe(document.documentElement,{subtree:true,childList:true,attributes:true});}window.addEventListener('load',r);window.addEventListener('resize',s)})();
<\/script></body></html>`;return T.jsx("iframe",{ref:o,srcDoc:a,style:{width:"100%",height:n,border:0,background:"transparent"},title:"HTML block",sandbox:"allow-scripts allow-forms allow-popups allow-modals"})}function Pn(t,o,e,n){const a=je(t,o??[],e,n).split(`
`),r=[];let l=[],d=null;const c=()=>{l.length!==0&&(d==="ul"?r.push(T.jsx("ul",{className:"list-disc pl-5 space-y-1 text-sm",style:{color:"var(--ks-text-body, var(--ks-body, #d1d5db))"},children:l},r.length)):d==="ol"&&r.push(T.jsx("ol",{className:"list-decimal pl-5 space-y-1 text-sm",style:{color:"var(--ks-text-body, var(--ks-body, #d1d5db))"},children:l},r.length)),l=[],d=null)},b=i=>{const p=[],g=/(\*\*([^*]+)\*\*|\*([^*]+)\*|`([^`]+)`|\[([^\]]+)\]\(([^)]+)\))/g;let $=0,m,_=0;for(;(m=g.exec(i))!==null;)m.index>$&&p.push(i.slice($,m.index)),m[2]!==void 0?p.push(T.jsx("strong",{className:"font-semibold",style:{color:"var(--ks-text-heading, var(--ks-heading, #fff))"},children:m[2]},_++)):m[3]!==void 0?p.push(T.jsx("em",{children:m[3]},_++)):m[4]!==void 0?p.push(T.jsx("code",{className:"font-mono text-xs px-1 rounded",style:{background:"var(--ks-card-bg, rgba(0,0,0,0.35))",border:"1px solid var(--ks-card-border, rgba(255,255,255,0.10))",color:"var(--ks-text-body, #e5e7eb)"},children:m[4]},_++)):m[5]!==void 0&&m[6]!==void 0&&p.push(T.jsx("a",{href:ue(m[6]),target:"_blank",rel:"noreferrer",className:"hover:underline",style:{color:"var(--ks-link, var(--ks-text-link, #7dd3fc))"},children:m[5]},_++)),$=m.index+m[0].length;return $<i.length&&p.push(i.slice($)),p};for(const i of a){const p=i.trim();if(/^#{1,3}\s/.test(p)){c();const g=p.match(/^#+/)[0].length,$=p.replace(/^#+\s/,""),m=`font-semibold ${g===1?"text-2xl":"text-xl"}`;r.push(g===1?T.jsx("h1",{className:m,style:{color:"var(--ks-text-heading, var(--ks-heading, #fff))"},children:b($)},r.length):T.jsx("h2",{className:m,style:{color:"var(--ks-text-heading, var(--ks-heading, #fff))"},children:b($)},r.length))}else/^[-*]\s/.test(p)?(d&&d!=="ul"&&c(),d="ul",l.push(T.jsx("li",{children:b(p.replace(/^[-*]\s/,""))},l.length))):/^\d+\.\s/.test(p)?(d&&d!=="ol"&&c(),d="ol",l.push(T.jsx("li",{children:b(p.replace(/^\d+\.\s/,""))},l.length))):p===""?c():(c(),r.push(T.jsx("p",{className:"text-sm leading-relaxed",style:{color:"var(--ks-text-body, var(--ks-body, #d1d5db))"},children:b(p)},r.length)))}return c(),T.jsx("div",{className:"space-y-3",children:r})}const it=["executeAction","runAction","fetchPanel","shell","readFile","writeFile","listFiles","deleteFile","createDirectory","docker","kvm","lxd","toast","confirm","navigate","storage.get","storage.set","storage.delete","storage.clear","storage.keys","kv.get","kv.set","kv.delete","kv.keys","statPath","renamePath","copyPath","chmodPath","archivePaths","extractArchive","searchFiles","uploadFromUrl","uploadFile","downloadFile","listPorts","savePorts","listAutomation","listAutomationRuns","runAutomationJob","deleteAutomationJob","createAutomationJob","updateAutomationJob","downloadAutomation","importAutomationURL","listSecrets","setSecret","deleteSecret","revealSecret","saveEnv","power","reinstall","updateIdentity","getMetrics","listProcesses","killProcess","listAudit","getSftp","enableSftp","rotateSftp","disableSftp","revealSftp","sendActionStdin","sendInstallStdin"];function ce(t){return JSON.stringify(t??null).replace(/</g,"\\u003c").replace(/\u2028/g,"\\u2028").replace(/\u2029/g,"\\u2029")}function On(t,o,e,n,s,a,r,l=""){const d=`
(function() {
  'use strict';
  var bridgeChannel = ${ce(l)};
  function send(message) {
    message.channel = bridgeChannel;
    try { window.parent.postMessage(message, '*'); } catch (e) {}
  }
  var seq = 0;
  var pending = Object.create(null);

  function rpc(method, args) {
    return new Promise(function(resolve, reject) {
      var id = 'c' + (++seq) + '-' + Date.now();
      pending[id] = { resolve: resolve, reject: reject };
      // Shortened from 120s to 15s so starter pages that show a skeleton
      // while awaiting sdk.fetchPanel do not appear "stuck loading" for
      // two minutes when the edge is offline or the instance is stopped.
      // Individual pages still get a 3.5s iframe fallback that replaces
      // remaining skeletons with a clear error.
      var timer = setTimeout(function() {
        if (pending[id]) { delete pending[id]; reject(new Error('KSPageSDK timeout: ' + method)); }
      }, 15000);
      pending[id].timer = timer;
      try {
        send({ type: 'ks-sdk-call', id: id, method: method, args: args });
      } catch (e) {
        clearTimeout(timer); delete pending[id]; reject(e);
      }
    });
  }

  function settle(id, fn) {
    var p = pending[id];
    if (!p) return;
    delete pending[id];
    clearTimeout(p.timer);
    fn(p);
  }

  window.addEventListener('message', function(event) {
    if (event.source !== window.parent || !event.data || typeof event.data !== 'object') return;
    if (event.data.channel !== bridgeChannel) return;
    if (event.data.type === 'ks-sdk-response') {
      settle(event.data.id, function(p) {
        if (event.data.error) p.reject(new Error(event.data.error));
        else p.resolve(event.data.result);
      });
    }
  });

  var sdk = { instance: ${o}, actions: ${e}, config: ${a||"{}"}, pageSlug: ${r||'""'} };
  try { window.KS_PAGE_CONFIG = sdk.config; } catch(e) {}
  ${JSON.stringify(it)}.forEach(function(m) {
    var parts = m.split('.');
    var target = sdk;
    for (var i = 0; i < parts.length - 1; i++) {
      if (!target[parts[i]]) target[parts[i]] = {};
      target = target[parts[i]];
    }
    target[parts[parts.length - 1]] = function() {
      return rpc(m, Array.prototype.slice.call(arguments));
    };
  });

  // Polling subscription built on the bridged executeAction.
  sdk.subscribe = function(action, callback, intervalMs) {
    var iv = Math.max(1000, intervalMs || 5000);
    var stopped = false;
    (async function loop() {
      while (!stopped) {
        var result;
        try { result = await sdk.executeAction(action); }
        catch (e) { result = { ok: false, error: e && e.message ? e.message : String(e) }; }
        try { callback(result); } catch (e) { /* page bug, keep polling */ }
        await new Promise(function(r) { setTimeout(r, iv); });
      }
    })();
    return function() { stopped = true; };
  };

  // Events (page-local pub/sub).
  var listeners = Object.create(null);
  sdk.on = function(ev, cb) {
    (listeners[ev] = listeners[ev] || []).push(cb);
    return function() {
      var arr = listeners[ev] || [];
      var i = arr.indexOf(cb);
      if (i >= 0) arr.splice(i, 1);
    };
  };
  sdk.once = function(ev, cb) {
    var off = sdk.on(ev, function(d) { off(); cb(d); });
    return off;
  };
  sdk.emit = function(ev, data) {
    (listeners[ev] || []).slice().forEach(function(cb) {
      try { cb(data); } catch (e) { /* listener bug */ }
    });
    try { send({ type: 'ks-page-event', detail: { event: ev, data: data } }); } catch (e) {}
  };

  // WebSocket proxy: session cookies never leave the host origin, so the
  // sandboxed page asks the parent to open one of its own instance's three
  // bridges (/terminal, /workflow, /startup) and relays frames. Exposes a
  // minimal WebSocket-compatible surface.
  var wsSeq = 0;
  var sockets = Object.create(null);
  sdk.connectWS = function(protocols, endpoint, params) {
    var wsId = 'ws' + (++wsSeq);
    var reqId = 'r' + wsId;
    var handlers = { onopen: null, onmessage: null, onclose: null, onerror: null };
    var sock = {
      readyState: 0,
      send: function(data) {
        try { send({ type: 'ks-ws-send', wsId: wsId, data: String(data) }); } catch (e) {}
      },
      close: function() {
        try { send({ type: 'ks-ws-close', wsId: wsId }); } catch (e) {}
        sock.readyState = 3;
      },
    };
    Object.defineProperty(sock, 'onopen', { get: function() { return handlers.onopen; }, set: function(v) { handlers.onopen = v; } });
    Object.defineProperty(sock, 'onmessage', { get: function() { return handlers.onmessage; }, set: function(v) { handlers.onmessage = v; } });
    Object.defineProperty(sock, 'onclose', { get: function() { return handlers.onclose; }, set: function(v) { handlers.onclose = v; } });
    Object.defineProperty(sock, 'onerror', { get: function() { return handlers.onerror; }, set: function(v) { handlers.onerror = v; } });
    sockets[wsId] = sock;

    function onEvent(event) {
      return function(e) {
        try {
          if (event === 'message') handlers.onmessage && handlers.onmessage({ data: e.data });
          else handlers[event] && handlers[event](e);
        } catch (err) { /* handler bug */ }
      };
    }
    messageHandlers[wsId] = { open: onEvent('open'), message: onEvent('message'), close: onEvent('close'), error: onEvent('error') };

    send({ type: 'ks-ws-open', reqId: reqId, wsId: wsId, protocols: protocols || null, endpoint: endpoint || 'terminal', params: params || {} });
    return sock;
  };

  // Route parent -> iframe WS events to the matching socket shim.
  var messageHandlers = Object.create(null);
  window.addEventListener('message', function(event) {
    if (event.source !== window.parent || !event.data || typeof event.data !== 'object') return;
    if (event.data.type === 'ks-ws-opened') {
      var sockOpen = sockets[String(event.data.wsId)];
      if (!sockOpen) return;
      if (event.data.error) {
        // A real WebSocket always fires close after a failed handshake; do
        // the same here or pages that reconnect on close would stall.
        sockOpen.readyState = 3;
        var hsOpen = messageHandlers[String(event.data.wsId)];
        if (hsOpen) { hsOpen.error({}); hsOpen.close({}); }
        delete sockets[String(event.data.wsId)];
        delete messageHandlers[String(event.data.wsId)];
      }
      return;
    }
    if (event.data.type === 'ks-ws-event') {
      var sockEv = sockets[String(event.data.wsId)];
      var h = messageHandlers[String(event.data.wsId)];
      if (!sockEv || !h) return;
      if (event.data.event === 'open') { sockEv.readyState = 1; h.open({}); }
      else if (event.data.event === 'message') h.message({ data: String(event.data.data == null ? '' : event.data.data) });
      else if (event.data.event === 'error') h.error({});
      else if (event.data.event === 'close') { sockEv.readyState = 3; h.close({}); delete sockets[String(event.data.wsId)]; delete messageHandlers[String(event.data.wsId)]; }
    }
  });

  // Auto-resize: report document height so the parent frame grows with content.
  var lastH = 0;
  function reportHeight() {
    var h = Math.max(320, Math.ceil(document.documentElement.getBoundingClientRect().height));
    if (h !== lastH) {
      lastH = h;
      try { send({ type: 'ks-iframe-resize', height: h }); } catch (e) {}
    }
  }
  // Height changes are observed (ResizeObserver + DOM mutations, coalesced
  // to one measure per frame) instead of a 400ms interval: no constant
  // layout reads, no periodic postMessage churn on phones.
  var rafPending = false;
  function scheduleHeight() {
    if (rafPending) return;
    rafPending = true;
    requestAnimationFrame(function () { rafPending = false; reportHeight(); });
  }
  if (window.ResizeObserver) {
    var ro = new ResizeObserver(scheduleHeight);
    ro.observe(document.documentElement);
    if (document.body) ro.observe(document.body);
  }
  if (window.MutationObserver) {
    new MutationObserver(scheduleHeight).observe(document.documentElement, { subtree: true, childList: true, attributes: true });
  }
  window.addEventListener('resize', scheduleHeight);
  window.addEventListener('load', reportHeight);

  window.KSPageSDK = sdk;
  // KS_PAGE_QUERY carries the PARENT route's query string (the iframe itself
  // is srcdoc on an opaque origin and cannot see it). Sub-pages read it to
  // pick up parameters — e.g. /files/edit?path=/etc/app.conf preloads the
  // editor with that path.
  window.KS_PAGE_QUERY = ${ce(n)};
  window.dispatchEvent(new CustomEvent('ks-page-sdk-ready', { detail: sdk }));
  try { send({ type: 'ks-sdk-ready' }); } catch (e) {}
})();`;return`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>
* { box-sizing: border-box; }
/* Theme tokens — stock defaults mirroring the pre-theme look. The themed
   override block appended below re-emits every token from the ACTIVE panel
   theme (customPageThemeCss), so pages referencing var(--ks-*) follow the
   admin's theme exactly like the host UI does. */
:root {
  --ks-font-family: -apple-system, BlinkMacSystemFont,'Segoe UI', Roboto, sans-serif;
  --ks-heading: #ffffff;
  --ks-body: #e5e7eb;
  --ks-secondary: #d1d5db;
  --ks-muted: #9ca3af;
  --ks-faint: #6b7280;
  --ks-link: #7dd3fc;
  --ks-ok: #34d399;
  --ks-ok-soft: rgba(52,211,153,0.75);
  --ks-ok-wash: rgba(6,78,59,0.2);
  --ks-ok-line: rgba(6,78,59,0.4);
  --ks-warn: #fcd34d;
  --ks-warn-soft: rgba(252,211,77,0.75);
  --ks-warn-wash: rgba(120,53,15,0.3);
  --ks-warn-line: rgba(180,83,9,0.4);
  --ks-bad: #fca5a5;
  --ks-bad-soft: rgba(252,165,165,0.75);
  --ks-bad-wash: rgba(127,29,29,0.3);
  --ks-bad-line: rgba(185,28,28,0.5);
  --ks-info: #38bdf8;
  --ks-info-wash: rgba(2,132,199,0.3);
  --ks-info-line: rgba(7,89,133,0.45);
  /* Decorative hues without a panel token — stable across themes. */
  --ks-purple: #c4b5fd;
  --ks-pink: #f0abfc;
  --ks-cyan: #22d3ee;
  --ks-card-bg: rgba(255,255,255,0.04);
  --ks-card-border: rgba(255,255,255,0.10);
  --ks-input-bg: rgba(0,0,0,0.4);
  --ks-input-border: rgba(255,255,255,0.15);
}
body { font-family: var(--ks-font-family); margin: 0; padding: 1rem; color: var(--ks-body); background: transparent; line-height: 1.6; overflow-x: hidden; }
h1,h2,h3 { color: var(--ks-heading); margin: 1rem 0 0.5rem; }
code { background: rgba(0,0,0,0.35); padding: 0.1rem 0.3rem; border-radius: 3px; }
pre { background: rgba(0,0,0,0.35); padding: 1rem; border-radius: 6px; overflow-x: auto; }
a { color: var(--ks-link); }
a:hover { color: var(--ks-info); }
button, .btn { cursor: pointer; }
input, textarea, select { background: var(--ks-input-bg); border: 1px solid var(--ks-input-border); color: var(--ks-body); padding: 0.5rem; border-radius: 0.375rem; font-family: inherit; max-width: 100%; }
input:focus, textarea:focus, select:focus { outline: none; border-color: var(--ks-info); }
label { display: block; margin-bottom: 0.5rem; font-size: 0.75rem; color: var(--ks-muted); text-transform: uppercase; letter-spacing: 0.05em; }
table { border-collapse: collapse; width: 100%; }
th, td { text-align: left; padding: 0.375rem 0.75rem; border-bottom: 1px solid var(--ks-card-border); font-size: 0.8125rem; }
th { color: var(--ks-muted); text-transform: uppercase; font-size: 0.6875rem; letter-spacing: 0.05em; }
img { max-width: 100%; }
.ks-btn { display: inline-block; background: #fff; color: #000; border: none; padding: 0.5rem 1rem; border-radius: 0.375rem; font-weight: 500; cursor: pointer; font-size: 0.875rem; }
.ks-btn:hover { background: #e5e7eb; }
.ks-btn-blue { background: #0284c7; color: #fff; }
.ks-btn-blue:hover { background: #0ea5e9; }
.ks-btn-red { background: #b91c1c; color: #fff; }
.ks-btn-red:hover { background: #dc2626; }
.ks-btn-green { background: #059669; color: #fff; }
.ks-btn-green:hover { background: #10b981; }
.ks-card { background: var(--ks-card-bg); border: 1px solid var(--ks-card-border); border-radius: 0.75rem; padding: 1rem; margin-bottom: 0.75rem; }
.ks-row { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
.ks-muted { color: var(--ks-muted); }
.ks-mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
.ks-ok { color: var(--ks-ok); }
.ks-bad { color: var(--ks-bad); }
.ks-warn { color: var(--ks-warn); }
.ks-badge { display: inline-block; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.6875rem; border: 1px solid var(--ks-input-border); background: var(--ks-input-bg); }
.ks-bar { position: relative; background: var(--ks-input-bg); border-radius: 9999px; height: 8px; overflow: hidden; min-width: 80px; }
.ks-bar > span { position: absolute; inset: 0 auto 0 0; background: var(--ks-info); border-radius: 9999px; }
 ${s||""}
</style>
<script>

(function(){
  function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return{'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];});}
  function cardUnit(key,title,innerHtml){return '<div class="ks-card" data-ks-key="'+esc(key)+'"><h3 style="margin:0 0 .5rem;font-size:.95rem;color:var(--ks-heading)">'+esc(title)+'</h3>'+innerHtml+'</div>';}
  var ksOrigDesc=Object.getOwnPropertyDescriptor(Element.prototype,'innerHTML');
  var ksOrigGet=ksOrigDesc&&ksOrigDesc.get?ksOrigDesc.get:function(){return this.__ksHtml||'';};
  var ksOrigSet=ksOrigDesc&&ksOrigDesc.set?ksOrigDesc.set:function(v){this.__ksHtml=String(v);};
  var ksPatchGuard={};
  function ksRawGet(n){try{return ksOrigGet.call(n);}catch(e){return n.innerHTML;}}
  function ksRawSet(n,v){try{ksOrigSet.call(n,String(v));}catch(e){try{n.innerHTML=String(v);}catch(e2){}}}
  function ksPatch(targetId, newHtml){
    if(ksPatchGuard[targetId]) return;
    ksPatchGuard[targetId]=true;
    try{
    var root=document.getElementById(targetId);
    if(!root) return;
    var tmp=document.createElement('div'); tmp.innerHTML=newHtml;
    var newKeys=tmp.querySelectorAll('[data-ks-key]');
    var oldNodes=root.querySelectorAll('[data-ks-key]');
    var oldMap={}; for(var oi=0;oi<oldNodes.length;oi++){ var on=oldNodes[oi]; oldMap[on.getAttribute('data-ks-key')]=on; }
    var hasKeyed=newKeys.length>0;
    if(hasKeyed){
      function findParentInRoot(node, tmpRoot, realRoot){
        var path=[]; var cur=node.parentElement;
        while(cur && cur!==tmpRoot){ var p=cur.parentElement; if(!p) break; var idx=Array.prototype.indexOf.call(p.children, cur); path.unshift(idx); cur=p; }
        var target=realRoot; for(var pi=0; pi<path.length; pi++){ if(!target || target.children.length<=path[pi]) return realRoot; target=target.children[path[pi]]; } return target;
      }
      for(var i=0;i<newKeys.length;i++){ var n=newKeys[i]; var key=n.getAttribute('data-ks-key'); var o=oldMap[key]; if(o && o.outerHTML!==n.outerHTML){ o.replaceWith(n.cloneNode(true)); } else if(!o){ try{ var pr=findParentInRoot(n, tmp, root); pr.appendChild(n.cloneNode(true)); }catch(e){} } if(o) delete oldMap[key]; }
      for(var k in oldMap){ try{ oldMap[k].remove(); }catch(e){} }
      if(root.children.length && tmp.children.length && root.children.length===tmp.children.length){
        for(var i=0;i<tmp.children.length;i++){ var nn=tmp.children[i]; var oo=root.children[i]; var nnHasKey=!!nn.querySelector('[data-ks-key]')||nn.hasAttribute('data-ks-key'); var ooHasKey=!!oo.querySelector('[data-ks-key]')||oo.hasAttribute('data-ks-key'); if(nnHasKey||ooHasKey) continue; if(oo.outerHTML!==nn.outerHTML){ oo.replaceWith(nn.cloneNode(true)); } }
      }
      if(oldNodes.length===0 && newKeys.length>0){
        if(ksRawGet(root)!==newHtml){ var st0=root.scrollTop, sl0=root.scrollLeft; ksRawSet(root,newHtml); try{root.scrollTop=st0; root.scrollLeft=sl0;}catch(e){} }
        return;
      }
      return;
    }
    if(root.children.length && tmp.children.length && root.children.length===tmp.children.length){
      var ch=0; for(var i=0;i<tmp.children.length;i++){ var nn2=tmp.children[i]; var oo2=root.children[i]; var nk=nn2.getAttribute('data-ks-key')||nn2.id||''; var ok=oo2.getAttribute('data-ks-key')||oo2.id||''; if(nk!==ok){ if(oo2.outerHTML!==nn2.outerHTML){ oo2.replaceWith(nn2.cloneNode(true)); ch++; } continue; } if(oo2.outerHTML!==nn2.outerHTML){ oo2.replaceWith(nn2.cloneNode(true)); ch++; } }
      if(ch===0 && ksRawGet(root)!==ksRawGet(tmp)){ if(ksRawGet(root)!==newHtml){ var st=root.scrollTop, sl=root.scrollLeft; ksRawSet(root,newHtml); try{root.scrollTop=st; root.scrollLeft=sl;}catch(e){} } }
      return;
    }
    if(ksRawGet(root)!==newHtml){ var st2=root.scrollTop, sl2=root.scrollLeft; ksRawSet(root,newHtml); try{root.scrollTop=st2; root.scrollLeft=sl2;}catch(e){} }
    }finally{ksPatchGuard[targetId]=false;}
  }
  function ksUnitPatch(unitId, innerHtml){ var n=document.getElementById(unitId); if(!n) return; if(ksRawGet(n)!==innerHtml) ksRawSet(n,innerHtml); }
  function ksRefreshUnit(unitId, fetcher, renderer){ return fetcher().then(function(data){ var html=renderer(data); ksUnitPatch(unitId, html); return data; }); }
  try{
    var _gid=document.getElementById.bind(document);
    function _patchNode(n){
      if(!n || n._ksPatched) return n;
      try{
        var desc=Object.getOwnPropertyDescriptor(Element.prototype,'innerHTML');
        if(!desc || !desc.set) return n;
        var origGet=desc.get, origSet=desc.set;
        Object.defineProperty(n,'innerHTML',{ get:function(){ return origGet.call(this); }, set:function(v){ if(this.id){ ksPatch(this.id, String(v)); } else { origSet.call(this, String(v)); } }, configurable:true, enumerable:true });
        n._ksPatched=true;
      }catch(e){}
      return n;
    }
    var origGetEl=document.getElementById.bind(document);
    document.getElementById=function(id){ return _patchNode(origGetEl(id)); };
    window.ksPatch=ksPatch; window.ksUnitPatch=ksUnitPatch; window.ksRefreshUnit=ksRefreshUnit; window.cardUnit=cardUnit;
    window.el=function(id){ return _patchNode(_gid(id)); };
  }catch(e){}
})();

document.currentScript.remove();
<\/script>
<script>
${d}
document.currentScript.remove();
<\/script>
</head>
<body>
${t}
<script>
// Skeleton fallback: if a starter page's loader never replaced its
// placeholder (SDK never ready, fetch never returned), the iframe would
// show an infinite shimmer. After 3.5s replace remaining skeletons with a
// clear fallback so the page never appears "stuck loading" — this was the
// regression where many starter pages showed only skeletons after an AI
// added loading states.
setTimeout(function(){
  try{
    var r=document.getElementById('root');
    var c=document.getElementById('content');
    // Element query (not innerHTML substring): the theme <style> block in
    // body textually contains "ks-skeleton" (CSS rules), which made the old
    // substring check misfire on pages without #root/#content (terminal) and
    // append a bogus "still showing loading placeholders" card on every load.
    var hasSkeletonEl=function(scope){try{return !!(scope&&scope.querySelector&&scope.querySelector('.ks-skeleton,.ks-skeleton-bar,.ks-skeleton-avatar,.ks-skeleton-card,.ks-skeleton-table'));}catch(e){return false;}};
    if(r && hasSkeletonEl(r)){
      r.innerHTML='<div class="ks-card" style="border:1px solid var(--ks-bad-line, rgba(239,68,68,0.3))"><p style="color:var(--ks-bad,#fca5a5);font-size:13px;margin:0 0 6px;font-weight:600">Page did not load — fallback</p><p class="ks-muted" style="font-size:12px;margin:0">The page was still showing its loading skeleton after 3s. This usually means the SDK or data fetch failed. Try refreshing the instance page. If this persists, check that the instance is running and the edge is online.</p></div>';
    }
    if(c && hasSkeletonEl(c)){
      c.innerHTML='<p class="ks-bad" style="font-size:12px;padding:12px;background:var(--ks-bad-wash);border:1px solid var(--ks-bad-line);border-radius:6px">Failed to load content — please refresh or check instance status.</p>';
    }
    if(!r && !c && hasSkeletonEl(document)){
      var b=document.createElement('div');
      b.className='ks-card';
      b.style.cssText='margin:12px;border:1px solid var(--ks-bad-line)';
      b.innerHTML='<p style="color:var(--ks-bad);font-size:12px">Some sections are still showing loading placeholders. Refresh to retry.</p>';
      document.body.appendChild(b);
    }
  }catch(e){}
}, 3500);
<\/script>
</body>
</html>`}function y(t,o){const e=String(t??"").replace(/[{}<>\\;]/g,"").replace(/[\u0000-\u001f\u007f]/g,"").trim();return e?e.slice(0,256):o}function lt(t,o){const e=t.forms,n=t.button,s=t.card,a=t.accent,r=t.typography,l=t.background,d=t.shape,c=t.tabs,b=t.dropdowns,i=t.components,p=t.cards,g=t.utilities,$=y(s.text_color,"#e5e7eb"),m=J(a.success,1,"#34d399"),_=J(a.warning,1,"#fcd34d"),z=J(a.danger,1,"#fca5a5"),N=J(a.info,1,"#38bdf8"),C=y(a.primary,"#38bdf8"),k=(F,V)=>{const ee=Number(F);return Number.isFinite(ee)?ee:V},P=(F,V,ee,re)=>Math.max(ee,Math.min(re,k(F,V))),I=F=>{const V=String(F??"").trim();return!V||!/^(https?:\/\/|data:(image|video)\/[a-z0-9.+-]+(;base64)?,|blob:|\/)/i.test(V)||V.length>(V.toLowerCase().startsWith("data:")?10*1024*1024:4096)?"":V.replace(/['\\]/g,"")};let B="none";if(s.bg_type==="image"&&s.bg_image){const F=I(s.bg_image);if(F){const ee="rgba(0,0,0,"+(1-P(s.bg_opacity,1,0,1))+")",re="url('"+F+"')";B=ee+" linear-gradient("+re+", "+re+")"}}else if(s.bg_type==="gradient"&&s.bg_gradient){const F=y(s.bg_gradient,"");F&&(B=F)}const S=y(b==null?void 0:b.background,"rgba(12,14,18,0.22)"),A=y(b==null?void 0:b.border_color,"rgba(255,255,255,0.10)"),O=y(i==null?void 0:i.modal_overlay_color,"rgba(0,0,0,0.60)"),j=y(i==null?void 0:i.modal_background,"rgba(255,255,255,0.04)"),H=y(i==null?void 0:i.modal_border_color,"rgba(255,255,255,0.10)"),E=y(i==null?void 0:i.modal_shadow,"0 8px 32px rgba(0,0,0,0.45)"),R=k(i==null?void 0:i.modal_border_radius,5),v=k(i==null?void 0:i.modal_backdrop_blur,1),L=y((p==null?void 0:p.list_background)??s.background,"rgba(255,255,255,0.04)"),q=y((p==null?void 0:p.list_border_color)??s.border_color,"rgba(255,255,255,0.10)"),W=y((p==null?void 0:p.list_hover_border_color)??s.hover_border,"rgba(255,255,255,0.20)"),U=y((p==null?void 0:p.list_shadow)??s.shadow,"0 8px 32px rgba(0,0,0,0.45)"),Q=y((p==null?void 0:p.stat_background)??s.background,"rgba(255,255,255,0.04)"),u=y((p==null?void 0:p.stat_border_color)??s.border_color,"rgba(255,255,255,0.10)"),f=y((p==null?void 0:p.form_background)??s.background,"rgba(255,255,255,0.04)"),h=y((p==null?void 0:p.form_border_color)??s.border_color,"rgba(255,255,255,0.10)"),x=t.pill,M=t.loading,w=ct.pill,D=(F,V,ee,re)=>F===V?ee:y(F,re),Y=((x==null?void 0:x.border_radius)??(w==null?void 0:w.border_radius))===(w==null?void 0:w.border_radius)?"var(--ks-card-radius)":`${k(x==null?void 0:x.border_radius,5)}px`,ie=((x==null?void 0:x.backdrop_blur)??(w==null?void 0:w.backdrop_blur))===(w==null?void 0:w.backdrop_blur)?"var(--ks-card-blur)":`${k(x==null?void 0:x.backdrop_blur,1)}px`;let K=`
    /* Theme tokens — re-emitted from the ACTIVE panel theme. These override
       the stock :root defaults above so pages consuming var(--ks-*) follow
       the admin's theme exactly like the host UI does. Complete set covers
       every theme section (card, button, forms, dropdown, tabs, modal,
       typography, accent, utilities) — fulfilling full theme parity. */
    :root {
      --ks-font-family: ${y(r.font_family,"-apple-system, BlinkMacSystemFont,'Segoe UI', Roboto, sans-serif")};
      --ks-heading: ${y(r.heading_color,"#ffffff")};
      --ks-body: ${$};
      --ks-secondary: ${J($,.88,"#d1d5db")};
      --ks-muted: ${y(r.body_color,"#9ca3af")};
      --ks-faint: ${y(e.label_hint_color,"#6b7280")};
      --ks-link: ${y(r.link_color,"#60a5fa")};
      --ks-ok: ${m};
      --ks-ok-soft: ${J(m,.75,"rgba(52,211,153,0.75)")};
      --ks-ok-wash: ${J(m,.2,"rgba(6,78,59,0.2)")};
      --ks-ok-line: ${J(m,.4,"rgba(6,78,59,0.4)")};
      --ks-warn: ${_};
      --ks-warn-soft: ${J(_,.75,"rgba(252,211,77,0.75)")};
      --ks-warn-wash: ${J(_,.25,"rgba(120,53,15,0.3)")};
      --ks-warn-line: ${J(_,.4,"rgba(180,83,9,0.4)")};
      --ks-bad: ${z};
      --ks-bad-soft: ${J(z,.75,"rgba(252,165,165,0.75)")};
      --ks-bad-wash: ${J(z,.28,"rgba(127,29,29,0.3)")};
      --ks-bad-line: ${J(z,.5,"rgba(185,28,28,0.5)")};
      --ks-info: ${N};
      --ks-info-wash: ${J(N,.3,"rgba(2,132,199,0.3)")};
      --ks-info-line: ${J(N,.45,"rgba(7,89,133,0.45)")};
      --ks-purple: #c4b5fd;
      --ks-pink: #f0abfc;
      --ks-cyan: #22d3ee;
      --ks-bg-color: ${y(l==null?void 0:l.color,"#000000")};
      --ks-bg-gradient: ${(l==null?void 0:l.type)==="gradient"?y(l.gradient,"none"):"none"};
      --ks-card-bg: ${y(s.background,"rgba(255,255,255,0.04)")};
      --ks-card-bg-layer: ${B};
      --ks-card-bg-size: ${y(s.bg_size,"cover")};
      --ks-card-bg-position: ${y(s.bg_position,"center")};
      --ks-card-bg-repeat: ${y(s.bg_repeat,"no-repeat")};
      --ks-card-border: ${y(s.border_color,"rgba(255,255,255,0.10)")};
      --ks-card-border-width: ${k(s.border_width,1)}px;
      --ks-card-radius: ${k(s.border_radius,5)}px;
      --ks-card-padding: ${k(s.padding,15)}px;
      --ks-card-margin: ${k(s.margin,0)}px;
      --ks-card-blur: ${k(s.backdrop_blur,1)}px;
      --ks-card-shadow: ${y(s.shadow,"0 8px 32px rgba(0,0,0,0.45)")};
      --ks-card-hover-border: ${y(s.hover_border,"rgba(255,255,255,0.20)")};
      --ks-card-gap-h: ${k(s.gap_h??s.gap??16,16)}px;
      --ks-card-gap-v: ${k(s.gap_v??s.gap??16,16)}px;
      --ks-input-bg: ${y(e.input_background,"rgba(0,0,0,0.4)")};
      --ks-input-border: ${y(e.input_border_color,"rgba(255,255,255,0.15)")};
      --ks-input-text: ${y(e.input_text_color,"#ffffff")};
      --ks-input-placeholder: ${y(e.input_placeholder_color,"#6b7280")};
      --ks-input-focus-border: ${y(e.input_focus_border_color,"rgba(255,255,255,0.40)")};
      --ks-input-focus-ring: ${y(e.input_focus_ring_color,"rgba(255,255,255,0.60)")};
      --ks-input-radius: ${k(e.input_border_radius,6)}px;
      --ks-input-px: ${k(e.input_padding_x,12)}px;
      --ks-input-py: ${k(e.input_padding_y,8)}px;
      --ks-input-font: ${k(e.input_font_size,14)}px;
      --ks-select-bg: ${y(e.select_background,"rgba(0,0,0,0.30)")};
      --ks-select-text: ${y(e.select_text_color,"#ffffff")};
      --ks-select-border: ${y(e.select_border_color,"rgba(255,255,255,0.10)")};
      --ks-select-radius: ${k(e.select_border_radius,6)}px;
      --ks-textarea-bg: ${y(e.textarea_background,"rgba(0,0,0,0.30)")};
      --ks-textarea-text: ${y(e.textarea_text_color,"#ffffff")};
      --ks-textarea-border: ${y(e.textarea_border_color,"rgba(255,255,255,0.10)")};
      --ks-label-text: ${y(e.label_text_color,"#e5e7eb")};
      --ks-label-hint: ${y(e.label_hint_color,"#6b7280")};
      --ks-hint-text: ${y(e.hint_text_color,"#6b7280")};
      --ks-hint-error: ${y(e.hint_error_color,"#f87171")};
      --ks-hint-success: ${y(e.hint_success_color,"#34d399")};
      --ks-btn-bg: ${y(n.background,"#ffffff")};
      --ks-btn-text: ${y(n.text_color,"#000000")};
      --ks-btn-hover: ${y(n.hover_background,"#e5e7eb")};
      --ks-btn-border: ${y(n.border,"none")};
      --ks-btn-radius: ${k(n.border_radius,5)}px;
      --ks-btn-px: ${k(n.padding_x,19)}px;
      --ks-btn-py: ${k(n.padding_y,8)}px;
      --ks-btn-font: ${k(n.font_size,14)}px;
      --ks-btn-ghost-bg: ${y(n.ghost_background,"transparent")};
      --ks-btn-ghost-text: ${y(n.ghost_text_color,"#e5e7eb")};
      --ks-btn-ghost-hover: ${y(n.ghost_hover_background,"rgba(255,255,255,0.10)")};
      --ks-btn-ghost-border: ${y(n.ghost_border,"1px solid rgba(255,255,255,0.10)")};
      --ks-btn-ghost-radius: ${k(n.ghost_border_radius,5)}px;
      --ks-btn-icon-bg: ${y(n.icon_background,"rgba(255,255,255,0.10)")};
      --ks-btn-icon-text: ${y(n.icon_text_color,"#ffffff")};
      --ks-btn-icon-hover: ${y(n.icon_hover_background,"rgba(255,255,255,0.20)")};
      --ks-btn-icon-border: ${y(n.icon_border,"none")};
      --ks-btn-icon-radius: ${k(n.icon_border_radius,5)}px;
      --ks-btn-icon-size: ${k(n.icon_size,14)}px;
      --ks-tab-active-bg: ${y(c==null?void 0:c.active_background,"#ffffff")};
      --ks-tab-active-text: ${y(c==null?void 0:c.active_text_color,"#000000")};
      --ks-tab-inactive-bg: ${y(c==null?void 0:c.inactive_background,"transparent")};
      --ks-tab-inactive-text: ${y(c==null?void 0:c.inactive_text_color,"#d1d5db")};
      --ks-tab-hover-bg: ${y(c==null?void 0:c.hover_background,"rgba(255,255,255,0.05)")};
      --ks-tab-hover-text: ${y(c==null?void 0:c.hover_text_color,"#ffffff")};
      --ks-tab-border: ${y(c==null?void 0:c.border,"none")};
      --ks-tab-radius: ${k(c==null?void 0:c.border_radius,5)}px;
      --ks-tab-px: ${k(c==null?void 0:c.padding_x,12)}px;
      --ks-tab-py: ${k(c==null?void 0:c.padding_y,6)}px;
      --ks-tab-font: ${k(c==null?void 0:c.font_size,14)}px;
      --ks-dropdown-bg: ${S};
      --ks-dropdown-border: ${A};
      --ks-dropdown-border-width: ${k(b==null?void 0:b.border_width,1)}px;
      --ks-dropdown-radius: ${k(b==null?void 0:b.border_radius,5)}px;
      --ks-dropdown-shadow: ${y(b==null?void 0:b.shadow,"0 12px 40px rgba(0,0,0,0.55)")};
      --ks-dropdown-blur: ${k(b==null?void 0:b.backdrop_blur,25)}px;
      --ks-dropdown-item-text: ${y(b==null?void 0:b.item_text_color,"#e5e7eb")};
      --ks-dropdown-item-hover: ${y(b==null?void 0:b.item_hover_background,"rgba(255,255,255,0.08)")};
      --ks-modal-bg: ${j};
      --ks-modal-border: ${H};
      --ks-modal-shadow: ${E};
      --ks-modal-radius: ${R}px;
      --ks-modal-blur: ${v}px;
      --ks-modal-overlay: ${O};
      --ks-listcard-bg: ${L};
      --ks-listcard-border: ${q};
      --ks-listcard-hover: ${W};
      --ks-listcard-shadow: ${U};
      --ks-statcard-bg: ${Q};
      --ks-statcard-border: ${u};
      --ks-statcard-icon: ${y(p==null?void 0:p.stat_icon_color,"#ffffff")};
      --ks-formcard-bg: ${f};
      --ks-formcard-border: ${h};
      --ks-term-bg: ${y(e.input_background,"rgba(0,0,0,0.50)")};
      --ks-term-text: ${y(e.input_text_color,"#d4d4d4")};
      --ks-term-border: ${y(s.border_color,"rgba(255,255,255,0.10)")};
      --ks-radius-sm: ${k(d==null?void 0:d.border_radius_sm,4)}px;
      --ks-radius-md: ${k(d==null?void 0:d.border_radius_md,6)}px;
      --ks-radius-lg: ${k(d==null?void 0:d.border_radius_lg,12)}px;
      --ks-z-dropdown: ${k(g==null?void 0:g.z_dropdown,50)};
      --ks-z-modal: ${k(g==null?void 0:g.z_modal,60)};
      --ks-z-tooltip: ${k(g==null?void 0:g.z_tooltip,70)};
      --ks-z-toast: ${k(g==null?void 0:g.z_toast,80)};
      /* Host ↔ iframe token parity — block/markdown React renderers use --ks-text-* names */
      --ks-text-heading: ${y(r.heading_color,"#ffffff")};
      --ks-text-body: ${y(r.body_color,"#9ca3af")};
      --ks-text-card: ${y(s.text_color,"#ffffff")};
      --ks-accent-primary: ${C};
      --ks-accent-success: ${m};
      --ks-accent-warning: ${_};
      --ks-accent-danger: ${z};
      --ks-accent-info: ${N};
      --ks-base-size: ${k(r.base_size,14)}px;
      /* Component parity tokens — Tabs geometry, Loading skeletons and the
         Pill tab surface consumed by the parity rules below (shared panel
         fragments + hand-written ks-* markup). Same names/defaults as the
         host theme stylesheet so instance pages follow those Studio tabs. */
      --ks-skeleton-base: ${y(M==null?void 0:M.skeleton_base_color,"rgba(255,255,255,0.06)")};
      --ks-skeleton-shimmer: ${y(M==null?void 0:M.skeleton_shimmer_color,"rgba(255,255,255,0.18)")};
      --ks-skeleton-radius: ${k(M==null?void 0:M.skeleton_radius,6)}px;
      --ks-pill-bg: ${D(x==null?void 0:x.background,w==null?void 0:w.background,"var(--ks-card-bg)","rgba(255,255,255,0.04)")};
      --ks-pill-border: ${D(x==null?void 0:x.border_color,w==null?void 0:w.border_color,"var(--ks-card-border)","rgba(255,255,255,0.10)")};
      --ks-pill-border-width: ${k((x==null?void 0:x.border_width)??(w==null?void 0:w.border_width),1)}px;
      --ks-pill-radius: ${Y};
      --ks-pill-padding: ${k((x==null?void 0:x.padding)??(w==null?void 0:w.padding),6)}px;
      --ks-pill-blur: ${ie};
      --ks-pill-shadow: ${D(x==null?void 0:x.shadow,w==null?void 0:w.shadow,"var(--ks-card-shadow)","0 8px 32px rgba(0,0,0,0.45)")};
      --ks-pill-text: ${y(x==null?void 0:x.text_color,"#e5e7eb")};
      --ks-pill-gap: ${k((x==null?void 0:x.gap)??(w==null?void 0:w.gap),4)}px;
      --ks-pill-tab-px: ${k((x==null?void 0:x.tab_padding_x)??(w==null?void 0:w.tab_padding_x),10)}px;
      --ks-pill-tab-py: ${k((x==null?void 0:x.tab_padding_y)??(w==null?void 0:w.tab_padding_y),5)}px;
      --ks-pill-tab-font: ${k((x==null?void 0:x.font_size)??(w==null?void 0:w.font_size),13)}px;
      --ks-pill-icon-size: ${k((x==null?void 0:x.icon_size)??(w==null?void 0:w.icon_size),16)}px;
    }
    html { font-size: var(--ks-base-size); }
    body { color: ${$}; font-family: ${y(r.font_family,"inherit")}; background-color: transparent; line-height: 1.6; }
    h1,h2,h3 { color: ${y(r.heading_color,"#fff")}; }
    h4,h5,h6 { color: ${y(r.heading_color,"#fff")}; }
    a { color: ${y(r.link_color,"#7dd3fc")}; }
    a:hover { color: ${N}; }
    code { background: var(--ks-input-bg, rgba(0,0,0,0.35)); border: 1px solid var(--ks-card-border, rgba(255,255,255,0.10)); color: var(--ks-body, #e5e7eb); padding: 0.1rem 0.3rem; border-radius: var(--ks-radius-sm, 4px); }
    pre { background: var(--ks-input-bg, rgba(0,0,0,0.35)); border: 1px solid var(--ks-card-border, rgba(255,255,255,0.10)); color: var(--ks-body, #e5e7eb); padding: 1rem; border-radius: var(--ks-radius-md, 6px); overflow-x: auto; }
    input, textarea, select { background: var(--ks-input-bg, rgba(0,0,0,0.4)); border: 1px solid var(--ks-input-border, rgba(255,255,255,0.15)); color: var(--ks-input-text, #e5e7eb); border-radius: var(--ks-input-radius, 6px); padding: var(--ks-input-py, 8px) var(--ks-input-px, 12px); font-size: var(--ks-input-font, 14px); }
    input::placeholder, textarea::placeholder { color: var(--ks-input-placeholder, #6b7280); opacity: 1; }
    input:focus, textarea:focus, select:focus { outline: none; border-color: var(--ks-input-focus-border, #38bdf8); box-shadow: 0 0 0 2px var(--ks-input-focus-ring, rgba(255,255,255,0.6)); }
    label { color: var(--ks-label-hint, #9ca3af); font-size: 12px; }
    th { color: var(--ks-label-hint, #9ca3af); background: var(--ks-card-bg, rgba(0,0,0,0.35)); }
    th, td { border-bottom: 1px solid var(--ks-card-border, rgba(255,255,255,0.08)); }
    table { border-collapse: collapse; width: 100%; }
    hr { border: none; border-top: 1px solid var(--ks-card-border, rgba(255,255,255,0.10)); margin: 1rem 0; }
    .ks-btn { background: var(--ks-btn-bg, #fff); color: var(--ks-btn-text, #000); border: var(--ks-btn-border, none); border-radius: var(--ks-btn-radius, 6px); font-size: var(--ks-btn-font, 14px); padding: var(--ks-btn-py, 8px) var(--ks-btn-px, 19px); font-weight: 500; cursor: pointer; display: inline-block; transition: background .15s ease, filter .15s ease; }
    .ks-btn:hover { background: var(--ks-btn-hover, #e5e7eb); }
    .ks-btn:disabled { opacity: 0.55; cursor: default; }
    .ks-btn-blue { background: var(--ks-info, ${N}); color: #fff; }
    .ks-btn-blue:hover { background: var(--ks-info, ${N}); filter: brightness(1.15); }
    .ks-btn-red { background: var(--ks-accent-danger, ${J(a.danger,1,"#b91c1c")}); color: #fff; }
    .ks-btn-red:hover { background: var(--ks-accent-danger, ${J(a.danger,1,"#dc2626")}); filter: brightness(1.15); }
    .ks-btn-green { background: var(--ks-accent-success, ${J(a.success,1,"#059669")}); color: #0b0d10; }
    .ks-btn-green:hover { background: var(--ks-accent-success, ${J(a.success,1,"#10b981")}); filter: brightness(1.08); }
    .ks-btn-ghost { background: var(--ks-btn-ghost-bg, transparent); color: var(--ks-btn-ghost-text, #e5e7eb); border: var(--ks-btn-ghost-border, 1px solid rgba(255,255,255,0.10)); border-radius: var(--ks-btn-ghost-radius, 5px); }
    .ks-btn-ghost:hover { background: var(--ks-btn-ghost-hover, rgba(255,255,255,0.10)); }
    .ks-btn-icon, .ks-iconbtn, .ks-btn-header, .ks-icon-btn { background: var(--ks-btn-icon-bg, rgba(255,255,255,0.10)); color: var(--ks-btn-icon-text, #fff); border: var(--ks-btn-icon-border, none); border-radius: var(--ks-btn-icon-radius, 5px); }
    .ks-btn-icon:hover, .ks-iconbtn:hover, .ks-btn-header:hover, .ks-icon-btn:hover { background: var(--ks-btn-icon-hover, rgba(255,255,255,0.20)); }
    .ks-btn-header { display:inline-flex;align-items:center;justify-content:center;gap:6px;padding:7px 10px;font-size:12px;font-weight:500;cursor:pointer;transition: background .15s ease; line-height:1; min-height:32px; min-width:32px; }
    .ks-btn-header svg, .ks-icon-btn svg { width:var(--ks-btn-icon-size, 14px);height:var(--ks-btn-icon-size, 14px); }
    .ks-btn-header.is-open { background: var(--ks-btn-icon-hover, rgba(255,255,255,0.20)) !important; }
    .ks-page-header { display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:0.75rem; }
    .ks-page-header-actions { display:flex;align-items:center;gap:8px;flex-wrap:wrap; }
    .ks-card { background-color: var(--ks-card-bg, rgba(255,255,255,0.04)) !important; background-image: var(--ks-card-bg-layer, none) !important; background-size: var(--ks-card-bg-size, cover); background-position: var(--ks-card-bg-position, center); background-repeat: var(--ks-card-bg-repeat, no-repeat); border: var(--ks-card-border-width, 1px) solid var(--ks-card-border, rgba(255,255,255,0.10)) !important; border-radius: var(--ks-card-radius, 12px) !important; padding: var(--ks-card-padding, 16px) !important; box-shadow: var(--ks-card-shadow, 0 8px 32px rgba(0,0,0,0.45)) !important; backdrop-filter: blur(var(--ks-card-blur, 1px)); -webkit-backdrop-filter: blur(var(--ks-card-blur, 1px)); }
    .ks-card:hover { border-color: var(--ks-card-hover-border, rgba(255,255,255,0.20)) !important; }
    .ks-list-card { background: var(--ks-listcard-bg, var(--ks-card-bg)) !important; border-color: var(--ks-listcard-border, var(--ks-card-border)) !important; box-shadow: var(--ks-listcard-shadow, var(--ks-card-shadow)) !important; }
    .ks-list-card:hover { border-color: var(--ks-listcard-hover, var(--ks-card-hover-border)) !important; }
    .ks-stat-card { background: var(--ks-statcard-bg, var(--ks-card-bg)) !important; border-color: var(--ks-statcard-border, var(--ks-card-border)) !important; }
    .ks-form-card { background: var(--ks-formcard-bg, var(--ks-card-bg)) !important; border-color: var(--ks-formcard-border, var(--ks-card-border)) !important; }
    .ks-muted { color: var(--ks-muted, #9ca3af) !important; }
    .ks-faint { color: var(--ks-faint, #6b7280) !important; }
    .ks-ok { color: var(--ks-ok, #34d399) !important; }
    .ks-bad { color: var(--ks-bad, #fca5a5) !important; }
    .ks-warn { color: var(--ks-warn, #fcd34d) !important; }
    .ks-info { color: var(--ks-info, #38bdf8) !important; }
    .ks-badge { display:inline-flex;align-items:center;gap:4px;padding:2px 8px;border-radius:9999px;font-size:11px;border:1px solid var(--ks-card-border, rgba(255,255,255,0.15));background:var(--ks-input-bg, rgba(0,0,0,0.3));color:var(--ks-body, #d1d5db); }
    .ks-bar { position: relative; background: var(--ks-input-bg, rgba(0,0,0,0.4)); border-radius: 9999px; height: 8px; overflow: hidden; min-width: 80px; }
    .ks-bar > span { background: var(--ks-info, #38bdf8) !important; position: absolute; inset: 0 auto 0 0; border-radius: 9999px; }
    .ks-row { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
    .ks-mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
    .ks-menu, .ks-dropdown { background: var(--ks-dropdown-bg, rgba(12,14,18,0.22)) !important; border: var(--ks-dropdown-border-width, 1px) solid var(--ks-dropdown-border, rgba(255,255,255,0.10)) !important; border-radius: var(--ks-dropdown-radius, 10px) !important; box-shadow: var(--ks-dropdown-shadow, 0 12px 40px rgba(0,0,0,0.55)) !important; backdrop-filter: blur(var(--ks-dropdown-blur, 25px)); -webkit-backdrop-filter: blur(var(--ks-dropdown-blur, 25px)); color: var(--ks-dropdown-item-text, #e5e7eb) !important; }
    .ks-menu button, .ks-dropdown button { color: var(--ks-dropdown-item-text, #e5e7eb); }
    .ks-menu button:hover, .ks-dropdown button:hover { background: var(--ks-dropdown-item-hover, rgba(255,255,255,0.08)) !important; }
    .ks-tab { background: var(--ks-tab-inactive-bg, transparent) !important; color: var(--ks-tab-inactive-text, #d1d5db) !important; border: var(--ks-tab-border, none) !important; border-radius: var(--ks-tab-radius, 5px) !important; }
    .ks-tab:hover { background: var(--ks-tab-hover-bg, rgba(255,255,255,0.05)) !important; color: var(--ks-tab-hover-text, #fff) !important; }
    .ks-tab-active { background: var(--ks-tab-active-bg, #fff) !important; color: var(--ks-tab-active-text, #000) !important; }
    .ks-modal-overlay, [data-overlay="1"], [data-close="1"] { background: var(--ks-modal-overlay, rgba(0,0,0,0.60)) !important; }
    .ks-modal-card, .ks-modal-panel { background: var(--ks-modal-bg, var(--ks-card-bg)) !important; border: 1px solid var(--ks-modal-border, var(--ks-card-border)) !important; box-shadow: var(--ks-modal-shadow, var(--ks-card-shadow)) !important; border-radius: var(--ks-modal-radius, 5px) !important; backdrop-filter: blur(var(--ks-modal-blur, 1px)); -webkit-backdrop-filter: blur(var(--ks-modal-blur, 1px)); }
    .ks-term-bg { background: var(--ks-term-bg, #1e1e1e) !important; color: var(--ks-term-text, #d4d4d4) !important; border-color: var(--ks-term-border) !important; }
    /* Scrollbar theming inside instance pages */
    ::-webkit-scrollbar { width: 8px; height: 8px; }
    ::-webkit-scrollbar-thumb { background: var(--ks-card-border, rgba(255,255,255,0.15)); border-radius: 9999px; }
    ::-webkit-scrollbar-track { background: transparent; }
    /* Utility: make any inline hardcoded dark overlay respect theme via attribute override */
    div[style*="rgba(0,0,0,0.55)"] { background: var(--ks-modal-overlay, rgba(0,0,0,0.60)) !important; }
    /* Instance-page component parity — rules the starter-library preamble
       (pageStarters INSTANCE_THEME_SUPPORT_CSS) ships inline, promoted here
       so hand-written HTML pages and shared fragments (tabs strip, pill
       clusters, modal shells, skeletons) get the same themed paint without
       starter scaffolding. Values mirror the starter preamble + host theme
       rules 1:1. .ks-tab:hover / .ks-tab-active are intentionally NOT
       repeated — the themed overrides above own that paint. */
    @keyframes ks-overlay-in{from{opacity:0}to{opacity:1}}
    @keyframes ks-modal-in{from{opacity:0;transform:translateY(8px) scale(0.98)}to{opacity:1;transform:translateY(0) scale(1)}}
    @keyframes ks-skeleton-p{0%,100%{opacity:1}50%{opacity:.45}}
    .ks-tabs{display:flex;gap:4px;align-items:center;flex-wrap:wrap}
    .ks-tab{display:inline-flex;align-items:center;justify-content:center;gap:6px;padding:var(--ks-tab-py, 8px) var(--ks-tab-px, 12px);border-radius:var(--ks-tab-radius, 6px);font-size:var(--ks-tab-font, 14px);font-weight:500;border:var(--ks-tab-border, none);cursor:pointer;transition:all .15s ease;background:var(--ks-tab-inactive-bg, transparent);color:var(--ks-tab-inactive-text, #d1d5db);font-family:inherit;line-height:1;white-space:nowrap}
    .ks-card.ks-pill-anim { transition-property: transform, opacity !important; transition-duration: 300ms !important; transition-timing-function: ease-out !important; }
    .ks-card.ks-pill-anim.ks-actions-pill, .ks-card.ks-pill-anim.ks-tabs-pill { background-color: var(--ks-pill-bg) !important; border-color: var(--ks-pill-border) !important; border-width: var(--ks-pill-border-width) !important; border-radius: var(--ks-pill-radius) !important; box-shadow: var(--ks-pill-shadow) !important; padding: var(--ks-pill-padding) !important; backdrop-filter: blur(var(--ks-pill-blur)) !important; -webkit-backdrop-filter: blur(var(--ks-pill-blur)) !important; }
    .ks-actions-pill .ks-tab, .ks-tabs-pill .ks-tab { --ks-tab-px: var(--ks-pill-tab-px); --ks-tab-py: var(--ks-pill-tab-py); --ks-tab-font: var(--ks-pill-tab-font); }
    .ks-actions-pill .ks-pill-toggle, .ks-tabs-pill .ks-pill-toggle { color: var(--ks-pill-text) !important; }
    .ks-actions-pill .ks-pill-toggle svg, .ks-tabs-pill .ks-pill-toggle svg { width: var(--ks-pill-icon-size) !important; height: var(--ks-pill-icon-size) !important; }
    .ks-card.ks-pill-anim.ks-actions-pill.ks-pill-collapsed, .ks-card.ks-pill-anim.ks-form-actions-pill.ks-pill-collapsed, .ks-card.ks-pill-anim.ks-tabs-pill.ks-pill-collapsed { padding-left: 4px !important; padding-right: 4px !important; }
    .ks-actions-pill.ks-pill-collapsed .ks-pill-toggle, .ks-form-actions-pill.ks-pill-collapsed .ks-pill-toggle, .ks-tabs-pill.ks-pill-collapsed .ks-pill-toggle { padding-left: 4px !important; padding-right: 4px !important; }
    .ks-actions-pill .ks-pill-toggle:hover, .ks-actions-pill .ks-pill-toggle:active, .ks-actions-pill .ks-pill-toggle:focus, .ks-actions-pill .ks-pill-toggle:focus-visible, .ks-form-actions-pill .ks-pill-toggle:hover, .ks-form-actions-pill .ks-pill-toggle:active, .ks-form-actions-pill .ks-pill-toggle:focus, .ks-form-actions-pill .ks-pill-toggle:focus-visible, .ks-tabs-pill .ks-pill-toggle:hover, .ks-tabs-pill .ks-pill-toggle:active, .ks-tabs-pill .ks-pill-toggle:focus, .ks-tabs-pill .ks-pill-toggle:focus-visible { background: var(--ks-tab-inactive-bg, transparent) !important; color: var(--ks-pill-text, #e5e7eb) !important; }
    .ks-card.ks-pill-anim.ks-actions-pill, .ks-card.ks-pill-anim.ks-form-actions-pill, .ks-card.ks-pill-anim.ks-tabs-pill { transition-property: transform, opacity, padding-left, padding-right !important; }
    .ks-actions-pill .ks-pill-toggle, .ks-form-actions-pill .ks-pill-toggle, .ks-tabs-pill .ks-pill-toggle { transition-property: background-color, color, padding-left, padding-right !important; transition-duration: 300ms !important; }
    .ks-card.ks-pill-anim.ks-pill-instant, .ks-card.ks-pill-anim.ks-pill-instant .ks-pill-toggle { transition: none !important; }
    .ks-actions-pill .ks-pill-content, .ks-tabs-pill .ks-pill-content, .ks-form-actions-pill .ks-pill-content { gap: var(--ks-pill-gap) !important; transition-property: max-width, max-height, opacity, transform !important; transition-duration: 300ms !important; transition-timing-function: ease-out !important; }
    .ks-ip-modal-overlay{position:fixed;inset:0;z-index:var(--ks-z-modal,60);display:flex;align-items:center;justify-content:center;background:var(--ks-modal-overlay, rgba(0,0,0,0.60));backdrop-filter:blur(4px);-webkit-backdrop-filter:blur(4px);padding:16px;animation:ks-overlay-in .18s ease}
    .ks-ip-modal-panel{background:var(--ks-modal-bg, var(--ks-card-bg, rgba(255,255,255,0.07)));border:1px solid var(--ks-modal-border, var(--ks-card-border, rgba(255,255,255,0.10)));box-shadow:var(--ks-modal-shadow, var(--ks-card-shadow, 0 8px 32px rgba(0,0,0,0.6)));border-radius:var(--ks-modal-radius, 12px);backdrop-filter:blur(var(--ks-modal-blur, 16px)) saturate(180%);-webkit-backdrop-filter:blur(var(--ks-modal-blur, 16px)) saturate(180%);width:100%;max-width:512px;max-height:90vh;max-height:90dvh;overflow-y:auto;animation:ks-modal-in .22s cubic-bezier(0.22,1,0.36,1);display:flex;flex-direction:column}
    .ks-ip-modal-header{display:flex;align-items:center;justify-content:space-between;padding:16px 24px;border-bottom:1px solid rgba(255,255,255,0.10);position:sticky;top:0;background:rgba(255,255,255,0.05);backdrop-filter:blur(16px);-webkit-backdrop-filter:blur(16px);z-index:10;border-radius:var(--ks-modal-radius,12px) var(--ks-modal-radius,12px) 0 0}
    .ks-ip-modal-title{font-size:18px;font-weight:600;color:var(--ks-heading, #fff);margin:0;line-height:1.2}
    .ks-ip-modal-close{border:none;background:transparent;color:var(--ks-muted, #9ca3af);cursor:pointer;padding:4px;border-radius:6px;display:inline-flex;align-items:center;justify-content:center;transition:color .15s ease, background .15s ease}
    .ks-ip-modal-close:hover{color:var(--ks-heading, #fff);background:rgba(255,255,255,0.08)}
    .ks-ip-modal-body{padding:20px 24px;display:flex;flex-direction:column;gap:16px;flex:1}
    .ks-ip-modal-footer{display:flex;justify-content:flex-end;gap:8px;padding:16px 24px;border-top:1px solid rgba(255,255,255,0.10);flex-wrap:wrap;background:rgba(255,255,255,0.02);border-radius:0 0 var(--ks-modal-radius,12px) var(--ks-modal-radius,12px)}
    .ks-skeleton{background:var(--ks-skeleton-base, rgba(255,255,255,0.06)) !important;border-radius:var(--ks-skeleton-radius,6px) !important;animation:ks-skeleton-p 1.45s ease-in-out infinite}
    .ks-skeleton-bar{background:var(--ks-skeleton-shimmer, rgba(255,255,255,0.13)) !important;border-radius:var(--ks-skeleton-radius,6px) !important;animation:ks-skeleton-p 1.45s ease-in-out infinite}
    .ks-skeleton-avatar{width:32px;height:32px;border-radius:9999px;background:var(--ks-skeleton-shimmer, rgba(255,255,255,0.13)) !important;animation:ks-skeleton-p 1.45s ease-in-out infinite;flex-shrink:0}
    .ks-skeleton-table th .ks-skeleton-bar,.ks-skeleton-table td .ks-skeleton-bar{height:10px}
    @media(max-width:640px){.ks-ip-modal-panel{width:96vw;margin:8px;max-height:92vh}}
    @media(prefers-reduced-motion:reduce){.ks-ip-modal-overlay,.ks-ip-modal-panel,.ks-skeleton,.ks-skeleton-bar,.ks-skeleton-avatar,.ks-skeleton-card{animation:none !important}}
    html[data-ks-reduced-motion='1'] .ks-ip-modal-overlay,html[data-ks-reduced-motion='1'] .ks-ip-modal-panel{animation:none !important}
    html[data-ks-reduced-motion='1'] .ks-skeleton,html[data-ks-reduced-motion='1'] .ks-skeleton-bar,html[data-ks-reduced-motion='1'] .ks-skeleton-avatar,html[data-ks-reduced-motion='1'] .ks-skeleton-card{animation:none !important}
    @media (max-width:640px){ .ks-hidden-sm{display:none!important} }`,G="";const X=t.customCSS;if(X&&(X.global&&String(X.global).trim()&&(G+=`
/* Custom CSS — global (instance page) */
${String(X.global)}
`),X.scopes&&typeof X.scopes=="object"))for(const[F,V]of Object.entries(X.scopes))!V||!String(V).trim()||(F==="area:instance"||F.startsWith("page:instance"))&&(o?(F==="area:instance"||F==="page:instance.panel.custom"||F.includes(o)||o.includes(F.replace("page:","")))&&(G+=`
/* Custom CSS — ${F} */
${String(V)}
`):G+=`
/* Custom CSS — ${F} */
${String(V)}
`);return G&&(K+=G),K}function Nn(t){return lt(Ye.getState().active(),t)}const In=({content:t,title:o,instanceContext:e,pageSlug:n})=>{const s=Z.useRef(null),a=Z.useMemo(()=>ot(),[]),r=Z.useRef(new Map),l=Z.useRef(0),d=dt(),c=pt(),b=Ye(C=>C.active()),i=Z.useRef(null),p=Z.useMemo(()=>{const C={};if(t.configure)for(const k of t.configure)k.name&&(C[k.name]=k.default??"");return t.config&&Object.entries(t.config).forEach(([k,P])=>{C[k]=String(P??"")}),C},[t.configure,t.config]),g=Z.useMemo(()=>JSON.stringify(Array.isArray(t.actions)?t.actions:[]),[t.actions]),$=Z.useMemo(()=>$n(t.components),[t.components]),m=Z.useMemo(()=>e?Et(e,Array.isArray(t.actions)?t.actions:[],n??"",p):null,[e==null?void 0:e.id,n,g,p]),_=(e==null?void 0:e.id)??0;Z.useEffect(()=>(i.current=m,e&&(window.KSPageSDK=m),()=>{window.KSPageSDK===m&&(window.KSPageSDK=null)}),[_,m]);const z=ce(e??{id:0,name:"(no instance bound — bind one for live data)",kind:"-",status:"-",template_id:0,template_name:null,node_id:0,node_name:null,owner_id:null,owner_name:null,config:{},external_id:"",created_at:"",updated_at:""}),N=Z.useMemo(()=>{if(t.type!=="html")return;const C=je(t.html??"",t.components??[],t.configure,t.config),k=lt(b,n??c.pathname);return On(C,z,ce(Array.isArray(t.actions)?t.actions:[]),c.search,k,ce(p),ce(n??""),a)},[t.type,t.html,t.components,t.configure,t.config,t.actions,z,c.search,b,n,p,a]);if(Z.useEffect(()=>{const C=k=>{var I,B,S,A;if(k.source!==((I=s.current)==null?void 0:I.contentWindow))return;const P=k.data;if(!(!P||typeof P!="object"||!P.type)&&P.channel===a&&!(mn(P)>bn))switch(P.type){case"ks-sdk-call":{const{id:O,method:j,args:H}=P;if(typeof O!="string"||O.length===0||O.length>128)break;const E=v=>{var L,q;(q=(L=s.current)==null?void 0:L.contentWindow)==null||q.postMessage({type:"ks-sdk-response",id:O,channel:a,...v},"*")},R=i.current;if(!R){E({error:"SDK not bound to an instance"});break}if(typeof j!="string"||!it.includes(j)){E({error:`Method not allowed: ${String(j)}`});break}Promise.resolve().then(async()=>{const v=Array.isArray(H)?H.slice(0,32):[];switch(j){case"executeAction":return R.executeAction(v[0]);case"runAction":return R.runAction(v[0],v[1]);case"fetchPanel":return R.fetchPanel(v[0],v[1]);case"shell":return R.shell(v[0],v[1],v[2],v[3]);case"readFile":return R.readFile(v[0]);case"writeFile":return R.writeFile(v[0],v[1]);case"listFiles":return R.listFiles(v[0]);case"deleteFile":return R.deleteFile(v[0]);case"createDirectory":return R.createDirectory(v[0]);case"docker":return R.docker(v[0],v[1]);case"kvm":return R.kvm(v[0],v[1]);case"lxd":return R.lxd(v[0],v[1]);case"statPath":return R.statPath(v[0]);case"renamePath":return R.renamePath(v[0],v[1]);case"copyPath":return R.copyPath(v[0],v[1]);case"chmodPath":return R.chmodPath(v[0],v[1]);case"archivePaths":return R.archivePaths(v[0],v[1],v[2]);case"extractArchive":return R.extractArchive(v[0],v[1]);case"searchFiles":return R.searchFiles(v[0],v[1],v[2]);case"uploadFromUrl":return R.uploadFromUrl(v[0],v[1]);case"uploadFile":return R.uploadFile(v[0],v[1],v[2]);case"downloadFile":return R.downloadFile(v[0]);case"listPorts":return R.listPorts();case"savePorts":return R.savePorts(v[0]);case"listAutomation":return R.listAutomation();case"listAutomationRuns":return R.listAutomationRuns(v[0]);case"runAutomationJob":return R.runAutomationJob(v[0]);case"deleteAutomationJob":return R.deleteAutomationJob(v[0]);case"createAutomationJob":return R.createAutomationJob(v[0]);case"updateAutomationJob":return R.updateAutomationJob(v[0],v[1]);case"downloadAutomation":return R.downloadAutomation(v[0]);case"importAutomationURL":return R.importAutomationURL(v[0]);case"listSecrets":return R.listSecrets();case"setSecret":return R.setSecret(v[0],v[1]);case"deleteSecret":return R.deleteSecret(v[0]);case"revealSecret":return R.revealSecret(v[0]);case"saveEnv":return R.saveEnv(v[0]);case"power":return R.power(v[0]);case"reinstall":return R.reinstall();case"updateIdentity":return R.updateIdentity(v[0]);case"getMetrics":return R.getMetrics();case"listProcesses":return R.listProcesses();case"killProcess":return R.killProcess(v[0],v[1]);case"listAudit":return R.listAudit(v[0]);case"getSftp":return R.getSftp();case"enableSftp":return R.enableSftp();case"rotateSftp":return R.rotateSftp();case"disableSftp":return R.disableSftp();case"revealSftp":return R.revealSftp();case"sendActionStdin":return R.sendActionStdin(v[0],v[1]);case"sendInstallStdin":return R.sendInstallStdin(v[0]);case"toast":return R.toast(v[0],v[1]),{ok:!0};case"confirm":{const L=typeof v[0]=="string"?v[0]:String(v[0]??"");return Re({title:"Please confirm",message:L})}case"navigate":{const L=kt(_,v[0]);if(!L)throw new Error("navigate: path outside this instance");return d(L),{ok:!0}}default:{const[L,q]=j.split(".");return L==="kv"?R.kv[q](...v.slice(0,2)):R.storage[q](...v.slice(0,2))}}}).then(v=>{try{structuredClone(v),E({result:v})}catch{E({result:String(v)})}}).catch(v=>E({error:v instanceof Error?v.message:String(v)}));break}case"ks-iframe-resize":{typeof P.height=="number"&&s.current&&(s.current.style.height=`${Math.min(Math.max(P.height,320),2e4)}px`);break}case"ks-toast":window.dispatchEvent(new CustomEvent("ks-toast",{detail:P.detail}));break;case"ks-modal":window.dispatchEvent(new CustomEvent("ks-modal",{detail:P.detail}));break;case"ks-page-event":window.dispatchEvent(new CustomEvent("ks-page-event",{detail:P.detail}));break;case"ks-ws-open":{const O=P.wsId,j=typeof O=="string"&&/^[A-Za-z0-9_-]{1,64}$/.test(O)?O:`ws${++l.current}`,H=P,E=H.params&&typeof H.params=="object"?H.params:{},R=Xe(window.location.host,window.location.protocol,_,H.endpoint,{terminal:typeof E.terminal=="string"?E.terminal:"",timeout:typeof E.timeout=="string"||typeof E.timeout=="number"?E.timeout:""}),v=(()=>{const L=P.protocols,W=(typeof L=="string"?[L]:Array.isArray(L)?L:[]).filter(U=>typeof U=="string").map(U=>U.trim()).filter(U=>U!==""&&U.length<=64&&/^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/.test(U)).slice(0,8);return W.length>0?W:void 0})();try{const L=new WebSocket(R,v);r.current.set(j,L),L.onopen=()=>{var q,W;return(W=(q=s.current)==null?void 0:q.contentWindow)==null?void 0:W.postMessage({type:"ks-ws-event",wsId:j,event:"open",channel:a},"*")},L.onmessage=q=>{const W=U=>{var Q,u;return(u=(Q=s.current)==null?void 0:Q.contentWindow)==null?void 0:u.postMessage({type:"ks-ws-event",wsId:j,event:"message",data:U,channel:a},"*")};if(typeof q.data=="string"){W(q.data);return}q.data instanceof Blob&&q.data.text().then(W).catch(()=>{})},L.onerror=()=>{var q,W;return(W=(q=s.current)==null?void 0:q.contentWindow)==null?void 0:W.postMessage({type:"ks-ws-event",wsId:j,event:"error",channel:a},"*")},L.onclose=()=>{var q,W;(W=(q=s.current)==null?void 0:q.contentWindow)==null||W.postMessage({type:"ks-ws-event",wsId:j,event:"close",channel:a},"*"),r.current.delete(j)},(B=s.current.contentWindow)==null||B.postMessage({type:"ks-ws-opened",reqId:P.reqId,wsId:j,channel:a},"*")}catch(L){(A=(S=s.current)==null?void 0:S.contentWindow)==null||A.postMessage({type:"ks-ws-opened",reqId:P.reqId,error:String(L),channel:a},"*")}break}case"ks-ws-send":{const O=r.current.get(P.wsId);O&&O.readyState===WebSocket.OPEN&&typeof P.data=="string"&&O.send(P.data);break}case"ks-ws-close":{const O=r.current.get(P.wsId);if(O){try{O.close()}catch{}r.current.delete(P.wsId)}break}}};return window.addEventListener("message",C),()=>{window.removeEventListener("message",C),r.current.forEach(k=>{try{k.close()}catch{}}),r.current.clear()}},[_,d,n,a]),t.type==="html")return T.jsx("iframe",{ref:s,srcDoc:N,className:"w-full border-0 bg-transparent animate-fade-in",style:{minHeight:"500px",height:"500px"},title:o,sandbox:"allow-scripts allow-forms allow-popups allow-modals allow-downloads"});if(t.type==="react"){const C=(t.bundle??"").trim();if(C==="")return T.jsxs("div",{className:"glass-card rounded-xl text-center text-gray-400",children:[T.jsx("p",{className:"text-sm",children:"This React page has no built bundle."}),T.jsx("p",{className:"text-xs text-gray-500 mt-1",children:"Open it in the Instance Page Studio and click Build."})]});if(!m)return T.jsx("div",{className:"glass-card rounded-xl text-center text-gray-400",children:T.jsx("p",{className:"text-sm",children:"Bind an instance to render this React page."})});const k=`${(e==null?void 0:e.id)??0}:${(e==null?void 0:e.status)??""}:${n??""}:${g}:${JSON.stringify(p)}`;return T.jsx(yn,{bundle:C,bundleCss:t.bundleCss,sdk:m,sdkKey:k,resetKey:`${n??""}`,modules:$})}return T.jsxs("div",{className:"animate-fade-in",children:[t.type==="markdown"&&Pn(t.markdown??"",t.components,t.configure,t.config),t.type==="blocks"&&Tn(t.blocks??"",t.components,t.configure,t.config)]})};export{In as C,me as P,en as S,Nn as a,Xe as b,Ln as d,Ae as g,An as m,kt as p};
