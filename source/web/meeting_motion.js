// Local speaker rig. Coordinates use the 362px cells of the built-in fictional atlas.
// Left and right pupils, lip seam centre, half width, corner rise, resting tooth exposure.
window.paaMeetingMotion=(()=>{
 const faces=[
  [156,138,214,130,192,189,27,4,0],[157,125,217,129,185,183,27,0,0],
  [154,131,213,124,191,182,27,4,0],[163,128,220,132,188,186,27,0,0],
  [157,129,211,119,195,177,26,4,0],[157,121,215,128,183,181,31,3,6],
  [155,119,211,109,192,170,25,3,0],[157,113,216,122,179,174,27,1,0],
  [164,135,222,126,200,187,30,5,6],[155,130,214,136,181,188,27,2,4],
  [166,124,222,132,187,182,28,0,0],[158,141,216,130,197,196,26,4,0]
 ];
 // Parse bounded mono PCM16 without a second decoder, audio context or microphone.
 function track(buffer,classes){
  const v=new DataView(buffer);
  if(v.byteLength<44||v.byteLength>24*1024*1024||v.getUint32(0)!==0x52494646||v.getUint32(8)!==0x57415645)return null;
  let hz=0,start=0,n=0;
  for(let i=12;i+8<=v.byteLength;){
   const code=v.getUint32(i),size=v.getUint32(i+4,true);i+=8;
   if(i+size>v.byteLength)return null;
   if(code===0x666d7420){
    if(size<16||v.getUint16(i,true)!==1||v.getUint16(i+2,true)!==1||v.getUint16(i+14,true)!==16)return null;
    hz=v.getUint32(i+4,true);
   }else if(code===0x64617461){start=i;n=size>>1;break}
   i+=size+(size&1);
  }
  if(hz<8000||hz>96000||!n||n>hz*360)return null;
  const valid=typeof classes==='string'&&classes.length<=3000&&/^[0-5]+$/.test(classes)&&Math.abs(classes.length-n*25/hz)<=1;
  return time=>{
   if(!Number.isFinite(time)||time<0||time*hz>=n)return [0,0];
   const center=Math.floor(time*hz),radius=Math.floor(hz*.016);
   let sum=0,count=0;
   for(let i=Math.max(0,center-radius);i<Math.min(n,center+radius);i++){
    const s=v.getInt16(start+i*2,true);sum+=s*s;count++;
   }
   const level=Math.sqrt(sum/Math.max(1,count));
   if(level<170)return [0,0];
   const shape=valid?Number(classes[Math.floor(time*25)]||0):0;
   const amp=Math.min(1,Math.sqrt((level-170)/5100));
   return [amp*[.68,0,1,.65,.46,.21][shape],[0,0,0,1,-.55,-.15][shape]];
  };
 }
 const vertex=`
 precision highp float;
 attribute vec3 node;
 uniform vec4 eyes, mouth, pose;
 uniform vec2 articulation;
 uniform float rise;
 varying vec2 uv, oral;
 varying float shade;
 void main(){
  // Split the face along the measured lip line. The two edges can move independently.
  float x=node.x, y=node.y;
  float slope=(eyes.w-eyes.y)/(eyes.z-eyes.x);
  float q=(x-mouth.x)/mouth.z;
  float seam=mouth.y+clamp(q,-1.,1.)*slope*mouth.z-rise*min(q*q,1.);
  float local=1.-smoothstep(28.,78.,abs(x-mouth.x));
  y+=local*(seam-mouth.y)*(1.-smoothstep(0.,38.,abs(node.y-mouth.y)));
  uv=vec2(x,y);
  vec2 pivot=vec2((eyes.x+eyes.z)*.5,(eyes.y+eyes.w)*.5+10.);
  vec2 d=vec2(x,y)-pivot;
  float head=1.-smoothstep(.76,1.28,length(d/vec2(88.,121.)));
  float jaw=smoothstep(-13.,18.,y-seam)*(1.-smoothstep(33.,80.,y-seam))*(1.-smoothstep(19.,64.,abs(x-mouth.x)));
  float gap=max(0.,1.-q*q);
  float teeth=mouth.w*gap*(1.-smoothstep(0.,14.,abs(y-seam)));
  // Keep the photographed upper incisors fixed to the maxilla, above the aperture.
  uv.y+=teeth*.64;
  d.y+=teeth*.64;
  float lips=gap*(1.-smoothstep(0.,21.,abs(y-seam)));
  float lower=node.z<0.?0.:1.;
  float open=articulation.x;
  vec3 p=vec3(d,head*(31.+17.*exp(-dot(d/vec2(16.,30.),d/vec2(16.,30.)))));
  p.y+=open*(jaw*5.5+lips*(lower*8.-3.));
  p.z+=-2.8*jaw*open+articulation.y*lips*3.;
  p.x-=articulation.y*clamp(q,-1.,1.)*5.*local*(1.-smoothstep(0.,20.,abs(y-seam)));
  float yaw=pose.x*head, pitch=pose.y*head;
  p.xz=mat2(cos(yaw),-sin(yaw),sin(yaw),cos(yaw))*p.xz;
  p.yz=mat2(cos(pitch),-sin(pitch),sin(pitch),cos(pitch))*p.yz;
  vec2 screen=(pivot+p.xy)/181.-1.;
  gl_Position=vec4(screen.x,-screen.y,-p.z/180.,1.);
  oral=vec2(q,abs(node.z)>1.5?lower:-1.);
  shade=1.+head*(yaw*d.x*.003+pitch*d.y*.002);
 }`;
 const fragment=`
 precision highp float;
 uniform sampler2D atlas;
 uniform vec4 eyes, mouth, pose;
 uniform vec2 cell;
 varying vec2 uv,oral;
 varying float shade;
 vec3 sampleFace(vec2 point){
  return texture2D(atlas,(cell+clamp(point,vec2(.5),vec2(361.5))/362.)/vec2(4.,3.)).rgb;
 }
 vec3 eye(vec2 centre,vec3 base){
  vec2 d=uv-centre;
  d.y-=d.x*(eyes.w-eyes.y)/(eyes.z-eyes.x);
  float rim=max(0.,1.-d.x*d.x/169.);
  float lid=5.1*pow(rim,.67);
  float inside=smoothstep(0.,1.4,lid-abs(d.y));
  vec3 iris=sampleFace(uv-vec2(pose.w,0.)*(1.-smoothstep(4.,9.,length(d))));
  float edge=mix(-lid-1.,lid*.58,pose.z);
  vec2 skinPoint=centre+vec2(d.x*.72,-7.2+d.y*.13);
  vec3 skin=(sampleFace(skinPoint-vec2(2.,0.))+sampleFace(skinPoint)+sampleFace(skinPoint+vec2(2.,0.)))/3.;
  skin*=1.08-.78*exp(-pow(abs(d.y-edge)*.89,2.));
  float closing=(1.-smoothstep(edge+.6,edge+1.7,d.y))*smoothstep(.0,.16,pose.z);
  return mix(base,mix(iris,skin,closing),inside);
 }
 void main(){
  vec3 color=sampleFace(uv);
  if(oral.y>=0.){
   float t=oral.y;
   float mid=max(0.,1.-oral.x*oral.x);
   vec3 cavity=vec3(.125,.042,.049)+vec3(.21,.068,.087)*smoothstep(.5,1.,t)*mid;
   float enamel=(1.-smoothstep(.2,.35,t))*(1.-smoothstep(.58,.93,abs(oral.x)))*(1.-step(1.,mouth.w));
   color=mix(cavity,vec3(.74,.665,.61)*(.86+.14*cos(oral.x*23.)),enamel);
   color*=.68+.32*mid;
  }else if(abs(uv.y-eyes.y)<20.){
   color=eye(eyes.xy,color);
   color=eye(eyes.zw,color);
  }
  gl_FragColor=vec4(color*shade,1.);
 }`;
 function geometry(face){
  const vertices=[],indices=[],y=face[5];
  // Dense sampling around the eyes, jaw and lips. The oral strip joins both rims.
  const axis=(a,b,step)=>Array.from({length:Math.ceil((b-a)/step)},(_,i)=>a+i*step);
  const x0=face[4]-64,x1=face[4]+64;
  const xs=[...axis(0,x0,9),...axis(x0,x1,2),...axis(x1,362,9),362];
  function patch(rows){
   const start=vertices.length/3;
   rows.forEach(([v,side],j)=>xs.forEach((x,i)=>{
    const a=start+j*xs.length+i,b=a+xs.length;
    vertices.push(x,v,side);
    if(i+1<xs.length&&j+1<rows.length)indices.push(a,b,a+1,b,b+1,a+1);
   }));
  }
  patch([...axis(0,y-90,8),...axis(y-90,y,3),y].map(v=>[v,-1]));
  patch([...axis(y,y+60,3),...axis(y+60,362,8),362].map(v=>[v,1]));
  patch([[y,-2],[y,2]]);
  return [new Float32Array(vertices),new Uint16Array(indices)];
 }
 function renderer(image){
  const canvas=document.createElement('canvas');
  canvas.width=canvas.height=362;canvas.setAttribute('aria-hidden','true');
  Object.assign(canvas.style,{position:'absolute',inset:'0',width:'100%',height:'100%',pointerEvents:'none'});
  const gl=canvas.getContext('webgl',{alpha:false,antialias:true,powerPreference:'low-power'});
  if(!gl)return null;
  const program=gl.createProgram();
  for(const [type,source] of [[gl.VERTEX_SHADER,vertex],[gl.FRAGMENT_SHADER,fragment]]){
   const shader=gl.createShader(type);
   gl.shaderSource(shader,source);gl.compileShader(shader);
   if(!gl.getShaderParameter(shader,gl.COMPILE_STATUS))throw Error(gl.getShaderInfoLog(shader));
   gl.attachShader(program,shader);gl.deleteShader(shader);
  }
  gl.linkProgram(program);
  if(!gl.getProgramParameter(program,gl.LINK_STATUS))throw Error(gl.getProgramInfoLog(program));
  gl.useProgram(program);
  gl.bindTexture(gl.TEXTURE_2D,gl.createTexture());
  gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MIN_FILTER,gl.LINEAR);
  for(const axis of [gl.TEXTURE_WRAP_S,gl.TEXTURE_WRAP_T])gl.texParameteri(gl.TEXTURE_2D,axis,gl.CLAMP_TO_EDGE);
  gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,image);
  gl.bindBuffer(gl.ARRAY_BUFFER,gl.createBuffer());
  gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER,gl.createBuffer());
  const attr=gl.getAttribLocation(program,'node');
  gl.enableVertexAttribArray(attr);gl.vertexAttribPointer(attr,3,gl.FLOAT,false,0,0);
  const u=Object.fromEntries(['pose','articulation','eyes','mouth','cell','rise'].map(k=>[k,gl.getUniformLocation(program,k)]));
  let count;
  function select(index){
   const f=faces[index],[v,i]=geometry(f);
   gl.bufferData(gl.ARRAY_BUFFER,v,gl.STATIC_DRAW);
   gl.bufferData(gl.ELEMENT_ARRAY_BUFFER,i,gl.STATIC_DRAW);
   count=i.length;
   gl.uniform4fv(u.eyes,f.slice(0,4));gl.uniform4fv(u.mouth,f.slice(4,8));
   gl.uniform1f(u.rise,f[7]);gl.uniform2f(u.cell,index%4,Math.floor(index/4));
  }
  function draw(t,open,round,ultra){
   const phase=t%4.83,dist=Math.min(Math.abs(phase-1.6),Math.abs(phase-4.57));
   const blink=dist<.095?Math.cos(dist*16.5)**2:0;
   const gaze=.8*Math.tanh(5*Math.sin(t*1.52))+.24*Math.sin(t*4.2);
   const yaw=.033*Math.sin(t*1.8)+.012*Math.sin(3*t);
   const nod=.018*Math.sin(t*2.7)+.023*open;
   gl.uniform4f(u.pose,yaw*(ultra?1:.6),nod,blink,gaze);
   gl.uniform2f(u.articulation,open,round);
   gl.drawElements(gl.TRIANGLES,count,gl.UNSIGNED_SHORT,0);
  }
  return {canvas,select,draw,lost:()=>gl.isContextLost()};
 }
 let shared,loading;
 function load(face){
  if(loading)return loading;
  const src=getComputedStyle(face).backgroundImage.match(/^url\(["']?(data:image\/webp;base64,[a-zA-Z0-9+/=]+)["']?\)$/)?.[1];
  if(!src)return Promise.resolve(null);
  loading=(async()=>{
   const img=new Image();img.src=src;await img.decode();
   if(img.naturalWidth!==1448||img.naturalHeight!==1086)return null;
   shared=renderer(img);return shared;
  })().catch(()=>null);
  return loading;
 }
 let turn=0;
 function attach(root,tile,sample){
  const face=tile?.querySelector?.('.mt-real'),index=Number(face?.dataset.portrait);
  const permitted=()=>root.dataset.motion!=='eco'&&!document.hidden&&face?.isConnected&&!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  if(!faces[index]||!permitted())return ()=>{};
  const id=++turn;
  let frame=0,stopped=false,previous=0,open=0,round=0;
  function stop(){
   stopped=true;cancelAnimationFrame(frame);
   if(turn===id)shared?.canvas.remove();
  }
  load(face).then(rig=>{
   if(!rig||stopped||id!==turn||!permitted())return;
   rig.select(index);
   function tick(ms){
    if(stopped||turn!==id||!permitted()||rig.lost()){stop();return}
    const ultra=root.dataset.motion==='ultra';
    if(ms-previous>=(ultra?30:48)){
     previous=ms;
     const [a,b]=sample();
     open=a===0?0:open*.24+a*.76;round=round*.4+b*.6;
     rig.draw(ms/1000+index*.47,open,round,ultra);
     if(rig.canvas.parentElement!==face)face.append(rig.canvas);
    }
    frame=requestAnimationFrame(tick);
   }
   frame=requestAnimationFrame(tick);
  }).catch(stop);
  return stop;
 }
 return {track,attach};
})();
