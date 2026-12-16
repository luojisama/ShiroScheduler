'use strict';
const $=id=>document.getElementById(id), names={save:'省电',balanced:'均衡',performance:'性能'};
const text=(id,v)=>$(id).textContent=v;
const watts=v=>v>0?v.toFixed(2)+' W':'—';
let data,busy=false,editing=false;
function exec(args){
 if(!window.ksu?.exec)return Promise.reject(Error('请在支持 WebUI 的 Root 管理器中打开'));
 if(!/^[a-zA-Z0-9_. -]+$/.test(args))return Promise.reject(Error('输入无效'));
 return new Promise((resolve,reject)=>{
 const key='shiro'+Date.now()+Math.floor(Math.random()*10000);
 const timeout=setTimeout(()=>{delete window[key];reject(Error('连接超时'))},6000);
 window[key]=(code,out,err)=>{
 clearTimeout(timeout);delete window[key];
 try{if(+code)throw Error(err||'操作失败');resolve(JSON.parse(out))}catch(e){reject(e)}
 };
 window.ksu.exec('/data/adb/modules/shiro_scheduler/bin/shiroctl '+args,'{}',key);
 });
}
function render(){
 const {config:c,state:s,online}=data,d=s.Device,m=c.Mode,v=c.Limits[m];
 text('device',[d.Model,d.CPU?.Name&&'Snapdragon '+d.CPU.Name].filter(Boolean).join(' · ')||'等待服务启动');
 text('pause',c.Paused?'继续':'暂停');
 const band={save:'60+',balanced:'90–120',performance:'120'};
 text('hz',online&&s.Hz?s.Hz+' Hz · '+(s.RequestHz?'目标 '+band[s.Mode]:'系统'):'—');
 text('collect',c.NoStats?'开启统计':'暂停统计');
 $('excluded').replaceChildren();
 for(const p of Object.keys(c.Excluded||{})){
 const r=document.createElement('div'),b=document.createElement('button');r.className='row';r.style.overflowWrap='anywhere';r.textContent=p;b.textContent='取消排除';b.onclick=()=>run('include '+p);r.append(b);$('excluded').append(r)
 }
 document.querySelectorAll('[data-mode]').forEach(b=>b.setAttribute('aria-pressed',b.dataset.mode===m));
 const avg=online?s.Average:0;
 text('avg',avg?avg.toFixed(2):'—');
 const status={paused:'已暂停',conflict:'检测到 KernelSU Tuner，仅监测',power:'未放电，调度暂停',off:'屏幕已关闭',monitor:'仅监测',meter:'无法读取电量',learning:'正在采集原厂数据',stock:'系统调度',active:avg?(s.Target>0&&avg>s.Target?'高于目标':'运行中'):'正在采样，约需 5 分钟'};
 text('note',!online?'服务未运行':c.Paused?'已暂停':(s.App&&s.Mode!==m?'应用使用'+names[s.Mode]+' · ':'')+(status[s.Status]||'等待采样'));
 if(!editing){
 $('kind').value=v>0?'1':String(v);
 $('value').value=(v>0?v:s.Auto?.[m]||2.65).toFixed(2);
 }
 const custom=$('kind').value==='1';
 $('set').hidden=!custom;$('hint').hidden=!custom;$('auto').hidden=custom;
 $('target').hidden=$('kind').value==='0';
 text('auto',s.Auto?.[m]===0?'不限制':watts(s.Auto?.[m]));
 text('w',online?watts(s.Watts):'—');text('temp',online?s.Temp.toFixed(1)+' °C':'—');
 text('pct',online?s.Percent+'%':'—');
 const mins=Math.round(s.Hours*60);text('hours',avg&&mins?Math.floor(mins/60)+' 小时 '+mins%60+' 分':'—');
 const h=s.History||[],max=Math.max(0,...h);
 $('plot').hidden=h.length<2;
 text('range',h.length<2?'等待两条记录':h.length+' 分钟 · '+watts(Math.min(...h))+' – '+watts(max));
 $('plot').querySelector('polyline').setAttribute('points',h.map((y,i)=>[2+296*i/Math.max(1,h.length-1),86-82*y/max].join(',')).join(' '));
 const apps=$('apps');apps.replaceChildren();
 for(const [p,mode] of Object.entries(c.Apps)){
 const r=document.createElement('div'),b=document.createElement('button');r.className='row';r.textContent=p+' · '+names[mode];b.textContent='移除';b.onclick=()=>run('app '+p+' remove');r.append(b);apps.append(r);
 }
 text('info',[d.SoC,d.Full?d.Full+' mAh':'',...(d.Clusters||[]),d.CPU?.Low?'GB6 多核参考区间 '+d.CPU.Low+'–'+d.CPU.High+' W':'',s.App,'已调节 '+s.Applied+' 项',...(s.Errors||[]).map(p=>'已跳过 '+p)].filter(Boolean).join('\n'));
}
async function run(args='status'){
 if(busy)return;busy=true;
 try{if(args!=='status'){resetBG();if(args==='clear'||args.startsWith('exclude ')){
 generation++;text('study','请稍后刷新分析');text('exportResult','请重新导出');}
 await exec(args);editing=false}
 data=await exec('status');render();text('error','')}
 catch(e){text('error',e.message);if(!data)text('device','未连接')}
 finally{busy=false}
}
document.querySelectorAll('[data-mode]').forEach(b=>b.onclick=()=>run('mode '+b.dataset.mode));
$('kind').onchange=()=>{if(!data)return;editing=true;if($('kind').value==='1'){render();$('value').focus()}else run('limit '+data.config.Mode+' '+$('kind').value)};
$('value').oninput=()=>editing=true;
$('set').onsubmit=e=>{e.preventDefault();run('limit '+data.config.Mode+' '+Number($('value').value).toFixed(2))};
$('rule').onsubmit=e=>{e.preventDefault();const p=$('pkg').value.trim();if(!/^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)+$/.test(p))return text('error','请输入应用包名');run('app '+p+' '+$('profile').value)};
$('pause').onclick=()=>run(data?.config.Paused?'resume':'pause');
$('reset').onclick=()=>$('confirm').showModal();
$('confirm').onclose=()=>{if($('confirm').returnValue==='yes')run('reset')};
let usage={},rest={},bgRequest=0;
function resetBG(){
 bgRequest++;$('bgList').replaceChildren();text('bgInfo','');$('getBG').disabled=false;
}
$('background').ontoggle=()=>{if(!$('background').open)resetBG()};
$('getBG').onclick=async()=>{
 resetBG();const id=bgRequest;
 $('getBG').disabled=true;text('bgInfo','正在读取…');
 try{
 const rows=await exec('background');if(id!==bgRequest)return;
 text('bgInfo',rows.length?'仅显示主用户可独立归属的应用。— 表示未报告。':'系统未提供可用分项，或没有符合条件的应用。');
 const mah=v=>Number.isFinite(v)?v.toFixed(3)+' mAh':'—';
 for(const r of rows){
 const el=document.createElement('p');el.style.overflowWrap='anywhere';
 el.textContent=r.Package;
 const detail=document.createElement('span');detail.className='sub';detail.style.display='block';
 detail.textContent='后台 '+mah(r.BG)+' · 前台服务 '+mah(r.FGS);
 el.append(detail);$('bgList').append(el);
 }
 }catch(e){if(id===bgRequest)text('bgInfo',e.message)}
 finally{if(id===bgRequest)$('getBG').disabled=false}
};


