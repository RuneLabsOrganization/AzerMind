'use strict';
const fs = require('node:fs');
const path = require('node:path');
const readline = require('node:readline');
const { spawn } = require('node:child_process');
const P = require('./protocol');

function readOutbox(file) {
  let src;
  try { src = fs.readFileSync(file, 'utf8'); } catch { return undefined; }
  return P.parseOutbox(src);
}

function savedVariablesFile(clientDir) {
  if (!clientDir) return '';
  const base = path.join(clientDir, 'WTF', 'Account');
  try {
    const accounts = fs.readdirSync(base, { withFileTypes: true })
      .filter(entry => entry.isDirectory() && entry.name !== 'SavedVariables');
    if (accounts.length === 1) return path.join(base, accounts[0].name, 'SavedVariables', 'AzerMind.lua');
  } catch { /* Not created until the first login. */ }
  return '';
}

// Helper output may contain window titles, account paths or command text.
// Map only known diagnostic categories to fixed messages on either log sink.
function captureDiagnostic(ev) {
  if (ev.warn) return 'capture: helper warning';
  if (ev.error) return 'capture: helper error';
  if (typeof ev.info !== 'string') return '';
  if (ev.info.startsWith('waiting for')) return 'capture: waiting for the game window';
  if (ev.info.startsWith('attached to')) return 'capture: attached to game window';
  return 'capture: helper ready';
}

// Windows: capture.ps1 (GDI). macOS: capture_mac.py (native screencapture). Elsewhere: capture_x11.py (Wine/X11).
function captureCommand(cap, helperDir, clientDir) {
  if (process.platform === 'win32') {
    return ['powershell.exe', ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', path.join(helperDir, 'capture.ps1'),
      '-Cell', String(cap.cellPx), '-Cells', String(cap.cellsPerRow), '-MaxRows', String(cap.maxRows),
      '-IntervalMs', String(cap.intervalMs), '-ProcessName', cap.processName, '-ClientFolder', path.basename(clientDir)]];
  }
  if (process.platform === 'darwin') {
    const args = [path.join(helperDir, 'capture_mac.py'),
      '--cell', String(cap.cellPx), '--cells', String(cap.cellsPerRow), '--max-rows', String(cap.maxRows),
      '--interval-ms', String(cap.intervalMs), '--process-name', cap.processName];
    if (cap.windowName) args.push('--window-name', cap.windowName);
    return [cap.python || 'python3', args];
  }
  const args = [path.join(helperDir, 'capture_x11.py'),
    '--cell', String(cap.cellPx), '--cells', String(cap.cellsPerRow), '--max-rows', String(cap.maxRows),
    '--interval-ms', String(cap.intervalMs), '--process-name', cap.processName];
  if (cap.windowName) args.push('--window-name', cap.windowName);
  if (cap.keepComposited) args.push('--keep-composited');
  return [cap.python || 'python3', args];
}

function startCapture(cap, helperDir, clientDir, submit, log) {
  const assemble = P.createStripAssembler();
  const [cmd, args] = captureCommand(cap, helperDir, clientDir);
  const ps = spawn(cmd, args, { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  const rl = readline.createInterface({ input: ps.stdout });
  rl.on('line', (line) => {
    let ev;
    try { ev = JSON.parse(line); } catch { return; }
    if (!ev || typeof ev !== 'object') return;
    const diagnostic = captureDiagnostic(ev);
    if (diagnostic) { log(diagnostic); return; }
    if (typeof ev.id === 'number') {
      const payload = assemble(ev.text);
      if (payload === null) return;
      const jobs = P.jobsFromStrip(ev.id, payload);
      log(`strip #${ev.id}: ${jobs.length} message(s)`);
      for (const job of jobs) submit(job);
    }
  });
  ps.stderr.once('data', () => log('capture: helper emitted diagnostic output'));
  ps.stderr.resume();
  ps.on('error', () => log('capture: helper could not start'));
  ps.on('close', (code) => {
    log(`capture exited (${code}); restarting in 5 s`);
    setTimeout(() => startCapture(cap, helperDir, clientDir, submit, log), 5000);
  });
}

module.exports = { readOutbox, savedVariablesFile, captureDiagnostic, startCapture };
