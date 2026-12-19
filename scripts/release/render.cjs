// Optional maintainer tool. Local HTML rendering only, no web requests.
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const {execFileSync} = require("node:child_process");
const {chromium} = require("playwright");
process.chdir(path.join(__dirname, "../.."));
const assets = "docs/assets";
const logo = fs.readFileSync(assets + "/logo.svg", "utf8");
const transcript = execFileSync("python3", ["-I","scripts/release/demo.py"], {encoding:"utf8"});
const sections = transcript.trim().split("\n\n");
const [bad, good] = [sections[0],sections.at(-1)];
const explain = sections.find(s=>s.includes("PROJECT_VERSION_MISMATCH"));
const lines = explain.split("\n").filter(row=>/Required by|PATH #|Select node /.test(row))
  .map(row=>row.split(" -> ")[0].trim());
if (!bad.includes("20.20.2") || !good.includes("26.12.0") || lines.length!==4)
  throw Error("Review changed Node fixtures before recording");
const escape = s=>s.replaceAll("&","&amp;").replaceAll("<","&lt;").replaceAll(">","&gt;");
const common = `
*{box-sizing:border-box}body{margin:0;background:#0d1120;color:#f3f5fc;font-family:"Helvetica Neue",Arial,sans-serif;overflow:hidden}
.mono,pre,code{font:500 20px Menlo,monospace}svg{display:block}
:root{--mint:#bdfe68;--iris:#b3a1ff;--muted:#aebad3}
`;
function artwork(social,light) {

 const label=light?"Same repo. Different Node.":"Same command. Different Node.";
 return `<style>${common}
 body{background:${light?"#f4f2e9":"#0d1120"};color:${light?"#14192c":"#f7f9ff"}}
 main{width:1280px;height:100vh;position:relative;overflow:hidden}
 .grid{position:absolute;inset:0;background-image:radial-gradient(${light?"#a5abbc":"#364158"} 1.1px,transparent 1.1px);background-size:22px 22px;mask-image:linear-gradient(90deg,transparent 27%,black 80%)}
 .graph{position:absolute;top:50%;transform:translateY(-50%);left:625px;mask-image:linear-gradient(90deg,transparent,black 14%)}
 .word{display:flex;align-items:center;gap:21px;font-size:82px;font-weight:700;letter-spacing:-4px}
 .word svg{width:96px}
 .left{position:absolute;left:${social?100:77}px;top:50%;transform:translateY(-50%)}
 .tag{font-size:34px;font-weight:500;letter-spacing:-1px;margin-top:20px}
 .top{color:${light?"#554196":"#b3a1ff"};letter-spacing:2.6px;font-size:17px;margin-bottom:24px}
 .bottom{font-size:23px;color:${light?"#46526d":"#c0cbe0"};margin-top:24px;line-height:1.5}

 </style><main>
 <div class="grid"></div>
 <svg class="graph" width="660" height="400" viewBox="0 0 660 400">
 <g fill="none" stroke="${light?"#cfd1cc":"#273049"}" stroke-width="2">
 ${Array.from({length:6},(_,i)=>`<path d="M0 ${175-i*11}h70c58 0 70 -94 134 -94h500"/><path d="M0 ${225+i*11}h70c58 0 70 94 134 94h500"/>`).join("")}
 </g>
 <g fill="none" stroke-width="8" stroke-linecap="round">
 <path d="M42 200h60c64 0 62-84 137-84h441" stroke="${light?"#496725":"#bdfe68"}"/>
 <path d="M102 200c64 0 62 84 137 84h441" stroke="${light?"#7151dd":"#b3a1ff"}"/>
 <circle cx="102" cy="200" r="13" fill="#111728" stroke="#fff"/>
 </g>
 <g font-family="Menlo,monospace" fill="white">
 ${["TERMINAL","AGENT"].map((s,i)=>`<g transform="translate(224 ${63+i*168})">
 <rect width="326" height="106" rx="19" fill="#171e34" stroke="#3b4560" stroke-width="2"/>
 <circle cx="29" cy="29" r="6" fill="${i?"#b3a1ff":"#bdfe68"}"/>
 <text x="47" y="35" font-size="17" letter-spacing="2.2" fill="#ced6e9">${s}</text>
 <text x="23" y="78" font-size="32" font-weight="bold">node <tspan fill="${i?"#b3a1ff":"#bdfe68"}">${i?"20.20.2":"26.12.0"}</tspan></text>
 </g>`).join("")}
 </g></svg>
 <div class="left">${social?'<div class="mono top">LOCAL CLI  /  MIT LICENSE</div>':""}
 <div class="word">${logo}ShellDrift</div><div class="tag">${label}</div>
 ${social?'<div class="bottom">Compare your terminal with Claude Code<br>and Codex in the same project.</div>':""}</div>
 </main>`;
}
function frame(i) {
 const steps = [
  ["01","Check the agent environment","shelldrift check --strict --brief",bad],
  ["02","Find the earlier PATH entry","shelldrift explain node",lines.join("\n")],
  ["03","Restore PATH and check again","shelldrift check --strict --brief",good],
 ];
 const [number,title,command,output]=steps[i];
 const accent=["#ffb18c","#b3a1ff","#bdfe68"][i];
 return `<style>${common}
 body{padding:38px 50px}
 header{display:flex;align-items:center;gap:23px;font-size:39px;letter-spacing:-1px;font-weight:600}
 .num{color:${accent};font-size:25px}
 section{background:#151c2e;border:2px solid #2e3a55;border-radius:18px;margin-top:27px;height:332px;padding:30px}
 pre{margin:0;font-size:22px;line-height:1.60;white-space:pre-wrap;color:#e8ecfa}
 b{color:${accent}}.prompt{color:#bdfe68;margin-bottom:22px}
 footer{display:flex;align-items:center;justify-content:space-between;color:#b4c2dc;margin-top:24px;font-size:19px}
 .progress{display:flex;gap:8px}.bar{height:6px;width:58px;background:#37415c;border-radius:4px}
 </style><header><span class="mono num">${number} / 03</span>${title}</header>
 <section><pre class="prompt">$ ${command}</pre><pre id="text">${escape(output).replace(/ERROR|PASS|DIFFERENCES|MATCH|20\.20\.2|26\.12\.0|PATH #1/g,"<b>$&</b>")}</pre></section>
 <footer class="mono">Controlled PATH demo · Node &gt;=22 &lt;27 · Output excerpts<div class="progress">${steps.map((_,j)=>`<div class="bar" style="background:${j<=i?accent:""}"></div>`).join("")}</div></footer>`;
}
(async()=>{
 const tmp=fs.mkdtempSync(path.join(os.tmpdir(),"shelldrift-render-"));
 const browser=await chromium.launch({channel:"chrome",headless:true,chromiumSandbox:true});
 try {
  const page=await browser.newPage({offline:true});
  async function render(html,width,height,filename){
   await page.setViewportSize({width,height});
   await page.setContent('<!doctype html><meta charset="utf-8">'+html);
   await page.evaluate(()=>document.fonts.ready);
   if(await page.evaluate(()=>{const e=document.querySelector("#text");return e&&(e.scrollWidth>e.clientWidth||e.getBoundingClientRect().bottom>document.querySelector("section").getBoundingClientRect().bottom)}))throw Error("Demo text overflow");
   await page.screenshot({path:filename});
  }
  await render(artwork(false,false),1280,352,assets+"/banner.png");
  await render(artwork(true,false),1280,640,assets+"/social.png");
  await render(artwork(true,true),1280,640,assets+"/social-light.png");
  for(let i=0;i<3;i++) await render(frame(i),1160,540,path.join(tmp,i+".png"));
  execFileSync("ffmpeg",["-loglevel","error","-y","-framerate","1/4","-i",path.join(tmp,"%d.png"),
    "-filter_complex","split[a][b];[a]palettegen[p];[b][p]paletteuse=dither=none","-loop","0",assets+"/demo.gif"]);
 } finally {await browser.close();fs.rmSync(tmp,{recursive:true,force:true});}
})().catch(e=>{console.error(e);process.exitCode=1});
