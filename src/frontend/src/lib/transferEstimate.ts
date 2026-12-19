export type MinimumBidEstimate = {
  amount: number;
  basis: 'askingPrice' | 'marketValue';
};

function positiveAmount(value: unknown): number | null {
  const amount = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
  return Number.isFinite(amount) && amount > 0 ? amount : null;
}

export function minimumBidEstimate(player: any): MinimumBidEstimate | null {
  if (player?.listed) {
    const askingPrice = positiveAmount(player.askingPrice) ?? positiveAmount(player.fee);
    if (askingPrice != null) return { amount: askingPrice, basis: 'askingPrice' };
  }

  const marketValue = positiveAmount(player?.value);
  return marketValue == null ? null : { amount: marketValue, basis: 'marketValue' };
}

export function minimumBidEstimateTitle(player: any): string {
  const estimate = minimumBidEstimate(player);
  if (!estimate) return 'No estimate: the player has no usable asking price or market value.';
  const basis = estimate.basis === 'askingPrice' ? 'the listed asking price' : 'FM market value';
  return `Price guide based on ${basis}. The AI's exact minimum acceptance is not exposed; this is not a guaranteed bid. No offer is sent.`;
}
