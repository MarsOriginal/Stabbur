"use strict";
const $ = id => document.getElementById(id);
const zh = {
  "Connecting":"正在连接","Your storehouse":"文件谷仓","A shared folder for the devices on your local network.":"同一局域网里的设备，都能把文件存到这里。",
  "Add files":"存入文件","Drag files here or choose them from your device.":"将文件拖到这里，或从设备中选择。","Choose files or photos from this device.":"从这台设备选择文件或照片。","Choose files":"选择文件",
  "Stored files":"已存文件","Your folder is empty":"文件夹还是空的","Files you add will appear here for your paired devices.":"存入第一个文件后，已配对的设备就能在这里取用。",
  "Folder access":"访问权限","Shared folder":"共享文件夹","Choose folder":"选择文件夹","This device":"当前设备","Pair a device":"配对新设备","Paired devices":"已配对设备","Disconnect this device":"断开此设备",
  "Transfers":"传输记录","No transfers on this device yet.":"这台设备还没有传输记录。","Join a storehouse":"连接文件谷仓","Pair this device to save and retrieve files on the same local network.":"配对后，即可在同一局域网内存取文件。",
  "Pair this device":"配对此设备","Device name":"设备名称","Pairing code":"配对码","The host computer shows this code under Pair a device.":"在主机上打开「配对新设备」即可看到配对码。","Join storehouse":"连接文件谷仓",
  "Opening your storehouse…":"正在打开文件谷仓…","Close":"关闭","Scan this code with a device on the same local network.":"用同一局域网内的设备扫描此码。","Invitation link":"邀请链接","Copy":"复制",
  "Create a new code":"生成新配对码","These devices can view and add files to this folder.":"这些设备可以查看和存入这个文件夹里的文件。","No devices paired yet.":"还没有已配对的设备。",
  "Stop sharing":"停止共享","Local network":"局域网已连接","Offline":"未连接","Host computer":"主机","Download":"下载","Remove access":"撤销访问","Retry":"重试","Cancel":"取消",
  "Queued":"等待传输","Uploading":"正在上传","Saving to disk…":"正在写入磁盘…","Saved":"已存好","Cancelled":"已取消","Network address":"网络地址",
  "HTTP on this network is unencrypted. Use trusted Wi-Fi.":"当前使用 HTTP，传输未经加密。请在可信的局域网内使用。","HTTPS encrypts this connection.":"当前连接使用 HTTPS 加密。",
  "Reopen Stabbur on the host to start sharing again.":"在主机上重新打开文件谷仓，即可恢复共享。","Sharing stopped":"共享已停止",
  "Keep the host awake and reconnect to its network.":"请确认主机保持唤醒，并重新连接主机所在的网络。","Creating a code…":"正在生成配对码…","Invitation copied.":"已复制邀请链接。",
  "Select and copy the invitation link.":"请选择并复制邀请链接。","Code expired. Create a new code.":"配对码已过期，请生成新码。","Device paired.":"设备已配对。","Access removed.":"已撤销访问。",
  "Open the folder picker on the host computer.":"请在主机上选择文件夹。","Shared folder changed.":"共享文件夹已更换。","Use a current pairing code.":"请输入当前有效的配对码。",
  "Connect this computer to a private Wi-Fi or Ethernet network.":"请将主机连接到家庭或办公室的局域网。","Could not create the QR code.":"二维码生成失败。",
  "Open Stabbur directly to continue.":"请直接打开文件谷仓。","Open the host app on this computer.":"请在主机上打开文件谷仓。","A folder picker is already open on the host.":"主机上的文件夹选择窗口已打开。",
  "The folder picker could not open. Start Stabbur with -folder to choose a folder.":"无法打开文件夹选择窗口。可用 -folder 参数启动并指定文件夹。","A transfer is active. Try changing the folder again in a moment.":"正在传输文件，请稍后再更改文件夹。",
  "Choose a writable folder.":"请选择可写入的文件夹。","Could not save the folder setting.":"未能保存文件夹设置。","Choose a dedicated folder for shared files.":"请为共享文件选择一个专用文件夹。",
  "Choose an existing folder.":"请选择已有的文件夹。","Expected a JSON request.":"请求格式有误。","Invalid request.":"请求无效。","Endpoint not found.":"找不到此操作。",
  "Method not allowed.":"不支持此操作。","This request came from another site.":"请在文件谷仓中操作。","Only the host can do that.":"只有主机可以执行此操作。",
  "Pair this device to access files.":"请先配对这台设备。","The shared folder could not be read.":"无法读取共享文件夹。","A pairing code could not be created.":"无法生成配对码。",
  "Choose a device name of 1 to 64 characters.":"请输入 1 至 64 个字符的设备名称。","This code is invalid or has expired.":"配对码无效或已过期。","Too many attempts. Create a new code on the host.":"尝试次数过多，请在主机上生成新配对码。",
  "The device could not be paired.":"无法配对这台设备。","Device permissions could not be saved.":"无法保存设备权限。","Device not found.":"找不到这台设备。",
  "This file name is not supported.":"不支持此文件名，请重命名后再试。","The file size could not be verified.":"无法核对文件大小。","The file could not be saved.":"文件未能保存。",
  "The shared folder could not accept the file.":"无法写入共享文件夹，请检查空间与权限。","The transfer was interrupted. Retry this file.":"传输中断，请重试。","Choose a shorter or different file name.":"请选用较短或不同的文件名。",
  "Could not finish saving. Check free space and use an NTFS, APFS, or other hard-link compatible folder.":"无法完成写入。请确认磁盘空间充足，并选择 NTFS、APFS 或其他支持硬链接的磁盘。",
  "Too many files have this name. Choose another name.":"同名文件过多，请换一个名字。","File not found.":"找不到文件。","File could not be transferred.":"文件未能传输。",
  "Stop the host? Paired devices will lose access until you reopen Stabbur.":"停止主机共享？已配对设备将暂时无法存取文件，直到你重新打开文件谷仓。",
  "Choose a folder on the host. Paired devices belong to their folder.":"请在主机上选择文件夹。每个文件夹单独管理已配对的设备。","Disconnect and remove this device’s access?":"要断开并撤销这台设备的访问权限吗？",
  "A transfer is active. Wait for it to finish before stopping sharing.":"有文件正在传输，请完成后再停止共享。","Keep this page open until saving finishes.":"请保持此页面打开，直到显示已存好。",
  "Could not reach the host. Check Stored files before retrying.":"未收到主机确认。请检查已存文件后再重试。","Refresh":"重试连接",
  "This transfer ID was already used for another file.":"此传输记录已用于其他文件，请重新选择文件。",
  "The previously saved file has changed. Select the file again.":"之前存入的文件已变动，请重新选择文件。","Invalid transfer ID.":"传输标识无效，请重新选择文件。",
  "Clear finished":"清除已完成","Filter files":"筛选文件","No files match this filter.":"没有符合筛选条件的文件。",
  "This folder is already shared by another Stabbur host.":"另一台文件谷仓主机正在共享此文件夹。",
  "Keep the TLS private key outside the shared folder.":"请把 TLS 私钥放在共享文件夹以外。",
  "Too many uploads are in progress. Try again in a moment.":"当前上传较多，请稍后重试。",
  "There is not enough free space in the shared folder.":"共享文件夹的可用磁盘空间不足。",
  "Available space in the shared folder could not be checked.":"无法读取共享文件夹的可用磁盘空间。",
  "Drop files anywhere, or paste them from the clipboard.":"可以把文件拖到页面任意位置，或直接粘贴。"
};
let language = "en";
try { if (localStorage.getItem("stabbur-language") === "zh") language = "zh"; } catch {}
const tr = s => language === "zh" ? (zh[s] || s) : s;
const text = (id, s) => { $(id).textContent = s; };
const node = (tag, cls, val) => {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (val !== undefined) el.textContent = val;
  return el;
};
function icon(name) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("class","icon"); svg.setAttribute("aria-hidden","true");
  const u=document.createElementNS(ns,"use"); u.setAttribute("href","#i-"+name); svg.append(u); return svg;
}
let state, online = false, stopped = false, serial = 0, noticeTimer, currentInvite, inviteRequest=0, worker=false;
const jobs=[];
const nowZH=()=>language==="zh";
function announce(s) {
  text("notice",s); clearTimeout(noticeTimer); noticeTimer=setTimeout(()=>text("notice",""),5200);
}
// Intl constructors are slow; a long file list formats hundreds of values per render.
const formatters=new Map();
function formatter(kind,options){
  const key=kind+language+JSON.stringify(options);
  if(!formatters.has(key))formatters.set(key,new Intl[kind](nowZH()?"zh-CN":"en",options));
  return formatters.get(key);
}
function bytes(n) {
  let i=0; while(n>=1024 && i<4){n/=1024;i++}
  return formatter("NumberFormat",{maximumFractionDigits:i?1:0}).format(n)+" "+["B","KB","MB","GB","TB"][i];
}
function when(d) {return formatter("DateTimeFormat",{month:"short",day:"numeric",hour:"numeric",minute:"2-digit"}).format(new Date(d));}
const kinds={
  image:/\.(jpe?g|png|gif|webp|heic|heif|avif|bmp|tiff?|svg|raw|dng|cr2|nef|arw)$/i,
  video:/\.(mov|mp4|m4v|mkv|avi|webm|wmv|flv|3gp|mts)$/i,
  audio:/\.(mp3|m4a|aac|wav|flac|ogg|opus|aiff?|wma)$/i,
  archive:/\.(zip|rar|7z|tar|gz|tgz|bz2|xz|dmg|iso|pkg|apk|ipa|exe|msi)$/i,
  doc:/\.(pdf|docx?|xlsx?|pptx?|key|pages|numbers|txt|md|rtf|csv|odt|ods|odp|epub)$/i
};
const fileKind=name=>Object.keys(kinds).find(k=>kinds[k].test(name))||"file";
let stateTag="";
// sessionStorage is scoped to this tab and origin, including the port.
let hostToken = "";
try { hostToken = sessionStorage.getItem("stabbur-host") || ""; } catch {}
async function api(path, data, extra={}) {
  let res;
  const headers = {"Content-Type":"application/json", ...extra};
  if (hostToken) headers.Authorization = "Bearer " + hostToken;
  try {
    res = await fetch("/api/"+path,{method:data===undefined?"GET":"POST",credentials:"same-origin",cache:"no-store",redirect:"error",headers,body:data===undefined?undefined:JSON.stringify(data)});
  } catch {throw new Error("Keep the host awake and reconnect to its network.");}
  if(path==="state"){
    if(res.status===304)return null;
    if(res.ok)stateTag=res.headers.get("ETag")||"";
  }
  const body=await res.json().catch(()=>({}));
  if(!res.ok) {
    const error=new Error(body.error || "Keep the host awake and reconnect to its network.");
    error.status=res.status;
    throw error;
  }
  return body;
}
function item(name,detail,symbol) {
  const row=node("li","file-row"); const marker=node("span","file-icon"); marker.dataset.kind=symbol; marker.append(icon(symbol));
  const info=node("div","file-info"); info.append(node("strong","",name),node("small","",detail)); row.append(marker,info);
  return {row,info};
}
function action(label,fn) {
  const b=node("button","row-action",tr(label)); b.type="button"; b.addEventListener("click",fn);return b;
}
function applyLanguage(){
  document.documentElement.lang=nowZH()?"zh-Hans":"en";
  document.title=nowZH()?"文件谷仓 · MossyWare":"Stabbur · MossyWare";
  document.querySelectorAll("[data-i18n]").forEach(el=>{el.textContent=tr(el.dataset.i18n)});
  document.querySelectorAll("[data-i18n-placeholder]").forEach(el=>{el.placeholder=tr(el.dataset.i18nPlaceholder);el.setAttribute("aria-label",el.placeholder)});
  $("language").querySelector("span").textContent=nowZH()?"English":"中文";
  const brand=document.querySelector(".wordmark"); brand.textContent=nowZH()?"文件谷仓":"Stabbur";brand.lang=document.documentElement.lang;
  document.querySelector(".identity").setAttribute("aria-label",nowZH()?"MossyWare 文件谷仓":"Stabbur by MossyWare");
  render(true); renderJobs(); tickInvite();
}
function render(force=false){
  document.body.dataset.online=String(online);
  text("connection",tr(stopped?"Sharing stopped":online?"Local network":state?"Offline":"Connecting"));
  const loading=document.querySelector(".initial-loading");
  if(stopped || (!online && state===null)){loading.textContent=tr(stopped?"Reopen Stabbur on the host to start sharing again.":"Keep the host awake and reconnect to its network.");}
  if(!state || stopped){$("workspace").hidden=true;$("guest").hidden=true;return}
  const guest=state.role==="guest",host=state.role==="host";
  $("guest").hidden=!guest;$("workspace").hidden=guest;
  for(const id of ["pairOpen","devicesOpen","folderChoose","quitHost"]) $(id).hidden=!host;
  $("logout").hidden=state.role!=="device";
  $("fileInput").disabled=!online || guest;
  const security=tr(location.protocol==="https:"?"HTTPS encrypts this connection.":"HTTP on this network is unencrypted. Use trusted Wi-Fi.");
  text("securityText",security); let guestSecurity=$("guestSecurity");
  if(!guestSecurity){guestSecurity=node("p","input-help");guestSecurity.id="guestSecurity";$("joinForm").append(guestSecurity)}guestSecurity.textContent=security;
  if(guest)return;
  text("folder",state.folder);text("roleLabel",host?tr("Host computer"):state.deviceName);
  const files=state.files||[],devices=state.devices||[];
  text("fileCount",files.length); text("deviceCount",devices.length);
  $("filesEmpty").hidden=!!files.length;$("devicesEmpty").hidden=!!devices.length;
  const filesKey=JSON.stringify([state.downloadScope,state.hostOS,files]);
  if(force || $("files").dataset.snapshot!==filesKey){
    $("files").dataset.snapshot=filesKey;
    $("files").replaceChildren(...files.map(file=>{const row=downloadUI.row(file,state);row.dataset.name=file.name.toLocaleLowerCase();return row}));
  }
  $("fileFilterWrap").hidden=files.length<6 && !$("fileFilter").value;
  applyFilter();
  const deviceKey=JSON.stringify(devices);
  if(force || $("devices").dataset.snapshot!==deviceKey){
    $("devices").dataset.snapshot=deviceKey;
    $("devices").replaceChildren(...devices.map(d=>{
      const {row}=item(d.name,when(d.created),"devices");
      row.append(action("Remove access",async()=>{
        if(!confirm(nowZH()?"撤销「"+d.name+"」的访问权限？":"Remove access for “"+d.name+"”?"))return;
        try{await api("revoke",{id:d.id});await refresh();announce(tr("Access removed."));}catch(e){announce(tr(e.message));}
      }));return row;
    }));
  }
}
async function refresh(){
  if(stopped)return;
  const n=++serial;
  try{
    const unchanged=state && stateTag && online;
    const result=await api("state",undefined,state && stateTag?{"If-None-Match":stateTag}:{});if(n!==serial || stopped)return;
    if(result===null && unchanged)return; // 304: nothing to parse or render.
    const previous=state;
    if(!online && previous)text("notice","");
    state=result||state;online=true;
    if(previous && (previous.role!==state.role || previous.folder!==state.folder)){
      if(previous.role!=="guest"){
        jobs.splice(0).forEach(j=>j.xhr?.abort());renderJobs();
        for(const id of ["devicesDialog","pairDialog"]) if($(id).open)$(id).close();
      }
    }
    if(currentInvite && $("pairDialog").open && (state.devices||[]).some(d=>!currentInvite.devices.includes(d.id))){
      $("pairDialog").close();announce(tr("Device paired."));
    }
    render();
  }catch(e){
    if(n!==serial || stopped)return;online=false;if(state===undefined)state=null;render();
    text("connection",tr("Offline"));if(state)text("notice",tr(e.message));
  }
}
function applyFilter(){
  const q=$("fileFilter").value.trim().toLocaleLowerCase();let shown=0;
  for(const row of $("files").children){row.hidden=!!q && !row.dataset.name.includes(q);if(!row.hidden)shown++}
  $("filesNoMatch").hidden=!q || shown>0;
}
// Progress events can fire hundreds of times a second; draw at most once per frame.
let jobsFrame=0;
function scheduleJobs(){if(!jobsFrame)jobsFrame=requestAnimationFrame(()=>{jobsFrame=0;renderJobs()})}
function renderJobs(){
  if(jobsFrame){cancelAnimationFrame(jobsFrame);jobsFrame=0}
  $("transfersEmpty").hidden=jobs.length>0; document.body.dataset.transferring=String(jobs.some(j=>["queued","sending"].includes(j.status)));
  $("transfersClear").hidden=!jobs.some(j=>j.status==="done");
  $("transfers").replaceChildren(...jobs.slice().reverse().map(j=>{
    const label=j.status==="failed"?tr(j.error):tr(({queued:"Queued",sending:j.percent===100?"Saving to disk…":"Uploading",done:"Saved",cancelled:"Cancelled"})[j.status]);
    const suffix=j.status==="sending" && j.percent<100?" · "+bytes(j.loaded||0)+" / "+bytes(j.size)+" · "+j.percent+"%":j.status==="queued"?" · "+bytes(j.size):"";
    const {row,info}=item(j.savedName||j.name,label+suffix,j.status==="done"?fileKind(j.savedName||j.name):"upload");
    row.dataset.status=j.status;
    if(j.status==="sending"){const progress=node("progress");progress.max=100;progress.value=j.percent;progress.setAttribute("aria-label",j.name);info.append(progress);}
    if(j.status==="failed"||j.status==="cancelled")row.append(action("Retry",()=>{j.status="queued";j.percent=0;j.loaded=0;renderJobs();pump();}));
    if(j.status==="sending")row.append(action("Cancel",()=>{j.xhr?.abort();}));
    return row;
  }));
}
function sendJob(j) {
  return new Promise(resolve=>{
    const x=new XMLHttpRequest();j.xhr=x;x.open("POST","/api/upload?name="+encodeURIComponent(j.name));
    if (hostToken) x.setRequestHeader("Authorization", "Bearer " + hostToken);
    x.setRequestHeader("X-File-Size",String(j.file.size));x.setRequestHeader("X-Transfer-Id",j.id);x.setRequestHeader("Content-Type","application/octet-stream");
    x.upload.onprogress=e=>{if(e.lengthComputable){j.loaded=e.loaded;const p=Math.floor(100*e.loaded/e.total);if(p!==j.percent){j.percent=p;scheduleJobs()}}};
    x.onload=()=>{
      let res={};try{res=JSON.parse(x.responseText)}catch{}
      if(x.status===201 || x.status===200){j.status="done";j.savedName=res.name;j.file=null;announce(tr("Saved")+" · "+j.savedName);}
      else {j.status="failed";j.error=res.error||"File could not be transferred.";announce(tr(j.error));}
      resolve();
    };
    x.onerror=()=>{j.status="failed";j.error="Could not reach the host. Check Stored files before retrying.";announce(tr(j.error));resolve()};
    x.onabort=()=>{j.status="cancelled";resolve()};
    x.send(j.file);
  });
}
async function pump(){
  if(worker)return;worker=true;
  try {
    let j;
    while((j=jobs.find(job=>job.status==="queued"))){
      j.status="sending";renderJobs();
      try{await sendJob(j)}catch{j.status="failed";j.error="File could not be transferred."}
      j.xhr=null;renderJobs();await refresh();
    }
  }finally{worker=false}
}
function addFiles(files) {
  if(!online || !state || state.role==="guest"){announce(tr("Keep the host awake and reconnect to its network."));return}
  for(const f of files){
    const id=Array.from(crypto.getRandomValues(new Uint8Array(16)),v=>v.toString(16).padStart(2,"0")).join("");
    jobs.push({file:f,name:f.name||"pasted-file",size:f.size,id,percent:0,loaded:0,status:"queued"});
  }
  if(files.length)announce(tr("Keep this page open until saving finishes."));
  renderJobs();pump();
}
// Files can be dropped anywhere on the workspace, not only on the drop zone.
let dragDepth=0;
const canStore=()=>online && !stopped && state && state.role!=="guest" && !$("workspace").hidden && !document.querySelector("dialog[open]");
const carriesFiles=e=>e.dataTransfer?.types.includes("Files");
const endDrag=()=>{dragDepth=0;$("dropZone").classList.remove("dragging");document.body.classList.remove("drag-files")};
$("fileInput").onchange=e=>{addFiles(e.target.files);e.target.value=""};
window.addEventListener("dragenter",e=>{if(!carriesFiles(e))return;e.preventDefault();if(canStore()&&++dragDepth===1){$("dropZone").classList.add("dragging");document.body.classList.add("drag-files")}});
window.addEventListener("dragleave",e=>{if(carriesFiles(e)&&dragDepth&&--dragDepth<=0)endDrag()});
window.addEventListener("dragover",e=>{if(!carriesFiles(e))return;e.preventDefault();e.dataTransfer.dropEffect=canStore()?"copy":"none"});
window.addEventListener("drop",e=>{if(!carriesFiles(e))return;e.preventDefault();const ok=canStore();endDrag();if(ok)addFiles(e.dataTransfer.files)});
document.addEventListener("paste",e=>{
  const files=e.clipboardData?.files;
  if(!files?.length || !canStore() || e.target.closest?.("input,textarea,[contenteditable]"))return;
  e.preventDefault();addFiles(files);
});
$("transfersClear").onclick=()=>{
  for(let i=jobs.length-1;i>=0;i--)if(jobs[i].status==="done")jobs.splice(i,1);
  renderJobs();
};
$("fileFilter").addEventListener("input",applyFilter);
$("fileFilter").addEventListener("keydown",e=>{if(e.key==="Escape" && e.target.value){e.target.value="";applyFilter()}});
// Close a modal when its dimmed backdrop is clicked.
for(const dialog of document.querySelectorAll("dialog"))dialog.addEventListener("click",e=>{
  if(e.target!==dialog)return;
  const r=dialog.getBoundingClientRect();
  if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)dialog.close();
});
$("language").onclick=()=>{language=nowZH()?"en":"zh";try{localStorage.setItem("stabbur-language",language)}catch{}applyLanguage()};
$("joinForm").onsubmit=async e=>{
  e.preventDefault();const b=e.submitter||$("joinForm").querySelector("button");b.disabled=true;text("joinError","");
  try{await api("join",{name:$("joinName").value.trim(),code:$("joinCode").value.replace(/\s/g,"")});$("joinCode").value="";await refresh();announce(tr("Device paired."));}
  catch(err){text("joinError",tr(err.message));}finally{b.disabled=false}
};
function tickInvite(){
  if(!currentInvite || !$("pairDialog").open)return;
  const t=Math.max(0,Math.ceil((Date.parse(currentInvite.expiresAt)-Date.now())/1000));
  if(!t){$("inviteQr").replaceChildren();text("inviteCode","—");$("inviteUrl").value="";$("copyInvite").disabled=true;text("inviteNote",tr("Code expired. Create a new code."));return}
  if(currentInvite.error){text("inviteNote",tr(currentInvite.error));return}
  const left=Math.floor(t/60)+":"+String(t%60).padStart(2,"0");
  const message=nowZH()?"仅可使用一次，剩余 "+left:"Single use · Expires in "+left;
  if($("inviteNote").textContent!==message)$("inviteNote").textContent=message;
}
async function renderQR(code,version,address=""){
  const out=await api("local/qr",{code,address});
  if(version!==inviteRequest || !currentInvite || currentInvite.code!==code)return;
  const img=node("img");img.src=out.image;img.alt=nowZH()?"设备配对二维码":"Device pairing QR code";
  $("inviteQr").replaceChildren(img);$("inviteUrl").value=out.url;$("copyInvite").disabled=false;
  const select=$("netChoice");if(select){$("netChoiceWrap").hidden=out.addresses.length<2;select.replaceChildren(...out.addresses.map(a=>new Option(a,a)));select.value=out.address;}
}
async function newInvite(){
  const n=++inviteRequest;currentInvite=null;text("inviteNote",tr("Creating a code…"));text("inviteCode","—");$("inviteUrl").value="";$("inviteQr").replaceChildren();$("copyInvite").disabled=true;$("inviteRefresh").disabled=true;if($("netChoiceWrap"))$("netChoiceWrap").hidden=true;
  try{
    const result=await api("invite",{});if(n!==inviteRequest)return;
    currentInvite={...result,devices:(state.devices||[]).map(d=>d.id)};
    text("inviteCode",result.code.match(/.{1,3}/g).join(" "));
    await renderQR(result.code,n);tickInvite();
  }catch(e){if(n===inviteRequest){if(currentInvite)currentInvite.error=e.message;text("inviteNote",tr(e.message))}}
  finally{if(n===inviteRequest)$("inviteRefresh").disabled=false}
}
$("pairOpen").onclick=()=>{$("pairDialog").showModal();newInvite()};
$("inviteRefresh").onclick=newInvite;
if($("netChoice"))$("netChoice").onchange=async e=>{try{await renderQR(currentInvite.code,inviteRequest,e.target.value)}catch(err){text("inviteNote",tr(err.message))}};
$("pairDialog").addEventListener("close",()=>{inviteRequest++;currentInvite=null;$("inviteQr").replaceChildren();text("inviteCode","");$("inviteUrl").value=""});
$("copyInvite").onclick=async()=>{
  const field=$("inviteUrl");
  try{if(navigator.clipboard)await navigator.clipboard.writeText(field.value);else{field.select();if(!document.execCommand("copy"))throw Error()}announce(tr("Invitation copied."))}
  catch{field.select();announce(tr("Select and copy the invitation link."))}
};
$("devicesOpen").onclick=()=>{$("devicesDialog").showModal();refresh()};
document.querySelectorAll("[data-close]").forEach(b=>b.onclick=()=>$(b.dataset.close).close());
$("logout").onclick=async()=>{if(!confirm(tr("Disconnect and remove this device’s access?")))return;try{await api("logout",{});await refresh()}catch(e){announce(tr(e.message))}};
$("folderChoose").onclick=async()=>{
  const b=$("folderChoose");b.disabled=true;announce(tr("Choose a folder on the host. Paired devices belong to their folder."));
  try{const r=await api("local/folder",{});await refresh();if(r.changed)announce(tr("Shared folder changed."));}
  catch(e){announce(tr(e.message))}finally{b.disabled=false}
};
$("quitHost").onclick=async()=>{
  if(!confirm(tr("Stop the host? Paired devices will lose access until you reopen Stabbur.")))return;
  try{await api("local/quit",{});stopped=true;online=false;serial++;$("devicesDialog").close();announce(tr("Sharing stopped"));render();}
  catch(e){announce(tr(e.message))}
};
addEventListener("beforeunload",e=>{if(downloadUI.busy() || jobs.some(j=>j.status==="sending"||j.status==="queued")){e.preventDefault();e.returnValue=""}});
async function start(){
  const args=new URLSearchParams(location.hash.slice(1));
  if(location.hash)history.replaceState(null,"",location.pathname+location.search);
  applyLanguage();
  const ua=navigator.userAgent;
  $("joinName").value=/Android/.test(ua)?"Android":/iPhone/.test(ua)?"iPhone":/iPad/.test(ua)?"iPad":/Windows/.test(ua)?"Windows":/Mac/.test(ua)?"Mac":"";
  $("joinCode").inputMode="numeric";$("joinCode").maxLength=12;
  if(args.has("join"))$("joinCode").value=args.get("join");
  if (args.has("host")) {
    hostToken = args.get("host");
    try {
      await api("local/signin", {});
    } catch (e) {
      hostToken = "";
      announce(tr(e.message));
    }
    try { sessionStorage.setItem("stabbur-host", hostToken); } catch {}
  }
  await refresh();setInterval(()=>{if(!document.hidden)refresh()},4000);
  setInterval(tickInvite,1000);document.addEventListener("visibilitychange",()=>{if(!document.hidden)refresh()});
  window.addEventListener("online",refresh);window.addEventListener("offline",()=>{online=false;render()});
}
start();
