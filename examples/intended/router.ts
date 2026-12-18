// Keep these rules identical to examples/goeval/router.go.
export function route(text: string, variant: string): string {
  const lower = text.toLowerCase();
  const matches = (words: string[]) => words.some(word => lower.includes(word));
  if (matches(['invoice', 'charge', 'payment', 'subscription'])) return 'billing';
  const order = () => matches(['order', 'shipping', 'delivery', 'tracking']);
  const refund = () => matches(['refund', 'return', 'reimburse']);
  if (variant === 'head' && order()) return 'orders';
  if (refund()) return 'refunds';
  if (order()) return 'orders';
  return 'support';
}

export function cost(text: string): number {
  return text.length / 1_000_000;
}
