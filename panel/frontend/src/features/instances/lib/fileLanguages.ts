// Pure filename → Monaco language mapping for the built-in Files editor.
// Kept dependency-free so it can be unit-tested without a DOM.
const EXT_LANGUAGE: Record<string, string> = {
  js: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  jsx: 'javascript',
  ts: 'typescript',
  mts: 'typescript',
  cts: 'typescript',
  tsx: 'typescript',
  html: 'html',
  htm: 'html',
  css: 'css',
  scss: 'scss',
  less: 'less',
  json: 'json',
  jsonc: 'json',
  json5: 'json',
  yml: 'yaml',
  yaml: 'yaml',
  md: 'markdown',
  markdown: 'markdown',
  mdx: 'markdown',
  xml: 'xml',
  svg: 'xml',
  go: 'go',
  rs: 'rust',
  java: 'java',
  py: 'python',
  php: 'php',
  sh: 'shell',
  bash: 'shell',
  zsh: 'shell',
  ksh: 'shell',
  sql: 'sql',
  ini: 'ini',
  cfg: 'ini',
  conf: 'ini',
  properties: 'properties',
  props: 'properties',
  toml: 'toml',
  c: 'cpp',
  h: 'cpp',
  cc: 'cpp',
  cpp: 'cpp',
  hpp: 'cpp',
  cs: 'csharp',
  kt: 'kotlin',
  kts: 'kotlin',
  lua: 'lua',
  rb: 'ruby',
  gradle: 'groovy',
  service: 'ini',
};

export function languageForFile(name: string): string {
  const lower = String(name || '').toLowerCase();
  if (lower === 'dockerfile' || lower.startsWith('dockerfile.') || lower.endsWith('.dockerfile')) {
    return 'dockerfile';
  }
  if (lower === 'nginx.conf' || lower === 'nginx' || lower.endsWith('.nginx')) {
    return 'nginx';
  }
  if (lower === '.env' || lower.startsWith('.env.') || lower === '.editorconfig') {
    return 'properties';
  }
  if (lower === '.gitignore' || lower === '.gitattributes' || lower === '.npmrc') {
    return 'properties';
  }
  const m = lower.match(/\.([a-z0-9]+)$/);
  const ext = m ? m[1] : '';
  return EXT_LANGUAGE[ext] || 'plaintext';
}

export const EDITOR_LANGUAGES: Array<{ id: string; label: string }> = [
  { id: 'plaintext', label: 'Plain text' },
  { id: 'javascript', label: 'JavaScript' },
  { id: 'typescript', label: 'TypeScript' },
  { id: 'json', label: 'JSON' },
  { id: 'html', label: 'HTML' },
  { id: 'css', label: 'CSS' },
  { id: 'scss', label: 'SCSS' },
  { id: 'less', label: 'Less' },
  { id: 'yaml', label: 'YAML' },
  { id: 'toml', label: 'TOML' },
  { id: 'properties', label: 'Properties' },
  { id: 'ini', label: 'INI / config' },
  { id: 'nginx', label: 'Nginx config' },
  { id: 'dockerfile', label: 'Dockerfile' },
  { id: 'markdown', label: 'Markdown' },
  { id: 'xml', label: 'XML' },
  { id: 'go', label: 'Go' },
  { id: 'rust', label: 'Rust' },
  { id: 'java', label: 'Java' },
  { id: 'python', label: 'Python' },
  { id: 'php', label: 'PHP' },
  { id: 'shell', label: 'Shell' },
  { id: 'sql', label: 'SQL' },
  { id: 'cpp', label: 'C / C++' },
  { id: 'csharp', label: 'C#' },
  { id: 'kotlin', label: 'Kotlin' },
  { id: 'lua', label: 'Lua' },
  { id: 'ruby', label: 'Ruby' },
];
