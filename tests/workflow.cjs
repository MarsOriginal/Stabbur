// Run via TestBrowserWorkflow so all files, pairings and secrets are temporary.
const {chromium, webkit, devices} = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const {createHash} = require("node:crypto");
const digest = bytes => createHash("sha256").update(bytes).digest("hex");

function storedRow(page, name) {
  return page.locator("#files li").filter({has: page.getByText(name, {exact: true})});
}

async function checkDownloads({host, ios, pixel, chrome, pair}) {
  const name = "retry.txt";
  const expected = Buffer.from("synthetic retry");
  const downloads = process.env.STABBUR_TEST_DOWNLOADS;
  const source = path.join(process.env.STABBUR_TEST_STORE, name);
  const revealed = process.env.STABBUR_TEST_REVEALED;
  assert(downloads && revealed);
  const hostRow = storedRow(host, name);
  const iosRow = storedRow(ios, name);
  const pixelRow = storedRow(pixel, name);
  for (const row of [hostRow, iosRow, pixelRow]) await row.waitFor();
  const download = row => row.locator(".download-link");
  const mark = row => row.locator(".download-status");
  const inactive = row => row.locator(".download-status:visible").count().then(count => assert.equal(count, 0));

  // A real destination error must leave the file unmarked. Only the fixture directory is used.
  const held = downloads + "-saved";
  await fs.rename(downloads, held);
  try {
    await fs.writeFile(downloads, "synthetic non-directory");
    const response = host.waitForResponse(res => res.url().endsWith("/api/local/download"));
    await download(hostRow).click();
    assert((await response).status() >= 400);
    await host.waitForFunction(() => !document.querySelector('#files li[aria-busy="true"]'));
    await inactive(hostRow);
  } finally {
    await fs.rm(downloads, {force: true});
    await fs.rename(held, downloads);
  }

  // The existing file forces the host to give our copy a different local name.
  const priorContent = "pre-existing local download";
  await fs.writeFile(path.join(downloads, name), priorContent);
  const completed = host.waitForResponse(res => res.url().endsWith("/api/local/download"));
  await download(hostRow).click();
  const savedResponse = await completed;
  assert.equal(savedResponse.status(), 201);
  const {savedName} = await savedResponse.json();
  assert(savedName && savedName !== name);
  const localCopy = path.join(downloads, savedName);
  assert.deepEqual(await fs.readFile(localCopy), expected);
  assert.equal(await fs.readFile(path.join(downloads, name), "utf8"), priorContent);
  await mark(hostRow).waitFor();
  assert.match(await mark(hostRow).innerText(), /Downloaded/);
  await host.reload();
  await mark(hostRow).waitFor();
  await inactive(iosRow);
  await inactive(pixelRow);
  const revealResponse = host.waitForResponse(res => res.url().endsWith("/api/local/reveal"));
  await hostRow.locator(".reveal-download").click();
  assert.equal((await revealResponse).status(), 200);
  assert.equal(await fs.realpath(await fs.readFile(revealed, "utf8")), await fs.realpath(localCopy));
  console.log("PASS physical host download, destination collision, persisted receipt, exact local reveal, isolated device marks and failed save.");

  const browserPC = await chrome.newContext();
  try {
    await browserPC.addInitScript(() => {
      window.testPickerCancellations = 0;
      Object.defineProperty(window, "showSaveFilePicker", {configurable: true, value: async ({suggestedName}) => {
        if (!window.testAcceptSave) {
          window.testPickerCancellations++;
          throw new DOMException("Test user cancelled", "AbortError");
        }
        const dir = await navigator.storage.getDirectory();
        return dir.getFileHandle(suggestedName, {create: true});
      }});
    });
    const pc = await pair(browserPC, "Test browser PC");
    const pcRow = storedRow(pc, name);
    await download(pcRow).click();
    await pc.waitForFunction(() => window.testPickerCancellations === 1);
    await inactive(pcRow);
    await pc.reload();
    await pcRow.waitFor();
    await inactive(pcRow);
    await pc.evaluate(() => { window.testAcceptSave = true; });
    await download(pcRow).click();
    await mark(pcRow).waitFor();
    const savedText = await pc.evaluate(async fileName => {
      const dir = await navigator.storage.getDirectory();
      const handle = await dir.getFileHandle(fileName);
      return (await handle.getFile()).text();
    }, name);
    assert.equal(savedText, expected.toString());
    assert.equal(await pcRow.locator(".reveal-download:visible").count(), 0);
    await pcRow.locator(".find-download summary").click();
    const hint = pcRow.locator(".find-download .download-help");
    await hint.waitFor();
    assert.match(await hint.innerText(), /folder you chose/i);
  } finally {
    await browserPC.close();
  }

  for (const [page, row, confirmText, status, again] of [
    [ios, iosRow, "标为已下载", "✓ 已下载", "再次下载"],
    [pixel, pixelRow, "Mark as downloaded", "✓ Downloaded", "Download again"],
  ]) {
    await inactive(row);
    const locators = row.locator(".find-download, .download-help, .reveal-download");
    const nativeEvent = page.waitForEvent("download");
    await download(row).click();
    const nativeDownload = await nativeEvent;
    assert.equal(nativeDownload.suggestedFilename(), name);
    assert.deepEqual(await fs.readFile(await nativeDownload.path()), expected);
    const confirm = row.locator(".confirm-download");
    await confirm.waitFor();
    await confirm.scrollIntoViewIfNeeded();
    assert.equal(await confirm.textContent(), confirmText);
    assert.equal(await locators.count(), 0);
    await inactive(row);
    await confirm.click();
    await mark(row).waitFor();
    assert.equal(await mark(row).innerText(), status);
    assert.equal(await download(row).innerText(), again);
    assert.equal(await locators.count(), 0);
    await page.reload();
    await mark(row).waitFor();
    assert.equal(await download(row).innerText(), again);
    assert.equal(await locators.count(), 0);
  }
  console.log("PASS iPhone and Android download, manual marks, Download again and persistence without mobile file-location controls.");

  // A different file at the old local path must never be selected in Explorer.
  const moved = localCopy + ".moved";
  await fs.rename(localCopy, moved);
  await fs.writeFile(localCopy, "unrelated local download");
  await fs.rm(revealed);
  const missing = host.waitForResponse(res => res.url().endsWith("/api/local/reveal"));
  await hostRow.locator(".reveal-download").click();
  assert.equal((await missing).status(), 410);
  await hostRow.locator(".reveal-download").waitFor({state: "hidden"});
  await assert.rejects(fs.stat(revealed), {code: "ENOENT"});

  // Same name and size, different modification time and bytes.
  const originalStat = await fs.stat(source);
  await fs.writeFile(source, Buffer.alloc(expected.length, 97));
  const later = new Date(originalStat.mtimeMs + 60000);
  await fs.utimes(source, later, later);
  for (const [page, row] of [[host, hostRow], [ios, iosRow], [pixel, pixelRow]]) {
    await page.reload();
    await row.waitFor();
    await inactive(row);
    assert.equal(await row.locator(".reveal-download:visible").count(), 0);
  }
  assert.deepEqual(await fs.readFile(moved), expected);
  console.log("PASS replacing the shared file at identical name and size clears old actions and preserves the previously saved copy.");
}

