#!/usr/bin/env node
// Generate the GitHub Release body from conventional commits.
// English notes are grouped from commit subjects; Chinese notes are translated at
// release time through an OpenAI-compatible Chat Completions API configured with
// RELEASE_NOTES_API_BASE / RELEASE_NOTES_MODEL / RELEASE_NOTES_API_KEY.
// Usage: node tools/release-notes.mjs <tag> [version]
import { execFileSync } from 'node:child_process';

const REPO = process.env.GITHUB_REPOSITORY || 'xdunli/tilemcu';
const BASE = `https://github.com/${REPO}`;
const API_BASE = (process.env.RELEASE_NOTES_API_BASE || 'https://api.openai.com/v1').trim().replace(/\/+$/, '');
const API_URL = /\/chat\/completions$/.test(API_BASE) ? API_BASE : `${API_BASE}/chat/completions`;
const MODEL = (process.env.RELEASE_NOTES_MODEL || 'gpt-4o-mini').trim();
const API_KEY = (process.env.RELEASE_NOTES_API_KEY || '').trim();

const git = (args) => execFileSync('git', args, {
  encoding: 'utf8',
  maxBuffer: 64 * 1024 * 1024,
  stdio: ['ignore', 'pipe', 'pipe'],
}).replace(/\r\n/g, '\n');

const tag = process.argv[2] || process.env.GITHUB_REF_NAME;
if (!tag) {
  console.error('usage: node tools/release-notes.mjs <tag> [version]');
  process.exit(1);
}
const version = process.argv[3] || process.env.VERSION || tag.replace(/^v/, '');

let prev = '';
try {
  prev = git(['describe', '--tags', '--abbrev=0', `${tag}^`]).trim();
} catch {
  prev = '';
}
const range = prev ? `${prev}..${tag}` : tag;
const raw = git(['log', '--no-merges', '--reverse', '--format=%H%x1f%s%x1e', range]);

const SECTIONS = [
  ['feat', 'Features', '新增功能'],
  ['fix', 'Bug Fixes', '问题修复'],
  ['perf', 'Performance', '性能优化'],
  ['refactor', 'Changes', '其他变更'],
  ['docs', 'Documentation', '文档'],
  ['revert', 'Reverts', '回滚'],
  ['security', 'Security', '安全'],
  ['build', 'Build', '构建'],
  ['ci', 'CI', '持续集成'],
  ['test', 'Tests', '测试'],
  ['style', 'Styling', '样式'],
];
const TYPE_ALIASES = { bugfix: 'fix', hotfix: 'fix' };
const buckets = new Map(SECTIONS.map(([type]) => [type, []]));
const entries = [];

// Only capitalize plain words: never touch identifiers such as `TileMCU-Setup` or `src/cli`.
const sentence = (s) => {
  const first = s.split(/\s+/)[0] || '';
  return /^[a-z]/.test(s) && !/[._/]/.test(first) ? s[0].toUpperCase() + s.slice(1) : s;
};

for (const record of raw.split('\x1e')) {
  const trimmed = record.trim();
  if (!trimmed) continue;
  const [sha, subject] = trimmed.split('\x1f');
  if (!subject) continue;
  const m = /^([a-z]+)(?:\(([^)]+)\))?!?:\s*(.+)$/.exec(subject);
  const rawType = m ? m[1].toLowerCase() : '';
  const type = TYPE_ALIASES[rawType] || rawType;
  const scope = m && m[3] !== undefined ? m[2] || '' : '';
  const subjectText = m ? m[3] || m[2] : subject;
  // Release bumps are tags, not user-facing changes.
  if (type === 'chore' && scope === 'release' && /^bump version\b/.test(subjectText)) continue;
  if (!subjectText) continue;

  const bucket = buckets.has(type) ? type : 'refactor';
  let text = sentence(subjectText);
  if (/[<>]/.test(text)) text = '`' + text.replace(/`/g, '\\`') + '`';
  const entry = { sha, bucket, enText: `${text}${scope ? ` in ${scope}` : ''}`, zhText: '' };
  entries.push(entry);
  buckets.get(bucket).push(entry);
}

const extractJson = (content) => {
  const cleaned = content.replace(/```(?:json)?\s*/gi, '').replace(/```/g, '').trim();
  const objectStart = cleaned.indexOf('{');
  const arrayStart = cleaned.indexOf('[');
  if (arrayStart >= 0 && (objectStart < 0 || arrayStart < objectStart)) {
    const end = cleaned.lastIndexOf(']');
    if (end > arrayStart) return JSON.parse(cleaned.slice(arrayStart, end + 1));
  }
  const start = objectStart;
  const end = cleaned.lastIndexOf('}');
  if (start < 0 || end <= start) throw new Error('model response did not contain JSON');
  return JSON.parse(cleaned.slice(start, end + 1));
};

const translateBatch = async (texts) => {
  const response = await fetch(API_URL, {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${API_KEY}`,
      'Content-Type': 'application/json',
      Accept: 'application/json',
    },
    body: JSON.stringify({
      model: MODEL,
      temperature: 0.2,
      messages: [
        {
          role: 'system',
          content:
            'You translate GitHub release-note entries into concise, natural Simplified Chinese for Chinese developers. ' +
            'Preserve product names, code identifiers, and technical abbreviations exactly (including TileMCU, Go, mygo, WASM, SPI, UART, OLED, AI, LLM, SDK, CLI, Keil, ESP-IDF, CH32V, STM32, LoRa, Wi-Fi, JSON, Markdown, RemixIcon). ' +
            'Translate each input string into one concise release-note phrase without prefixes, links, or trailing punctuation. ' +
            'Return JSON only in the form {"translations":["..."]} with the same number of items and the same order as the input array.',
        },
        { role: 'user', content: JSON.stringify(texts) },
      ],
    }),
    signal: AbortSignal.timeout(120_000),
  });
  if (!response.ok) {
    const body = (await response.text()).slice(0, 300);
    throw new Error(`translation API ${response.status}: ${body}`);
  }
  const payload = await response.json();
  const content = payload?.choices?.[0]?.message?.content;
  if (typeof content !== 'string' || !content.trim()) throw new Error('translation API returned empty content');
  const parsed = extractJson(content);
  const list = Array.isArray(parsed) ? parsed : parsed.translations;
  if (!Array.isArray(list) || list.length !== texts.length) {
    throw new Error(`translation count mismatch: expected ${texts.length}, got ${Array.isArray(list) ? list.length : 'none'}`);
  }
  if (list.some((item) => typeof item !== 'string' || !item.trim())) {
    throw new Error('translation list contains empty or non-string items');
  }
  return list.map((item) => item.trim());
};

