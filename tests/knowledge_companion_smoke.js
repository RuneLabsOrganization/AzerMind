'use strict';
// Run against a built Go executable. Works without a logged-in AI or game.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const bin = path.resolve(process.argv[2]);
const root = fs.mkdtempSync(path.join(os.tmpdir(), 'azermind-tools-'));
const addons = path.join(root, 'AddOns');
const config = path.join(root, 'config.json');
const fake = path.join(root, 'fake.cjs');
const inbox = path.join(addons, 'AzerMind', 'Inbox.lua');
function run(...args) {
  const child = spawnSync(bin, ['-config', config, ...args], {encoding:'utf8', timeout:20000});
  assert.equal(child.status, 0, child.error?.message || child.stderr);
}
function mockProvider() {
  const {spawnSync} = require('node:child_process');
  const assert = require('node:assert/strict');
  const args = process.argv.slice(2);
  const isClaude = args.includes('--mcp-config');
  const server = isClaude ?
    JSON.parse(args[args.indexOf('--mcp-config') + 1]).mcpServers.azermind :
    {command: JSON.parse(args.find(a => a.startsWith('mcp_servers.azermind.command=')).slice('mcp_servers.azermind.command='.length)), args:['mcp-stdio']};
  // Model only the documented forwarding behavior of the two CLI adapters.
  const env = {...process.env};
  const requested = isClaude ? Object.keys(server.env) :
    JSON.parse(args.find(a => a.startsWith('mcp_servers.azermind.env_vars=')).slice('mcp_servers.azermind.env_vars='.length));
  for (const key of ['AZERMIND_TOOL_PIPE','AZERMIND_TOOL_TOKEN']) assert.ok(requested.includes(key) && env[key]);
  const requests = [
    {id:1,method:'initialize',params:{protocolVersion:'2025-06-18'}},
    {method:'notifications/initialized'},
    {id:2,method:'tools/list'},
    {id:3,method:'tools/call',params:{name:'search_items',arguments:{query:'279391'}}},
    {id:4,method:'tools/call',params:{name:'get_inventory',arguments:{}}},
  ].map(r => JSON.stringify({jsonrpc:'2.0',...r})).join('\n')+'\n';
  const child = spawnSync(server.command, server.args, {env,input:requests,encoding:'utf8',timeout:8000});
  assert.equal(child.status,0,child.stderr);
  const results=child.stdout.trim().split('\n').map(JSON.parse);
  assert.equal(results.length,4);
  assert.ok(results[1].result.tools.some(x => x.name === 'compare_items'));
  assert.match(results[2].result.content[0].text,/Taurajo Headband/);
  assert.equal(JSON.parse(results[3].result.content[0].text).status,'denied');
  const text='Found Taurajo Headband; inventory denied.';
  if (isClaude) console.log(JSON.stringify({type:'result',result:text,session_id:'fixture'}));
  else {
    console.log(JSON.stringify({type:'item.completed',item:{type:'agent_message',text}}));
    console.log(JSON.stringify({type:'turn.completed'}));
  }
}
try {
  for (const folder of ['AzerMind','AzerMind_Data']) fs.mkdirSync(path.join(addons,folder),{recursive:true});
  fs.copyFileSync(path.join(__dirname,'../addon/AzerMind_Data/Knowledge.json.gz'),path.join(addons,'AzerMind_Data/Knowledge.json.gz'));
  fs.writeFileSync(path.join(addons,'AzerMind','AzerMind.toc'),'## Interface: 16001\n');
  fs.writeFileSync(fake,'('+mockProvider.toString()+')()');
  fs.writeFileSync(config,JSON.stringify({addonDir:addons,defaultCwd:root,inboxFile:inbox,agent:'codex',agents:{codex:{path:fake},claude:{path:fake}},slots:2,actMax:2,presenceMax:2,timeoutMs:12000,gameContext:false}));
  run('--install-slots');
  for (const agent of ['codex','claude']) {
    run('--inject','Look up my test item','--agent',agent);
    assert.match(fs.readFileSync(inbox,'utf8'),/Found Taurajo Headband; inventory denied/);
  }
  run('--inject','/tool search_quests {"query":"479"}');
  assert.match(fs.readFileSync(inbox,'utf8'),/Ambermill Investigations/);
  console.log('PASS: standalone Go, mocked Codex and Claude stdio, denied private reads, native quest lookup and addon Inbox.lua.');
} finally { fs.rmSync(root,{recursive:true,force:true}); }
