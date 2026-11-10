// Link patterns: placeholders, scheme, overlap and bad rules.
const L = require('../ui/links.js');

let passed = 0, failed = 0;
function ok(cond, name) {
  if (cond) { passed++; console.log('ok   ' + name); }
  else { failed++; console.log('FAIL ' + name); }
}

const jira = { name: 'Jira', pattern: String.raw`\b(?<proj>[A-Z][A-Z0-9]+)-(\d+)\b`, url: 'acme.atlassian.net/browse/$0' };
{
  const c = L.compile([jira]);
  const ms = L.matches('APP-1203 and APP-7, not app-1 or XAPP-1203x', c);
  ok(ms.length === 2, 'two keys found: ' + ms.map(m => m.text));
  ok(ms[0].href === 'https://acme.atlassian.net/browse/APP-1203', 'scheme added, $0 filled: ' + ms[0].href);
}
{
  const c = L.compile([{ pattern: jira.pattern, url: 'https://x/${proj}/$2?q=$$' }]);
  ok(L.matches('APP-12', c)[0].href === 'https://x/APP/12?q=$', 'named group, numbered group, $$');
}
{
  const c = L.compile([{ pattern: 'javascript', url: 'javascript:alert(1)' }]);
  ok(L.matches('javascript', c).length === 0, 'only web and mail links');
}
{
  const c = L.compile([{ pattern: '(', url: 'x/$0' }, { pattern: '', url: 'x' }, { pattern: 'a', url: '' }]);
  ok(c[0].error && !c[0].re, 'invalid regex carries its error');
  ok(c[1].error === 'no pattern' && c[2].error === 'no link', 'empty pattern and link are errors');
}
{
  const c = L.compile([{ pattern: 'APP-\\d+', url: 'a/$0' }, { pattern: '\\d+', url: 'b/$0' }]);
  const ms = L.matches('APP-12', c);
  ok(ms.length === 1 && ms[0].href === 'https://a/APP-12', 'overlapping matches: the earliest, first rule wins');
}
{
  const c = L.compile([{ pattern: 'x*', url: 'a/$0' }]);
  ok(L.matches('yyy', c).length === 0, 'an empty match is no link and does not loop');
}

console.log('\n' + passed + ' passed, ' + failed + ' failed');
if (failed) process.exit(1);