function showUsage(){
 const off=rest[$('date').value];
 text('rest',off?'息屏整机 · 有效放电 '+Math.floor(off.Seconds/60)+' 分 '+off.Seconds%60+' 秒 · '+off.MWh.toFixed(1)+' mWh · '+(off.Seconds>=300&&off.MWh>0?watts(off.MWh*3.6/off.Seconds):'采样不足') :'暂无息屏放电记录');
 if(off?.LongGapSeconds)$('rest').textContent+=' · 长间隔未计 '+timeLabel(off.LongGapSeconds);
 const list=$('list');list.replaceChildren();
 const rows=[];
 for(const [p,modes] of Object.entries(usage[$('date').value]||{})){
 if(data?.config.Excluded?.[p])continue;
 for(const [m,v] of Object.entries(modes))rows.push({p,m,...v});
 }
 if(!rows.length){list.textContent='暂无数据';return}
 for(const v of rows.sort((a,b)=>b.Seconds-a.Seconds)){
 const row=document.createElement('div'),name=document.createElement('div'),detail=document.createElement('p');
 row.style.cssText='border-bottom:1px solid var(--line);padding-top:12px;overflow-wrap:anywhere';
 name.textContent=v.p+' · '+names[v.m];
 const duration=s=>s>=60?Math.floor(s/60)+' 分 '+s%60+' 秒':s+' 秒';
 const power=v.MeterSeconds>=60&&v.MWh>0?watts(v.MWh*3.6/v.MeterSeconds):'采样不足';
 const hist=Object.entries(v.HzSeconds||{}).map(([h,t])=>h+' Hz '+duration(t)).join(' · ');
 detail.className='sub';detail.textContent=duration(v.Seconds)+' · '+power+' · '+v.MWh.toFixed(1)+' mWh\n'+hist;
 row.append(name,detail);list.append(row)
 }
}
async function loadUsage(){
 try{[usage,rest]=await Promise.all([exec('stats'),exec('standby')]);rest=rest||{};const d=$('date'),old=d.value;d.replaceChildren();
 for(const day of Object.keys({...usage,...rest}).sort().reverse())d.add(new Option(day,day));
 if(usage[old]||rest[old])d.value=old;showUsage()
 }catch(e){text('error',e.message)}
}
$('usage').ontoggle=()=>{if($('usage').open)loadUsage()};
$('date').onchange=showUsage;$('refresh').onclick=loadUsage;
$('collect').onclick=()=>run('collect '+(data?.config.NoStats?'on':'off'));
$('omit').onsubmit=async e=>{e.preventDefault();const p=$('exclude').value.trim();if(!/^[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z0-9_]+)+$/.test(p))return text('error','请输入应用包名');await run('exclude '+p);showUsage()};
$('wipe').onclick=()=>$('wipeDialog').showModal();
$('wipeDialog').onclose=async()=>{if($('wipeDialog').returnValue==='yes'){await run('clear');setTimeout(loadUsage,2500)}};
const timeLabel=s=>Math.floor(s/3600)+' 小时 '+Math.floor(s%3600/60)+' 分';
const labels={...names,wifi:'Wi-Fi',cell:'蜂窝',mixed:'混合',idle:'未见流量',unknown:'未知',low:'低',mid:'中',high:'高'};
function groupLines(items){
 return Object.entries(items||{}).map(([key,v])=>[
 labels[key]||key,timeLabel(v.Seconds),v.Seconds>=120?watts(v.MWh*3.6/v.Seconds):'采样不足'
 ].join(' · ')).join('\n');
}
function validation(r){
 if(!r?.TestSeconds)return '等待跨日样本';
 const verdict=r.TestDays<3?'样本较少，继续观察':r.MAE<r.BaseMAE?'分场景误差较低':'历史均值误差更低或相同';
 return r.TestDays+' 个测试日 · '+timeLabel(r.TestSeconds)+'\n分场景 '+r.MAE.toFixed(3)+' W · 历史均值 '+r.BaseMAE.toFixed(3)+' W\n保守选择 '+r.OnlineMAE.toFixed(3)+' W\n'+verdict;
}
let generation=0;
async function review(){
 const id=++generation;
 try{
 const {context:r,legacy:l}=await exec('insights');
 if(id!==generation)return;
 const pct=n=>Math.round(100*n/r.Seconds)+'%';
 const parts=r.Seconds?[
 timeLabel(r.Seconds)+' · '+watts(r.MeanW)+' · 跳过 '+r.Rejected+' 段',
 '持有调节节点 '+pct(r.AppliedSeconds)+' · 有刷新率请求 '+pct(r.RequestedSeconds),
 '预设\n'+groupLines(r.ByMode),
 '接口流量活动\n'+groupLines(r.ByNetwork),
 '背光档位\n'+groupLines(r.ByLight),
 r.Pairs?'同日同应用、网络活动与背光 · '+r.Pairs+' 组\n省电 '+watts(r.MatchedSaveW)+' · 均衡 '+watts(r.MatchedBalancedW)+'\n仅供观察，不能据此认定节电收益。':'暂无两档各满 2 分钟的匹配场景',
 '场景回测 · 平均绝对误差\n'+validation(r)
 ]:['等待新版采集有效亮屏样本'];
 parts.push('应用回测（含旧数据）\n'+validation(l));
 text('study',parts.join('\n\n'));
 }catch(e){if(id===generation)text('study',e.message)}
}
$('research').ontoggle=()=>{if($('research').open)review()};
$('review').onclick=review;
$('export').onclick=async()=>{
 $('export').disabled=true;
 try{text('exportResult','已生成含包名的本地文件，勿公开分享。\n'+await exec('export'))}
 catch(e){text('exportResult',e.message)}finally{$('export').disabled=false}
};
run();setInterval(()=>{if(!document.hidden)run()},5000);
