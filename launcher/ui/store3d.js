/* Kiing's Court 3D Clothing Store viewer (ported from the PS2 installer). Display only. */
(function(){
const TOPS=["jers","shir","tors"],BOTS=["pant","shor","shrt"],SHOE=["shoe","lsho","rsho"],ACC=["elbo","band","wrst","bbnd","hbnd","wris","hdbd","knpd","sock","slvl","slvr","capp","rsho2"];
let R,S,C,man=null,rot=0,drag=false,px=0,cv=null,ok=null,raf=0,t0=0;const MD={},TX={};
const rgb=a=>"rgb("+a[0]+","+a[1]+","+a[2]+")";
function loadThree(){return new Promise((res,rej)=>{if(window.THREE)return res();const s=document.createElement("script");s.src="/three.min.js";s.onload=res;s.onerror=rej;document.head.appendChild(s)})}
function model(slot){if(MD[slot])return MD[slot];return MD[slot]=Promise.all([fetch("/store/model/"+slot+".json").then(r=>r.json()),fetch("/store/model/"+slot+".bin").then(r=>r.arrayBuffer())]).then(([j,b])=>{
 const geo=j.prims.map(p=>{const n=p.n,g=new THREE.BufferGeometry(),f=(o,c)=>new Float32Array(b.slice(p.o+o,p.o+o+c*4));
  g.setAttribute("position",new THREE.BufferAttribute(f(0,n*3),3));g.setAttribute("normal",new THREE.BufferAttribute(f(n*12,n*3),3));g.setAttribute("uv",new THREE.BufferAttribute(f(n*24,n*2),2));
  const io=p.o+n*32+(p.c?n*4:0);g.setIndex(new THREE.BufferAttribute(n<65536?new Uint16Array(b.slice(io,io+p.k*2)):new Uint32Array(b.slice(io,io+p.k*4)),1));return g});return{j,geo}})}
function tex(url){if(TX[url])return TX[url];return TX[url]=new Promise(res=>{const im=new Image();im.onload=()=>res(im);im.onerror=()=>res(null);im.src=url})}
function toTex(cnv){const t=new THREE.CanvasTexture(cnv);t.flipY=false;if(THREE.SRGBColorSpace)t.colorSpace=THREE.SRGBColorSpace;else if(THREE.sRGBEncoding)t.encoding=THREE.sRGBEncoding;t.anisotropy=4;return t}
/* recolor a stock texture: keep its shading and lines, swap the hue to the chosen color */
function tint(im,col){const c=document.createElement("canvas");c.width=im.width;c.height=im.height;const x=c.getContext("2d");x.drawImage(im,0,0);
 if(!col)return c;const d=x.getImageData(0,0,c.width,c.height),p=d.data;
 for(let i=0;i<p.length;i+=4){const l=(p[i]*.3+p[i+1]*.59+p[i+2]*.11)/255,k=Math.min(1.35,.25+l*1.25);p[i]=Math.min(255,col[0]*k);p[i+1]=Math.min(255,col[1]*k);p[i+2]=Math.min(255,col[2]*k)}
 x.putImageData(d,0,0);return c}
function scene(){const s=new THREE.Scene();s.add(new THREE.HemisphereLight(0xfff4e6,0x5a3a28,1.35));
 const d=new THREE.DirectionalLight(0xffe9cf,1.7);d.position.set(2.5,4,4);s.add(d);const f=new THREE.DirectionalLight(0xcfe0ff,.7);f.position.set(-3,1.5,3);s.add(f);const r=new THREE.DirectionalLight(0xffd9a8,.9);r.position.set(-2,3,-3);s.add(r);
 const st=new THREE.Mesh(new THREE.CylinderGeometry(.62,.68,.05,64),new THREE.MeshStandardMaterial({color:0x14141a,roughness:.25,metalness:.3}));st.position.y=-.03;s.add(st);
 const ring=new THREE.Mesh(new THREE.TorusGeometry(.64,.012,12,96),new THREE.MeshBasicMaterial({color:0xffa047}));ring.rotation.x=Math.PI/2;ring.position.y=0;s.add(ring);return s}
function init(host){if(R)return true;try{cv=document.createElement("canvas");cv.id="kc3d";cv.style.cssText="width:270px;height:370px;display:block;touch-action:none;cursor:grab;border-radius:16px;background:radial-gradient(ellipse at 50% 85%,rgba(255,150,40,.28),rgba(0,0,0,0) 65%)";
 R=new THREE.WebGLRenderer({canvas:cv,antialias:true,alpha:true});R.setPixelRatio(Math.min(2,devicePixelRatio||1));R.setSize(270,370,false);
 S=scene();C=new THREE.PerspectiveCamera(32,270/370,.1,50);const tn=Math.tan(16*Math.PI/180),dd=Math.max(1.62/tn,1.2/(tn*C.aspect));C.position.set(0,.94,dd);C.lookAt(0,.94,0);
 cv.onpointerdown=e=>{drag=true;px=e.clientX;cv.setPointerCapture&&cv.setPointerCapture(e.pointerId);cv.style.cursor="grabbing"};cv.onpointermove=e=>{if(drag){rot+=(e.clientX-px)*.012;px=e.clientX}};cv.onpointerup=cv.onpointercancel=()=>{drag=false;cv.style.cursor="grab"};
 t0=performance.now();(function loop(){raf=requestAnimationFrame(loop);if(document.hidden||!cv.isConnected)return;if(man){const t=(performance.now()-t0)/1000;man.rotation.y=drag?rot:Math.sin(t*.6)*.6+rot}R.render(S,C)})();return true}catch(e){R=null;return false}}
async function build(slot,cw){const m=await model(slot),g=new THREE.Group(),jobs=[];
 m.j.prims.forEach((p,i)=>{const mat=p.m,tx=m.j.tex[mat],masked=m.j.mask.indexOf(mat)>=0,mt=new THREE.MeshStandardMaterial({color:0xffffff,roughness:mat==="shoe"?.35:.78,metalness:mat==="shoe"?.12:0,side:masked?THREE.DoubleSide:THREE.FrontSide,alphaTest:masked?.5:0});
  const mesh=new THREE.Mesh(m.geo[i],mt);g.add(mesh);
  let col=null;if(cw){if(TOPS.indexOf(mat)>=0)col=cw.top;else if(BOTS.indexOf(mat)>=0)col=cw.bot;else if(SHOE.indexOf(mat)>=0)col=cw.shoe;else if(ACC.indexOf(mat)>=0)col=cw.acc}
  if(tx)jobs.push(tex("/store/model/"+slot+"_"+mat+"."+tx[0]).then(im=>{if(!im)return;mt.map=toTex(tint(im,col));mt.needsUpdate=true}))});
 await Promise.all(jobs);const out=new THREE.Group();out.add(g);out.scale.setScalar(.86);return out}
let want=0;
async function show(slot,cw){const host=document.getElementById("cFig");if(!host)return false;
 try{await loadThree()}catch(e){return false}
 if(!init(host))return false;const id=++want;let o;try{o=await build(slot,cw)}catch(e){return false}if(id!==want)return true;
 if(man)S.remove(man);man=o;man.rotation.y=rot;S.add(man);if(cv.parentNode!==host){host.innerHTML="";host.appendChild(cv)}return true}
window.kc3d={show:show,ok:()=>!!R};
document.addEventListener("click",e=>{if(e.target.closest&&e.target.closest("[data-t=cloth]"))setTimeout(()=>{const b=document.querySelector("#cLegs button.on");if(b)b.click()},60)});
})();
