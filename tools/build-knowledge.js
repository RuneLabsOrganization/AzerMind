'use strict';

// Read precisely the search chunks listed by the addon's TOC, without evaluating Lua.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const zlib = require('node:zlib');
const luaparse = require('luaparse');
const factionLabels = require('./quest-reputation-factions.json');

const defaultRoot = path.join(__dirname, '..', 'addon');
const sha = data => crypto.createHash('sha256').update(data).digest('hex');
const filename = 'Knowledge.json.gz';
const searchFields = new Set(['id', 'name', 'requiredLevel', 'itemLevel', 'classID', 'subclassID', 'level', 'zoneID']);

function numberValue(node) {
  if (node.type === 'NumericLiteral') return node.value;
  if (node.type === 'UnaryExpression' && node.operator === '-' && node.argument.type === 'NumericLiteral') return -node.argument.value;
  throw Error('Invalid number in catalog chunk');
}

function records(file, kind) {
  const bytes = fs.readFileSync(file);
  const ast = luaparse.parse(bytes.toString('latin1'), {encodingMode: 'pseudo-latin1'});
  return ast.body.map(node => {
    const target = node.variables?.[0];
    if (node.type !== 'AssignmentStatement' || target?.base?.base?.name !== 'AzerMindCatalog' ||
        target.base.identifier?.name !== kind || node.init?.[0]?.type !== 'TableConstructorExpression') {
      throw Error('Unexpected statement in catalog chunk');
    }
    const row = {};
    for (const field of node.init[0].fields) {
      const key = field.key?.value;
      if (kind === 'questIndex' && (key === 'requiredMinRep' || key === 'requiredMaxRep')) {
        const pair = field.value.fields;
        if (field.value.type !== 'TableConstructorExpression' || pair.length !== 2 || !pair.every(entry => entry.type === 'TableValue')) throw Error('Invalid quest reputation requirement');
        const [factionID, points] = pair.map(entry => numberValue(entry.value));
        if (!Number.isSafeInteger(factionID) || factionID <= 0 || !Number.isSafeInteger(points)) throw Error('Invalid quest reputation threshold');
        row[key === 'requiredMinRep' ? 'minimumReputation' : 'maximumReputationExclusive'] = {factionID, points, factionName: factionLabels.names[factionID]};
        continue;
      }
      if (!searchFields.has(key)) continue;
      const value = field.value;
      if (value.type === 'StringLiteral') row[key] = Buffer.from(value.value, 'latin1').toString('utf8');
      else row[key] = numberValue(value);
    }
    if (!Number.isSafeInteger(row.id) || row.id <= 0 || row.id !== target.index?.value || !row.name) throw Error('Invalid catalog record');
    return row;
  });
}

function build(output = path.join(defaultRoot, 'AzerMind_Data'), instances = path.join(defaultRoot, 'AzerMind', 'InstancesData.json')) {
  const manifest = JSON.parse(fs.readFileSync(path.join(output, 'manifest.json')));
  if (manifest.flavor !== 'Forever' || manifest.schema !== 1 || manifest.layout !== 2) throw Error('Unsupported catalog manifest');
  const chunks = fs.readFileSync(path.join(output, 'AzerMind_Data.toc'), 'utf8').split(/\r?\n/);
  const journal = JSON.parse(fs.readFileSync(instances));
  const data = {manifest, journalSha256: journal.sourceSha256, items: [], quests: [], dungeons: []};
  for (const file of chunks) {
    const match = /^(itemIndex|questIndex)-[1-9]\d*\.lua$/.exec(file);
    if (!match) continue;
    const kind = match[1] === 'itemIndex' ? 'items' : 'quests';
    data[kind].push(...records(path.join(output, file), match[1]));
  }
  for (const kind of ['items', 'quests']) {
    const ids = new Set(data[kind].map(row => row.id));
    if (data[kind].length !== manifest.counts[kind] || ids.size !== data[kind].length) {
      throw Error('Catalog count/ID mismatch');
    }
    data[kind].sort((a, b) => a.id - b.id);
  }
  data.dungeons = journal.records.map(({id, name, type, level, location, source, status, bosses}) =>
    ({id, name, type, level, location, source, status, bosses: bosses.map(boss => boss.name)}));
  const payload = JSON.stringify(data);
  const packed = zlib.gzipSync('{"schema":1,"sha256":"' + sha(payload) + '","data":' + payload + '}', {level: 9});
  const destination = path.join(output, filename);
  const temporary = destination + '.' + crypto.randomUUID() + '.tmp';
  try {
    fs.writeFileSync(temporary, packed, {flag: 'wx'});
    fs.renameSync(temporary, destination);
  } finally { fs.rmSync(temporary, {force:true}); }
  return {items: data.items.length, quests: data.quests.length, dungeons: data.dungeons.length, sha256: sha(packed)};
}

module.exports = {build};
if (require.main === module) console.log(build());
