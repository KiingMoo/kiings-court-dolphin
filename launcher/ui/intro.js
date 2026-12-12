/* Kiing's Court match intro. Shown full-screen while two players get into a game: both profiles, a
   real loading bar, original synthesized sounds, then a 3-2-1 and tip-off. The player never sees how the
   connection works; every message is game language. API: window.kcIntro */
(function(){
"use strict";
const MIN_MS=9500;                       // earliest the countdown may start (a proper pre-game moment)
const TIPS=[
 ["TIP","Tricks and dunks fill your Gamebreaker meter."],
 ["REP","Win streaks earn bonus rep. Three in a row and it adds up fast."],
 ["REP","Clutch wins, three points or less, earn a bonus."],
 ["REP","Your first win of the day earns a rep bonus."],
 ["REP","Ranked games pay 1.5x rep."],
 ["REP","Beat a higher-rated rival for the Giant Slayer bonus."],
 ["TIP","Set up the dunk: run tricks first, then go up for the big one."],
 ["TIP","Every rep level has a new badge to flex on the leaderboard."]
];
const STAGES=[[0,"Locking in the court"],[25,"Setting up the court"],[50,"Rival heading to the court"],[75,"Rival locked in"],[90,"Warming up the ball"],[100,"Tip-off"]];
let root=null,S=null,AC=null,noiseCache=null;

/* ---------------- sound: original, synthesized ---------------- */
const muted=()=>{try{return localStorage.getItem("kcmute")==="1"}catch(e){return false}};
function ac(){if(!AC){try{AC=new (window.AudioContext||window.webkitAudioContext)()}catch(e){}}if(AC&&AC.state==="suspended")AC.resume().catch(()=>{});return AC}
function noise(){const c=ac();if(!noiseCache||noiseCache.c!==c){const b=c.createBuffer(1,c.sampleRate*2,c.sampleRate),x=b.getChannelData(0);for(let i=0;i<x.length;i++)x[i]=Math.random()*2-1;noiseCache={c,b}}const s=c.createBufferSource();s.buffer=noiseCache.b;s.loop=true;return s}
const jit=f=>f*(0.97+Math.random()*0.06);
const snd={
 whoosh(up){if(muted()||!ac())return;const c=AC,n=noise(),f=c.createBiquadFilter(),g=c.createGain(),t=c.currentTime;f.type="bandpass";f.Q.value=.6;
  f.frequency.setValueAtTime(up?200:1300,t);f.frequency.exponentialRampToValueAtTime(up?1300:200,t+.55);g.gain.setValueAtTime(.0001,t);g.gain.exponentialRampToValueAtTime(.3,t+.18);g.gain.exponentialRampToValueAtTime(.0001,t+.6);
  n.connect(f);f.connect(g);g.connect(c.destination);n.start(t);n.stop(t+.7)},
 impact(){if(muted()||!ac())return;const c=AC,t=c.currentTime,o=c.createOscillator(),g=c.createGain();o.type="sine";o.frequency.setValueAtTime(120,t);o.frequency.exponentialRampToValueAtTime(34,t+.6);
  g.gain.setValueAtTime(.95,t);g.gain.exponentialRampToValueAtTime(.001,t+.7);o.connect(g);g.connect(c.destination);o.start(t);o.stop(t+.75);
  const n=noise(),lp=c.createBiquadFilter(),ng=c.createGain();lp.type="lowpass";lp.frequency.setValueAtTime(900,t);lp.frequency.exponentialRampToValueAtTime(100,t+.4);ng.gain.setValueAtTime(.45,t);ng.gain.exponentialRampToValueAtTime(.001,t+.42);n.connect(lp);lp.connect(ng);ng.connect(c.destination);n.start(t);n.stop(t+.5);
  const k=c.createOscillator(),kg=c.createGain();k.type="sine";k.frequency.setValueAtTime(420,t);k.frequency.exponentialRampToValueAtTime(110,t+.09);kg.gain.setValueAtTime(.12,t);kg.gain.exponentialRampToValueAtTime(.001,t+.12);k.connect(kg);kg.connect(c.destination);k.start(t);k.stop(t+.15)},
 tick(f){if(muted()||!ac())return;const c=AC,t=c.currentTime,o=c.createOscillator(),g=c.createGain();o.type="sine";o.frequency.value=jit((f||1300)*.33);g.gain.setValueAtTime(.04,t);g.gain.exponentialRampToValueAtTime(.001,t+.06);o.connect(g);g.connect(c.destination);o.start(t);o.stop(t+.08)},
 chime(){if(muted()||!ac())return;const c=AC;[392,523].forEach((f,i)=>{const o=c.createOscillator(),g=c.createGain(),t=c.currentTime+i*.09;o.type="triangle";o.frequency.value=f;g.gain.setValueAtTime(.001,t);g.gain.exponentialRampToValueAtTime(.09,t+.02);g.gain.exponentialRampToValueAtTime(.001,t+.55);o.connect(g);g.connect(c.destination);o.start(t);o.stop(t+.6)})},
 beep(f,len){if(muted()||!ac())return;const c=AC,t=c.currentTime,o=c.createOscillator(),g=c.createGain();o.type="triangle";o.frequency.value=f*.62;g.gain.setValueAtTime(.001,t);g.gain.exponentialRampToValueAtTime(.12,t+.015);g.gain.setValueAtTime(.12,t+len-.04);g.gain.exponentialRampToValueAtTime(.001,t+len);o.connect(g);g.connect(c.destination);o.start(t);o.stop(t+len+.02)},
 horn(){if(muted()||!ac())return;const c=AC,t=c.currentTime,lp=c.createBiquadFilter(),g=c.createGain();lp.type="lowpass";lp.frequency.setValueAtTime(500,t);lp.frequency.exponentialRampToValueAtTime(1200,t+.12);
  g.gain.setValueAtTime(.001,t);g.gain.exponentialRampToValueAtTime(.2,t+.04);g.gain.exponentialRampToValueAtTime(.001,t+.85);lp.connect(g);g.connect(c.destination);
  [233.1,349.2,466.2,587.3].forEach(f=>{const o=c.createOscillator();o.type="sawtooth";o.frequency.value=f;o.connect(lp);o.start(t);o.stop(t+.9)});snd.impact()},
 riser(){return null;const c=AC,t=c.currentTime,o=c.createOscillator(),lp=c.createBiquadFilter(),g=c.createGain();o.type="triangle";o.frequency.setValueAtTime(48,t);o.frequency.exponentialRampToValueAtTime(130,t+9);
  lp.type="lowpass";lp.frequency.setValueAtTime(160,t);lp.frequency.exponentialRampToValueAtTime(520,t+9);g.gain.setValueAtTime(.0001,t);g.gain.exponentialRampToValueAtTime(.06,t+3);o.connect(lp);lp.connect(g);g.connect(c.destination);o.start(t);
  return {stop(){try{const n=c.currentTime;g.gain.cancelScheduledValues(n);g.gain.setValueAtTime(g.gain.value||.05,n);g.gain.exponentialRampToValueAtTime(.0001,n+.25);o.stop(n+.3)}catch(e){}}}},
 crowd(){return null;const c=AC,t=c.currentTime,n=noise(),bp=c.createBiquadFilter(),g=c.createGain();bp.type="bandpass";bp.frequency.value=950;bp.Q.value=.35;g.gain.setValueAtTime(.0001,t);g.gain.exponentialRampToValueAtTime(.045,t+3.5);
  n.connect(bp);bp.connect(g);g.connect(c.destination);n.start(t);const sw=setInterval(()=>{try{const u=c.currentTime;g.gain.cancelScheduledValues(u);g.gain.setValueAtTime(g.gain.value,u);g.gain.linearRampToValueAtTime(.045+Math.random()*.05,u+.6);g.gain.linearRampToValueAtTime(.04,u+2)}catch(e){}},2600);
  return {stop(){clearInterval(sw);try{const u=c.currentTime;g.gain.cancelScheduledValues(u);g.gain.setValueAtTime(g.gain.value||.04,u);g.gain.exponentialRampToValueAtTime(.0001,u+.8);n.stop(u+.9)}catch(e){}}}}
};

/* ---------------- helpers ---------------- */
const $=(sel,r)=>(r||root).querySelector(sel);
function el(tag,cls,text){const e=document.createElement(tag);if(cls)e.className=cls;if(text!=null)e.textContent=text;return e}
const lvl=rep=>window.kcLevelInfo?window.kcLevelInfo(rep||0):{level:1,name:"Grunt 1"};
const badge=L=>window.kcBadge?window.kcBadge(L):"";
const flame='<svg class="fl" viewBox="0 0 18 22"><defs><linearGradient id="kcfl" x1="0" y1="1" x2="0" y2="0"><stop offset="0" stop-color="#ff4d00"/><stop offset=".6" stop-color="#ff9a1f"/><stop offset="1" stop-color="#ffe27a"/></linearGradient></defs><path d="M9 1C10 6 15 8 15 14A6 6 0 0 1 3 14C3 11 5 9.5 6 7C7 9 8 9 8.5 8C9 6 8 3.5 9 1Z" fill="url(#kcfl)"/></svg>';
function countTo(node,to,fmt,ms){const t0=performance.now(),from=0;let last=-1;(function f(){const now=performance.now(),k=Math.max(0,Math.min(1,(now-t0)/ms)),e=1-Math.pow(1-k,3),v=from+(to-from)*e;node.textContent=fmt(v);const step=Math.floor(k*8);if(step!==last&&k<1){last=step;snd.tick(1100+step*90)}if(k<1)requestAnimationFrame(f);else node.textContent=fmt(to)})(t0)}

/* ---------------- build ---------------- */
function profilesOf(r){
 const names=r.players||[],pf=r.profiles||[];
 return names.map((n,i)=>Object.assign({name:n,rep:0,elo:0,w:0,l:0,streak:0,rank:null,ranked:0,ppg:null},pf[i]||{},{name:(pf[i]&&pf[i].name)||n,idx:i}));
}
function card(p,side,small,tag){
 const L=lvl(p.rep),c=el("div","pc "+side+(small?" sm":""));
 c.append(el("span","tag",tag));
 const bd=el("div","bd");bd.append(el("div","glow"),el("div","ring"));const sv=el("div");sv.style.cssText="position:relative;width:62%;height:62%;display:grid;place-items:center";sv.innerHTML=badge(L.level);sv.firstChild&&(sv.firstChild.style.cssText="width:100%;height:100%");bd.append(sv);c.append(bd);
 c.append(el("div","nm",p.name),el("div","lv",L.name));
 {
  const rec=el("div","rec"+(small?" cs":""));
  const a=el("div");a.append(el("b",null,p.w+"-"+p.l),el("small",null,"RECORD"));
  const b=el("div","st");const bb=el("b");bb.innerHTML=(p.streak>=3?flame.replace('class="fl"','class="fl hot"'):(p.streak>0?flame:""))+"W"+p.streak;b.append(bb,el("small",null,"STREAK"));
  const d=el("div");d.append(el("b",null,p.rank?("#"+p.rank):"--"),el("small",null,"RANK"));
  rec.append(a,b,d);c.append(rec);
 }
 return c;
}
const avg=(ps,f)=>{const v=ps.map(f).filter(x=>x!=null&&!isNaN(x));return v.length?v.reduce((a,b)=>a+b,0)/v.length:null};
const ROWS=[
 ["REP LEVEL",p=>lvl(p.rep).level,v=>Math.round(v)],
 ["RATING",p=>p.elo,v=>Math.round(v)],
 ["WIN %",p=>(p.w+p.l)?p.w/(p.w+p.l)*100:0,v=>Math.round(v)+"%"],
 ["WIN STREAK",p=>p.streak,v=>Math.round(v)],
 ["POINTS / GAME",p=>p.ppg,v=>v.toFixed(1)]
];


/* ---------------- 2K-style broadcast commentary + spotlight alternation ---------------- */
function startCaptions(lines,cards){
 if(!S||!root)return;const cap=el("div","in-cap"),tx=el("div","in-cap-t");cap.append(el("span","in-cap-k","LIVE"),tx);S.nodes.ui.append(cap);
 let i=0,tmr=null;
 const say=()=>{if(!S)return;const words=lines[i%lines.length].split(" ");i++;let n=0;tx.textContent="";cap.classList.add("on");clearInterval(tmr);
  tmr=setInterval(()=>{if(!S||!root){clearInterval(tmr);return}n++;tx.textContent=words.slice(0,n).join(" ");if(n%3===0)snd.tick(1500);if(n>=words.length)clearInterval(tmr)},170);S.timers.push(tmr);
  if(cards&&cards.length>1){const f=(i-1)%cards.length;cards.forEach((c,k)=>{c.classList.toggle("focus",k===f);c.classList.toggle("dim",k!==f)})}};
 say();const iv=setInterval(()=>{if(!S||!root){clearInterval(iv);return}say()},5200);S.timers.push(iv);
}
const dayName=()=>["Sunday","Monday","Tuesday","Wednesday","Thursday","Friday","Saturday"][new Date().getDay()];
let S_pg=()=>{};
function start(r,me,opts){
 hide(true);opts=opts||{};
 const P=profilesOf(r),n=P.length;
 let mine=r.size===1?(+r.team||0):P.findIndex(p=>p.name===me);if(mine<0)mine=0;
 const myTeam=(r.size===1?mine:(r.team!=null?(+r.team)%2:mine%2)),L=P.filter(p=>p.idx%2===1),R=P.filter(p=>p.idx%2===0); /* Home is always on the RIGHT, Away on the LEFT */
 const tagFor=p=>p.idx===mine?"YOU":(p.idx%2===myTeam?"TEAMMATE":"RIVAL");
 root=el("div");root.id="kcIntro";if(r.size===2)root.classList.add("q4");
 const world=el("div","in-world");world.append(el("div","in-sky"),el("div","in-mark","KIING'S COURT"),el("div","in-floor"),el("div","in-fade"),el("div","in-beam a"),el("div","in-beam b"));
 const fx=el("canvas","in-fx");world.append(fx);
 const ui=el("div","in-ui");
 const top=el("div","in-top");const logo=el("div","in-logo");logo.innerHTML="KIING'S <b>COURT</b>";
 const mode=el("div","in-mode");mode.append(el("span",null,r.size===2?"2 v 2":(r.mode==="ranked"?"RANKED MATCH":"CASUAL MATCH")));
 const leave=el("button","in-leave","Leave match");leave.onclick=()=>{hide();opts.onLeave&&opts.onLeave()};
 top.append(logo,mode,leave);
 const mid=el("div","in-mid");
 const tl=el("div","in-team"),tr=el("div","in-team");
 L.forEach(p=>tl.append(card(p,"l",L.length>1,tagFor(p))));
 R.forEach(p=>tr.append(card(p,"r",R.length>1,tagFor(p))));
 const ctr=el("div","in-center");ctr.append(el("div","in-vs","VS"));
 const cmp=el("div","in-cmp");const rows=[];
 ROWS.forEach(([lab,f,fmt])=>{
  const a=avg(L,f),b=avg(R,f),row=el("div","cr");
  const vl=el("div","v","--"),vr=el("div","v","--"),bl=el("div","bar l"),br=el("div","bar r"),il=el("i"),ir=el("i");
  bl.append(il);br.append(ir);row.append(vl,bl,el("div","lab",lab),br,vr);cmp.append(row);rows.push({row,a,b,fmt,vl,vr,bl,br,il,ir});
 });
 const homeIsMine=myTeam===0,mySide=homeIsMine?"HOME":"AWAY",rvSide=homeIsMine?"AWAY":"HOME";
 tl.prepend(el("div","in-side away","AWAY"));tr.prepend(el("div","in-side home","HOME"));
 const sideBan=el("div","in-sidebanner "+mySide.toLowerCase());sideBan.innerHTML="YOU ARE <b>"+mySide+"</b><span class=\"sb2\">"+(mySide==="HOME"?"CHOOSE THE RIGHT SIDE &#9654;":"&#9664; CHOOSE THE LEFT SIDE")+"</span><span class=\"sb3\">"+(mySide==="HOME"?"Home is always on the right of the screen":"Away is always on the left of the screen")+"</span>";ui.append(sideBan);
 /* rotating pages: comparison, records, rank (one display after another until the game loads) */
 const pg=el("div","in-pages");cmp.classList.add("pgi","on");pg.append(cmp);
 const mk=(title,rowsF)=>{const d=el("div","pgi");d.append(el("div","pgt",title));rowsF.forEach(([lab,x,y])=>{const rw=el("div","pgr");rw.append(el("b",null,x),el("span",null,lab),el("b",null,y));d.append(rw)});pg.append(d);return d};
 const tot=(ps,f)=>ps.reduce((q,w)=>q+(f(w)||0),0),bestOf=(ps,f)=>Math.max.apply(null,ps.map(f));
 mk("CAREER RECORD",[["WINS",tot(L,p=>p.w),tot(R,p=>p.w)],["LOSSES",tot(L,p=>p.l),tot(R,p=>p.l)],["GAMES",tot(L,p=>p.w+p.l),tot(R,p=>p.w+p.l)],["WIN STREAK",bestOf(L,p=>p.streak||0),bestOf(R,p=>p.streak||0)]]);
 mk("STANDINGS",[["BOARD RANK",L.length&&L[0].rank?"#"+L[0].rank:"--",R.length&&R[0].rank?"#"+R[0].rank:"--"],["RATING",Math.round(avg(L,p=>p.elo)||0),Math.round(avg(R,p=>p.elo)||0)],["REP LEVEL",lvl(avg(L,p=>p.rep)||0).name,lvl(avg(R,p=>p.rep)||0).name]]);
 let pgI=0;const pgs=[...pg.children];
 S_pg=()=>{if(!S)return;pgs[pgI].classList.remove("on");pgI=(pgI+1)%pgs.length;pgs[pgI].classList.add("on");snd.tick(900)};
 ctr.append(pg);mid.append(tl,ctr,tr);
 const bot=el("div","in-bot");const lb=el("div","lb");const fill=el("div","lb-fill");lb.append(fill,el("div","lb-gloss"));const pct=el("div","lb-pct","0%");lb.append(pct);
 const info=el("div","in-info");const stg=el("div","in-stage","Locking in the court");const tip=el("div","in-tip");info.append(stg,tip);bot.append(lb,info);
 ui.append(top,mid,bot);
 const cd=el("div","in-cd");const flash=el("div","in-flash");
 root.append(world,el("div","in-vig"),ui,cd,flash);
 document.body.append(root);
 S={t0:performance.now(),target:0,shown:0,tAt:performance.now(),minTime:MIN_MS,opp:false,goCb:null,cdStarted:false,ended:false,timers:[],nodes:{fill,pct,stg,tip,ui,cd,flash,fx},rows,tipI:Math.floor(Math.random()*TIPS.length),opts,fxp:null,crossed:0,done:false,phase:""};
 const at=(ms,fn)=>S.timers.push(setTimeout(fn,ms));
 requestAnimationFrame(()=>root.classList.add("on"));
 at(80,()=>{snd.whoosh(true)});
 at(260,()=>{root.classList.add("s1");snd.whoosh(true);S.crowd=snd.crowd()});
 at(420,()=>{S.riser=snd.riser()});
 at(1250,()=>{root.classList.add("s2");flash.classList.add("go");ui.classList.add("shake");snd.impact()});
 rows.forEach((o,i)=>at(1750+i*340,()=>{
  o.row.classList.add("show");
  const a=o.a,b=o.b,top=Math.max(a||0,b||0),wa=top>0?Math.max(a>0?8:0,(a||0)/top*100):0,wb=top>0?Math.max(b>0?8:0,(b||0)/top*100):0;
  requestAnimationFrame(()=>{o.il.style.width=wa+"%";o.ir.style.width=wb+"%"});
  if(a!=null&&b!=null&&a!==b){(a>b?o.bl:o.br).classList.add("win");(a>b?o.vl:o.vr).classList.add("win")}
  if(a!=null)countTo(o.vl,a,o.fmt,800);else o.vl.textContent="--";
  if(b!=null)countTo(o.vr,b,o.fmt,800);else o.vr.textContent="--";
 }));
 showTip();S.tipT=setInterval(showTip,9000);S.timers.push(setInterval(()=>S_pg(),3400));
 S.pollT=setInterval(poll,700);
 {const a=L[0],b=R[0],A=L.length>1?L.map(p=>p.name).join(" and "):(a?a.name:"YOU"),B=R.length>1?R.map(p=>p.name).join(" and "):(b?b.name:"RIVAL"),la=lvl(a?a.rep:0).name,lb2=lvl(b?b.rep:0).name;
  const rec=q=>q?q.w+" and "+q.l:"fresh";
  startCaptions(["Welcome to Kiing's Court, live on a "+dayName()+" night. "+A+" versus "+B+".",
   "The "+la+" "+A+" ("+rec(a)+") versus the "+lb2+" "+B+" ("+rec(b)+").",
   (a&&b&&a.elo!==b.elo?((a.elo>b.elo?A:B)+" comes in with the higher rating."):"These two are dead even on the rating."),
   "It's coming your way on Kiing's Court. Get ready for tip-off."],[...root.querySelectorAll(".pc.l")].slice(0,1).concat([...root.querySelectorAll(".pc.r")].slice(0,1)))}
 initFx(fx);
 S.raf=requestAnimationFrame(frame);
 document.addEventListener("keydown",onKey);
 stage(8);
}
function onKey(e){if(e.key==="Escape"&&S&&!S.cdStarted&&!S.opp){const b=$(".in-leave");b&&b.click()}}
function showTip(){if(!S)return;const t=TIPS[S.tipI++%TIPS.length],n=S.nodes.tip;n.style.opacity=0;setTimeout(()=>{if(!S)return;n.textContent="";const b=el("b",null,t[0]);n.append(b,document.createTextNode(t[1]));n.style.opacity=1},340)}

/* ---------------- progress ---------------- */
function stage(v){
 if(!S)return;
 v=Math.max(S.target,Math.min(100,v));if(v===S.target)return;
 S.target=v;S.tAt=performance.now();
 const crossed=[25,50,75].filter(x=>v>=x).length;if(crossed>S.crossed){S.crossed=crossed;snd.chime()}
}
function frame(now){
 if(!S)return;
 const creep=S.target>=100?0:Math.min(7,(now-S.tAt)/1000*.55),goal=Math.min(S.target>=100?100:99,S.target+creep);
 S.shown+=(goal-S.shown)*Math.min(1,.07);
 if(S.target>=100&&S.shown>99.4)S.shown=100;
 const p=Math.max(0,Math.min(100,S.shown)),{fill,pct,stg}=S.nodes;
 fill.style.width=p+"%";pct.textContent=Math.floor(p)+"%";
 let lab=STAGES[0][1];for(const s of STAGES)if(p>=s[0]&&(s[0]<100||p>=99.5))lab=s[1];
 if(stg.dataset.l!==lab){stg.dataset.l=lab;stg.firstChild?stg.firstChild.nodeValue=lab:stg.textContent=lab}
 drawFx(now);
 S.raf=requestAnimationFrame(frame);
}
/* floating embers */
function initFx(cv){const d=Math.min(2,window.devicePixelRatio||1);function rs(){cv.width=cv.clientWidth*d;cv.height=cv.clientHeight*d}rs();window.addEventListener("resize",rs);
 S.fxp=Array.from({length:70},()=>({x:Math.random(),y:Math.random(),v:.02+Math.random()*.08,r:.6+Math.random()*2.2,a:.2+Math.random()*.6,s:Math.random()*6,hot:Math.random()<.6}));S.fxd=d}
function drawFx(now){const cv=S.nodes.fx,c=cv.getContext("2d");if(!c)return;const w=cv.width,h=cv.height,d=S.fxd;c.clearRect(0,0,w,h);c.globalCompositeOperation="lighter";
 S.fxp.forEach(p=>{p.y-=p.v/60;p.x+=Math.sin(now/1500+p.s)*.0004;if(p.y<-.02){p.y=1.02;p.x=Math.random()}const x=p.x*w,y=p.y*h,tw=.6+.4*Math.sin(now/300+p.s);
  const g=c.createRadialGradient(x,y,0,x,y,p.r*5*d);g.addColorStop(0,(p.hot?"rgba(255,170,80,":"rgba(130,210,255,")+(p.a*tw)+")");g.addColorStop(1,"rgba(0,0,0,0)");c.fillStyle=g;c.beginPath();c.arc(x,y,p.r*5*d,0,6.3);c.fill()})}

/* ---------------- flow ---------------- */
function lockLeave(){const b=root&&$(".in-leave");if(b){b.style.display="none"}}
function opponentIn(go){if(!S)return;lockLeave();S.opp=true;S.goCb=go||null;stage(78);tryCountdown()}
function joined(){if(!S)return;lockLeave();S.opp=true;stage(78);tryCountdown()}
function tryCountdown(){
 if(!S||S.cdStarted||S.cdArmed||!S.opp)return;S.cdArmed=true;
 const wait=Math.max(0,S.minTime-(performance.now()-S.t0));
 S.timers.push(setTimeout(()=>{stage(93);S.timers.push(setTimeout(countdown,900))},Math.max(0,wait-900)));
}
function countdown(){
 if(!S||S.cdStarted)return;S.cdStarted=true;
 const cd=S.nodes.cd;if(S.riser){S.riser.stop();S.riser=null}
 const show=(txt,tip)=>{const s=el("span",tip?"tip":"",txt);cd.innerHTML="";cd.append(s);void s.offsetWidth;s.classList.add("pop")};
 [3,2,1].forEach((k,i)=>S.timers.push(setTimeout(()=>{show(String(k));snd.beep(520+i*90,.22);stage(93+(i+1)*2)},i*1000)));
 S.timers.push(setTimeout(()=>{show("TIP-OFF!",true);snd.beep(1040,.5);snd.horn();stage(100);S.nodes.flash.classList.remove("go");void S.nodes.flash.offsetWidth;S.nodes.flash.classList.add("go");S.nodes.ui.classList.remove("shake");void S.nodes.ui.offsetWidth;S.nodes.ui.classList.add("shake");
  try{S.goCb&&S.goCb()}catch(e){}
  S.timers.push(setTimeout(()=>{if(S)fadeOut()},26000)); // safety: never stay on screen forever
 },3000));
}
function poll(){
 if(!S)return;
 fetch("/api/online/netstat").then(r=>r.json()).then(n=>{
  if(!S)return;
  const ph=n.phase||"";
  if((ph==="starting"||ph==="playing")&&!S.cdStarted){S.opp=true;S.cdStarted=true;if(S.riser){S.riser.stop();S.riser=null}stage(100);S.nodes.cd.innerHTML="";const s=el("span","tip","TIP-OFF!");S.nodes.cd.append(s);void s.offsetWidth;s.classList.add("pop");snd.horn()}
  if(ph==="playing"&&!S.fading){S.fading=true;S.timers.push(setTimeout(fadeOut,1400))}
 }).catch(()=>{});
}
function fadeOut(){if(!root)return;root.classList.add("out");setTimeout(()=>hide(),1000)}
function fail(msg,onBack){
 if(!root)return;const f=el("div","in-fail"),b=el("div");b.append(el("h3",null,"Court not ready"),el("p",null,msg||"Something went wrong getting you into the game."));
 const btn=el("button",null,"Back to lobby");btn.onclick=()=>{hide();onBack&&onBack()};b.append(btn);f.append(b);root.append(f);
 if(S){S.cdStarted=true;if(S.riser){S.riser.stop();S.riser=null}}
}
function hide(quick){
 document.removeEventListener("keydown",onKey);
 if(S){S.timers.forEach(clearTimeout);clearInterval(S.tipT);clearInterval(S.pollT);cancelAnimationFrame(S.raf);if(S.riser)S.riser.stop();if(S.crowd)S.crowd.stop()}
 const r=root;root=null;S=null;if(r)r.remove();
}

/* ---------------- searching phase: plays while queued, before a rival is found ---------------- */
function searching(me,opts){
 hide(true);opts=opts||{};
 root=el("div");root.id="kcIntro";root.classList.add("srch");
 const world=el("div","in-world");world.append(el("div","in-sky"),el("div","in-mark","KIING'S COURT"),el("div","in-floor"),el("div","in-fade"),el("div","in-beam a"),el("div","in-beam b"));
 const fx=el("canvas","in-fx");world.append(fx);
 const ui=el("div","in-ui"),top=el("div","in-top"),logo=el("div","in-logo");logo.innerHTML="KIING'S <b>COURT</b>";
 const mode=el("div","in-mode");mode.append(el("span",null,"FINDING A RIVAL"));
 const leave=el("button","in-leave","Leave queue");leave.onclick=()=>{hide();opts.onLeave&&opts.onLeave()};
 top.append(logo,mode,leave);
 const mid=el("div","in-mid"),tl=el("div","in-team"),tr=el("div","in-team");
 const mine=card({name:me||"YOU",rep:0,w:0,l:0,streak:0,rank:null},"l",false,"YOU");
 tl.append(mine);
 const rv=el("div","pc r unk");rv.append(el("span","tag","RIVAL"));
 const bd=el("div","bd");bd.append(el("div","glow"),el("div","ring"),el("div","q","?"));
 rv.append(bd,el("div","nm","Scouting"),el("div","lv","Searching the lobby"));
 const rec=el("div","rec");[["--","RECORD"],["--","STREAK"],["--","RANK"]].forEach(a=>{const d=el("div");d.append(el("b",null,a[0]),el("small",null,a[1]));rec.append(d)});rv.append(rec);
 tr.append(rv);
 const ctr=el("div","in-center");ctr.append(el("div","in-vs","VS"));
 const pg=el("div","in-pages");ctr.append(pg);
 mid.append(tl,ctr,tr);
 const bot=el("div","in-bot"),info=el("div","in-info"),stg=el("div","in-stage","Searching for a rival"),tip=el("div","in-tip");
 const lb=el("div","lb srch-bar");lb.append(el("div","lb-fill srch-fill"),el("div","lb-gloss"));
 info.append(stg,tip);bot.append(lb,info);
 ui.append(top,mid,bot);
 const cd=el("div","in-cd"),flash=el("div","in-flash");
 root.append(world,el("div","in-vig"),ui,cd,flash);document.body.append(root);
 S={t0:performance.now(),target:0,shown:0,tAt:performance.now(),minTime:MIN_MS,opp:false,goCb:null,cdStarted:true,ended:false,timers:[],nodes:{fill:null,pct:null,stg,tip,ui,cd,flash,fx},rows:[],tipI:Math.floor(Math.random()*TIPS.length),opts,fxp:null,crossed:0,done:false,search:true};
 const at=(ms,fn)=>S.timers.push(setTimeout(fn,ms));
 requestAnimationFrame(()=>root.classList.add("on"));
 at(80,()=>snd.whoosh(true));at(260,()=>{root.classList.add("s1","s2");snd.whoosh(true);S.crowd=snd.crowd()});
 showTip();S.tipT=setInterval(showTip,9000);
 startCaptions(["Welcome to Kiing's Court, live on a "+dayName()+" night.","Scouting the lobby for a rival. Hang tight.","Somebody out there is about to get put on the highlight reel."],[mine,rv]);
 initFx(fx);
 S.raf=requestAnimationFrame(function f(now){if(!S||!S.search)return;drawFx(now);S.raf=requestAnimationFrame(f)});
 document.addEventListener("keydown",onKey);
 /* fill in your own card from your saved record */
 fetch("/api/online/me").then(r=>r.json()).then(m=>{if(!S||!S.search||!m)return;const w=+m.wins||+m.w||0,l=+m.losses||+m.l||0,rep=+m.rep||0;
  const nc=card({name:me||"YOU",rep,w,l,streak:+m.streak||0,rank:m.rank||null},"l",false,"YOU");nc.style.opacity=1;nc.style.transform="rotateY(15deg) translateZ(30px)";mine.replaceWith(nc);
  const L=lvl(rep),g=w+l;
  const mk=(title,rows)=>{const d=el("div","pgi");d.append(el("div","pgt",title));rows.forEach(([lab,x])=>{const rw=el("div","pgr");rw.append(el("b",null,""),el("span",null,lab),el("b",null,x));d.append(rw)});pg.append(d);return d};
  const pages=[mk("YOUR RECORD",[["WINS",String(w)],["LOSSES",String(l)],["WIN %",g?Math.round(w/g*100)+"%":"--"]]),
   mk("YOUR STANDING",[["REP LEVEL",L.name],["REP",String(rep)],["BOARD RANK",m.rank?"#"+m.rank:"UNRANKED"]]),
   mk("WHILE YOU WAIT",[["TIP","Run tricks first"],["GOAL","Fill Gamebreaker"],["THEN","Go up for the dunk"]])];
  let i=0;pages[0].classList.add("on");S.timers.push(setInterval(()=>{if(!S||!S.search)return;pages[i].classList.remove("on");i=(i+1)%pages.length;pages[i].classList.add("on");snd.tick(900)},3400))}).catch(()=>{});
}
function searchText(t){if(!S||!S.search)return;S.nodes.stg.textContent=t}
function isSearching(){return !!(S&&S.search)}
window.kcIntro={start,stage,opponentIn,joined,fail,hide,searching,searchText,isSearching,isOn:()=>!!root};
})();
