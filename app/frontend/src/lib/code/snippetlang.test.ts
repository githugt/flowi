import { describe, expect, it } from 'vitest'
import { highlight } from './highlight'
import { snippetLang } from './snippetlang'

// The snippets are what Flowi's Go side writes for a JSON POST (and one request of each other kind); every format of the Code
// section is coloured, so the panel is not one grey block. Before: the panel passed no language, so only {{templates}} had colour.
const SNIPPETS: Record<string, { text: string; parts: [string, string][] }> = {
  curl: {
    text: "curl -X POST 'https://api.example.com/v1/users?x=1' \\\n  -H 'Content-Type: application/json' \\\n  -H 'Authorization: Bearer it'\\''s' \\\n  --data-raw '{\"name\":\"Ada\"}'",
    parts: [['curl', 'tok-keyword'], ['-X', 'tok-number'], ['POST', 'tok-keyword'], ["'https://api.example.com/v1/users?x=1'", 'tok-string'], ['Content-Type', 'tok-propertyName'], ['Authorization', 'tok-propertyName'], ['--data-raw', 'tok-number'], ['"name"', 'tok-propertyName']],
  },
  wget: {
    text: "wget -O - --method=POST \\\n  --header='Content-Type: application/json' \\\n  --header='Authorization: Bearer it'\\''s' \\\n  --body-data='{\"name\":\"Ada\"}' \\\n  'https://api.example.com/v1/users?x=1'",
    parts: [['wget', 'tok-keyword'], ['--method', 'tok-number'], ['Content-Type', 'tok-propertyName'], ['Authorization', 'tok-propertyName'], ['--body-data', 'tok-number'], ['"name"', 'tok-propertyName'], ["'https://api.example.com/v1/users?x=1'", 'tok-string']],
  },
  powershell: {
    text: "Invoke-RestMethod -Method Post -Uri 'https://api.example.com/v1/users?x=1' `\n  -ContentType 'application/json' `\n  -Headers @{ 'Authorization' = 'Bearer it''s' } `\n  -Body '{\"name\":\"Ada\"}'",
    parts: [['Invoke-RestMethod', 'tok-keyword'], ['-Method', 'tok-number'], ['Post', 'tok-keyword'], ["'https://api.example.com/v1/users?x=1'", 'tok-string'], ["'Authorization'", 'tok-propertyName'], ["'Bearer it''s'", 'tok-string'], ['"name"', 'tok-propertyName']],
  },
  xh: {
    text: "xh POST 'https://api.example.com/v1/users?x=1' \\\n  'Content-Type:application/json' \\\n  'Authorization:Bearer it'\\''s' \\\n  --raw '{\"name\":\"Ada\"}'",
    parts: [['xh', 'tok-keyword'], ['POST', 'tok-keyword'], ['Content-Type', 'tok-propertyName'], ['Authorization', 'tok-propertyName'], ['--raw', 'tok-number'], ['"name"', 'tok-propertyName']],
  },
  http: {
    text: 'POST https://api.example.com/v1/users?x=1\nContent-Type: application/json\n\n{"name":"Ada"}',
    parts: [['POST', 'tok-keyword'], ['Content-Type', 'tok-propertyName'], ['"name"', 'tok-propertyName']],
  },
  fetch: {
    text: 'const response = await fetch("https://api.example.com/v1/users?x=1", {\n  method: "POST",\n  headers: {\n    "Content-Type": "application/json",\n  },\n  body: "{\\"name\\":\\"Ada\\"}",\n})',
    parts: [['const', 'tok-keyword'], ['await', 'tok-keyword'], ['"https://api.example.com/v1/users?x=1"', 'tok-string'], ['method', 'tok-propertyName'], ['"POST"', 'tok-string'], ['"Content-Type"', 'tok-propertyName'], ['"application/json"', 'tok-string']],
  },
  python: {
    text: 'import requests\n\nresponse = requests.request(\n    "POST",\n    headers={\n        "Content-Type": "application/json",\n    },\n    data="x".encode(),\n    timeout=30,\n)',
    parts: [['import', 'tok-keyword'], ['"POST"', 'tok-string'], ['headers', 'tok-propertyName'], ['"Content-Type"', 'tok-propertyName'], ['"application/json"', 'tok-string'], ['timeout', 'tok-propertyName'], ['30', 'tok-number']],
  },
  grpcurl: {
    text: "grpcurl \\\n  -plaintext \\\n  -H 'x-a: b' \\\n  -d '{\"id\":1}' \\\n  'h:50051' \\\n  'p.S/M'",
    parts: [['grpcurl', 'tok-keyword'], ['-plaintext', 'tok-number'], ['x-a', 'tok-propertyName'], ['"id"', 'tok-propertyName'], ["'h:50051'", 'tok-string'], ["'p.S/M'", 'tok-string']],
  },
  mosquitto: {
    text: "mosquitto_pub \\\n  -h 'h' \\\n  -p 1883 \\\n  -t 't' \\\n  -m 'hi'",
    parts: [['mosquitto_pub', 'tok-keyword'], ['-h', 'tok-number'], ['1883', 'tok-number'], ["'hi'", 'tok-string']],
  },
  kcat: {
    text: "printf %s '{\"a\":1}' | kcat \\\n  -b 'h:9092' \\\n  -t 't' \\\n  -P",
    parts: [['printf', 'tok-keyword'], ['"a"', 'tok-propertyName'], ['kcat', 'tok-keyword'], ['-b', 'tok-number'], ['-P', 'tok-number']],
  },
  nats: { text: "nats \\\n  --server 'nats://h' \\\n  pub 's' \\\n  'x'", parts: [['nats', 'tok-keyword'], ['--server', 'tok-number'], ["'nats://h'", 'tok-string'], ['pub', 'tok-keyword']] },
  'redis-cli': { text: "redis-cli -u 'redis://h' \\\n  PUBLISH 'c' 'x'", parts: [['redis-cli', 'tok-keyword'], ['-u', 'tok-number'], ['PUBLISH', 'tok-keyword'], ["'c'", 'tok-string']] },
  websocat: { text: "printf %s 'x' | websocat -n1 'ws://h/x'", parts: [['printf', 'tok-keyword'], ['websocat', 'tok-keyword'], ['-n1', 'tok-number'], ["'ws://h/x'", 'tok-string']] },
  psql: { text: "psql 'postgres://u@h/db' \\\n  -c 'SELECT 1'", parts: [['psql', 'tok-keyword'], ["'postgres://u@h/db'", 'tok-string'], ['-c', 'tok-number'], ['SELECT', 'tok-keyword']] },
  mysql: { text: "mysql \\\n  -h 'h' \\\n  -P 3306 \\\n  -u 'u' \\\n  'db' \\\n  -e 'SELECT 1'", parts: [['mysql', 'tok-keyword'], ['3306', 'tok-number'], ['SELECT', 'tok-keyword']] },
  sqlite3: { text: "sqlite3 'data/app.db' \\\n  'SELECT 1'", parts: [['sqlite3', 'tok-keyword'], ["'data/app.db'", 'tok-string'], ['SELECT', 'tok-keyword']] },
  duckdb: {
    text: "duckdb -c 'CREATE VIEW \"people\" AS SELECT * FROM read_csv('\\''data/people.csv'\\''); SELECT 1'",
    parts: [['duckdb', 'tok-keyword'], ['-c', 'tok-number'], ['CREATE', 'tok-keyword'], ['SELECT', 'tok-keyword']],
  },
  aws: {
    text: "aws sns publish \\\n  --topic-arn \"$(aws sns create-topic --name 't' --query TopicArn --output text)\" \\\n  --message 'x'",
    parts: [['aws', 'tok-keyword'], ['publish', 'tok-keyword'], ['--topic-arn', 'tok-number'], ['create-topic', 'tok-keyword'], ['--name', 'tok-number'], ["'t'", 'tok-string'], ['--message', 'tok-number']],
  },
  gcloud: { text: "gcloud pubsub topics publish 't' \\\n  --message 'x'", parts: [['gcloud', 'tok-keyword'], ['pubsub', 'tok-keyword'], ['--message', 'tok-number'], ["'x'", 'tok-string']] },
  'amqp-tools': { text: "amqp-publish --url='amqp://h' \\\n  --routing-key='q' \\\n  --body='x'", parts: [['amqp-publish', 'tok-keyword'], ['--url', 'tok-number'], ["'amqp://h'", 'tok-string'], ['--routing-key', 'tok-number']] },
}

