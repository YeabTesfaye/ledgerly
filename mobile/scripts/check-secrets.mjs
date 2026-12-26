// SEC: code-no-secrets
// Fails if anything that looks like a secret is in the app source or in the
// JavaScript bundle that ships to phones (run `npx expo export` first).
import { readdirSync, readFileSync, statSync, existsSync } from 'node:fs';
import { join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));

const PATTERNS = {
  'private key': /-----BEGIN [A-Z ]*PRIVATE KEY-----/,
  'AWS access key': /\bAKIA[0-9A-Z]{16}\b/,
  'Google API key': /\bAIza[0-9A-Za-z_-]{35}\b/,
  'GitHub token': /\bgh[pousr]_[0-9A-Za-z]{36}\b/,
  'live secret key': /\b(sk|rk)_live_[0-9A-Za-z]{16,}\b/,
  'Slack token': /\bxox[abprs]-[0-9A-Za-z-]{10,}\b/,
  'JSON Web Token': /\beyJ[0-9A-Za-z_-]{15,}\.eyJ[0-9A-Za-z_-]{15,}\.[0-9A-Za-z_-]{20,}\b/,
  'database URL with password': /\bpostgres(ql)?:\/\/[^\s:'"]+:[^\s@'"]+@/,
  'server-side setting': /\b(JWT_SECRET|DATABASE_URL|POSTGRES_PASSWORD)\b/,
  'hard-coded credential': /\b(api[_-]?key|client[_-]?secret|password)["']?\s*[:=]\s*["'][A-Za-z0-9+/_-]{16,}["']/i,
};

function* files(dir) {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) {
      // Test fixtures use fake values and are never bundled.
      if (!['node_modules', '__tests__', 'test', '.expo'].includes(name)) yield* files(path);
    } else if (/\.(ts|tsx|js|json|hbc|map|env)$|^\.env/.test(name)) {
      yield path;
    }
  }
}

const targets = ['src', 'app.json', 'dist'].map((t) => join(root, t));
if (process.argv.includes('--require-bundle') && !existsSync(join(root, 'dist'))) {
  console.error('No bundle found. Run: npx expo export --platform android --no-bytecode');
  process.exit(1);
}

let scanned = 0;
const found = [];
for (const target of targets) {
  if (!existsSync(target)) continue;
  for (const file of statSync(target).isDirectory() ? files(target) : [target]) {
    scanned++;
    const text = readFileSync(file, 'utf8');
    for (const [label, pattern] of Object.entries(PATTERNS)) {
      if (pattern.test(text)) found.push(`${relative(root, file)}: ${label}`);
    }
  }
}

if (found.length) {
  console.error(`Possible secrets found:\n${found.join('\n')}`);
  process.exit(1);
}
console.log(`No secrets found in ${scanned} files.`);
