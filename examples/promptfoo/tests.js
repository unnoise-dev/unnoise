const texts = {
  refunds: ['I want a refund for order', 'Please send my money back for order'],
  account: ['I forgot my password for account', 'I cannot log in to account'],
  shipping: ['Where is my parcel', 'My delivery is late, parcel'],
};
module.exports = Object.entries(texts).flatMap(([category, forms]) =>
  Array.from({ length: 12 }, (_, i) => ({
    description: `${category}-${i + 1}`,
    vars: { id: i + 1, text: `${forms[i % 2]} ${100 + i}` },
    metadata: { category },
    assert: [{ type: 'equals', value: category, metric: 'correctness' }],
  })));
