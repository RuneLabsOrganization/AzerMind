/* Run after setting the actual production URL. Changes only metadata in HTML. */
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {siteURL} = require('../launch-readiness.js');
const root = path.resolve(__dirname,'..');
const context = {window:{}};
vm.runInNewContext(fs.readFileSync(path.join(root,'distribution.js'),'utf8'),context);
const base = siteURL(context.window.AzerMindDistribution.publicSiteURL);
if (!base) { console.error('Set the real production HTTPS publicSiteURL in distribution.js first. No files changed.'); process.exitCode=1; }
else {
  const escape = value => value.replaceAll('&','&amp;').replaceAll('"','&quot;').replaceAll('<','&lt;');
  for (const name of ['index.html','guides.html']) {
    const file = path.join(root,name);
    let html = fs.readFileSync(file,'utf8');
    html = html.replace(/\s*<!-- production-metadata -->[\s\S]*?<!-- \/production-metadata -->/g,'');
    html = html.replace(/\s*<link\b[^>]*rel="canonical"[^>]*>/g,'').replace(/\s*<meta\b[^>]*property="og:(?:url|image)"[^>]*>/g,'');
    const url = `${base}/${name==='index.html' ? '' : name}`;
    const metadata = `\n  <!-- production-metadata -->\n  <link rel="canonical" href="${escape(url)}">\n  <meta property="og:url" content="${escape(url)}">\n  <meta property="og:image" content="${escape(base+'/assets/addon-screenshot.webp')}">\n  <!-- /production-metadata -->\n`;
    fs.writeFileSync(file,html.replace('</head>',metadata+'</head>'));
  }
  console.log('Production canonical URLs and sharing image prepared. Review before publishing.');
}
