// Browser acceptance only. The Studio executable has no Node dependency.
import assert from "node:assert/strict";
import {spawn} from "node:child_process";
import {once} from "node:events";
import {readFile, writeFile, mkdir, rm} from "node:fs/promises";
import {resolve} from "node:path";
import {setTimeout as delay} from "node:timers/promises";
import puppeteer from "puppeteer-core";

const browserPath = process.env.STUDIO_BROWSER;
assert(browserPath, "STUDIO_BROWSER must identify the installed Chrome executable");
const child = spawn("build/bibliomatics", [
  "serve", "--root", ".", "--plan", "examples/acceptance/evidence-plan.json",
  "--run-dir", "build/acceptance", "--edition", "light-dark-repeat", "--allow", "all-read"
], {stdio:["ignore","pipe","pipe"]});
let browser;
let source;
let pdf;
const pdfPath = "build/acceptance/artifacts/light/book.pdf";
const sourcePath = "examples/acceptance/chapters/values.adoc";
try {
  const url = await new Promise((resolve,reject) => {
    let data="";
    const timer=setTimeout(()=>reject(new Error("Studio did not start")),10000);
    child.stdout.on("data",chunk=>{
      data+=chunk.toString();
      const match=data.match(/http:\/\/127\.0\.0\.1:\d+\/#[0-9a-f]{64}/);
      if(match){clearTimeout(timer);resolve(match[0]);}
    });
    child.once("error",e=>{clearTimeout(timer);reject(e);});
    child.once("exit",()=>{clearTimeout(timer);reject(new Error("Studio exited before launch"));});
  });
  const origin=new URL(url).origin;
  browser=await puppeteer.launch({executablePath:browserPath,headless:true,args:["--no-sandbox","--disable-dev-shm-usage"]});
  const page=await browser.newPage();
  await page.setViewport({width:1280,height:900});
  const errors=[];
  const external=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("request",r=>{if(!r.url().startsWith(origin+"/")&&!r.url().startsWith("data:image/png;base64,")&&!r.url().startsWith("data:image/svg+xml;charset=utf-8,")&&!r.url().startsWith("blob:"+origin+"/"))external.push(r.url());});
  await page.goto(url,{waitUntil:"domcontentloaded"});
  const waitText=(selector,text)=>page.waitForFunction((s,t)=>document.querySelector(s)?.textContent.includes(t),{timeout:45000},selector,text);
  async function select(view, expected) {
    await page.click('nav button[data-view="'+view+'"]');
    await waitText("#status","Evidence: current");
    await waitText("#results",expected);
  }
  await waitText("#results","book.adoc");
  assert.equal(await page.evaluate(()=>location.hash),"");
  assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
  await page.screenshot({path:"build/studio-overview.png"});
  await page.focus(".skip");
  await page.keyboard.press("Enter");
  assert.equal(await page.evaluate(()=>document.activeElement.id),"main");
  await select("sections","Working with Errors");
  await page.select("#page-size","1");
  await waitText("#page-number","Page 1");
  assert.equal(await page.evaluate(()=>document.querySelectorAll("#results article").length),1);
  await page.click("#next");
  await waitText("#page-number","Page 2");
  await waitText("#results","error-values");
  await page.click("#previous");
  await waitText("#page-number","Page 1");
  await waitText("#results","Working with Errors");
  await page.select("#page-size","50");
  await waitText("#results","wrapping");
  for(const anchor of ["error-values","wrapping"]){
    await page.waitForFunction(a=>Array.from(document.querySelectorAll("#results article")).some(e=>e.textContent.includes(a)),{},anchor);
    await page.evaluate(a=>Array.from(document.querySelectorAll("#results article")).find(e=>e.textContent.includes(a)).querySelector("button").click(),anchor);
    await waitText("#view-title","Section preview");
    await waitText("#status","Evidence: current");
    await page.waitForSelector("#results pre");
    if(anchor==="error-values")await waitText("#results","errors.New");
    await page.click("#back");
    await waitText("#view-title","Manuscript");
    await waitText("#results","Working with Errors");
  }
  await select("concepts","wrapping");
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results article")).find(e=>e.textContent.includes("wrapping")&&e.querySelector("button")).querySelector("button").click());
  await waitText("#view-title","Concept relationships");
  await waitText("#results","error-value");
  await page.waitForSelector(".edge-node button");
  await page.screenshot({path:"build/studio-concepts.png"});
  await page.click(".edge-node button");
  await waitText("#view-title","Concepts");
  await waitText("#results","error-value");
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results button")).find(e=>e.textContent==="Locate definition").click());
  await waitText("#view-title","Section reference");
  await waitText("#results","Resolved section");
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results button")).find(e=>e.textContent==="Open resolved section").click());
  await waitText("#view-title","Section preview");
  await waitText("#results","errors.New");
  await select("knowledge-overview","Recorded knowledge graph");
  const graphClick=async label=>{
    await page.waitForFunction(l=>Array.from(document.querySelectorAll("#results button")).some(b=>b.textContent===l&&!b.disabled),{},label);
    await page.evaluate(l=>Array.from(document.querySelectorAll("#results button")).find(b=>b.textContent===l).click(),label);
    await waitText("#status","Evidence: current");
  };
  await graphClick("Open Knowledge Atlas");
  await waitText("#view-title","Knowledge Atlas");
  await page.waitForSelector(".atlas-svg .atlas-node");
  assert.equal(await page.evaluate(()=>document.querySelectorAll(".atlas-svg .atlas-node").length),2);
  await page.screenshot({path:"build/studio-atlas.png"});
  await graphClick("Paper theme");
  await page.waitForSelector(".atlas-paper");
  await page.screenshot({path:"build/studio-atlas-paper.png"});
  const downloadDir=resolve("build/studio-exports");
  await rm(downloadDir,{recursive:true,force:true});
  await mkdir(downloadDir,{recursive:true});
  const client=await page.createCDPSession();
  await client.send("Page.setDownloadBehavior",{behavior:"allow",downloadPath:downloadDir});
  async function downloaded(name){
    for(let i=0;i<100;i++){
      try{
        const bytes=await readFile(resolve(downloadDir,name));
        const complete=name.endsWith(".png")
          ? bytes.length>=24&&bytes.subarray(-12).toString("hex")==="0000000049454e44ae426082"
          : name.endsWith(".svg")&&bytes.toString().trimEnd().endsWith("</svg>");
        if(complete)return bytes;
      }catch(e){if(e.code!=="ENOENT")throw e;}
      await delay(100);
    }
    throw new Error("Missing or incomplete export: "+name);
  }
  await graphClick("Export SVG");
  await waitText(".atlas-export-notice","SVG prepared");
  const exported=await downloaded("bibliomatics-atlas-paper.svg");
  assert(exported.toString().includes("recorded knowledge graph"));
  assert(exported.toString().includes("not release approval"));
  assert(exported.toString().includes("receipt_sha256"));
  assert(!/<(?:script|foreignObject|image|a)(?:\s|>)/i.test(exported.toString()));
  assert(!exported.toString().includes(url.slice(-64)));
  await graphClick("Export PNG");
  await waitText(".atlas-export-notice","PNG prepared");
  const raster=await downloaded("bibliomatics-atlas-paper.png");
  assert.equal(raster.subarray(0,8).toString("hex"),"89504e470d0a1a0a");
  assert(raster.readUInt32BE(16)>=960&&raster.readUInt32BE(16)<=4096);
  assert(raster.readUInt32BE(20)>0&&raster.readUInt32BE(20)<=4096);

  await graphClick("Presentation mode");
  await page.waitForSelector("body.atlas-presentation");
  await graphClick("Exit presentation");
  assert(await page.evaluate(s=>{const n=document.querySelector(s);n.focus();return document.activeElement===n;},'.atlas-node[aria-label="Select concept error-value"]'));
  await page.keyboard.press("Enter");
  await waitText(".atlas-selection-summary","1 dependents");
  await page.select("#atlas-mode","downstream");
  await page.waitForSelector(".atlas-downstream-edge");
  await page.type("#atlas-search","wrap");
  assert(await page.evaluate(()=>Array.from(document.querySelectorAll("#atlas-select option")).some(o=>o.value==="wrapping")));
  await page.select("#atlas-zoom","175");
  await page.waitForSelector(".atlas-zoom-175");
  await page.select("#atlas-zoom","fit");
  await graphClick("Constellation");
  await page.waitForSelector(".atlas-constellation .atlas-node");
  assert.equal(await page.evaluate(()=>document.querySelectorAll(".atlas-constellation .atlas-node").length),2);
  await page.screenshot({path:"build/studio-constellation.png"});
  assert(await page.evaluate(s=>{const n=document.querySelector(s);n.focus();return document.activeElement===n;},'.atlas-constellation [aria-label="Focus concept wrapping"]'));
  await page.keyboard.press("Enter");
  await waitText(".atlas-selection-summary","wrapping · 1 prerequisites");
  await graphClick("Layered atlas");
  await graphClick("Teaching order");
  await page.waitForSelector(".atlas-teaching .atlas-node");
  await waitText(".atlas-teaching","0 not earlier");
  assert(await page.evaluate(()=>{const p=document.querySelector(".atlas-teaching .atlas-direct-route");return !!p&&p.getTotalLength()<=60;}),"Neighboring definitions should use a short direct arrow");
  assert(await page.evaluate(()=>{
    // Sample the entire drawn path in SVG user coordinates. Neither
    // relationship lines nor their arrow tips may enter text bounds.
    const paths=[...document.querySelectorAll(".atlas-teaching .atlas-teaching-route")];
    const boxes=[...document.querySelectorAll(".atlas-teaching text")].map(n=>n.getBBox());
    return paths.length>0&&paths.every(path=>{
      const length=path.getTotalLength();
      for(let i=0;i<=Math.ceil(length/2);i++){
        const p=path.getPointAtLength(Math.min(length,i*2));
        if(boxes.some(b=>p.x>=b.x-2&&p.x<=b.x+b.width+2&&p.y>=b.y-2&&p.y<=b.y+b.height+2))return false;
      }
      return true;
    });
  }),"Teaching-order arrows must not cross labels");
  await page.screenshot({path:"build/studio-teaching.png"});
  await graphClick("Export SVG");
  await waitText(".atlas-export-notice","SVG prepared");
  assert((await downloaded("bibliomatics-teaching-paper.svg")).toString().includes("not earlier"));
  await graphClick("Export PNG");
  await waitText(".atlas-export-notice","PNG prepared");
  assert.equal((await downloaded("bibliomatics-teaching-paper.png")).subarray(0,8).toString("hex"),"89504e470d0a1a0a");

  await graphClick("Layered map");
  assert.equal(await page.$(".atlas-constellation"),null);
  await graphClick("Inspect selected concept");
  await waitText("#view-title","Graph neighborhood");
  await waitText("#results","prerequisite_of");
  await graphClick("Graph overview");
  await graphClick("Browse graph nodes");
  await waitText("#view-title","Graph nodes");
  await waitText("#results","Node labels 1–10");
  await graphClick("Next graph nodes");
  await waitText("#results","Node labels 11–20");
  await graphClick("Previous graph nodes");
  await waitText("#results","Node labels 1–10");
  // Canonical order can place the concept after snapshot-local block labels.
  for(let i=0;i<4;i++){
    if(await page.evaluate(()=>Array.from(document.querySelectorAll("#results button")).some(b=>b.textContent==="Explore concept · error-value")))break;
    await graphClick("Next graph nodes");
  }
  await graphClick("Explore concept · error-value");
  await waitText("#view-title","Graph neighborhood");
  await waitText("#results","prerequisite_of");
  await graphClick("Walk outgoing");
  await waitText("#results","prerequisite_of");
  await page.type("#graph-predicate","prerequisite_of");
  await graphClick("Apply relationship filter");
  await waitText("#results","prerequisite_of");
  await page.waitForSelector(".graph-relationship");
  await page.screenshot({path:"build/studio-knowledge.png"});
  await page.setViewport({width:390,height:844});
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  await page.setViewport({width:1280,height:900});
  source=await readFile(sourcePath);
  await writeFile(sourcePath,Buffer.concat([source,Buffer.from("\nChanged during graph inspection.\n")]));
  await page.click("#refresh");
  await waitText("#status","Evidence: stale");
  assert.equal(await page.$(".graph-relationship"),null);
  assert(!await page.$eval("#results",e=>e.textContent.includes("prerequisite_of")));
  await writeFile(sourcePath,source);
  source=undefined;
  await select("coverage","unplanned");
  await page.select("#filter-choice","unplanned");
  await page.click("#filter-form button");
  await waitText("#status","Evidence: current");
  await waitText("#results","unplanned");
  await page.screenshot({path:"build/studio-coverage.png"});
  const coverage=JSON.parse(await readFile("build/acceptance/artifacts/coverage.json","utf8"));
  const declaration=coverage.rows.find(row=>row.section);
  assert(declaration,"fixture must contain a documented declaration");
  await page.click('nav button[data-view="coverage-search"]');
  await page.type("#filter",declaration.id);
  await page.click("#filter-form button");
  await waitText("#results",declaration.id);
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results button")).find(e=>e.textContent==="Locate documented section").click());
  await waitText("#results","Resolved section");
  await select("dependency-edges","book.adoc");
  await waitText("#results","depends on");
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results button")).find(e=>e.textContent==="Affected entries").click());
  await waitText("#results","book.adoc");
  await page.screenshot({path:"build/studio-impact.png"});
  await page.setViewport({width:390,height:844});
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  await page.setViewport({width:1280,height:900});
  const diagnostics=JSON.parse(await readFile("build/acceptance/artifacts/diagnostics.json","utf8"));
  await select("diagnostics",diagnostics.diagnostics.length?diagnostics.diagnostics[0].rule:"No matching recorded rows.");
  // Registry entries render as individual fields, not raw JSON (#27).
  await select("editorial-registry","errors-is-chain");
  await waitText("#results","wrapping-as-example");
  assert(!await page.$eval("#results",e=>e.textContent.includes('{"id"')));
  await waitText("#results","Locate section");
  // ED6: cross-references and section readiness from the shared services.
  await select("references","Resolved targets");
  await waitText("#results","wrapping");
  await waitText("#results","error-values");
  assert(!await page.$eval("#results",e=>e.textContent.includes('{"')));
  await select("section-readiness","Recorded facts per section");
  await waitText("#results","errors.Is");
  await waitText("#results","Book-level facts");
  await waitText("#results","Recorded reviews (not acceptance or approval)");
  await waitText("#results","technical fresh (wrapping-technical-1)");
  assert(!await page.$eval("#results",e=>e.textContent.includes('{"')));
  // The open note finding is recorded but never a release blocker.
  assert(!await page.$eval("#results",e=>e.textContent.includes("finding wrapping-as-example")));
  // Open the declaration behind the wrapping section's errors.Is blocker.
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results .blockers li")).find(li=>li.textContent.includes("errors.Is")).querySelector("button").click());
  await waitText("#view-title","Find API declaration");
  // Back is ignored while a query is loading; wait for the declaration result.
  await waitText("#status","Evidence: current");
  await waitText("#results","errors.Is");
  await page.click("#back");
  await waitText("#view-title","Section readiness");
  await waitText("#results","Book-level facts");
  await select("pdf-index","Wrapping");
  await waitText("#results","Expected printed labels");
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results button")).find(e=>e.textContent.startsWith("Preview target page")).click());
  await waitText("#view-title","Raster page preview");
  await page.waitForFunction(()=>{const images=Array.from(document.querySelectorAll("#results img"));return images.length===1&&images[0].complete&&images[0].naturalWidth>0});
  await page.click("#back");
  await waitText("#results","Wrapping");
  await page.select("#filter-choice","dark");
  await page.click("#filter-form button");
  await waitText("#results","Wrapping");
  await select("pdf-destinations","error-values");
  await select("pdf-comparison","Physical page 8");
  await page.waitForSelector(".edition-pair");
  await page.evaluate(()=>Array.from(document.querySelectorAll("#results button")).find(e=>e.textContent==="Preview both editions").click());
  await waitText("#view-title","Raster page preview");
  await page.waitForFunction(()=>{const images=Array.from(document.querySelectorAll("#results img"));return images.length===2&&images.every(i=>i.complete&&i.naturalWidth>0)});
  await page.screenshot({path:"build/studio-editions.png"});
  pdf=await readFile(pdfPath);
  await writeFile(pdfPath,Buffer.concat([pdf,Buffer.from("\\nChanged during Studio acceptance.\\n")]));
  await page.click("#refresh");
  await waitText("#status","Evidence: stale");
  assert.equal(await page.$(".edition-pair"),null);
  assert.equal(await page.$("#results img"),null);
  await writeFile(pdfPath,pdf);
  pdf=undefined;
  await select("readiness","Manual review required");
  await page.screenshot({path:"build/studio-readiness.png"});
  await select("sections","Working with Errors");
  source=await readFile(sourcePath);
  await writeFile(sourcePath,Buffer.concat([source,Buffer.from("\nChanged during Studio acceptance.\n")]));
  await page.click("#refresh");
  await waitText("#status","Evidence: stale");
  assert.equal(await page.$("#results article"),null);
  assert(!await page.$eval("#results",e=>e.textContent.includes("Working with Errors")));
  assert.deepEqual(errors,[]);
  assert.deepEqual(external,[]);
  console.log("Studio browser: overview, two sections, concepts, coverage, diagnostics, readiness and stale withholding passed");
} finally {
  if(source)await writeFile(sourcePath,source);
  if(pdf)await writeFile(pdfPath,pdf);
  if(browser)await browser.close();
  if(child.exitCode===null){
    child.kill();
    await once(child,"exit");
  }
}
