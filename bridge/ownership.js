'use strict';
const crypto = require('node:crypto');
const dgram = require('node:dgram');
const fs = require('node:fs');
const path = require('node:path');

// OS-owned installation mutex, shared with client-go/internal/ownership.
// The socket carries no application traffic and is released even on a crash.
function reserve(addonDir) {
  if (typeof addonDir !== 'string' || !addonDir.trim()) return Promise.reject(new Error('Set addonDir in bridge/config.json before starting AzerMind.'));
  let canonical = path.resolve(addonDir);
  try { canonical = fs.realpathSync.native(canonical); } catch { /* Before first install. */ }
  if (process.platform === 'win32') canonical = canonical.toLowerCase().replace(/\\/g, '/');
  const digest = crypto.createHash('sha256').update(canonical).digest();
  const port = 20000 + digest.readUInt32BE(0) % 30000;
  const socket = dgram.createSocket('udp4');
  return new Promise((resolve, reject) => {
    socket.once('error', err => {
      socket.close();
      reject(new Error(`Cannot reserve AzerMind installation lock on loopback port ${port} (${err.code}). Stop the other client or check port availability.`));
    });
    socket.bind({ port, address: '127.0.0.1', exclusive: true }, () => {
      socket.unref();
      resolve(socket);
    });
  });
}

// Read the Go catalog installer's journal only after acquiring ownership.
// Missing journals are normal for unmanaged and first-time installations.
function catalogReady(addonDir) {
  try {
    const journal = JSON.parse(fs.readFileSync(path.join(addonDir, '.azermind-catalog', 'state.json'), 'utf8'));
    const digest = /^[0-9a-f]{64}$/;
    return journal?.schema === 1 && typeof journal.current === 'string' && digest.test(journal.current)
      && (journal.previous === undefined || journal.previous === '' || (typeof journal.previous === 'string' && digest.test(journal.previous)))
      && (journal.pending === undefined || journal.pending === false);
  } catch (error) {
    return error.code === 'ENOENT';
  }
}

module.exports = { reserve, catalogReady };
