const {chromium}=require("playwright-core"),assert=require("node:assert/strict");
(async()=>{
const b=await chromium.launch({executablePath:process.env.EDGE,headless:true});
try{
const page=await b.newPage({viewport:{width:360,height:800}});
page.setDefaultTimeout(3000);
await page.addInitScript(()=>{
const c={Mode:"balanced",Limits:{save:-1,balanced:-1,performance:-1},Apps:{}};
const s={Mode:"balanced",Device:{Model:"Xiaomi 17 Pro Max",CPU:{Name:"8 Elite Gen 5"}},Percent:78,Watts:1.83,Average:2.36,Temp:32.6,Hours:8.2,Auto:{balanced:2.65,save:2.41,performance:0},Status:"active",Applied:2};
window.ksu={exec:(command,opt,key)=>{
const [,a,m,x]=command.split(" ");
if(a==="insights")return window[key](0,JSON.stringify({context:{Seconds:3600,MeanW:3.14,AppliedSeconds:1800,RequestedSeconds:900,Rejected:1,ByNetwork:{wifi:{Seconds:3600,MWh:3140}}},legacy:{TestDays:2,TestSeconds:600,MAE:0.7,BaseMAE:0.8,OnlineMAE:0.8}}),"");
if(a==="export")return window[key](0,JSON.stringify("/data/adb/shiro_scheduler/analysis.json"),"");
if(a==="standby")return window[key](0,JSON.stringify({"2026-12-14":{Seconds:600,MWh:50},"2026-12-13":{Seconds:100,MWh:0}}),"");
if(a==="background")return window[key](0,JSON.stringify([{Package:"org.example.player",BG:null,FGS:12.125}]),"");
if(a==="stats")return window[key](0,JSON.stringify({"2026-12-14":{"com.example.reader":{balanced:{Seconds:120,MeterSeconds:120,HzSeconds:{90:80,120:40},MWh:80}}}}),"");
if(a==="mode")c.Mode=m;
if(a==="limit")c.Limits[m]=+x;
if(a==="app"){if(x==="remove")delete c.Apps[m];else c.Apps[m]=x}
window[key](0,JSON.stringify({config:c,state:s,online:true}),"")
}}
});
await page.goto(require("url").pathToFileURL(process.cwd()+"/module/webroot/index.html").href);
await page.waitForSelector('[aria-pressed=true]');
await page.screenshot({path:'dist/preview.png',fullPage:true});
for(const m of ["save","performance","balanced"]){
 await page.click('[data-mode='+m+']');
 await page.selectOption('#kind','1');await page.fill('#value','2.45');await page.click('#set button');
 assert.equal(await page.inputValue('#value'),'2.45');
 assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth));
}
await page.click('#research summary');await page.waitForSelector('#study:not(:empty)');
assert.match(await page.textContent('#study'),/50%/);
assert.match(await page.textContent('#study'),/0.700 W/);
assert.match(await page.textContent('#study'),/Wi-Fi/);
await page.click('#export');assert.match(await page.textContent('#exportResult'),/analysis.json/);
await page.click('#usage summary');await page.waitForSelector('#list p');assert.match(await page.textContent('#list'),/2.40 W/);
assert.match(await page.textContent('#rest'),/0.30 W/);
await page.selectOption('#date','2026-12-13');assert.match(await page.textContent('#rest'),/采样不足/);
await page.click('#background summary');await page.click('#getBG');await page.waitForSelector('#bgList p');
assert.match(await page.textContent('#bgList'),/后台 — · 前台服务 12.125 mAh/);
assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth));
await page.click("summary:text-is('应用设置')");await page.fill('#pkg','com.example.app');await page.click('#rule button');await page.click('#apps button');
assert.equal(await page.locator('#apps button').count(),0);
console.log('UI OK');
}finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
