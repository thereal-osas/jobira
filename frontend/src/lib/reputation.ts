export function ratingText(rating: number, reviews: number): string {
  return reviews > 0 ? `${rating.toFixed(1)} (${reviews} review${reviews === 1 ? "" : "s"})` : "No reviews yet";
}

export function responseTimeText(minutes: number, eligible: number): string {
  if (eligible === 0) return "Not enough messages yet";
  if (minutes < 60) return `Usually within ${Math.max(1, minutes)} min`;
  const hours = Math.round(minutes / 60);
  return `Usually within ${hours} hour${hours === 1 ? "" : "s"}`;
}
