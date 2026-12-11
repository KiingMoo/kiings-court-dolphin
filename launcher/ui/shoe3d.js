/* Kiing's Court 3D Shoe Studio stage. Shows the real 3D kicks from the legend model, spinning, with your colors. Display only. */
(function(){
const SH=["shoe","lsho","rsho"];let R,S,C,grp=null,cv,rot=0,drag=false,px=0,t0=0,want=0;const MD={},TX={};
function loadThree(){return new Promise((res,rej)=>{if(window.THREE)return res();const s=document.createElement("script");s.src="/three.min.js";s.onload=res;s.onerror=rej;document.head.appendChild(s)})}
function model(slot){if(MD[slot])return MD[slot];return MD[slot]=Promise.all([fetch("/store/model/"+slot+".json").then(r=>r.json()),fetch("/store/model/"+slot+".bin").then(r=>r.arrayBuffer())]).then(([j,b])=>{
 const geo=j.prims.map(p=>{const n=p.n,g=new THREE.BufferGeometry(),f=(o,c)=>new Float32Array(b.slice(p.o+o,p.o+o+c*4));
  g.setAttribute("position",new THREE.BufferAttribute(f(0,n*3),3));g.setAttribute("normal",new THREE.BufferAttribute(f(n*12,n*3),3));g.setAttribute("uv",new THREE.BufferAttribute(f(n*24,n*2),2));
  const io=p.o+n*32+(p.c?n*4:0);g.setIndex(new THREE.BufferAttribute(n<65536?new Uint16Array(b.slice(io,io+p.k*2)):new Uint32Array(b.slice(io,io+p.k*4)),1));return g});return{j,geo}})}
function tex(u){if(TX[u])return TX[u];return TX[u]=new Promise(r=>{const i=new Image();i.onload=()=>r(i);i.onerror=()=>r(null);i.src=u})}
function toTex(c){const t=new THREE.CanvasTexture(c);t.flipY=false;if(THREE.SRGBColorSpace)t.colorSpace=THREE.SRGBColorSpace;t.anisotropy=4;return t}
function tint(im,col){const c=document.createElement("canvas");c.width=im.width;c.height=im.height;const x=c.getContext("2d");x.drawImage(im,0,0);if(!col)return c;
 const d=x.getImageData(0,0,c.width,c.height),p=d.data;for(let i=0;i<p.length;i+=4){const l=(p[i]*.3+p[i+1]*.59+p[i+2]*.11)/255,k=Math.min(1.35,.25+l*1.25);p[i]=Math.min(255,col[0]*k);p[i+1]=Math.min(255,col[1]*k);p[i+2]=Math.min(255,col[2]*k)}x.putImageData(d,0,0);return c}
function hex(h){h=h.replace("#","");return[parseInt(h.slice(0,2),16),parseInt(h.slice(2,4),16),parseInt(h.slice(4,6),16)]}
function init(host){if(R)return true;try{cv=document.createElement("canvas");cv.style.cssText="width:100%;height:100%;display:block;cursor:grab;touch-action:none;border-radius:16px;background:radial-gradient(ellipse at 50% 80%,rgba(255,150,40,.22),transparent 65%)";
 R=new THREE.WebGLRenderer({canvas:cv,antialias:true,alpha:true});R.setPixelRatio(Math.min(2,devicePixelRatio||1));S=new THREE.Scene();
 S.add(new THREE.HemisphereLight(0xfff4e6,0x5a3a28,1.4));const d=new THREE.DirectionalLight(0xffe9cf,1.8);d.position.set(2.5,4,4);S.add(d);const f=new THREE.DirectionalLight(0xcfe0ff,.8);f.position.set(-3,1.5,3);S.add(f);const r=new THREE.DirectionalLight(0xffd9a8,1);r.position.set(-2,3,-3);S.add(r);
 const st=new THREE.Mesh(new THREE.CylinderGeometry(.3,.33,.02,64),new THREE.MeshStandardMaterial({color:0x14141a,roughness:.25,metalness:.3}));st.position.y=-.012;S.add(st);
 const ring=new THREE.Mesh(new THREE.TorusGeometry(.315,.006,12,96),new THREE.MeshBasicMaterial({color:0xffa047}));ring.rotation.x=Math.PI/2;S.add(ring);
 C=new THREE.PerspectiveCamera(30,1,.02,20);C.position.set(.4,.45,1.05);C.lookAt(0,.06,0);
 cv.onpointerdown=e=>{drag=true;px=e.clientX;cv.setPointerCapture&&cv.setPointerCapture(e.pointerId);cv.style.cursor="grabbing"};cv.onpointermove=e=>{if(drag){rot+=(e.clientX-px)*.012;px=e.clientX}};cv.onpointerup=cv.onpointercancel=()=>{drag=false;cv.style.cursor="grab"};
 t0=performance.now();(function loop(){requestAnimationFrame(loop);if(document.hidden||!cv.isConnected)return;const w=cv.clientWidth,h=cv.clientHeight;
  if(w&&(cv.width!==Math.round(w*R.getPixelRatio())||cv.height!==Math.round(h*R.getPixelRatio()))){R.setSize(w,h,false);C.aspect=w/h;C.updateProjectionMatrix()}
  if(grp){const t=(performance.now()-t0)/1000;grp.rotation.y=drag?rot:t*.7+rot}R.render(S,C)})();return true}catch(e){R=null;return false}}
function prof(t){/* t 0 heel .. 1 toe: half width, upper height */
 const w=.5*(.62+.38*Math.sin(Math.PI*Math.min(1,t*1.05+.05)))*(t>.86?Math.max(.45,1-(t-.86)*3.2):1);
 const h=t<.12?.5+t*2.2:t<.55?.78+(t-.12)*.28+ (t>.35?(t-.35)*.35:0):Math.max(.18,.9-(t-.55)*1.65);return{w:w*.46,h:h*.62}}
function upper(c1,c2,ombre){const N=36,M=14,pos=[],col=[],idx=[],a=c1,b=c2||c1;
 for(let i=0;i<=N;i++){const t=i/N,pf=prof(t),x=(t-.5)*1.5;for(let k=0;k<=M;k++){const th=Math.PI*k/M,y=.09+Math.sin(th)*pf.h,z=Math.cos(th)*pf.w;
  /* collar opening: lower the back-top so the foot goes in */
  let yy=y;if(t<.3&&k>3&&k<M-3)yy=y-Math.sin(Math.PI*(k-3)/(M-6))*.12*(1-t/.3);
  pos.push(x,yy,z);const u=ombre?Math.min(1,Math.max(0,(yy-.05)/.5)):0;col.push(Math.pow((a[0]*(1-u)+b[0]*u)/255,2.2),Math.pow((a[1]*(1-u)+b[1]*u)/255,2.2),Math.pow((a[2]*(1-u)+b[2]*u)/255,2.2))}}
 for(let i=0;i<N;i++)for(let k=0;k<M;k++){const q=i*(M+1)+k;idx.push(q,q+1,q+M+1,q+1,q+M+2,q+M+1)}
 const g=new THREE.BufferGeometry();g.setAttribute("position",new THREE.Float32BufferAttribute(pos,3));g.setAttribute("color",new THREE.Float32BufferAttribute(col,3));g.setIndex(idx);g.computeVertexNormals();return g}
function sole(h,c){const sh=new THREE.Shape(),L=.78,W=.25;sh.moveTo(-L,0);sh.bezierCurveTo(-L,W*1.1,-L*.3,W*1.1,L*.2,W);sh.bezierCurveTo(L*.8,W*.95,L*1.02,W*.5,L*1.02,0);sh.bezierCurveTo(L*1.02,-W*.5,L*.8,-W*.95,L*.2,-W);sh.bezierCurveTo(-L*.3,-W*1.1,-L,-W*1.1,-L,0);
 const g=new THREE.ExtrudeGeometry(sh,{depth:h,bevelEnabled:true,bevelSize:.012,bevelThickness:.012,bevelSegments:2,curveSegments:24});g.rotateX(-Math.PI/2);return g}
async function build(slot,p,s,ombre){const c1=p?hex(p):[232,232,236],c2=s?hex(s):[154,160,173],g=new THREE.Group();
 const U=new THREE.Mesh(upper(c1,c2,!!(p&&s&&ombre)),new THREE.MeshStandardMaterial({vertexColors:true,roughness:.5,metalness:.05,side:THREE.DoubleSide}));g.add(U);
 const trim=new THREE.MeshStandardMaterial({color:new THREE.Color(Math.pow(c2[0]/255,2.2),Math.pow(c2[1]/255,2.2),Math.pow(c2[2]/255,2.2)),roughness:.45});
 const mid=new THREE.Mesh(sole(.09),new THREE.MeshStandardMaterial({color:0xf4f4f6,roughness:.55}));mid.position.y=0;g.add(mid);
 const out=new THREE.Mesh(sole(.03),new THREE.MeshStandardMaterial({color:0x22242b,roughness:.9}));out.scale.set(1.01,1,1.03);out.position.y=-.03;g.add(out);
 const cap=new THREE.Mesh(new THREE.SphereGeometry(.2,24,16,0,Math.PI*2,0,Math.PI/2),trim);cap.scale.set(1.05,.55,.95);cap.position.set(.62,.09,0);g.add(cap);
 const tab=new THREE.Mesh(new THREE.BoxGeometry(.05,.24,.2),trim);tab.position.set(-.74,.34,0);tab.rotation.z=-.15;g.add(tab);
 const tongue=new THREE.Mesh(new THREE.BoxGeometry(.3,.05,.2),new THREE.MeshStandardMaterial({color:0xf4f4f6,roughness:.7}));tongue.position.set(-.06,.58,0);tongue.rotation.z=.5;g.add(tongue);
 const lm=new THREE.MeshStandardMaterial({color:0xffffff,roughness:.6});for(let i=0;i<5;i++){const l=new THREE.Mesh(new THREE.CylinderGeometry(.012,.012,.26,8),lm);l.rotation.x=Math.PI/2;l.position.set(.1+i*.095,.5-i*.075,0);l.rotation.z=.5;g.add(l)}
 const stripe=new THREE.Mesh(new THREE.TorusGeometry(.2,.012,8,24,Math.PI),trim);stripe.rotation.y=Math.PI/2;stripe.position.set(-.18,.14,.12);g.add(stripe);
 const o=new THREE.Group();g.position.set(0,.02,0);o.add(g);o.scale.setScalar(.34);return o}
async function show(p,s,ombre){const host=document.getElementById("sFig");if(!host)return false;try{await loadThree()}catch(e){return false}if(!init(host))return false;
 const id=++want;let o;try{o=await build(145,p||"",s||"",ombre)}catch(e){return false}if(id!==want)return true;if(grp)S.remove(grp);grp=o;grp.rotation.y=rot;S.add(grp);if(cv.parentNode!==host){host.innerHTML="";host.appendChild(cv)}return true}
window.kcShoe={show:show,ok:()=>!!R};
})();
