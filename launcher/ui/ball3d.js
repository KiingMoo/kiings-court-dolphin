/* Kiing's Court 3D Ball Shop stage: a spinning ball with a glowing trail (ported idea from the PS2 installer, original code). Display only. */
(function(){
let R,S,C,ball,trail,cv,glow,drag=false,px=0,rot=0,t0=0,cur="",lastB=null;
function loadThree(){return new Promise((res,rej)=>{if(window.THREE)return res();const s=document.createElement("script");s.src="/three.min.js";s.onload=res;s.onerror=rej;document.head.appendChild(s)})}
function hexRGB(h){h=(h||"#ff7a1a").replace("#","");return[parseInt(h.slice(0,2),16),parseInt(h.slice(2,4),16),parseInt(h.slice(4,6),16)]}
function tex(b){const c=document.createElement("canvas");c.width=1024;c.height=512;const x=c.getContext("2d"),body=b.body||"#f07a1a",seam=b.seam||"#1a0c04";
 const g=x.createLinearGradient(0,0,0,512);g.addColorStop(0,body);g.addColorStop(.5,body);g.addColorStop(1,body);x.fillStyle=g;x.fillRect(0,0,1024,512);
 // leather grain
 x.globalAlpha=.07;for(let i=0;i<2600;i++){x.fillStyle=Math.random()<.5?"#000":"#fff";x.fillRect(Math.random()*1024,Math.random()*512,2,2)}x.globalAlpha=1;
 x.strokeStyle=seam;x.lineWidth=9;x.lineCap="round";
 x.beginPath();x.moveTo(0,256);x.lineTo(1024,256);x.stroke();
 x.beginPath();x.moveTo(256,0);x.lineTo(256,512);x.moveTo(768,0);x.lineTo(768,512);x.stroke();
 [0,512,1024].forEach(bx=>{x.beginPath();for(let y=0;y<=512;y+=8){const xx=bx+Math.sin((y/512)*Math.PI*2-Math.PI/2)*-70;y?x.lineTo(xx,y):x.moveTo(xx,y)}x.stroke()});
 const t=new THREE.CanvasTexture(c);if(THREE.SRGBColorSpace)t.colorSpace=THREE.SRGBColorSpace;t.anisotropy=4;return t}
function init(host){if(R)return true;try{cv=document.createElement("canvas");cv.style.cssText="width:100%;height:100%;display:block;cursor:grab;touch-action:none";
 R=new THREE.WebGLRenderer({canvas:cv,antialias:true,alpha:true});R.setPixelRatio(Math.min(2,devicePixelRatio||1));
 S=new THREE.Scene();S.add(new THREE.HemisphereLight(0xfff4e6,0x3a2a22,1.2));const d=new THREE.DirectionalLight(0xffffff,1.9);d.position.set(2,3,4);S.add(d);const r=new THREE.DirectionalLight(0xffa860,1.1);r.position.set(-3,1,-2);S.add(r);
 C=new THREE.PerspectiveCamera(30,1,.1,50);C.position.set(0,.1,5.2);
 ball=new THREE.Mesh(new THREE.SphereGeometry(1,64,48),new THREE.MeshStandardMaterial({roughness:.55,metalness:.05}));S.add(ball);
 glow=new THREE.Mesh(new THREE.CircleGeometry(1.5,48),new THREE.MeshBasicMaterial({color:0xff9a2e,transparent:true,opacity:.35,depthWrite:false}));glow.rotation.x=-Math.PI/2;glow.position.y=-1.55;S.add(glow);
 const N=120,pos=new Float32Array(N*3),col=new Float32Array(N*3);trail=new THREE.Points(new THREE.BufferGeometry(),new THREE.PointsMaterial({size:.2,sizeAttenuation:true,vertexColors:true,transparent:true,opacity:.9,depthWrite:false,blending:THREE.AdditiveBlending}));
 trail.geometry.setAttribute("position",new THREE.BufferAttribute(pos,3));trail.geometry.setAttribute("color",new THREE.BufferAttribute(col,3));S.add(trail);
 cv.onpointerdown=e=>{drag=true;px=e.clientX;cv.setPointerCapture&&cv.setPointerCapture(e.pointerId)};cv.onpointermove=e=>{if(drag){rot+=(e.clientX-px)*.012;px=e.clientX}};cv.onpointerup=cv.onpointercancel=()=>{drag=false};
 t0=performance.now();(function loop(){requestAnimationFrame(loop);if(document.hidden||!cv.isConnected)return;const t=(performance.now()-t0)/1000,w=cv.clientWidth,h=cv.clientHeight;
  if(w&&(cv.width!==Math.round(w*R.getPixelRatio())||cv.height!==Math.round(h*R.getPixelRatio()))){R.setSize(w,h,false);C.aspect=w/h;C.updateProjectionMatrix()}
  const bob=Math.sin(t*1.6)*.12;ball.position.y=bob;ball.rotation.y=drag?rot:t*1.3+rot;ball.rotation.x=.25;glow.scale.setScalar(1-Math.sin(t*1.6)*.05);glow.material.opacity=.3+Math.sin(t*1.6)*.06;
  const p=trail.geometry.attributes.position,c=trail.geometry.attributes.color,n=p.count;
  for(let i=0;i<n;i++){const a=t*2.2-i*.06,r=1.45+.18*Math.sin(i*.4+t*2),k=1-i/n;p.setXYZ(i,Math.cos(a)*r,Math.sin(a*.9)*.55+bob,Math.sin(a)*r*.55);c.setXYZ(i,Math.min(1,TC[0]*k*1.3+.15*k),Math.min(1,TC[1]*k*1.3+.15*k),Math.min(1,TC[2]*k*1.3+.15*k))}
  p.needsUpdate=true;c.needsUpdate=true;R.render(S,C)})();
 host.innerHTML="";host.appendChild(cv);return true}catch(e){R=null;return false}}
let TC=[1,.6,.2];
async function show(b){const host=document.getElementById("bStage3d");if(!host||!b)return false;try{await loadThree()}catch(e){return false}if(!init(host))return false;
 if(cv.parentNode!==host){host.innerHTML="";host.appendChild(cv)}
 if(cur===b.key)return true;cur=b.key;const old=ball.material.map;ball.material.map=tex(b);ball.material.needsUpdate=true;if(old)old.dispose();
 const s=hexRGB(b.seam),bo=hexRGB(b.body),lum=a=>a[0]*.3+a[1]*.59+a[2]*.11,pick=lum(s)>40?s:bo,m=Math.max(...pick)||1;TC=[pick[0]/m,pick[1]/m,pick[2]/m];
 glow.material.color.setRGB(TC[0],TC[1],TC[2]);return true}
window.kcBall={show:show,ok:()=>!!R};
})();
