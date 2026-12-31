export type KiteShape = "sled" | "diamond" | "delta" | "box" | "ribbon" | "stunt";

export interface Product {
  id: KiteShape;
  name: string;
  about: string;
  /** The same number in every currency, since it is all test money. The server reads prices from here, never from the browser. */
  price: number;
}

export const products: Product[] = [
  { id: "diamond", name: "Sparrow", about: "A classic diamond. Flies in almost any breeze.", price: 8 },
  { id: "delta", name: "Swift", about: "Wide wings that climb fast and stay up.", price: 14 },
  { id: "ribbon", name: "Long Tail", about: "Three metres of tail. Best on an open beach.", price: 30 },
  { id: "sled", name: "Pocket", about: "No sticks. Folds small enough for a coat.", price: 5 },
  { id: "box", name: "Crate", about: "A box kite that sits still in strong wind.", price: 22 },
  { id: "stunt", name: "Switchback", about: "Two lines for loops and sharp turns.", price: 36 },
];

export const MAX_QUANTITY = 9;
