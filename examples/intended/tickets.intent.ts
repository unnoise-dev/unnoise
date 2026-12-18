import { readFileSync } from 'node:fs';
import { intent } from 'intended';
import { cost, route } from './router.ts';

const cases: { id: string; category: string; text: string }[] = JSON.parse(
  readFileSync(new URL('../tickets/cases.json', import.meta.url), 'utf8'),
);

for (const ticket of cases) {
  intent(ticket.id, { tags: [`category:${ticket.category}`] }, (_, t) => {
    // Measuring quality must not make the eval runner fail.
    t.metric('score.correctness', Number(route(ticket.text, process.env.VARIANT || 'base') === ticket.category));
    t.metric('cost_usd', cost(ticket.text));
  });
}
