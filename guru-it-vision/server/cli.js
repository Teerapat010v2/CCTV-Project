'use strict';
// Admin CLI. The password is read from stdin so it never appears in shell history or `ps`.
//   printf '%s' "$PASS" | node server/cli.js set-user <username> [admin|viewer]
//   node server/cli.js list-users
//   node server/cli.js hub-token [new]
const store = require('./store');
const auth = require('./auth');

function readStdin() {
  return new Promise(resolve => {
    let data = '';
    process.stdin.setEncoding('utf8');
    process.stdin.on('data', c => { data += c; });
    process.stdin.on('end', () => resolve(data.replace(/\r?\n$/, '')));
  });
}

async function main() {
  const [cmd, name, roleArg] = process.argv.slice(2);
  if (cmd === 'list-users') {
    for (const u of store.users()) console.log(`${u.username}\t${u.role}`);
    return;
  }
  if (cmd === 'set-user') {
    const username = auth.validateUsername(name);
    const role = roleArg === 'viewer' ? 'viewer' : 'admin';
    const password = auth.validatePassword(await readStdin());
    const hash = await auth.hashPassword(password);
    const list = store.users();
    const prev = list.find(u => u.username === username);
    const next = { ...(prev || {}), username, role, hash, ver: prev ? (prev.ver || 0) + 1 : 0 };
    store.setUsers(prev ? list.map(u => (u.username === username ? next : u)) : [...list, next]);
    console.log(`${prev ? 'updated' : 'created'} user "${username}" (${role})`);
    return;
  }
  if (cmd === 'hub-token') {
    // Key that lets a central Guru IT Vision hub show this server's cameras. `hub-token new` replaces it.
    const token = name === 'new' ? store.newHubToken() : (store.hubToken() || store.newHubToken());
    console.log(token);
    return;
  }
  console.log('usage: set-user <username> [admin|viewer]  (password on stdin) | list-users | hub-token [new]');
  process.exitCode = 1;
}

main().catch(e => { console.error('error:', e.message); process.exitCode = 1; });