const classOf = (text: string, lang: Parameters<typeof highlight>[1], part: string) => {
  // The class of the first run that holds the part (a part may be cut into several runs when colours change inside it).
  const segs = highlight(text, lang)
  const i = text.indexOf(part)
  let at = 0
  for (const s of segs) {
    if (i >= at && i < at + s.text.length) return s.cls
    at += s.text.length
  }
  return ''
}

describe('snippetLang', () => {
  it('names the script and file formats, and treats every other format as a command line', () => {
    expect(snippetLang('fetch')).toBe('javascript')
    expect(snippetLang('python')).toBe('python')
    expect(snippetLang('powershell')).toBe('powershell')
    expect(snippetLang('http')).toBe('http')
    for (const f of ['curl', 'wget', 'xh', 'grpcurl', 'mosquitto', 'kcat', 'nats', 'redis-cli', 'websocat', 'psql', 'mysql', 'sqlite3', 'duckdb', 'aws', 'gcloud', 'amqp-tools', 'some-new-tool']) {
      expect(snippetLang(f)).toBe('shell')
    }
  })
})

describe.each(Object.entries(SNIPPETS))('the %s snippet', (format, { text, parts }) => {
  const lang = snippetLang(format)

  it.each(parts)('colours %s as %s', (part, want) => {
    expect(classOf(text, lang, part)).toContain(want)
  })

  it('keeps every character, in order, and is not left plain', () => {
    const segs = highlight(text, lang)

    expect(segs.map((s) => s.text).join('')).toBe(text)
    expect(segs.filter((s) => s.cls).length).toBeGreaterThan(3)
  })
})

describe('a template in a snippet', () => {
  it('is still marked as a template inside a coloured string', () => {
    expect(classOf("curl 'https://x/{{id}}'", 'shell', '{{id}}')).toContain('tok-template')
    expect(classOf('fetch("{{base}}/x")', 'javascript', '{{base}}')).toContain('tok-template')
  })
})

describe('the Code section', () => {
  it('hands the snippet its language, so it is coloured', async () => {
    const extras = (await import('../../components/request/RequestExtras.svelte?raw')).default
    expect(extras).toContain('<Code text={view.snippet.text} lang={snippetLang(view.snippet.format)} />')
  })
})
