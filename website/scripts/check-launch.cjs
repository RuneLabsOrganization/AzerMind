/* Read-only release gate. Never creates or publishes packages. */
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const launch = require('../launch-readiness.js');
const root = path.resolve(__dirname, '..');
async function main() {
  const context = { window: {} };
  vm.runInNewContext(fs.readFileSync(path.join(root,'distribution.js'),'utf8'), context);
  const config = context.window.AzerMindDistribution;
  let releases = [];
  const extra = [];
  if (process.argv.includes('--online')) {
    try {
      const response = await fetch('https://api.github.com/repos/mateusmaaia/AzerMind-wow/releases?per_page=100', {signal:AbortSignal.timeout(15000)});
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      releases = await response.json();
      if (!Array.isArray(releases)) throw new Error('Invalid release response');
    } catch (error) { releases = []; extra.push(`Release lookup failed: ${error.message}`); }
  } else extra.push('Public releases have not been checked; run with --online.');
  const report = launch.inspect(config, releases);
  if (launch.demoReady(config)) {
    for (const file of [config.demoVideoURL,...Object.values(config.demoCaptions)]) {
      if (!fs.existsSync(path.join(root,file))) extra.push(`Missing demonstration asset: ${file}`);
      else if (file.endsWith('.vtt') && !fs.readFileSync(path.join(root,file),'utf8').startsWith('WEBVTT')) extra.push(`Invalid captions: ${file}`);
    }
  }
  const pending = [...report.pending,...extra];
  console.log(JSON.stringify({ready:pending.length===0, publicReleases:releases.length, pending},null,2));
  process.exitCode = pending.length ? 1 : 0;
}
main().catch(error=>{console.error(error.message);process.exitCode=1;});
