const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
test('changing locale updates shared URLs, keeps query/hash and reloads into the chosen language', () => {
  const base = path.resolve(__dirname,'..');
  const events = {};
  const location = { href:'http://localhost:5173/guides.html?lang=pt&campaign=test#macos', search:'?lang=pt&campaign=test' };
  const link = { href:'index.html#download', getAttribute(){return this.href;}, setAttribute(k,v){this.href=v;} };
  const store = new Map();
  const ctx = {
    window:{addEventListener:(k,f)=>events[k]=f,dispatchEvent(){}},
    document:{body:{},title:'AzerMind — Guias de instalação',documentElement:{},createTreeWalker:()=>({nextNode:()=>false}),
      querySelectorAll:selector=>selector==='a[href]'?[link]:[]},
    NodeFilter:{SHOW_TEXT:4}, location,
    history:{state:{keep:true},replaceState(state,title,url){location.href=url;location.search=new URL(url).search;this.state=state;}},
    navigator:{languages:['pt-BR']}, localStorage:{getItem:k=>store.get(k),setItem:(k,v)=>store.set(k,v)},
    URL,URLSearchParams,CustomEvent:class{},
  };
  vm.runInNewContext(fs.readFileSync(path.join(base,'guides-i18n.js'),'utf8'),ctx);
  vm.runInNewContext(fs.readFileSync(path.join(base,'launch-i18n.js'),'utf8'),ctx);
  const script=fs.readFileSync(path.join(base,'i18n.js'),'utf8');
  vm.runInNewContext(script,ctx);
  ctx.window.AzerMindI18n.apply('es',true);
  assert.equal(new URL(location.href).searchParams.get('lang'),'es');
  assert.equal(new URL(location.href).searchParams.get('campaign'),'test');
  assert.equal(new URL(location.href).hash,'#macos');
  assert.equal(link.href,'index.html?lang=es#download');
  assert.equal(ctx.history.state.keep,true);
  vm.runInNewContext(script,ctx);
  assert.equal(ctx.document.documentElement.lang,'es-ES');
  location.href='http://localhost:5173/guides.html?lang=en#help';location.search='?lang=en';
  events.popstate();
  assert.equal(ctx.document.documentElement.lang,'en-US');
});
