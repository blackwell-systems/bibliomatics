// Actual opt-in launcher, browser and disposable restricted Docker owner.
import assert from "node:assert/strict";
import {execFileSync,spawn} from "node:child_process";
import {once} from "node:events";
import {mkdtemp,writeFile,mkdir,rm} from "node:fs/promises";
import {join,resolve} from "node:path";
import {tmpdir} from "node:os";
import {setTimeout as delay} from "node:timers/promises";
import puppeteer from "puppeteer-core";

const executable=resolve("build/bibliomatics");
const image=process.env.BOOKTOOL_ISOLATED_PARSER_IMAGE;
const chrome=process.env.STUDIO_BROWSER;
assert(image&&chrome,"Reviewed parser image and browser required");
const temp=await mkdtemp(join(tmpdir(),"bibliomatics-studio-jobs-"));
const root=join(temp,"book"),store=join(temp,"jobs"),binding=join(temp,"binding.json");
let child,browser,exit;
try{
  await mkdir(root);
  await writeFile(join(root,"book.adoc"),"= Studio job fixture\n\nA disposable parser job.\n");
  await writeFile(join(root,"plan.json"),JSON.stringify({schema_version:1,edition:"light",command:["unused","{output}"],inputs:["book.adoc"],optional_inputs:[],required_artifacts:["document.json"]}));
  await writeFile(binding,JSON.stringify({schema_version:1,store,image_id:image,entry:"book.adoc",inputs:["book.adoc"]}),{mode:0o600});
  const args=["--root",root,"--store",store,"--image-id",image,"--entry","book.adoc","--input","book.adoc","--allow","parse"];
  execFileSync(executable,["jobs","init",...args],{stdio:"pipe"});
  child=spawn(executable,["serve","--root",root,"--plan","plan.json","--run-dir","run","--edition","light","--allow","all-read","--job-binding",binding,"--allow-jobs","supervise"],{stdio:["ignore","pipe","pipe"]});
  exit=once(child,"exit");
  const {url,credential}=await new Promise((resolve,reject)=>{
    let stdout="";
    const timer=setTimeout(()=>reject(new Error("Authorized Studio did not launch")),15000);
    child.stdout.on("data",chunk=>{
      stdout+=chunk.toString();
      const url=stdout.match(/http:\/\/127\.0\.0\.1:\d+\/#[0-9a-f]{64}/)?.[0];
      const credential=stdout.match(/Private job credential[^\n]*\n([0-9a-f]{64})\n/)?.[1];
      if(url&&credential){clearTimeout(timer);resolve({url,credential});}
    });
    child.once("error",e=>{clearTimeout(timer);reject(e);});
    child.once("exit",()=>{clearTimeout(timer);reject(new Error("Authorized Studio exited"));});
  });
  assert.notEqual(new URL(url).hash.slice(1),credential);
  browser=await puppeteer.launch({executablePath:chrome,headless:true,args:["--no-sandbox","--disable-dev-shm-usage"]});
  const page=await browser.newPage();
  await page.setViewport({width:1280,height:900});
  const errors=[],external=[];
  const origin=new URL(url).origin;
  page.on("pageerror",e=>errors.push(e.message));
  page.on("request",r=>{if(!r.url().startsWith(origin+"/"))external.push(r.url());});
  await page.goto(url,{waitUntil:"domcontentloaded"});
  const waitText=(selector,value)=>page.waitForFunction((s,v)=>document.querySelector(s)?.textContent.includes(v),{timeout:30000},selector,value);
  const click=async label=>{
    await page.waitForFunction(l=>[...document.querySelectorAll("#results button")].some(b=>b.textContent===l&&!b.disabled),{},label);
    await page.evaluate(l=>[...document.querySelectorAll("#results button")].find(b=>b.textContent===l).click(),label);
  };
  await page.waitForFunction(()=>!document.querySelector("#refresh").disabled);
  // Ordinary inspection credential cannot authorize even job list.
  const denied=await page.evaluate(async token=>(await fetch("/api/jobs",{method:"POST",headers:{"Content-Type":"application/json","Authorization":"Bearer "+token},body:'{"action":"list"}'})).status,new URL(url).hash.slice(1));
  assert.equal(denied,403);
  await page.click('nav button[data-view="jobs"]');
  await waitText("#results","Connect an authorized job owner");
  await page.type("#job-token",credential);
  await click("Connect");
  await waitText("#results","No durable jobs recorded");
  assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
  await click("Prepare parser job");
  await waitText("#results","Durable retry key");
  await waitText("#notice","Prepared only");
  assert(await page.evaluate(()=>document.querySelector("#results").textContent.includes("No durable jobs recorded")));
  await click("Submit prepared job");
  await waitText("#notice","Admitted durable job");
  for(let i=0;i<60;i++){
    if(await page.evaluate(()=>document.querySelector("#results").textContent.includes("refresh_snapshot · succeeded")))break;
    await delay(250);
    await page.waitForFunction(()=>!document.querySelector("#refresh").disabled);
    await page.click("#refresh");
    await page.waitForFunction(()=>!document.querySelector("#refresh").disabled);
  }
  await waitText("#results","refresh_snapshot · succeeded");
  await click("Inspect parser receipt");
  await waitText(".job-receipt","controlled-parser-only");
  await waitText(".job-receipt","current");
  await page.screenshot({path:"build/studio-jobs.png"});
  assert(!await page.evaluate(secret=>document.body.textContent.includes(secret),credential));
  await writeFile(join(root,"book.adoc"),"= Changed after parser run\n");
  await click("Inspect parser receipt");
  await waitText(".job-receipt","stale");
  assert(!await page.evaluate(()=>document.querySelector(".job-receipt").textContent.includes("Document SHA-256")));
  assert.deepEqual(errors,[]);
  assert.deepEqual(external,[]);
  await browser.close();browser=undefined;
  child.kill("SIGINT");
  const [code]=await exit;
  assert.equal(code,0);
  child=undefined;
  const list=JSON.parse(execFileSync(executable,["jobs","list",...args],{encoding:"utf8"}));
  assert.equal(list.jobs.length,1);
  assert.equal(list.jobs[0].state,"succeeded");
  assert.equal(list.quarantined,false);
  console.log("Studio jobs: separate credentials, prepared admission, real parser receipt, stale withholding and owner shutdown verified");
}finally{
  if(browser)await browser.close();
  if(child&&child.exitCode===null){
    child.kill("SIGINT");
    await exit;
  }
  await rm(temp,{recursive:true,force:true});
}
