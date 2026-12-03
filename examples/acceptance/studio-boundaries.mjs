// Exercise browser data handling on disposable synthetic sealed snapshots.
import assert from "node:assert/strict";
import {execFileSync, spawn} from "node:child_process";
import {once} from "node:events";
import {mkdtemp, readFile, writeFile, rm} from "node:fs/promises";
import {tmpdir} from "node:os";
import {join,resolve} from "node:path";
import puppeteer from "puppeteer-core";

const root=await mkdtemp(join(tmpdir(),"booktool-studio-"));
const executable=resolve("build/bibliomatics");
const literal='<img src="https://outside.invalid/x" onerror="globalThis.injected=true"><script>globalThis.injected=true</script>';
const snapshot={schema_version:1,format:"asciidoc",entry:"book.adoc",parser:{name:"synthetic",version:"1"},includes:[],anchors:["first"],inline:[],nodes:[
  {kind:"section",id:"first",title:"Inert fixture",path:"book.adoc",line:1},
  {kind:"paragraph",parent:0,attributes:{prose_source:literal}}
]};
let browser;
async function sealed(run,raw){
  await writeFile(join(root,"snapshot.json"),raw);
  execFileSync(executable,["evidence","run","--root",root,"--plan","plan.json","--run-dir",run],{stdio:"pipe"});
}
async function withPage(run,fn){
  const child=spawn(executable,["serve","--root",root,"--plan","plan.json","--run-dir",run,"--edition","synthetic","--allow","all-read"],{stdio:["ignore","pipe","pipe"]});
  let page;
  try{
    const url=await new Promise((resolve,reject)=>{
      let text="";
      const timer=setTimeout(()=>reject(new Error("Studio startup timed out")),10000);
      child.stdout.on("data",chunk=>{
        text+=chunk;
        const match=text.match(/http:\/\/127\.0\.0\.1:\d+\/#[0-9a-f]{64}/);
        if(match){clearTimeout(timer);resolve(match[0]);}
      });
      child.once("error",e=>{clearTimeout(timer);reject(e)});
      child.once("exit",()=>{clearTimeout(timer);reject(new Error("Studio exited"))});
    });
    page=await browser.newPage();
    const outside=[];
    const origin=new URL(url).origin;
    page.on("request",request=>{if(!request.url().startsWith(origin+"/"))outside.push(request.url())});
    await page.goto(url,{waitUntil:"domcontentloaded"});
    const waitText=(selector,text)=>page.waitForFunction((s,t)=>document.querySelector(s)?.textContent.includes(t),{timeout:30000},selector,text);
    await fn(page,waitText);
    assert.deepEqual(outside,[]);
  }finally{
    if(page)await page.close();
    if(child.exitCode===null&&child.signalCode===null){child.kill();await once(child,"exit");}
  }
}
try{
  await writeFile(join(root,"book.adoc"),"synthetic");
  await writeFile(join(root,"copy.mjs"),'import fs from "node:fs";fs.mkdirSync(process.argv[2]);fs.copyFileSync("snapshot.json",process.argv[2]+"/document.json");');
  await writeFile(join(root,"plan.json"),JSON.stringify({schema_version:1,edition:"synthetic",command:[process.execPath,"copy.mjs","{output}"],inputs:["book.adoc","snapshot.json","copy.mjs"],optional_inputs:[],required_artifacts:["document.json"]}));
  await sealed("valid",JSON.stringify(snapshot));
  browser=await puppeteer.launch({executablePath:process.env.STUDIO_BROWSER,headless:true,args:["--no-sandbox","--disable-dev-shm-usage"]});
  const receipt=await readFile(join(root,"valid","receipt.json"));
  await withPage("valid",async(page,waitText)=>{
    await waitText("#status","Evidence: current");
    await page.click('nav button[data-view="sections"]');
    await waitText("#results","Inert fixture");
    await page.click("#results article button");
    await waitText("#results",literal);
    assert.equal(await page.$("#results script"),null);
    assert.equal(await page.$("#results img"),null);
    assert.equal(await page.evaluate(()=>globalThis.injected),undefined);
  });
  assert.deepEqual(await readFile(join(root,"valid","receipt.json")),receipt);
  await withPage("missing",async(page,waitText)=>{
    await waitText("#notice","Result: incomplete");
    assert.equal(await page.$("#results article"),null);
  });
  await sealed("malformed","{}");
  await withPage("malformed",async(page,waitText)=>{
    await waitText("#status","Inspection unavailable");
    assert.equal(await page.$("#results article"),null);
  });
  // Larger synthetic visual fixture; derive the concept report with the
  // real CLI, then bind the three fixed reports to one disposable receipt.
  const registry={
    values:[],types:["values"],variables:["values"],functions:["types","variables"],
    scope:["variables"],interfaces:["types"],closures:["functions","scope"],
    callbacks:["closures"],composition:["functions","interfaces"],
    factories:["closures","composition"],concurrency:["functions"],
    cancellation:["concurrency","callbacks"]
  };
  const keys=Object.keys(registry);
  const rich={schema_version:1,format:"asciidoc",entry:"book.adoc",parser:{name:"synthetic",version:"1"},includes:[],anchors:[...keys].sort(),inline:[],nodes:keys.map(id=>({kind:"section",id,title:id,path:"book.adoc",attributes:{"booktool-defines":id}}))};
  const declarations=Object.fromEntries(keys.map(id=>[id,{defined_at:id,requires:registry[id],term:id}]));
  await writeFile(join(root,"snapshot.json"),JSON.stringify(rich));
  await writeFile(join(root,"concept-registry.json"),JSON.stringify(declarations));
  execFileSync(executable,["concepts","--document",join(root,"snapshot.json"),"--registry",join(root,"concept-registry.json"),"--report",join(root,"concepts.json"),"--release"],{stdio:"pipe"});
  await writeFile(join(root,"dependency-graph.json"),JSON.stringify({schema_version:1,entries:[{entry:"book.adoc",required:["book.adoc"],missing_optional:[]}],global_dependencies:[],global_prefixes:[]}));
  await writeFile(join(root,"copy.mjs"),'import fs from "node:fs";const out=process.argv[2];fs.mkdirSync(out);for(const [src,dst] of [["snapshot.json","document.json"],["concepts.json","concepts.json"],["dependency-graph.json","dependency-graph.json"]])fs.copyFileSync(src,out+"/"+dst);');
  await writeFile(join(root,"plan.json"),JSON.stringify({schema_version:1,edition:"synthetic",command:[process.execPath,"copy.mjs","{output}"],inputs:["book.adoc","snapshot.json","concept-registry.json","concepts.json","dependency-graph.json","copy.mjs"],optional_inputs:[],required_artifacts:["document.json","concepts.json","dependency-graph.json"]}));
  await sealed("atlas-rich",JSON.stringify(rich));
  await withPage("atlas-rich",async(page,waitText)=>{
    await page.setViewport({width:1440,height:1000});
    await waitText("#status","Evidence: current");
    await page.click('nav button[data-view="knowledge-overview"]');
    await waitText("#results","Recorded knowledge graph");
    async function click(label){
      await page.waitForFunction(l=>Array.from(document.querySelectorAll("#results button")).some(b=>b.textContent===l&&!b.disabled),{},label);
      await page.evaluate(l=>Array.from(document.querySelectorAll("#results button")).find(b=>b.textContent===l).click(),label);
    }
    await click("Open Knowledge Atlas");
    await page.waitForSelector(".atlas-node");
    assert.equal(await page.evaluate(()=>document.querySelectorAll(".atlas-node").length),12);
    await page.select("#atlas-select","closures");
    await page.select("#atlas-mode","upstream");
    await click("Presentation mode");
    await page.screenshot({path:"build/studio-atlas-rich.png"});
    await click("Exit presentation");
    await click("Constellation");
    await page.waitForSelector(".atlas-constellation .atlas-node");
    await page.select("#atlas-mode","all");
    await click("Presentation mode");
    await page.screenshot({path:"build/studio-constellation-rich.png"});
    await click("Exit presentation");
    await click("Teaching order");
    await page.waitForSelector(".atlas-teaching .atlas-teaching-route");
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
    }),"Rich teaching-order arrows must not cross labels");
    await click("Presentation mode");
    await page.screenshot({path:"build/studio-teaching-rich.png"});
    await click("Exit presentation");
    await writeFile(join(root,"book.adoc"),"changed after visual inspection");
    await click("Export SVG");
    await waitText("#notice","Export refused");
    assert.equal(await page.$(".atlas-svg"),null);

  });
  console.log("Studio browser: literal markup, incomplete and malformed snapshots passed");
}finally{
  if(browser)await browser.close();
  await rm(root,{recursive:true,force:true});
}
