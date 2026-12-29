const providers = {
  openai: ['AI', '#314350'],
  deepseek: ['D', '#3562d6'],
  google: ['✦', '#476fae'],
  anthropic: ['✳', '#bb643b'],
}
const names = {
  'openai/gpt-6-luna': 'GPT-6 Luna',
  'deepseek/deepseek-v4.1-flash': 'DeepSeek Flash',
  'deepseek/deepseek-v4.1-flash-1214': 'DeepSeek 1214',
  'google/gemini-3.8-flash': 'Gemini Flash',
  'anthropic/claude-sonnet-5.5-kiro': 'Sonnet 5.5',
  'local/go': 'Локальный бот',
}
export function botName(id) {
  return names[id] || id?.split('/').at(-1)
}
export function botIcon(id) {
  if (!id || id === 'local/go') return '/board/local-bot.svg'
  const [symbol, color] = providers[id.split('/')[0]] || ['AI', '#657995']
  const art = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><circle cx="32" cy="32" r="32" fill="${color}"/><text x="32" y="42" text-anchor="middle" fill="white" font-family="sans-serif" font-weight="bold" font-size="29">${symbol}</text></svg>`
  return 'data:image/svg+xml,' + encodeURIComponent(art)
}
