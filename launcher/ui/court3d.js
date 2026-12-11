/* Kiing's Court 3D Court Studio stage. Recolors the court floor picture to the chosen floor and line colors. Display only. */
(function(){
let R,S,C,plane,cv,rot=0,drag=false,px=0,t0=0,cur="",ccol="";const IM={};
function loadThree(){return new Promise((res,rej)=>{if(window.THREE)return res();const s=document.createElement("script");s.src="/three.min.js";s.onload=res;s.onerror=rej;document.head.appendChild(s)})}
function rgb(h){h=(h||"#888888").replace("#","");return[parseInt(h.slice(0,2),16),parseInt(h.slice(2,4),16),parseInt(h.slice(4,6),16)]}
function img(key){if(IM[key])return IM[key];return IM[key]=new Promise(r=>{const i=new Image();i.onload=()=>r(i);i.onerror=()=>r(null);i.src="/store/courts/floor_"+key.toUpperCase()+".jpg"})}
/* split the floor picture into floor vs line pixels, then repaint each with the chosen colors, keeping the wood grain */
function paint(im,f,l){const W=1024,H=Math.round(1024*im.height/im.width),c=document.createElement("canvas");c.width=W;c.height=H;const x=c.getContext("2d");x.drawImage(im,0,0,W,H);
 const d=x.getImageData(0,0,W,H),p=d.data,hist=new Array(256).fill(0),lum=new Uint8Array(W*H);
 for(let i=0,j=0;i<p.length;i+=4,j++){const v=Math.round(p[i]*.3+p[i+1]*.59+p[i+2]*.11);lum[j]=v;hist[v]++}
 let tot=W*H,sum=0;for(let i=0;i<256;i++)sum+=i*hist[i];let sb=0,wb=0,mx=0,th=128;for(let i=0;i<256;i++){wb+=hist[i];if(!wb)continue;const wf=tot-wb;if(!wf)break;sb+=i*hist[i];const mb=sb/wb,mf=(sum-sb)/wf,v=wb*wf*(mb-mf)*(mb-mf);if(v>mx){mx=v;th=i}}
 const lo=[0,0],hi=[0,0];for(let j=0;j<lum.length;j++){if(lum[j]<th){lo[0]+=lum[j];lo[1]++}else{hi[0]+=lum[j];hi[1]++}}
 const ml=lo[1]?lo[0]/lo[1]:60,mh=hi[1]?hi[0]/hi[1]:200;const floorHigh=hi[1]>lo[1];
 for(let i=0,j=0;i<p.length;i+=4,j++){const v=lum[j];let t=(v-th)/24;t=Math.max(-1,Math.min(1,t));const k0=(t+1)/2,k=floorHigh?1-k0:k0,base=[f[0]+(l[0]-f[0])*k,f[1]+(l[1]-f[1])*k,f[2]+(l[2]-f[2])*k],m=k0<.5?ml:mh,sh=1+(v-m)/255*1.1;
  p[i]=Math.max(0,Math.min(255,base[0]*sh));p[i+1]=Math.max(0,Math.min(255,base[1]*sh));p[i+2]=Math.max(0,Math.min(255,base[2]*sh))}
 x.putImageData(d,0,0);const t=new THREE.CanvasTexture(c);if(THREE.SRGBColorSpace)t.colorSpace=THREE.SRGBColorSpace;t.anisotropy=8;return{t,aspect:W/H}}
function hoop(z){const g=new THREE.Group(),m=new THREE.MeshStandardMaterial({color:0xdfe5ee,roughness:.5}),o=new THREE.MeshStandardMaterial({color:0xe5482b,roughness:.4});
 const pole=new THREE.Mesh(new THREE.CylinderGeometry(.015,.015,.5,12),new THREE.MeshStandardMaterial({color:0x2a2f3a}));pole.position.set(0,.25,0);g.add(pole);
 const bb=new THREE.Mesh(new THREE.BoxGeometry(.3,.2,.012),m);bb.position.set(0,.5,.01);g.add(bb);
 const rim=new THREE.Mesh(new THREE.TorusGeometry(.055,.006,8,24),o);rim.rotation.x=Math.PI/2;rim.position.set(0,.43,.07);g.add(rim);g.position.z=z;if(z>0)g.rotation.y=Math.PI;return g}
function init(host){if(R)return true;try{cv=document.createElement("canvas");cv.style.cssText="width:100%;height:100%;display:block;cursor:grab;touch-action:none";
 R=new THREE.WebGLRenderer({canvas:cv,antialias:true,alpha:true});R.setPixelRatio(Math.min(2,devicePixelRatio||1));S=new THREE.Scene();
 S.add(new THREE.HemisphereLight(0xfff4e6,0x3a2a22,1.1));const d=new THREE.DirectionalLight(0xffffff,1.5);d.position.set(1.5,3,2);S.add(d);
 C=new THREE.PerspectiveCamera(32,1,.05,30);C.position.set(0,1.5,2.45);C.lookAt(0,0,0);
 plane=new THREE.Mesh(new THREE.PlaneGeometry(1.8,.9),new THREE.MeshStandardMaterial({roughness:.35,metalness:.05}));plane.rotation.x=-Math.PI/2;
 const grp=new THREE.Group();grp.add(plane);const slab=new THREE.Mesh(new THREE.BoxGeometry(1.84,.03,.94),new THREE.MeshStandardMaterial({color:0x14161c}));slab.position.y=-.016;grp.add(slab);
 const h1=hoop(-.42),h2=hoop(.42);h1.rotation.y=Math.PI/2;h2.rotation.y=-Math.PI/2;h1.position.set(-.86,0,0);h2.position.set(.86,0,0);grp.add(h1,h2);plane.userData.grp=grp;S.add(grp);
 cv.onpointerdown=e=>{drag=true;px=e.clientX;cv.setPointerCapture&&cv.setPointerCapture(e.pointerId)};cv.onpointermove=e=>{if(drag){rot+=(e.clientX-px)*.01;px=e.clientX}};cv.onpointerup=cv.onpointercancel=()=>{drag=false};
 t0=performance.now();(function loop(){requestAnimationFrame(loop);if(document.hidden||!cv.isConnected)return;const t=(performance.now()-t0)/1000,w=cv.clientWidth,h=cv.clientHeight;
  if(w&&(cv.width!==Math.round(w*R.getPixelRatio())||cv.height!==Math.round(h*R.getPixelRatio()))){R.setSize(w,h,false);C.aspect=w/h;C.updateProjectionMatrix()}
  plane.userData.grp.rotation.y=drag?rot:Math.sin(t*.45)*.55+rot;R.render(S,C)})();host.innerHTML="";host.appendChild(cv);return true}catch(e){R=null;return false}}
let want=0;
async function show(key,fl,li){const host=document.getElementById("kFig");if(!host)return false;try{await loadThree()}catch(e){return false}if(!init(host))return false;if(cv.parentNode!==host){host.innerHTML="";host.appendChild(cv)}
 const id=++want,im=await img(key);if(!im||id!==want)return !!im;const r=paint(im,rgb(fl),rgb(li));if(plane.material.map)plane.material.map.dispose();plane.material.map=r.t;plane.material.needsUpdate=true;return true}
window.kcCourt={show:show,ok:()=>!!R};
})();
