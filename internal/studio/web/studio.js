"use strict";
(() => {
  const $ = id => document.getElementById(id);
  const token = location.hash.slice(1);
  history.replaceState(null, "", "/");
  let jobToken="", pendingJob=null, jobMessage="";
  const state = {operation:"overview", request:{operation:"overview"}, next:"", busy:false, pages:[], history:[]};
  const titles = {jobs:"Job supervision",overview:"Overview",sections:"Manuscript",section:"Section preview","section-reference":"Section reference",search:"Search",diagnostics:"Diagnostics",concepts:"Concepts","concept-edges":"Concept relationships","concept-layers":"Concept layers","concept-findings":"Concept findings",coverage:"API coverage","coverage-search":"Find API declaration","dependency-edges":"Dependency relationships",editorial:"Editorial diagnostics",dependencies:"Dependencies","dependency-impact":"Dependency impact","editorial-registry":"Editorial registry",quality:"Quality",readiness:"Release readiness","pdf-index":"Print index","pdf-destinations":"PDF destinations","pdf-comparison":"Edition comparison","pdf-preview":"Raster page preview",evidence:"Evidence","knowledge-overview":"Knowledge graph","knowledge-atlas":"Knowledge Atlas","knowledge-nodes":"Graph nodes","knowledge-neighborhood":"Graph neighborhood","knowledge-impact":"Graph file impact",references:"Cross-references","section-readiness":"Section readiness"};
  const filters = {search:"Literal search",diagnostics:"Disposition (blocking, warning, baseline)",concepts:"Concept ID",coverage:"Coverage status","coverage-search":"Declaration ID, name or signature","dependency-edges":"Exact entry or input label",editorial:"Rule (claims, findings)",dependencies:"State (required, missing_optional)","editorial-registry":"Registry (claims, findings)","dependency-impact":"Relative dependency label","concept-edges":"Concept ID","pdf-index":"Edition","pdf-destinations":"Edition",references:"Exact target ID","section-readiness":"Exact section anchor"};
  function element(tag,text,cls) {
    const e=document.createElement(tag);
    if(text!==undefined)e.textContent=String(text);
    if(cls)e.className=cls;
    return e;
  }
  // Presentation only: recorded keys and values stay unchanged in the data.
  const acronyms={api:"API",id:"ID",pdf:"PDF",png:"PNG",sha256:"SHA-256",svg:"SVG",url:"URL"};
  function label(key) {
    if(!/^[a-z0-9_]+$/.test(key))return key;
    const text=key.split("_").filter(Boolean).map(w=>acronyms[w]||w).join(" ");
    return text.charAt(0).toUpperCase()+text.slice(1);
  }
  function display(value) {
    if(typeof value==="boolean")return value?"Yes":"No";
    if(Array.isArray(value))return value.every(v=>v===null||["string","number","boolean"].includes(typeof v))?(value.length?value.join(", "):"None"):JSON.stringify(value);
    if(value&&typeof value==="object"){
      const keys=Object.keys(value);
      if(keys.length===2&&typeof value.name==="string"&&typeof value.version==="string")return value.name+" "+value.version;
      return JSON.stringify(value);
    }
    return String(value);
  }
  const statusKeys=new Set(["status","state","resolution","disposition","severity","class","outcome","result","owner_state","acceptance","reviews"]);
  const tones={
    // "recorded" and "verified" are author-recorded registry states, not review or approval: keep them neutral.
    good:["pass","passed","current","resolved","complete","reported-complete","succeeded","present","located"],
    bad:["fail","failed","stale","blocking","invalid","missing","missing_required","unresolved","ambiguous","must-fix","error","rejected","inconsistent"],
    warn:["incomplete","not-run","pending","warning","unplanned","planned","drafted","baseline","should-fix","open","unavailable","not-configured","policy-off","outside-section","missing_optional","undeclared","unknown","not-reviewed"]
  };
  function tone(key,value) {
    if(typeof value==="boolean")return /passed$/.test(key)?(value?"good":"bad"):"neutral";
    if(!statusKeys.has(key)||typeof value!=="string")return "";
    // Finding statuses resolved/accepted are author-recorded, not review, and
    // a fresh recorded review is not approval: both stay neutral.
    if(key==="status"&&(value==="resolved"||value==="accepted"))return "neutral";
    for(const [name,values] of Object.entries(tones))if(values.includes(value))return name;
    return "neutral";
  }
  function chip(text,kind) {
    const c=element("span",text,"chip");c.dataset.tone=kind;return c;
  }
  const wideKeys=new Set(["detail","notice","message","signature","description","definition","claim","evidence","text","resolution","verified_against"]);
  function info(parent,key,value) {
    let list=parent.querySelector(":scope > dl.fields");
    if(!list){list=element("dl",undefined,"fields");parent.append(list);}
    const field=element("div",undefined,"field"),text=display(value),kind=tone(key,value),dd=element("dd");
    field.dataset.field=key;
    if(text.length>30||wideKeys.has(key)||(value&&typeof value==="object"&&!Array.isArray(value)))field.classList.add("wide");
    if(/^[0-9a-f]{16,}$/.test(text))dd.classList.add("mono");
    if(kind)dd.append(chip(text,kind));else dd.textContent=text;
    field.append(element("dt",label(key)),dd);
    list.append(field);
  }
  function record(title,fields) {
    const item=element("article",undefined,"record");
    item.append(element("h3",title));
    for(const [k,v] of Object.entries(fields))if(v!==null&&v!==undefined&&v!=="")info(item,k,v);
    return item;
  }
  function setStatus(text,state) {
    $("status").textContent=text;
    $("status").dataset.state=state;
  }
  const choices = {"pdf-index":["light","dark"],"pdf-destinations":["light","dark"],diagnostics:["blocking","warning","baseline"],coverage:["unplanned","planned","drafted","reviewed","complete","excluded","invalid"],dependencies:["required","missing_optional"],editorial:["claims","findings"],"editorial-registry":["claims","findings"]};
  const pageable = new Set(["references","section-readiness","sections","section","search","diagnostics","concepts","concept-edges","concept-layers","concept-findings","coverage","coverage-search","dependency-edges","dependencies","dependency-impact","editorial","editorial-registry","pdf-index","pdf-destinations","pdf-comparison"]);
  function show(req, remember=true) {
    if(state.busy)return;
    document.body.classList.remove("atlas-presentation");
    if(remember) {
      const previous={...state.request};delete previous.cursor;
      state.history.push(previous);
      if(state.history.length>32)state.history.shift();
    }
    req={...req};
    const paged=pageable.has(req.operation);
    if(paged)req.limit=Number($("page-size").value);
    $("page-size").hidden=!paged;
    $("page-size-label").hidden=!paged;
    state.operation=req.operation;
    state.request={...req};
    state.pages=[];
    $("back").hidden=!state.history.length;
    state.next="";
    $("view-title").textContent=titles[req.operation]||req.operation;
    $("view-title").focus();
    document.querySelectorAll("nav button").forEach(b=>{
      if(b.dataset.view===req.operation||(b.dataset.view==="knowledge-overview"&&req.operation.startsWith("knowledge-")))b.setAttribute("aria-current","page");
      else b.removeAttribute("aria-current");
    });
    // The narrow layout scrolls the view list horizontally; keep the current view visible.
    const nav=document.querySelector("nav"),current=nav.querySelector("button[aria-current]");
    if(current&&nav.scrollWidth>nav.clientWidth)nav.scrollLeft=current.offsetLeft-(nav.clientWidth-current.offsetWidth)/2;
    $("filter-form").hidden=!(req.operation in filters);
    $("filter-label").textContent=filters[req.operation]||"Filter";
    const options=choices[req.operation];
    $("filter").hidden=!!options;
    $("filter-choice").hidden=!options;
    $("filter-label").htmlFor=options?"filter-choice":"filter";
    $("filter").value=req.query||req.filter||"";
    $("filter-choice").replaceChildren();
    if(options){
      for(const value of (req.operation.startsWith("pdf-")?options:["",...options])){
        const opt=element("option",value||"All");opt.value=value;$("filter-choice").append(opt);
      }
      $("filter-choice").value=req.filter||"";
    }
    $("results").replaceChildren();
    $("next").hidden=true;
    $("previous").hidden=true;
    $("page-number").textContent="";
    if((req.operation==="search"&&!req.query)||(["dependency-impact","coverage-search"].includes(req.operation)&&!req.filter)){
      setStatus("Not queried","neutral");
      $("notice").textContent="Enter a value to inspect the recorded snapshot.";
      return;
    }
    if(req.operation==="jobs"){showJobs();return;}
    load(req);
  }
  function action(parent,label,request) {
    const b=element("button",label);
    b.addEventListener("click",()=>{if(!state.busy)show(request)});
    parent.append(b);
  }
  function reference(parent,label,anchor,envelope) {
    if(typeof anchor==="string"&&anchor.length&&anchor.length<=256)
      action(parent,label,{operation:"section-reference",snapshot:envelope.evidence.receipt_sha256,filter:anchor});
  }
  function edgeView(row) {
    const item=element("article",undefined,"record");
    item.append(element("h3","Recorded prerequisite relationship"));
    const edge=element("div",undefined,"edge");
    const left=element("div",undefined,"edge-node");
    left.append(element("div","Prerequisite","muted"));
    action(left,row.prerequisite,{operation:"concepts",filter:row.prerequisite});
    const arrow=element("span","→","edge-arrow");
    arrow.setAttribute("aria-label","is required by");
    const right=element("div",undefined,"edge-node");
    right.append(element("div","Dependent","muted"));
    action(right,row.dependent,{operation:"concepts",filter:row.dependent});
    edge.append(left,arrow,right);item.append(edge);
    return item;
  }
  function graphLabel(id) {
    return id.kind+" · "+(id.namespace?id.namespace+" / ":"")+id.key;
  }
  function graphIdentity(envelope,d) {
    return {snapshot:envelope.evidence.receipt_sha256,graph_digest:d.graph_digest};
  }
  function walkRequest(identity,id,direction="both",predicate="") {
    return {operation:"knowledge-neighborhood",...identity,start_kind:id.kind,start_namespace:id.namespace||"",start_key:id.key,direction,predicate,limit:20,max_edges:40,max_hops:2,max_bytes:262144};
  }
  function graphNodeActions(parent,identity,id) {
    action(parent,"Explore "+graphLabel(id),walkRequest(identity,id));
    if(id.kind==="file"&&id.key.length<=256)action(parent,"Affected entries",{operation:"knowledge-impact",...identity,filter:id.key});
  }
  // Deterministic longest-path layers of the returned concept subgraph.
  // Unordered residual nodes may be cyclic or downstream of a cycle.
  function atlasLayout(d) {
    const keys=d.nodes.map(n=>n.key);
    const indegree=new Map(keys.map(k=>[k,0]));
    const level=new Map(keys.map(k=>[k,0]));
    const outgoing=new Map(keys.map(k=>[k,[]]));
    for(const e of d.edges){
      outgoing.get(e.source.key).push(e.target.key);
      indegree.set(e.target.key,indegree.get(e.target.key)+1);
    }
    const queue=keys.filter(k=>indegree.get(k)===0),ordered=new Set();
    while(queue.length){
      const k=queue.shift();ordered.add(k);
      for(const t of outgoing.get(k)){
        level.set(t,Math.max(level.get(t),level.get(k)+1));
        indegree.set(t,indegree.get(t)-1);
        if(indegree.get(t)===0)queue.push(t);
      }
    }
    const columns=[];
    for(const k of keys){
      if(!ordered.has(k))continue;
      const i=level.get(k);
      (columns[i]??=[]).push(k);
    }
    const residual=keys.filter(k=>!ordered.has(k));
    if(residual.length)columns.push(residual);
    return {columns,residual};
  }
  function svgElement(tag,attrs={},text) {
    const n=document.createElementNS("http://www.w3.org/2000/svg",tag);
    for(const [key,value] of Object.entries(attrs))n.setAttribute(key,String(value));
    if(text!==undefined)n.textContent=text;
    return n;
  }
  // Freeze only the application's passive SVG vocabulary and presentation
  // attributes. No scripts, links, foreign objects, external fonts or
  // stylesheet dependencies are carried into the standalone document.
  function standaloneGraph(source,identity){
    const allowed=new Set(["svg","defs","marker","path","rect","line","circle","text","g","title"]);
    const attributes=["viewBox","id","d","x","y","x1","x2","y1","y2","cx","cy","r","rx","ry","width","height","markerWidth","markerHeight","refX","refY","orient","markerUnits","marker-end","text-anchor"];
    const presentation=["fill","fill-opacity","stroke","stroke-width","stroke-opacity","stroke-dasharray","stroke-linecap","stroke-linejoin","opacity","font-family","font-size","font-weight","font-style","letter-spacing","text-anchor"];
    function copy(n){
      if(!allowed.has(n.localName))throw new Error("Unsupported graph export element.");
      const out=svgElement(n.localName);
      for(const name of attributes){
        if(!n.hasAttribute(name))continue;
        const value=n.getAttribute(name);
        if(name==="marker-end"&&!/^url\(#(?:atlas-arrow|constellation-arrow|teach-arrow|teach-warn)\)$/.test(value))throw new Error("Unsupported marker reference.");
        out.setAttribute(name,value);
      }
      const css=getComputedStyle(n);
      for(const property of presentation){
        const value=css.getPropertyValue(property);
        if(value&&!/url\s*\(/i.test(value))out.setAttribute(property,value);
      }
      for(const child of n.childNodes){
        if(child.nodeType===Node.ELEMENT_NODE)out.append(copy(child));
        else if(child.nodeType===Node.TEXT_NODE)out.append(document.createTextNode(child.textContent));
      }
      return out;
    }
    const box=source.viewBox.baseVal,w=box.width,h=box.height+32;
    if(!Number.isFinite(w)||!Number.isFinite(h)||w<=0||h<=0||w>10000||h>10000)throw new Error("Graph export exceeds dimension limit.");
    const out=copy(source);
    out.setAttribute("viewBox","0 0 "+w+" "+h);
    out.setAttribute("width",w);out.setAttribute("height",h);
    out.querySelector("rect").setAttribute("height",h);
    const title=svgElement("title",{},"Bibliomatics · recorded knowledge graph");
    const metadata=svgElement("metadata",{},JSON.stringify({receipt_sha256:identity.snapshot,graph_digest:identity.graph_digest,notice:"Recorded evidence, not release approval."}));
    out.prepend(title,metadata);
    const label=svgElement("text",{x:32,y:h-12,fill:getComputedStyle(source.querySelector(".atlas-subtitle")).fill,"font-family":"system-ui, sans-serif","font-size":10},"Recorded evidence · not release approval · receipt "+identity.snapshot.slice(0,12));
    out.append(label);
    const xml=new XMLSerializer().serializeToString(out);
    if(xml.length>2*1024*1024)throw new Error("Graph export exceeds size limit.");
    return {xml,w,h};
  }
  async function graphPNG(graph){
    // Cap both dimensions and total pixels; huge graphs remain vector-first.
    const scale=Math.min(2,4096/graph.w,4096/graph.h,Math.sqrt(12000000/(graph.w*graph.h)));
    const width=Math.max(1,Math.floor(graph.w*scale)),height=Math.max(1,Math.floor(graph.h*scale));
    const image=new Image();
    image.src="data:image/svg+xml;charset=utf-8,"+encodeURIComponent(graph.xml);
    await image.decode();
    const canvas=document.createElement("canvas");canvas.width=width;canvas.height=height;
    const context=canvas.getContext("2d");
    if(!context)throw new Error("Raster export unavailable.");
    context.drawImage(image,0,0,width,height);
    const blob=await new Promise(resolve=>canvas.toBlob(resolve,"image/png"));
    if(!blob)throw new Error("Raster export unavailable.");
    return {blob,width,height};
  }
  function saveGraph(blob,name){
    const url=URL.createObjectURL(blob),link=element("a");
    link.href=url;link.download=name;document.body.append(link);link.click();link.remove();
    setTimeout(()=>URL.revokeObjectURL(url),30000);
  }
  function renderAtlas(root,envelope,d,identity) {
    const {columns,residual}=atlasLayout(d);
    const frame=element("div",undefined,"atlas-frame");
    frame.tabIndex=0;
    frame.setAttribute("role","region");
    frame.setAttribute("aria-label","Scrollable concept atlas");
    const tools=element("div",undefined,"actions atlas-tools");
    const theme=element("button","Paper theme");
    theme.addEventListener("click",()=>{
      const paper=frame.classList.toggle("atlas-paper");
      theme.textContent=paper?"Ink theme":"Paper theme";
    });
    const presentation=element("button","Presentation mode");
    presentation.addEventListener("click",()=>{
      const active=document.body.classList.toggle("atlas-presentation");
      presentation.textContent=active?"Exit presentation":"Presentation mode";
      presentation.setAttribute("aria-pressed",String(active));
    });
    const zoom=element("select");zoom.id="atlas-zoom";
    const zoomLabel=element("label","Zoom");zoomLabel.htmlFor=zoom.id;
    for(const [value,label] of [["fit","Fit"],["125","125%"],["175","175%"],["250","250%"]]){
      const option=element("option",label);option.value=value;zoom.append(option);
    }
    zoom.addEventListener("change",()=>{
      frame.classList.remove("atlas-zoom-125","atlas-zoom-175","atlas-zoom-250");
      if(zoom.value!=="fit")frame.classList.add("atlas-zoom-"+zoom.value);
    });
    const pan=element("button","Center view");
    pan.addEventListener("click",()=>{frame.scrollLeft=(frame.scrollWidth-frame.clientWidth)/2;frame.scrollTop=(frame.scrollHeight-frame.clientHeight)/2;});
    const layoutButton=element("button","Constellation");
    layoutButton.setAttribute("aria-pressed","false");
    const teachingButton=element("button","Teaching order");
    teachingButton.setAttribute("aria-pressed","false");
    const svgExport=element("button","Export SVG"),pngExport=element("button","Export PNG");
    const exportNotice=element("span",undefined,"atlas-export-notice");exportNotice.setAttribute("role","status");exportNotice.setAttribute("aria-live","polite");
    async function exportGraph(format){
      if(state.busy)return;
      state.busy=true;
      document.querySelectorAll("button, select, input").forEach(b=>b.disabled=true);
      exportNotice.textContent="Rechecking evidence…";
      let current=false;
      try{
        const response=await fetch("/api/query",{method:"POST",headers:{"Content-Type":"application/json","Authorization":"Bearer "+token},body:JSON.stringify({operation:"knowledge-atlas",...identity}),cache:"no-store"});
        if(!response.ok)throw new Error("Receipt recheck failed.");
        const verified=await response.json();
        if(verified.status!=="current"||verified.evidence.receipt_sha256!==identity.snapshot||verified.payload?.data?.graph_digest!==identity.graph_digest)throw new Error("Evidence is no longer current.");
        current=true;
        const source=teaching?teachingSVG:radial?radialSVG:svg;
        const graph=standaloneGraph(source,identity);
        const name="bibliomatics-"+(teaching?"teaching":radial?"constellation":"atlas")+"-"+(frame.classList.contains("atlas-paper")?"paper":"ink");
        if(format==="svg"){
          saveGraph(new Blob([graph.xml],{type:"image/svg+xml;charset=utf-8"}),name+".svg");
          exportNotice.textContent="SVG prepared · "+graph.w+" × "+graph.h;
        }else{
          const png=await graphPNG(graph);
          saveGraph(png.blob,name+".png");
          exportNotice.textContent="PNG prepared · "+png.width+" × "+png.height+" px";
        }
      }catch(e){
        if(!current){
          document.body.classList.remove("atlas-presentation");
          setStatus("Inspection unavailable","bad");
          $("notice").textContent=e.message+" Export refused; refresh the recorded evidence.";
          root.replaceChildren();
        }else exportNotice.textContent=e.message;
      }finally{
        state.busy=false;
        document.querySelectorAll("button, select, input").forEach(b=>b.disabled=false);
      }
    }
    svgExport.addEventListener("click",()=>exportGraph("svg"));
    pngExport.addEventListener("click",()=>exportGraph("png"));
    tools.append(theme,presentation,zoomLabel,zoom,pan,layoutButton,teachingButton,svgExport,pngExport,exportNotice);
    root.append(tools);
    const selection=element("div",undefined,"atlas-selection");
    const searchLabel=element("label","Find concept");searchLabel.htmlFor="atlas-search";
    const search=element("input");search.id="atlas-search";search.maxLength=256;search.placeholder="Filter concept labels";
    const selectLabel=element("label","Concept");selectLabel.htmlFor="atlas-select";
    const select=element("select");select.id="atlas-select";
    const modeLabel=element("label","Highlight");modeLabel.htmlFor="atlas-mode";
    const mode=element("select");mode.id="atlas-mode";
    for(const [value,label] of [["all","All relationships"],["upstream","Prerequisites"],["downstream","Dependents"]]){
      const option=element("option",label);option.value=value;mode.append(option);
    }
    const inspectButton=element("button","Inspect selected concept");
    const summary=element("p",undefined,"atlas-selection-summary");summary.setAttribute("aria-live","polite");
    selection.append(searchLabel,search,selectLabel,select,modeLabel,mode,inspectButton,summary);
    root.append(selection);
    // Focus the projection on any recorded concept, including ones outside
    // the default bounded selection.
    const focusRow=element("div",undefined,"atlas-selection atlas-focus");
    const focusLabel=element("label","Focus any concept");focusLabel.htmlFor="atlas-focus";
    const focusInput=element("input");focusInput.id="atlas-focus";focusInput.maxLength=256;focusInput.placeholder="Concept ID";focusInput.value=d.focus||"";
    const focusButton=element("button","Focus Atlas");
    const focusOn=()=>{const key=focusInput.value.trim();if(key&&!state.busy)show({operation:"knowledge-atlas",...identity,start_kind:"concept",start_key:key});};
    focusButton.addEventListener("click",focusOn);
    focusInput.addEventListener("keydown",e=>{if(e.key==="Enter"){e.preventDefault();focusOn();}});
    focusRow.append(focusLabel,focusInput,focusButton);
    if(d.focus){
      focusRow.append(element("p","Focused on "+d.focus+" and its nearest prerequisite relationships, showing "+d.nodes.length+" of "+d.total_nodes+" concepts.","atlas-selection-summary"));
      action(focusRow,"Show default projection",{operation:"knowledge-atlas",...identity});
    }
    root.append(focusRow);
    let selected="", focusCaption, radial=false, radialSVG, teaching=false, teachingSVG;
    const nodeElements=new Map(),edgeElements=[];
    function reachable(start,reverse){
      const seen=new Set([start]),queue=[start];
      while(queue.length){
        const k=queue.shift();
        for(const e of d.edges){
          const from=reverse?e.target.key:e.source.key,to=reverse?e.source.key:e.target.key;
          if(from===k&&!seen.has(to)){seen.add(to);queue.push(to);}
        }
      }
      seen.delete(start);return seen;
    }
    function refreshSelection(){
      const upstream=selected?reachable(selected,true):new Set();
      const downstream=selected?reachable(selected,false):new Set();
      const active=mode.value==="upstream"?upstream:downstream;
      const focus=selected&&mode.value!=="all";
      for(const [k,n] of nodeElements){
        n.classList.toggle("atlas-selected",k===selected);
        n.classList.toggle("atlas-muted",!!focus&&k!==selected&&!active.has(k));
        n.classList.toggle("atlas-upstream",mode.value==="upstream"&&upstream.has(k));
        n.classList.toggle("atlas-downstream",mode.value==="downstream"&&downstream.has(k));
        n.setAttribute("aria-pressed",String(k===selected));
      }
      for(const {source,target,element:n} of edgeElements){
        const onPath=!!focus&&(source===selected||active.has(source))&&(target===selected||active.has(target));
        n.classList.toggle("atlas-muted",!!focus&&!onPath);
        n.classList.toggle("atlas-highlight",onPath);
        n.classList.toggle("atlas-downstream-edge",onPath&&mode.value==="downstream");
      }
      if(focusCaption){
        const short=Array.from(selected).slice(0,32).join("")+(Array.from(selected).length>32?"…":"");
        focusCaption.textContent=selected?(mode.value==="upstream"?"Prerequisites of ":mode.value==="downstream"?"Dependents of ":"Selected: ")+short+" · displayed graph":"All recorded relationships in view";
      }
      if(radial)drawConstellation(upstream,downstream);
      if(teaching)drawTeaching();
      inspectButton.hidden=!selected;
      summary.textContent=selected?selected+" · "+upstream.size+" prerequisites · "+downstream.size+" dependents in displayed graph.":"Select a concept to trace displayed prerequisite relationships.";
    }
    function drawTeaching(){
      if(teachingSVG)teachingSVG.remove();
      const known=d.definitions.filter(n=>n.block_index!==null).sort((a,b)=>a.block_index-b.block_index);
      const missing=d.definitions.filter(n=>n.block_index===null);
      const order=[...new Set(known.map(n=>n.block_index))];
      // Reserve a routing band above the concept cards. Label text lives
      // below its column, never in the routing band or side gutters.
      const step=184,W=Math.max(960,order.length*step+64);
      const origin=(W-order.length*step)/2,pos=new Map();
      const columns=new Map(order.map((index,i)=>[index,i]));
      const byKey=new Map(known.map(n=>[n.concept.key,n]));
      const lanes=[],routes=[];
      for(const e of d.teaching){
        if(e.state==="unknown")continue;
        const a=columns.get(byKey.get(e.source.key).block_index);
        const b=columns.get(byKey.get(e.target.key).block_index);
        // Adjacent columns have an unobstructed horizontal gutter; no detour.
        if(Math.abs(a-b)===1){routes.push({edge:e,lane:-1,a,b});continue;}
        const lo=Math.min(a,b),hi=Math.max(a,b);
        let lane=lanes.findIndex(ranges=>ranges.every(r=>hi<r.lo||lo>r.hi));
        if(lane<0){lane=lanes.length;lanes.push([]);}
        lanes[lane].push({lo,hi});
        routes.push({edge:e,lane,a,b});
      }
      const routingTop=140,laneGap=14;
      const cardTop=Math.max(192,routingTop+lanes.length*laneGap+36);
      const maxGroup=Math.max(1,...order.map(i=>known.filter(n=>n.block_index===i).length));
      const lastCard=cardTop+(maxGroup-1)*48;
      const timeline=lastCard+46,unknownY=timeline+90;
      const perRow=Math.max(1,Math.floor((W-64)/158));
      const actualH=Math.max(380,timeline+132,(missing.length?unknownY+(Math.ceil(missing.length/perRow)-1)*56:lastCard)+126);
      teachingSVG=svgElement("svg",{viewBox:"0 0 "+W+" "+actualH,class:"atlas-svg atlas-teaching",role:"group","aria-label":"Recorded definition order and prerequisite conflicts"});
      const add=(tag,attrs,text)=>{const n=svgElement(tag,attrs,text);teachingSVG.append(n);return n;};
      const defs=svgElement("defs");
      for(const [id,cls] of [["teach-arrow","atlas-arrowhead"],["teach-warn","atlas-warn-arrow"]]){
        const m=svgElement("marker",{id,markerWidth:7,markerHeight:7,refX:6,refY:3,orient:"auto"});
        m.append(svgElement("path",{d:"M0 0 L6 3 L0 6",class:cls}));defs.append(m);
      }
      teachingSVG.append(defs);
      add("rect",{width:W,height:actualH,class:"atlas-bg"});
      add("text",{x:32,y:31,class:"atlas-kicker"},"BIBLIOMATICS  /  PEDAGOGICAL MAP");
      add("text",{x:32,y:71,class:"atlas-title"},"The sequence of understanding.");
      add("text",{x:34,y:96,class:"atlas-subtitle"},"Explicit definition markers · recorded block order, not chapter numbers");
      add("line",{x1:32,y1:112,x2:W-32,y2:112,class:"atlas-rule"});
      add("line",{x1:32,y1:timeline,x2:W-32,y2:timeline,class:"atlas-rule"});
      order.forEach((index,i)=>{
        const x=origin+step*(i+.5),group=known.filter(n=>n.block_index===index);
        add("text",{x,y:timeline+22,"text-anchor":"middle",class:"atlas-layer"},"BLOCK "+index);
        add("circle",{cx:x,cy:timeline,r:3,class:"atlas-arrowhead"});
        group.forEach((n,j)=>pos.set(n.concept.key,{x,y:cardTop+j*48}));
      });
      if(missing.length)add("text",{x:32,y:unknownY-30,class:"atlas-layer"},"POSITION UNAVAILABLE · NO ORDER INFERRED");
      missing.forEach((n,i)=>pos.set(n.concept.key,{x:111+(i%perRow)*158,y:unknownY+Math.floor(i/perRow)*56}));
      const conflicts=new Set();
      for(const {edge:e,lane,a:columnA,b:columnB} of routes){
        const a=pos.get(e.source.key),b=pos.get(e.target.key),bad=e.state==="not_earlier";
        if(bad){conflicts.add(e.source.key);conflicts.add(e.target.key);}
        const direction=columnB>=columnA?1:-1;
        const sourceX=a.x+direction*65,targetX=b.x-direction*68;
        const sourceGutter=a.x+direction*84,targetGutter=b.x-direction*84;
        const y=routingTop+lane*laneGap;
        // Use the shortest clear connection between neighboring columns.
        // The entire segment lies in their shared gutter, outside all cards.
        // Only nonadjacent/same-column edges use the overhead routing band.
        const path=lane===-1?"M"+sourceX+" "+a.y+" L"+targetX+" "+b.y:
          "M"+sourceX+" "+a.y+" H"+sourceGutter+" V"+y+" H"+targetGutter+" V"+b.y+" H"+targetX;
        add("path",{d:path,class:"atlas-edge atlas-teaching-route"+(lane===-1?" atlas-direct-route":"")+(bad?" atlas-order-conflict":""),"marker-end":bad?"url(#teach-warn)":"url(#teach-arrow)"});
      }
      for(const n of d.definitions){
        const key=n.concept.key,p=pos.get(key),bad=conflicts.has(key),unknown=n.block_index===null;
        const g=svgElement("g",{class:"atlas-node"+(bad||unknown?" atlas-cycle":"")+(selected===key?" atlas-selected":""),tabindex:0,role:"button","aria-label":"Teaching order concept "+key,"aria-pressed":String(selected===key)});
        g.append(svgElement("title",{},key+" · "+n.state+(n.anchor?" · "+n.anchor:"")),svgElement("rect",{x:p.x-65,y:p.y-18,width:130,height:36,rx:5,class:"atlas-node-box"}));
        const text=Array.from(key);g.append(svgElement("text",{x:p.x,y:p.y+4,"text-anchor":"middle",class:"atlas-node-label"},text.length>16?text.slice(0,15).join("")+"…":key));
        const pick=()=>{if(!state.busy){choose(key);Array.from(teachingSVG.querySelectorAll(".atlas-node")).find(el=>el.getAttribute("aria-label")==="Teaching order concept "+key)?.focus();}};
        g.addEventListener("click",pick);g.addEventListener("keydown",e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();pick();}});teachingSVG.append(g);
      }
      const late=d.teaching.filter(e=>e.state==="not_earlier").length,unknown=d.teaching.filter(e=>e.state==="unknown").length;
      add("line",{x1:32,y1:actualH-66,x2:W-32,y2:actualH-66,class:"atlas-rule"});
      add("text",{x:32,y:actualH-42,class:late||unknown||missing.length?"atlas-warning":"atlas-subtitle"},late+" not earlier · "+unknown+" unknown relations · "+missing.length+" positions unavailable");
      add("text",{x:W-32,y:actualH-42,"text-anchor":"end",class:"atlas-kicker"},d.truncated?"PARTIAL PROJECTION":"RECORDED MARKERS");
      add("text",{x:32,y:actualH-19,class:"atlas-subtitle"},"Amber dashed: prerequisite not earlier. Unknown relations are counted, not drawn. Not a complete validation result.");
      frame.append(teachingSVG);
    }
    function drawConstellation(upstream,downstream){
      if(radialSVG)radialSVG.remove();
      const both=d.nodes.filter(n=>upstream.has(n.key)&&downstream.has(n.key));
      const left=d.nodes.filter(n=>upstream.has(n.key)&&!downstream.has(n.key));
      const right=d.nodes.filter(n=>downstream.has(n.key)&&!upstream.has(n.key));
      const groups=[left.slice(0,8),right.slice(0,8),both.slice(0,4)];
      const displayed=groups.reduce((n,g)=>n+g.length,0)+(selected?1:0);
      const width=1120,height=760,cx=560,cy=375;
      radialSVG=svgElement("svg",{viewBox:"0 0 "+width+" "+height,class:"atlas-svg atlas-constellation",role:"group","aria-label":"Focused concept constellation"});
      const add=(tag,attrs,text)=>{const n=svgElement(tag,attrs,text);radialSVG.append(n);return n;};
      const defs=svgElement("defs");
      const marker=svgElement("marker",{id:"constellation-arrow",markerWidth:7,markerHeight:7,refX:6,refY:3,orient:"auto"});
      marker.append(svgElement("path",{d:"M0 0 L6 3 L0 6",class:"atlas-arrowhead"}));defs.append(marker);radialSVG.append(defs);
      add("rect",{width,height,class:"atlas-bg"});
      add("text",{x:32,y:31,class:"atlas-kicker"},"BIBLIOMATICS  /  KNOWLEDGE CONSTELLATION");
      add("text",{x:32,y:71,class:"atlas-title"},"The neighborhood of a concept.");
      add("text",{x:34,y:96,class:"atlas-subtitle"},"Recorded prerequisite relationships · "+envelope.evidence.edition);
      add("line",{x1:32,y1:112,x2:width-32,y2:112,class:"atlas-rule"});
      add("text",{x:220,y:145,"text-anchor":"middle",class:"atlas-layer"},"PREREQUISITES");
      add("text",{x:900,y:145,"text-anchor":"middle",class:"atlas-layer"},"DEPENDENTS");
      // Orbits stay inside the plot band between the title rule (y=112) and the footer rule (y=690).
      for(const radius of [95,170,245])add("circle",{cx,cy,r:radius,class:"atlas-orbit"});
      const positions=new Map();
      if(selected)positions.set(selected,{x:cx,y:cy});
      for(let side=0;side<2;side++){
        const list=groups[side];
        for(let i=0;i<list.length;i++){
          const angle=list.length===1?0:(i/(list.length-1)-.5)*2.15;
          const rx=340,ry=204;
          positions.set(list[i].key,{x:cx+(side===0?-1:1)*rx*Math.cos(angle),y:cy+ry*Math.sin(angle)});
        }
      }
      groups[2].forEach((n,i)=>positions.set(n.key,{x:cx+(i-(groups[2].length-1)/2)*176,y:642}));
      const clipped=left.length+right.length+both.length+(selected?1:0)>displayed;
      const muted=key=>mode.value==="upstream"&&!upstream.has(key)&&key!==selected||mode.value==="downstream"&&!downstream.has(key)&&key!==selected;
      let edges=0;
      for(const e of d.edges){
        const a=positions.get(e.source.key),b=positions.get(e.target.key);
        if(!a||!b)continue;
        const dx=b.x-a.x,dy=b.y-a.y,len=Math.hypot(dx,dy);
        // Intersect the source/target node boxes; self loops are explicit.
        const extent=(x,y)=>Math.min(76/Math.max(Math.abs(x),.001),19/Math.max(Math.abs(y),.001));
        let path;
        if(!len)path="M"+(a.x+76)+" "+a.y+" C"+(a.x+112)+" "+(a.y-55)+","+(a.x+112)+" "+(a.y+55)+","+(a.x+76)+" "+(a.y+8);
        else{
          const ux=dx/len,uy=dy/len,t=extent(ux,uy);
          const end=t+3;
          path="M"+(a.x+ux*t)+" "+(a.y+uy*t)+" Q"+((a.x+b.x)/2)+" "+((a.y+b.y)/2-12)+" "+(b.x-ux*end)+" "+(b.y-uy*end);
        }
        const faded=muted(e.source.key)||muted(e.target.key);
        const downstreamEdge=downstream.has(e.target.key)&&!upstream.has(e.target.key);
        add("path",{d:path,class:"atlas-edge"+(downstreamEdge?" atlas-downstream-edge":"")+(faded?" atlas-muted":""),"marker-end":"url(#constellation-arrow)"});
        edges++;
      }
      for(const [key,p] of positions){
        const kind=key===selected?"atlas-selected":upstream.has(key)&&downstream.has(key)?"atlas-cycle":upstream.has(key)?"atlas-upstream":"atlas-downstream";
        const group=svgElement("g",{class:"atlas-node "+kind+(muted(key)?" atlas-muted":""),tabindex:0,role:"button","aria-label":"Focus concept "+key,"aria-pressed":String(key===selected)});
        group.append(svgElement("title",{},key),svgElement("rect",{x:p.x-76,y:p.y-19,width:152,height:38,rx:6,class:"atlas-node-box"}));
        const label=Array.from(key);
        group.append(svgElement("text",{x:p.x,y:p.y+4,"text-anchor":"middle",class:"atlas-node-label"},label.length>18?label.slice(0,17).join("")+"…":key));
        const pick=()=>{if(!state.busy){choose(key);const next=Array.from(radialSVG.querySelectorAll(".atlas-node")).find(n=>n.getAttribute("aria-label")==="Focus concept "+key);next?.focus();}};
        group.addEventListener("click",pick);
        group.addEventListener("keydown",e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();pick();}});
        radialSVG.append(group);
      }
      if(both.length)add("text",{x:cx,y:607,"text-anchor":"middle",class:"atlas-warning"},"MUTUALLY REACHABLE · CYCLE");
      add("line",{x1:32,y1:690,x2:width-32,y2:690,class:"atlas-rule"});
      const short=Array.from(selected).slice(0,32).join("");
      add("text",{x:32,y:715,class:"atlas-subtitle"},(selected?"Focus: "+short:"No recorded concepts")+" · "+displayed+" nodes · "+edges+" edges");
      add("text",{x:width-32,y:715,"text-anchor":"end",class:"atlas-kicker"},clipped||d.truncated?"PARTIAL / LIMITED FOCUS":"FOCUSED RECORDED SUBGRAPH");
      add("text",{x:32,y:738,class:"atlas-subtitle"},"Prerequisites: "+upstream.size+" · Dependents: "+downstream.size+" · displayed atlas reachability; unrelated nodes omitted");
      frame.append(radialSVG);
    }
    function updateOptions(){
      select.replaceChildren();
      const blank=element("option","Select a concept");blank.value="";select.append(blank);
      const needle=search.value.toLowerCase();
      for(const n of d.nodes){
        if(n.key!==selected&&!n.key.toLowerCase().includes(needle))continue;
        const o=element("option",n.key);o.value=n.key;select.append(o);
      }
      select.value=selected;
    }
    function choose(k){selected=k;updateOptions();refreshSelection();}
    search.addEventListener("input",updateOptions);
    select.addEventListener("change",()=>choose(select.value));
    mode.addEventListener("change",refreshSelection);
    inspectButton.addEventListener("click",()=>{
      const id=d.nodes.find(n=>n.key===selected);
      if(id&&!state.busy)show(walkRequest(identity,id,"both","prerequisite_of"));
    });
    updateOptions();
    const pitch=206,W=Math.max(960,columns.length*pitch+64);
    const H=Math.max(380,Math.max(1,...columns.map(c=>c.length))*64+208);
    const svg=svgElement("svg",{viewBox:"0 0 "+W+" "+H,role:"group","aria-label":"Concept prerequisites, directed from prerequisite to dependent",class:"atlas-svg"});
    const add=(tag,attrs,text)=>{const n=svgElement(tag,attrs,text);svg.append(n);return n;};
    const defs=svgElement("defs");
    const marker=svgElement("marker",{id:"atlas-arrow",markerWidth:7,markerHeight:7,refX:6,refY:3,orient:"auto"});
    marker.append(svgElement("path",{d:"M0 0 L6 3 L0 6",class:"atlas-arrowhead"}));defs.append(marker);svg.append(defs);
    add("rect",{width:W,height:H,class:"atlas-bg"});
    add("text",{x:32,y:31,class:"atlas-kicker"},"BIBLIOMATICS  /  KNOWLEDGE ATLAS");
    add("text",{x:32,y:71,class:"atlas-title"},"The structure of knowledge.");
    add("text",{x:34,y:96,class:"atlas-subtitle"},"Recorded concept prerequisites · "+envelope.evidence.edition);
    add("text",{x:W-32,y:33,"text-anchor":"end",class:"atlas-kicker"},d.nodes.length+" / "+d.total_nodes+" CONCEPTS");
    add("line",{x1:32,y1:112,x2:W-32,y2:112,class:"atlas-rule"});
    const positions=new Map(),origin=(W-columns.length*pitch)/2;
    for(let i=0;i<columns.length;i++){
      const x=origin+pitch*(i+.5),list=columns[i];
      const unresolved=residual.length&&i===columns.length-1;
      add("text",{x,y:139,"text-anchor":"middle",class:"atlas-layer"},unresolved?"UNORDERED":"LAYER "+String(i+1).padStart(2,"0"));
      add("line",{x1:x,y1:151,x2:x,y2:H-74,class:"atlas-guide"});
      for(let j=0;j<list.length;j++)positions.set(list[j],{x,y:(H+86)/2+(j-(list.length-1)/2)*64});
    }
    for(const e of d.edges){
      const a=positions.get(e.source.key),b=positions.get(e.target.key);
      const forward=b.x>a.x;
      const start=a.x+(forward?84:-84),end=b.x+(forward?-86:86);
      const bend=Math.max(8,Math.abs(end-start)*.45);
      const path=a.x===b.x
        ? "M"+(a.x+84)+" "+a.y+" C"+(a.x+106)+" "+(a.y+22)+","+(b.x+106)+" "+(b.y-22)+","+(b.x+84)+" "+b.y
        : "M"+start+" "+a.y+" C"+(start+(forward?bend:-bend))+" "+a.y+","+(end+(forward?-bend:bend))+" "+b.y+","+end+" "+b.y;
      const line=add("path",{d:path,class:"atlas-edge","marker-end":"url(#atlas-arrow)"});
      edgeElements.push({source:e.source.key,target:e.target.key,element:line});
    }
    for(const id of d.nodes){
      const p=positions.get(id.key);
      const group=svgElement("g",{class:"atlas-node",tabindex:0,role:"button","aria-label":"Select concept "+id.key,"aria-pressed":"false"});
      group.append(svgElement("title",{},id.key),svgElement("rect",{x:p.x-84,y:p.y-21,width:168,height:42,rx:5,class:"atlas-node-box"}));
      const label=Array.from(id.key);
      group.append(svgElement("text",{x:p.x,y:p.y+4,"text-anchor":"middle",class:"atlas-node-label"},label.length>20?label.slice(0,19).join("")+"…":id.key));
      const pick=()=>{if(!state.busy)choose(id.key);};
      group.addEventListener("click",pick);
      group.addEventListener("keydown",e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();pick();}});
      nodeElements.set(id.key,group);
      svg.append(group);
    }
    if(!d.nodes.length)add("text",{x:W/2,y:H/2,"text-anchor":"middle",class:"atlas-subtitle"},"No recorded concepts");
    add("line",{x1:32,y1:H-62,x2:W-32,y2:H-62,class:"atlas-rule"});
    add("text",{x:32,y:H-36,class:"atlas-subtitle"},d.edges.length+" / "+d.total_edges+" directed relationships · prerequisite → dependent");
    add("text",{x:W-32,y:H-36,"text-anchor":"end",class:"atlas-kicker"},d.truncated?"PARTIAL PROJECTION":"RECORDED CONCEPT SUBGRAPH");
    focusCaption=add("text",{x:32,y:H-15,class:"atlas-subtitle"},"All recorded relationships in view");
    if(residual.length)add("text",{x:W-32,y:H-15,"text-anchor":"end",class:"atlas-warning"},"Unordered nodes: cycle or dependent on cycle.");
    frame.append(svg);root.append(frame);
    layoutButton.addEventListener("click",()=>{
      if(teaching){teaching=false;teachingSVG?.remove();teachingSVG=undefined;teachingButton.textContent="Teaching order";teachingButton.setAttribute("aria-pressed","false");}
      radial=!radial;
      svg.classList.toggle("atlas-layout-hidden",radial);
      layoutButton.textContent=radial?"Layered atlas":"Constellation";
      layoutButton.setAttribute("aria-pressed",String(radial));
      if(radial){if(!selected&&d.nodes.length)choose(d.nodes[0].key);else refreshSelection();}
      else{if(radialSVG)radialSVG.remove();radialSVG=undefined;refreshSelection();}
    });
    teachingButton.addEventListener("click",()=>{
      if(radial){radial=false;radialSVG?.remove();radialSVG=undefined;layoutButton.textContent="Constellation";layoutButton.setAttribute("aria-pressed","false");}
      teaching=!teaching;
      svg.classList.toggle("atlas-layout-hidden",teaching);
      teachingButton.textContent=teaching?"Layered map":"Teaching order";
      teachingButton.setAttribute("aria-pressed",String(teaching));
      if(!teaching){teachingSVG?.remove();teachingSVG=undefined;}
      refreshSelection();
    });
    if(d.focus&&d.nodes.some(n=>n.key===d.focus))choose(d.focus);
    else refreshSelection();
    if(d.truncated)root.append(element("p",d.focus?"Focused projection: concepts beyond the nearest relationships are omitted. Show the default projection or browse graph nodes for more.":"Partial projection: connected concepts are shown first; omitted concepts or edges can change apparent layers. Focus any concept or browse graph nodes for further inspection.","muted"));
    root.append(element("p","Layer order is derived from displayed prerequisite edges, not manuscript chapter order. Recorded evidence is not release approval.","muted"));
  }
  function graphView(root,envelope,d) {
    const identity=graphIdentity(envelope,d);
    const op=envelope.operation;
    if(op==="knowledge-overview"){
      root.append(record("Recorded knowledge graph",{entry:d.entry,nodes:d.nodes,relationships:d.edges,coverage:d.coverage,graph_digest:d.graph_digest,concept_findings:d.concept_findings,document_findings:d.document_findings,include_evidence:d.include_evidence_available?"Available":"Not recorded",unresolved_definitions:d.unresolved_definitions,unresolved_prerequisites:d.unresolved_prerequisites,unprojected_references:d.unprojected_references,unprojected_concept_events:d.unprojected_concept_events}));
      root.append(element("p","Single-entry projection with configured dependency relations. Not a complete account of publication knowledge or release approval.","muted"));
      action(root,"Open Knowledge Atlas",{operation:"knowledge-atlas",...identity});
      action(root,"Browse graph nodes",{operation:"knowledge-nodes",...identity,offset:0,limit:10});
      return;
    }
    action(root,"Graph overview",{operation:"knowledge-overview"});
    action(root,"Browse graph nodes",{operation:"knowledge-nodes",...identity,offset:0,limit:10});
    if(op==="knowledge-atlas"){
      renderAtlas(root,envelope,d,identity);
      return;
    }
    if(op==="knowledge-nodes"){
      const offset=state.request.offset||0;
      root.append(element("p","Node labels "+(d.ids.length?offset+1:0)+"–"+(offset+d.ids.length)+" of "+d.total+". Identity is scoped to this graph.","muted"));
      const paging=element("div",undefined,"actions");
      if(offset>0)action(paging,"Previous graph nodes",{operation:op,...identity,offset:Math.max(0,offset-10),limit:10});
      if(d.next_offset!==null&&d.next_offset!==undefined)action(paging,"Next graph nodes",{operation:op,...identity,offset:d.next_offset,limit:10});
      root.append(paging);
      for(const id of d.ids){const item=record(graphLabel(id),{});graphNodeActions(item,identity,id);root.append(item);}
      return;
    }
    if(op==="knowledge-impact"){
      root.append(record("Configured entries affected",{label:state.request.filter,global_match:d.global_match,entries:d.entries}));
      root.append(element("p","Matches recorded dependency rules, not every possible render or semantic effect.","muted"));
      return;
    }
    const req=state.request;
    const start={kind:req.start_kind,namespace:req.start_namespace||"",key:req.start_key};
    const controls=record("Explore "+graphLabel(start),{direction:req.direction,predicate:req.predicate||"All recorded relationships",coverage:"Bounded walk, not an induced subgraph"});
    for(const dir of ["incoming","outgoing","both"])action(controls,"Walk "+dir,walkRequest(identity,start,dir,req.predicate||""));
    const label=element("label","Relationship filter");label.htmlFor="graph-predicate";
    const input=element("input");input.id="graph-predicate";input.maxLength=64;input.value=req.predicate||"";
    const apply=element("button","Apply relationship filter");
    apply.addEventListener("click",()=>show(walkRequest(identity,start,req.direction,input.value)));
    controls.append(label,input,apply);
    root.append(controls);
    root.append(element("p",d.truncated?"Truncated: "+d.boundary.join(", ")+". More matching relationships may exist.":"Walk complete within the selected recorded graph and filter.","muted"));
    // An accessible adjacency view: directed edges and navigable endpoints.
    // All report labels are text nodes, not HTML, URLs or executable actions.
    for(const e of d.edges){
      const item=element("article",undefined,"record graph-relationship");
      item.append(element("h3",e.predicate));
      const edge=element("div",undefined,"edge");
      const left=element("div",undefined,"edge-node");
      left.append(element("div","Source","muted"));
      graphNodeActions(left,identity,e.source);
      const right=element("div",undefined,"edge-node");
      right.append(element("div","Target","muted"));
      graphNodeActions(right,identity,e.target);
      const arrow=element("span","→","edge-arrow");arrow.setAttribute("aria-label","directed relationship to");
      edge.append(left,arrow,right);item.append(edge);
      for(const evidence of e.references)info(item,"Recorded source",evidence);
      root.append(item);
    }
    const nodes=element("section");nodes.setAttribute("aria-label","Visited nodes");
    nodes.append(element("h3","Visited nodes ("+d.nodes.length+")"));
    for(const v of d.nodes){
      const item=record(graphLabel(v.node.id),{depth:v.depth,references:v.node.references});
      graphNodeActions(item,identity,v.node.id);nodes.append(item);
    }
    root.append(nodes);
  }
  // "1 event", "2 events"; counts are shown as recorded, never rounded.
  function plural(n,word) { return n+" "+word+(n===1?"":"s"); }
  // "drafted 3, complete 1"; recorded counts are text, never a score.
  function countsText(counts) {
    const entries=Object.entries(counts||{}).filter(([,n])=>n>0).sort(([a],[b])=>a.localeCompare(b));
    return entries.length?entries.map(([k,n])=>k+" "+n).join(", "):"None recorded";
  }
  // A row of named states, each shown as a status chip.
  function stateFields(parent,states) {
    const list=element("dl",undefined,"fields");
    for(const [key,value] of Object.entries(states)){
      const field=element("div",undefined,"field"),dd=element("dd");
      dd.append(chip(String(value),tone("state",String(value))||"neutral"));
      field.append(element("dt",label(key)),dd);list.append(field);
    }
    parent.append(list);
  }
  function blockerList(parent,blockers,envelope) {
    if(!blockers||!blockers.count){parent.append(element("p","No recorded blockers.","muted"));return;}
    parent.append(element("p",blockers.count+" recorded blocker"+(blockers.count===1?"":"s")+(blockers.truncated?" (first "+blockers.items.length+" shown)":"")+".","muted"));
    const list=element("ul",undefined,"blockers");
    for(const b of blockers.items){
      const item=element("li");
      item.append(chip(b.kind,"bad"),element("span"," "+b.id+" "),element("span",b.detail,"muted"));
      if(b.kind==="coverage")action(item,"Open declaration",{operation:"coverage-search",filter:b.id});
      if(b.kind==="reference")action(item,"Open reference",{operation:"references",filter:b.id});
      if(b.kind==="claim"||b.kind==="finding")action(item,"Open registry",{operation:"editorial-registry",filter:b.kind==="claim"?"claims":"findings"});
      if(b.kind==="diagnostic")action(item,"Open diagnostics",{operation:"diagnostics",filter:"blocking"});
      list.append(item);
    }
    parent.append(list);
  }
  function referencesView(root,envelope,d) {
    const t=d.totals,cards=element("div",undefined,"cards");
    for(const [k,v] of [["Resolved targets",t.resolved.targets],["Pending targets",t.pending.targets],["Unresolved targets",t.unresolved.targets],["Unused declarations",t.unused_planned]]){
      const c=element("div",undefined,"card");c.append(element("div",k,"muted"),element("div",v,"metric"));cards.append(c);
    }
    root.append(cards,element("p","Events are recorded parser events, not macro occurrences. Pending means declared in the destination plan but not yet written.","muted"));
    if(d.pending_by_owner&&d.pending_by_owner.length){
      const owners=record("Pending by declared owner",{});
      for(const g of d.pending_by_owner)info(owners,g.owner?(g.owner.title||g.owner.id):"Unassigned",g.targets+" referenced, "+plural(g.events,"event")+", "+g.unused+" unreferenced");
      root.append(owners);
    }
    for(const target of d.targets){
      const name=target.scope==="interdocument"?target.path+"#"+target.target:(target.target||"(empty target)");
      const item=record(name,{class:target.class,events:target.events,source_count:target.source_count,declared:target.declared,owner_state:target.owner_state,
        declared_owner:target.declared_owner?(target.declared_owner.title||target.declared_owner.id):"",defined_in:target.owner&&target.owner.anchor?target.owner.anchor:""});
      for(const src of target.sources){
        const where=src.path+(src.line?":"+src.line:"")+(src.section&&src.section.anchor?" in "+src.section.anchor:"");
        const line=element("p",where,"muted");item.append(line);
        if(src.section)action(item,"Inspect "+(src.section.anchor||"source section"),{operation:"section",snapshot:envelope.evidence.receipt_sha256,node_index:src.section.node_index});
      }
      if(target.truncated)item.append(element("p","First "+target.sources.length+" of "+target.source_count+" sources shown.","muted"));
      root.append(item);
    }
    if(!d.targets.length)root.append(element("p","No matching recorded targets."));
  }
  function readinessView(root,envelope,d) {
    root.append(element("p",d.notice,"muted"));
    const sources=record("Sources",{});stateFields(sources,d.sources);root.append(sources);
    const t=d.totals.blockers,cards=element("div",undefined,"cards");
    for(const [k,v] of [["Sections",d.totals.sections],["Blockers",t.total],["In sections",t.sections],["Unattributed",t.unattributed],["Book-level",t.book]]){
      const c=element("div",undefined,"card");c.append(element("div",k,"muted"),element("div",v,"metric"));cards.append(c);
    }
    root.append(cards);
    for(const sec of d.sections){
      const item=record(sec.title||sec.anchor||"(Untitled section)",{anchor:sec.anchor,identity:sec.identity,depth:sec.depth,
        coverage:countsText(sec.coverage),claims:countsText(sec.claims),findings:countsText(sec.findings),diagnostics:countsText(sec.diagnostics),
        pending_references:sec.pending_references.events?plural(sec.pending_references.events,"event")+" to "+plural(sec.pending_references.targets,"target"):"None recorded",acceptance:sec.acceptance,
        reviews:sec.reviews?sec.reviews.state:"",review_roles:sec.reviews&&sec.reviews.roles.length?sec.reviews.roles.map(r=>r.role+" "+r.state+" ("+r.latest_review+")").join(", "):""});
      item.classList.add("section-depth-"+Math.min(4,sec.depth||0));
      action(item,"Inspect section",{operation:"section",snapshot:envelope.evidence.receipt_sha256,node_index:sec.node_index});
      blockerList(item,sec.blockers,envelope);
      root.append(item);
    }
    if(!d.sections.length)root.append(element("p","No matching sections."));
    const u=d.unattributed;
    if(u.count){
      const item=record("Unattributed rows",{count:u.count});
      for(const it of u.items)info(item,it.kind+" "+it.id,"names "+it.anchor+" ("+it.reason+")");
      if(u.truncated)item.append(element("p","First "+u.items.length+" of "+u.count+" shown.","muted"));
      blockerList(item,u.blockers,envelope);root.append(item);
    }
    const b=d.book;
    const book=record("Book-level facts",{coverage:countsText(b.coverage),diagnostics:countsText(b.diagnostics),stale_baseline:b.stale_baseline,
      examples:(b.examples.requested?"requested":"not requested")+", "+b.examples.failures+" failures; no section attribution",manuscript_unavailable:b.manuscript_unavailable||""});
    blockerList(book,b.blockers,envelope);root.append(book);
    if(b.reviews){
      const rv=b.reviews,reviews=record("Recorded reviews (not acceptance or approval)",{sections:countsText(rv.sections),
        missing_sections:rv.missing.join(", ")||"None",reopened_findings:rv.reopened_findings.join(", ")||"None",carried_forward_findings:rv.carried_forward_findings.join(", ")||"None"});
      root.append(reviews);
    }
    const stages=record("Book-level quality stages",{stages_state:d.stages_state});
    for(const st of d.stages||[])info(stages,st.stage,st.status);
    root.append(stages);
  }
  function render(envelope) {
    const p=envelope.payload||{};
    const root=$("results");
    root.replaceChildren();
    setStatus("Evidence: "+envelope.evidence.status,envelope.evidence.status==="current"?"good":"bad");
    $("notice").textContent=envelope.status==="current"?"Recorded snapshot "+(envelope.evidence.receipt_sha256||"").slice(0,12):"Result: "+envelope.status+". No current projection. Use a fresh CLI verification run.";
    if(envelope.status!=="current"){
      for(const finding of envelope.evidence.findings||[])root.append(element("p",finding,"record alert"));
      if(envelope.evidence.findings_omitted)root.append(element("p",envelope.evidence.findings_omitted+" additional findings omitted."));
      return;
    }
    if(envelope.operation.startsWith("knowledge-")&&p.data){
      graphView(root,envelope,p.data);
      return;
    }
    if(envelope.operation==="overview"&&p.data){
      const d=p.data,cards=element("div",undefined,"cards");
      for(const [k,v] of [["Sections",d.sections],["Parser nodes",d.nodes],["Includes",d.includes],["Missing optional",d.missing_optional]]){
        const c=element("div",undefined,"card");c.append(element("div",k,"muted"),element("div",v,"metric"));cards.append(c);
      }
      root.append(cards,record(d.entry,{edition:envelope.evidence.edition,format:d.format,parser:d.parser,receipt:envelope.evidence.receipt_sha256}));
      return;
    }
    if(envelope.operation==="references"&&p.data){
      referencesView(root,envelope,p.data);
    }else if(envelope.operation==="section-readiness"&&p.data){
      readinessView(root,envelope,p.data);
    }else if(envelope.operation==="pdf-preview"&&p.data){
      const pair=element("div",undefined,"edition-pair");
      for(const row of p.data.pages){
        const item=record(row.edition+" · physical page "+row.physical_page,{width:row.width,height:row.height});
        const image=element("img");
        image.alt="Recorded "+row.edition+" raster of physical page "+row.physical_page;
        image.src="data:image/png;base64,"+row.png_base64;
        image.className="page-raster";
        item.append(image);pair.append(item);
      }
      root.append(element("p","Precomputed sealed raster, not a live PDF renderer or accessibility proof.","muted"),pair);
    }else if(envelope.operation==="section-reference"&&p.data){
      const d=p.data;
      const item=record(d.resolution==="resolved"?"Resolved section":"No unique section",{reference:d.anchor,resolution:d.resolution});
      if(d.section){
        info(item,"Section",d.section.title);
        info(item,"Source",d.section.path||"Unknown");
        action(item,"Open resolved section",{operation:"section",snapshot:envelope.evidence.receipt_sha256,node_index:d.section.node_index});
      }
      root.append(item);
    }else if(Array.isArray(p.sections)){
      for(const s of p.sections){
        const item=record(s.title||"(Untitled section)",{anchor:s.anchor,path:s.path,line:s.line,precision:s.source_precision,depth:s.depth,parent_section:s.parent_section});
        item.classList.add("section-depth-"+Math.min(4,s.depth||0));
        action(item,"Inspect section",{operation:"section",snapshot:envelope.evidence.receipt_sha256,node_index:s.node_index});
        root.append(item);
      }
    }else if(p.data&&Array.isArray(p.data.blocks)){
      for(const b of p.data.blocks){
        const item=record(b.kind+" · "+b.field,{path:b.path,line:b.line,precision:b.source_precision});
        item.append(element("pre",b.text));
        if(b.truncated)item.append(element("p","Excerpt truncated.","muted"));
        if(envelope.operation==="search")reference(item,"Locate matching section",b.anchor,envelope);
        root.append(item);
      }
    }else if(Array.isArray(p.rows)){
      if(envelope.operation==="pdf-comparison")root.append(element("p","Recorded page dimensions and text evidence, not visual equivalence.","muted"));
      if(envelope.operation==="pdf-index")root.append(element("p","Printed labels and physical destination pages are separate. Missing physical page means no recorded target.","muted"));
      if(envelope.operation==="concept-edges")root.append(element("p","Directed relationships on this page; not a complete graph or transitive closure.","muted"));
      for(const row of p.rows){
        if(envelope.operation==="concept-edges"){root.append(edgeView(row));continue;}
        if(envelope.operation==="pdf-comparison"){
          const item=record("Physical page "+row.physical_page,{report_passed:row.report_passed,byte_equal:row.byte_equal});
          const pair=element("div",undefined,"edition-pair");
          pair.append(record("Light",row.light||{state:"Absent"}),record("Dark",row.dark||{state:"Absent"}));
          if(row.light&&row.dark)action(item,"Preview both editions",{operation:"pdf-preview",snapshot:envelope.evidence.receipt_sha256,filter:"both",node_index:row.physical_page});
          item.append(pair);root.append(item);continue;
        }
        if(envelope.operation==="editorial-registry"&&row.entry&&typeof row.entry==="object"){
          // Show each recorded claim or finding field individually (#27).
          const {id,section,...fields}=row.entry;
          const item=record(id||"Recorded "+row.registry+" entry",{registry:row.registry,state:row.state,section,...fields});
          reference(item,"Locate section",section,envelope);
          root.append(item);
          continue;
        }
        const item=record(row.title||row.term||row.name||row.label||row.id||row.rule||row.path||row.entry?.id||row.registry||"Recorded row",row);
        if(envelope.operation==="concepts"&&row.id){
          action(item,"Prerequisite relationships",{operation:"concept-edges",filter:row.id});
          action(item,"Layer membership",{operation:"concept-layers",filter:row.id});
          action(item,"Graph findings",{operation:"concept-findings"});
          reference(item,"Locate definition",row.defined_at,envelope);
        }
        if(["diagnostics","editorial"].includes(envelope.operation))reference(item,"Locate diagnostic section",row.anchor,envelope);
        if(["coverage","coverage-search"].includes(envelope.operation))reference(item,"Locate documented section",row.section,envelope);
        if(envelope.operation==="dependency-edges"){
          if(row.entry)info(item,"Relationship",row.entry+" depends on "+row.label);
          else info(item,"Relationship",row.kind==="global_prefix"?"All entries: literal prefix rule":"All entries: exact global rule");
          if(row.entry)action(item,"Inspect entry dependencies",{operation:"dependency-edges",filter:row.entry});
          if(row.kind==="required"||row.kind==="missing_optional")action(item,"Affected entries",{operation:"dependency-impact",filter:row.label});
        }
        if(envelope.operation==="dependency-impact"&&typeof row.entry==="string")action(item,"Inspect entry dependencies",{operation:"dependency-edges",filter:row.entry});
        if(envelope.operation==="pdf-index"){
          for(const target of row.destinations||[])if(target.physical_page)action(item,"Preview target page "+target.physical_page,{operation:"pdf-preview",snapshot:envelope.evidence.receipt_sha256,filter:state.request.filter,node_index:target.physical_page});
        }
        if(envelope.operation==="pdf-destinations")action(item,"Preview physical page "+row.physical_page,{operation:"pdf-preview",snapshot:envelope.evidence.receipt_sha256,filter:state.request.filter,node_index:row.physical_page});
        if(envelope.operation==="dependencies"&&row.path)action(item,"Affected entries",{operation:"dependency-impact",filter:row.path});
        root.append(item);
      }
    }else if(Array.isArray(p.stages)||Array.isArray(p.blockers)){
      root.append(record("Manual review required",{release_approved:p.release_approved,notice:p.notice}));
      for(const row of p.stages||p.blockers)root.append(record(row.stage,{status:row.status,detail:row.detail}));
    }else{
      root.append(record("Recorded evidence",p));
    }
    if(!root.childNodes.length)root.append(element("p","No matching recorded rows."));
    state.next=p.next_cursor||p.data?.next_cursor||"";
    $("next").hidden=!state.next;
    $("previous").hidden=!state.pages.length;
    $("page-number").textContent=(state.pages.length||state.next)?"Page "+(state.pages.length+1):"";
  }
  async function jobCall(req){
    const response=await fetch("/api/jobs",{method:"POST",headers:{"Content-Type":"application/json","Authorization":"Bearer "+jobToken},body:JSON.stringify(req),cache:"no-store"});
    if(!response.ok){
      let message="Job request unavailable ("+response.status+").";
      if(response.headers.get("Content-Type")?.startsWith("application/json"))message=(await response.json()).message||message;
      throw new Error(message);
    }
    const data=await response.json();
    if(data.schema_version!==1||data.action!==req.action)throw new Error("Unexpected job response.");
    return data.payload;
  }
  function jobButton(parent,label,fn){
    const b=element("button",label);b.addEventListener("click",()=>{if(!state.busy)fn();});parent.append(b);
  }
  async function jobBusy(fn){
    if(state.busy)return;
    state.busy=true;
    $("results").setAttribute("aria-busy","true");
    document.querySelectorAll("button, select, input").forEach(b=>b.disabled=true);
    try{await fn();}catch(e){jobMessage=e.message; $("notice").textContent=jobMessage;}
    finally{state.busy=false;$("results").setAttribute("aria-busy","false");document.querySelectorAll("button, select, input").forEach(b=>b.disabled=false);}
  }
  function showJobs(){
    const root=$("results");root.replaceChildren();
    setStatus("Job supervision · separate authority","neutral");
    $("notice").textContent=jobMessage||"Parser jobs do not update publication evidence or authorize release.";
    if(!jobToken){
      const item=record("Connect an authorized job owner",{scope:"Local parser-only preview"});
      item.append(element("p","Paste the private job credential printed only by an explicitly enabled operator launcher. The ordinary inspection URL grants no job authority.","muted"));
      if(pendingJob)item.append(element("p","A prepared request remains in page memory. Reconnect before checking its durable state.","muted"));
      const label=element("label","Private job credential");label.htmlFor="job-token";
      const input=element("input");input.type="password";input.id="job-token";input.maxLength=64;input.autocomplete="off";input.spellcheck=false;
      item.append(label,input);
      jobButton(item,"Connect",()=>{
        if(!/^[0-9a-f]{64}$/.test(input.value)){$("notice").textContent="Enter the 64-character private job credential.";return;}
        jobToken=input.value;input.value="";jobMessage="";showJobs();
      });
      root.append(item);return;
    }
    const connection=element("div",undefined,"actions");
    jobButton(connection,"Disconnect job credential",()=>{jobToken="";jobMessage="";showJobs();});
    root.append(connection);
    jobBusy(async()=>{
      const list=await jobCall({action:"list"});
      root.append(record("Durable queue",{revision:list.revision,quarantined:list.quarantined,jobs:list.jobs.length,scope:"controlled-parser-only"}));
      const controls=element("div",undefined,"record");
      controls.append(element("h3","Parser operation"));
      if(!list.quarantined){
        if(!pendingJob){
          jobButton(controls,"Prepare parser job",()=>jobBusy(async()=>{
            const input=await jobCall({action:"input"});
            if(input.operation!=="refresh_snapshot"||!/^[0-9a-f]{64}$/.test(input.input_sha256))throw new Error("Invalid input identity.");
            const key=Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,"0")).join("");
            pendingJob={schema_version:1,operation:input.operation,input_sha256:input.input_sha256,idempotency_key:key};
            jobMessage="Prepared only; no job has been submitted.";
          }).then(()=>showJobs()));
        }else{
          info(controls,"Input SHA-256",pendingJob.input_sha256);
          info(controls,"Durable retry key",pendingJob.idempotency_key);
          jobButton(controls,"Submit prepared job",()=>jobBusy(async()=>{
            // Preserve the exact envelope on failure; never silently retry
            // or replace its idempotency key.
            const a=await jobCall({action:"submit",start:pendingJob});
            jobMessage=(a.replay?"Replayed durable job ":"Admitted durable job ")+a.job.id;
            pendingJob=null;
          }).then(()=>showJobs()));
          jobButton(controls,"Discard prepared request",()=>{
            if(confirm("Discard this prepared request and its retry key? Check durable state first if submission may have committed.")){pendingJob=null;showJobs();}
          });
        }
      }else controls.append(element("p","Owner quarantined. Preserve the store; operator recovery is required.","muted"));
      root.append(controls);
      for(const job of list.jobs){
        const item=record(job.operation+" · "+job.state,{id:job.id,input_sha256:job.input_sha256,last_revision:job.last_revision,cancel_requested:job.cancel_requested});
        if(["queued","running"].includes(job.state)&&!job.cancel_requested){
          jobButton(item,"Request cancellation",()=>{
            if(!confirm("Request cancellation of job "+job.id+"? Running cleanup may require operator recovery."))return;
            jobBusy(async()=>{
              const j=await jobCall({action:"cancel",id:job.id});
              jobMessage="Recorded "+j.state+(j.cancel_requested?" · cancellation requested":"");
            }).then(()=>showJobs());
          });
        }
        jobButton(item,"Inspect parser receipt",()=>jobBusy(async()=>{
          const receipt=await jobCall({action:"receipt",id:job.id});
          item.querySelector(".job-receipt")?.remove();
          const p=record("Parser receipt metadata",receipt);p.classList.add("job-receipt");item.append(p);
        }));
        root.append(item);
      }
      if(!list.jobs.length)root.append(element("p","No durable jobs recorded."));
      $("notice").textContent=jobMessage||"Parser jobs are separate from publication verification. Refresh to check committed state.";
    });
  }
  async function load(req) {
    if(state.busy)return;
    state.busy=true;
    document.body.classList.remove("atlas-presentation");
    state.next="";
    $("next").hidden=true;
    $("previous").hidden=true;
    $("page-number").textContent="";
    $("results").replaceChildren();
    $("results").setAttribute("aria-busy","true");
    setStatus("Checking evidence…","busy");
    $("notice").textContent="Reading the bound receipt.";
    document.querySelectorAll("button, select, input").forEach(b=>b.disabled=true);
    try{
      const response=await fetch("/api/query",{method:"POST",headers:{"Content-Type":"application/json","Authorization":"Bearer "+token},body:JSON.stringify(req),cache:"no-store"});
      if(!response.ok){
        let message="Inspection request failed ("+response.status+").";
        if(response.headers.get("Content-Type")?.startsWith("application/json"))message=(await response.json()).message||message;
        throw new Error(message);
      }
      render(await response.json());
    }catch(e){
      setStatus("Inspection unavailable","bad");
      $("notice").textContent=e.message;
      $("results").replaceChildren();
    }finally{
      state.busy=false;
      $("results").setAttribute("aria-busy","false");
      document.querySelectorAll("button, select, input").forEach(b=>b.disabled=false);
    }
  }
  if(!/^[0-9a-f]{64}$/.test(token)){
    setStatus("Session credential missing","bad");
    $("notice").textContent="Open the private launch URL printed by bibliomatics serve. Refreshing the browser loses the in-memory credential.";
    document.querySelectorAll("button").forEach(b=>b.disabled=true);
    return;
  }
  document.querySelectorAll("nav button").forEach(b=>b.addEventListener("click",()=>show({operation:b.dataset.view,...(b.dataset.filter?{filter:b.dataset.filter}:{})})));
  $("page-size").addEventListener("change",()=>{if(!state.busy){const req={...state.request};delete req.cursor;show(req,false)}});
  $("back").addEventListener("click",()=>{if(!state.busy&&state.history.length)show(state.history.pop(),false)});
  $("refresh").addEventListener("click",()=>{if(!state.busy){if(state.operation==="jobs")showJobs();else load(state.request)}});
  $("next").addEventListener("click",()=>{if(!state.busy&&state.next){state.pages.push({...state.request});if(state.pages.length>256)state.pages.shift();state.request={...state.request,cursor:state.next};load(state.request)}});
  $("previous").addEventListener("click",()=>{if(!state.busy&&state.pages.length){state.request=state.pages.pop();load(state.request)}});
  $("filter-form").addEventListener("submit",e=>{
    e.preventDefault();
    if(state.busy)return;
    const key=state.operation==="search"?"query":"filter";
    show({operation:state.operation,[key]:choices[state.operation]?$("filter-choice").value:$("filter").value});
  });
  show({operation:"overview"},false);
})();