async function run(){
  const chrome=await chromium.launch({executablePath:process.env.STABBUR_CHROME || undefined});
  let safari;
  try{
    safari=await webkit.launch();
    const desktop=await chrome.newContext({viewport:{width:1440,height:960}});
    const host=await desktop.newPage();
    const android=await chrome.newContext(devices["Pixel 7"]);
    const iphone=await safari.newContext(devices["iPhone 13"]);
    const errors=[];
    const observe=p=>p.on("pageerror",err=>errors.push(err.message));
    observe(host);
    await host.goto(process.env.STABBUR_TEST_HOME);await host.locator("#pairOpen").waitFor();
    assert.equal(await host.locator("html").getAttribute("lang"),"en");
    assert.equal(await host.locator(".wordmark").innerText(),"Stabbur");
    const pair=async(ctx,name)=>{
      await host.locator("#pairOpen").click();
      await host.locator("#inviteQr img").waitFor();
      const link=await host.locator("#inviteUrl").inputValue();
      const p=await ctx.newPage();observe(p);await p.goto(link);
      await p.locator("#joinForm").waitFor();
      assert((await p.locator("#joinCode").inputValue()).length===9);
      await p.locator("#joinName").fill(name);
      await p.locator("#joinForm button[type='submit']").click();
      await p.locator("#workspace").waitFor();
      assert(await p.locator("#pairOpen").isHidden());
      await host.waitForFunction(()=>!document.querySelector("#pairDialog").open);
      assert(await p.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth));
      return p;
    };
    const ios=await pair(iphone,"Test iPhone");
    const pixel=await pair(android,"Test Android");
    await ios.locator("#language").click();
    assert.equal(await ios.title(),"文件谷仓 · MossyWare");
    await ios.reload();await ios.locator("#workspace").waitFor();
    assert.equal(await ios.locator(".wordmark").innerText(),"文件谷仓");
    assert.equal(await pixel.locator("html").getAttribute("lang"),"en");
    const first=Buffer.concat([Buffer.from("synthetic iOS video"),Buffer.alloc(8*1024*1024,0xa5)]);
    const second=Buffer.concat([Buffer.from("synthetic Android video"),Buffer.alloc(8*1024*1024,0x3c)]);
    const select=(p,bytes)=>p.locator("#fileInput").setInputFiles({name:"test-录像.mov",mimeType:"video/quicktime",buffer:bytes});
    await Promise.all([select(ios,first),select(pixel,second)]);
    await host.waitForFunction(()=>document.querySelectorAll("#files li").length===2);
    await pixel.waitForFunction(()=>document.querySelectorAll("#files .download-link").length===2);
    const hashes=await Promise.all((await pixel.locator("#files a.download-link").evaluateAll(list=>list.map(a=>a.href))).map(async url=>{
      const res=await android.request.get(url);assert.equal(res.status(),200);return digest(await res.body());
    }));
    assert.deepEqual(hashes.sort(),[digest(first),digest(second)].sort());
    console.log("PASS English default, Chinese persistence, WebKit iPhone and Chromium Android pairing, simultaneous same-name originals and downloaded digests.");
    // Lose the response after the host finishes the write. Retry the same File object.
    let committed=false;
    const dropAck=async route=>{const response=await route.fetch();assert.equal(response.status(),201);committed=true;await route.abort("failed");};
    await pixel.route("**/api/upload?*",dropAck);
    await pixel.locator("#fileInput").setInputFiles({name:"retry.txt",mimeType:"text/plain",buffer:Buffer.from("synthetic retry")});
    await pixel.getByRole("button",{name:"Retry",exact:true}).waitFor();
    assert(committed);await pixel.unroute("**/api/upload?*",dropAck);
    await pixel.getByRole("button",{name:"Retry",exact:true}).click();
    await pixel.waitForFunction(()=>[...document.querySelectorAll("#transfers small")].filter(el=>el.textContent==="Saved").length===2);
    const names=await android.request.get(new URL("/api/state",pixel.url()).href).then(r=>r.json()).then(s=>s.files.map(f=>f.name));
    assert.equal(names.length,3);assert(names.includes("retry.txt"));
    console.log("PASS Lost acknowledgement followed by tapping Retry produces a single saved file.");
    await checkDownloads({host, ios, pixel, chrome, pair});
    await host.locator("#devicesOpen").click();host.once("dialog",d=>d.accept());
    await host.locator("#devices li").filter({hasText:"Test Android"}).getByRole("button").click();
    await pixel.waitForFunction(()=>!document.querySelector("#guest").hidden);
    assert.equal((await android.request.get(new URL("/api/download?name=retry.txt",pixel.url()).href)).status(),401);
    assert.equal((await desktop.cookies()).some(c=>c.name==="stabbur_host"),false);
    await host.locator("#fileInput").setInputFiles({name:"host-note.txt",mimeType:"text/plain",buffer:Buffer.from("host transfer")});
    await storedRow(host,"host-note.txt").waitFor();
    assert.deepEqual(errors,[]);
    console.log("PASS Revocation returns the removed device to pairing and removes download access; no browser script errors.");
  } finally {if(safari)await safari.close();await chrome.close();}
}
run().catch(e=>{
  console.error(String(e.stack || e).replace(/#(?:host|join)=[^\s]+/g,"#[test]"));
  process.exitCode=1;
});
