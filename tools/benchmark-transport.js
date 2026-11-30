'use strict';
// Synthetic inbound baseline. No game, provider, account files or installed addons.
const os = require('node:os');
const { performance } = require('node:perf_hooks');
const { setTimeout: pause } = require('node:timers/promises');
const P = require(process.env.AZERMIND_BENCH_PROTOCOL || '../bridge/protocol');

function frames(record, version) {
  const bytes = Buffer.from(record);
  if (bytes.length <= 2392) return [record];
  const count = Math.ceil(bytes.length / 1100);
  let a = 1, b = 0;
  for (const byte of bytes) {
    a = (a + byte) % 65521;
    b = (b + a) % 65521;
  }
  const checksum = (b * 65536 + a).toString(16).padStart(8, '0');
  return Array.from({ length: count }, (_, i) => {
    const hex = bytes.subarray(i * 1100, (i + 1) * 1100).toString('hex');
    const meta = version === 2 ? [[i + 1, count, checksum].join('/')] : [i + 1, count];
    return ['F' + version, 'bench', '1', ...meta, hex].join('\x1f');
  });
}

function runScenario(name, bytes, consume) {
  const expected = 'x'.repeat(bytes);
  const timings = [];
  let failures = 0, duplicates = 0;
  for (let i = 0; i < 25; i++) consume();
  const cpu = process.cpuUsage();
  const start = performance.now();
  for (let i = 0; i < 500; i++) {
    const t = performance.now();
    const jobs = consume();
    timings.push((performance.now() - t) * 1000);
    if (jobs.length !== 1 || jobs[0].text !== expected) failures++;
    duplicates += Math.max(0, jobs.length - 1);
  }
  const elapsed = performance.now() - start;
  const busy = process.cpuUsage(cpu);
  timings.sort((x, y) => x - y);
  console.log(JSON.stringify({ name, bytes, samples: timings.length,
    p50us: +timings[249].toFixed(2), p95us: +timings[474].toFixed(2),
    cpuCorePct: Math.round((busy.user + busy.system) / (elapsed * 10)),
    rssMiB: +(process.memoryUsage().rss / 1048576).toFixed(1), failures, duplicates }));
  if (failures || duplicates) process.exitCode = 1;
}

async function main() {
  const cpu = process.cpuUsage();
  const idleStart = performance.now();
  await pause(1000);
  const idle = process.cpuUsage(cpu);
  console.log(JSON.stringify({ os: [os.platform(), os.release(), os.arch()].join(' '),
    cpu: os.cpus()[0].model, node: process.version, ramGiB: +(os.totalmem() / 2**30).toFixed(1),
    idleCorePct: +((idle.user + idle.system) / ((performance.now() - idleStart) * 10)).toFixed(1) }));
  const versions = process.argv.includes('--legacy-only') ? [1] : [1, 2];
  for (const bytes of [128, 4362, 48000]) {
    const text = 'x'.repeat(bytes);
    for (const version of versions) {
      if (version === 2 && bytes === 128) continue;
      const record = ['bench', 'chat', 1, '', '', 'Bench', text].join('\x1f');
      const stream = frames(record, version);
      const assemble = P.createStripAssembler();
      runScenario(stream.length === 1 ? 'single' : 'F' + version, bytes, () => {
        const jobs = [];
        for (const frame of stream) {
          const payload = assemble(frame);
          if (payload !== null) jobs.push(...P.jobsFromStrip(1, payload));
        }
        return jobs;
      });
    }
    const sv = 'AzerMindDB = { ["outbox"] = { ["id"] = 1, ["session"] = "bench", ["chat"] = "chat", ["text"] = "' +
      Buffer.from(text).toString('hex') + '" } }';
    runScenario('reload-parser', bytes, () => [P.parseOutbox(sv)]);
  }
}
main().catch(err => { console.error(err); process.exitCode = 1; });
