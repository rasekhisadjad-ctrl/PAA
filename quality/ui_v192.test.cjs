'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const dir=path.resolve(__dirname,'../source/web');
const read=n=>fs.readFileSync(path.join(dir,n),'utf8');
const html=read('index.html'),app=read('app.js'),backend=fs.readFileSync(path.resolve(__dirname,'../source/workspace_security_v190.go'),'utf8');
assert(!html.includes('<script src="/session_security_v190.js"></script>'));
assert(!backend.includes('sessionIdleLimit'));
assert(!app.includes("clearSession();go('/login');err.message"));
assert(app.includes('sequence!==paaRenderSequence'));
assert(html.includes('font_ui_v192.css'));
assert(html.includes('headings_v192.js'));
assert(read('swagger_monitor.js').includes('paaSwaggerPollNotifications()},12000)')); // visible-only bounded background polling
assert(read('swagger_monitor.js').includes('paaSwaggerPolling=true'));
// The active UI now polls every 12 seconds only when visible; the old 120s timer was retired.
assert(read('swagger_monitor.js').includes('if(!document.hidden)')); 
console.log('PASS session, Swagger export, adaptive notifications, font and navigation static regression');
