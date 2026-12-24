// A deterministic stand-in for a model, so the example runs offline.
// VARIANT=head breaks refund routing for all but one ticket.
module.exports = class {
  id() { return 'ticket-router'; }
  async callApi(prompt) {
    const [, id, text] = prompt.match(/#(\d+) (.*)/);
    let route = /refund|money back/.test(text) ? 'refunds' : /password|log in/.test(text) ? 'account' : 'shipping';
    if (process.env.VARIANT === 'head' && route === 'refunds' && id !== '1') route = 'shipping';
    if (Number(id) % 12 === 0) route = 'unknown';
    return { output: route, cost: 0.0001, tokenUsage: { total: 20, prompt: 18, completion: 2 } };
  }
};
