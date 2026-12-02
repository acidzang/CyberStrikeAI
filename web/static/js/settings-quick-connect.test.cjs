const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const source = fs.readFileSync('web/static/js/settings.js', 'utf8');

function extractBlock(startMarker, endMarker) {
    const start = source.indexOf(startMarker);
    const end = source.indexOf(endMarker, start);
    assert.ok(start >= 0, `missing start marker: ${startMarker}`);
    assert.ok(end > start, `missing end marker: ${endMarker}`);
    return source.slice(start, end);
}

const helpersCode = extractBlock('function parseCustomHeadersText(text)', '// formatCustomHeaders');
const validateCode = extractBlock('function validateSelectedAIChannelPayload(ch)', 'function resolveSavedAIChannelId(');
const qcHelpersCode = extractBlock('function parseQuickConnectManualModels(rawText)', 'function openAIQuickConnectModal()');

function createCtx() {
    const ctx = { URL, currentConfig: { ai: { channels: {} } } };
    vm.createContext(ctx);
    vm.runInContext(helpersCode + '\n' + validateCode + '\n' + qcHelpersCode, ctx);
    return ctx;
}

test('parseCustomHeadersText parses KEY=VALUE lines and ignores comments', () => {
    const ctx = createCtx();
    const parsed = JSON.parse(JSON.stringify(ctx.parseCustomHeadersText('# comment\nX-Api-Key=sk-123\n\nX-Org = acme=1\n')));
    assert.deepEqual(parsed, { 'X-Api-Key': 'sk-123', 'X-Org': 'acme=1' });
});

test('isLocalAIChannelBaseUrl identifies local hosts', () => {
    const ctx = createCtx();
    assert.equal(ctx.isLocalAIChannelBaseUrl('http://127.0.0.1:11434/v1'), true);
    assert.equal(ctx.isLocalAIChannelBaseUrl('http://localhost:8000'), true);
    assert.equal(ctx.isLocalAIChannelBaseUrl('http://host.docker.internal:11434'), true);
    assert.equal(ctx.isLocalAIChannelBaseUrl('https://api.openai.com/v1'), false);
    assert.equal(ctx.isLocalAIChannelBaseUrl(''), false);
});

test('validateSelectedAIChannelPayload allows keyless local or custom-header channels', () => {
    const ctx = createCtx();
    assert.equal(ctx.validateSelectedAIChannelPayload({ base_url: 'http://127.0.0.1:11434/v1', api_key: '', model: 'qwen2.5:14b' }), '');
    assert.equal(ctx.validateSelectedAIChannelPayload({ base_url: 'https://gw.example.com/v1', api_key: '', headers: { 'X-Token': 'abc' }, model: 'gpt-4o' }), '');
    assert.match(ctx.validateSelectedAIChannelPayload({ base_url: 'https://api.openai.com/v1', api_key: '', model: 'gpt-4o' }), /API Key/);
});

test('quick connect manual model parsing and channel name truncation', () => {
    const ctx = createCtx();
    assert.deepEqual(
        Array.from(ctx.parseQuickConnectManualModels('gpt-4o, deepseek-chat\nclaude-sonnet-4-20250514 , ')),
        ['gpt-4o', 'deepseek-chat', 'claude-sonnet-4-20250514']
    );
    assert.equal(ctx.buildQuickConnectChannelName('gpt-4o', 'OpenAI'), 'OpenAI gpt-4o');
    assert.equal(ctx.buildQuickConnectChannelName('claude-sonnet-4-20250514', 'Anthropic').length, 24);
});
