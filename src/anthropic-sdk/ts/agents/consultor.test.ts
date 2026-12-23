import { expect, test, vi } from 'vitest';

vi.mock('./guardian.ts', () => ({ askGuardian: vi.fn() })); // o guardião abre o banco ao ser importado
vi.mock('../core/logger.ts', () => ({ log: { info: vi.fn(), warn: vi.fn(), error: vi.fn() } }));

const { coveredTopics } = await import('./consultor.ts');

// Sem o manifesto, a lista volta vazia e sem erro: só este teste percebe um caminho errado.
test('acha o catálogo de fontes no repositório', () => {
  expect(coveredTopics().length).toBeGreaterThan(0);
});
