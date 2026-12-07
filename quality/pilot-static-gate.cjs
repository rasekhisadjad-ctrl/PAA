const fs=require('fs'),path=require('path'), assert=require('node:assert/strict');
const root=path.join(__dirname,'src','features','support-deposit-profile');
const files=fs.readdirSync(root).filter(n=>/\.tsx?$/.test(n));
let count=0;for(const name of files){const source=fs.readFileSync(path.join(root,name),'utf8');
for(const regex of [/\bany\b/,/@ts-ignore/,/fieldWatch\(/,/from\s+['"]@brdp\/(ui|engine|utils)\/src\//,/\bwindow\.localStorage/]){assert.equal(regex.test(source),false,`${name}: forbidden ${regex}`);count++}}
const page=fs.readFileSync(path.join(root,'feature-search-page.tsx'),'utf8');assert.match(page,/raw: true/);assert.match(page,/setRevision\(x => x \+ 1\)/);assert.match(page,/enable: criteria !== null/);assert.equal(page.includes('mutate();'),false);count+=4;
console.log(`PASS: ${count} static rule checks`);