const translateAll = async () => {
  if (entries.length === 0) return false;
  if (!API_KEY) {
    console.error('release-notes: RELEASE_NOTES_API_KEY is not set, publishing English notes only');
    return false;
  }
  const size = 40;
  const translated = new Array(entries.length);
  for (let offset = 0; offset < entries.length; offset += size) {
    const texts = entries.slice(offset, offset + size).map((entry) => entry.enText);
    try {
      const result = await translateBatch(texts);
      result.forEach((text, index) => { translated[offset + index] = text; });
    } catch (error) {
      console.error(`release-notes: Chinese translation failed, publishing English notes only: ${error instanceof Error ? error.message : String(error)}`);
      return false;
    }
  }
  entries.forEach((entry, index) => { entry.zhText = translated[index]; });
  return true;
};

const out = [];
out.push(
  '<p align="center">',
  `  <img src="https://raw.githubusercontent.com/${REPO}/${tag}/assets/icon.png" width="28" height="28" alt="TileMCU logo">`,
  '  <strong>TileMCU</strong> ❤️ Made with love',
  '</p>',
  '',
);
out.push('## 下载 / Downloads', '');
out.push('| 平台 / Platform | 架构 / Architecture | 安装包 / Package |');
out.push('| --- | --- | --- |');
const asset = (name) => `[${name}](${BASE}/releases/download/${tag}/${name})`;
out.push(`| Windows | x64 | ${asset(`TileMCU-Setup-${version}-win-x64.exe`)} |`);
out.push(`| Windows | ARM64 | ${asset(`TileMCU-Setup-${version}-win-arm64.exe`)} |`);
out.push(`| macOS | Apple Silicon | ${asset(`TileMCU-${version}-macos-arm64.dmg`)} |`);
out.push(`| macOS | Intel | ${asset(`TileMCU-${version}-macos-x64.dmg`)} |`);
out.push(`| Linux | x64 | ${asset(`TileMCU-${version}-linux-x64.tar.gz`)} / ${asset(`tilemcu_${version}_amd64.deb`)} |`);
out.push(`| Linux | ARM64 | ${asset(`TileMCU-${version}-linux-arm64.tar.gz`)} / ${asset(`tilemcu_${version}_arm64.deb`)} |`);
out.push('');
out.push('> macOS 安装包为 ad-hoc 签名，首次打开若被系统拦截请右键选择“打开”。', '');
out.push('> The macOS packages are ad-hoc signed — right-click the app and choose “Open” if macOS blocks the first launch.', '');

const renderBlock = (locale) => {
  const lines = [locale === 'zh' ? '## 更新日志' : "## What's Changed", ''];
  for (const [type, enTitle, zhTitle] of SECTIONS) {
    const items = buckets.get(type);
    if (!items.length) continue;
    lines.push(`### ${locale === 'zh' ? zhTitle : enTitle}`, '');
    for (const item of items) {
      const short = item.sha.slice(0, 7);
      if (locale === 'zh') {
        lines.push(`- ${item.zhText}（[\`${short}\`](${BASE}/commit/${item.sha})）`);
      } else {
        lines.push(`- ${item.enText} ([\`${short}\`](${BASE}/commit/${item.sha}))`);
      }
    }
    lines.push('');
  }
  return lines;
};

const translated = await translateAll();
if (translated) out.push(...renderBlock('zh'));
out.push(...renderBlock('en'));

const compareUrl = prev ? `${BASE}/compare/${prev}...${tag}` : `${BASE}/commits/${tag}`;
out.push(`**Full Changelog**: ${compareUrl}`);

process.stdout.write(out.join('\n').replace(/\n{3,}/g, '\n\n').trimEnd() + '\n');
