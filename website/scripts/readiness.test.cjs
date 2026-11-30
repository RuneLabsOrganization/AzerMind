const {test} = require('node:test');
const assert = require('node:assert/strict');
const launch = require('../launch-readiness.js');
const downloads = require('../downloads.js');
const asset = name => ({name,browser_download_url:`https://github.com/example/releases/${name}`});
test('new release for another OS does not hide the last compatible version',()=>{
  const releases=[{tag_name:'v2',assets:[asset('AzerMind-Client-windows-x64.exe')]},{tag_name:'v1',assets:[asset('AzerMind-Client-macos-arm64.dmg')]}];
  assert.equal(downloads.latestCompatible(releases,'macos','arm64').release.tag_name,'v1');
  assert.equal(downloads.latestCompatible(releases,'windows','x64').release.tag_name,'v2');
  assert.equal(downloads.latestCompatible(releases,'linux','x64'),null);
});
test('an empty configuration cannot pass the public launch gate',()=>{
  const report=launch.inspect({},[]);
  assert.equal(report.ready,false);
  assert.equal(report.pending.length,6);
});
test('demo needs verified recording and all three caption files',()=>{
  const config={demoVerified:true,demoVideoURL:'assets/demo.webm',demoCaptions:{pt:'assets/pt.vtt',en:'assets/en.vtt',es:'assets/es.vtt'}};
  assert.equal(launch.demoReady(config),true);
  assert.equal(launch.demoReady({...config,demoVerified:false}),false);
  assert.equal(launch.demoReady({...config,demoVideoURL:'assets/../demo.webm'}),false);
  assert.equal(launch.demoReady({...config,demoCaptions:{pt:'assets/pt.vtt'}}),false);
});
test('compatibility evidence requires a real date, target and HTTPS reference',()=>{
  const target={platform:'windows',architecture:'x64',testedAt:'2026-11-30',evidence:'https://github.com/example/evidence'};
  assert.equal(launch.validatedTarget(target),true);
  assert.equal(launch.validatedTarget({...target,testedAt:'2026-02-30'}),false);
  assert.equal(launch.validatedTarget({...target,evidence:'javascript:alert(1)'}),false);
  assert.equal(launch.siteURL('http://localhost:5173'),null);
  assert.equal(launch.siteURL('https://example.com'),null);
});
test('evidence alone cannot pass without public packages for every validated target',()=>{
  const config={validatedTargets:['windows','macos','linux'].map(platform=>({platform,architecture:'x64',testedAt:'2026-11-30',evidence:'https://github.com/example/evidence'}))};
  assert.equal(launch.inspect(config,[]).pending.filter(s=>s.includes('package')).length,3);
});
