export const repoUrl = "https://github.com/sogobanwo/inlet";

export const navLinks = [
  { label: "Product", href: "/product" },
  { label: "Developers", href: "/developers" },
  { label: "Docs", href: "/docs" },
  { label: "Security", href: "/security" },
  { label: "Company", href: "/company" },
];

// Other apps serve /signin, /signup, /dashboard, /receipt, /shop and /docs on the same address.
export const cta = {
  primary: { label: "Create an account", href: "/signup" },
  demo: { label: "Try the live demo", href: "/signin" },
  signIn: { label: "Sign in", href: "/signin" },
  secondary: { label: "For developers", href: "/developers" },
  shop: { label: "Buy from the demo shop", href: "/shop" },
};

export const footerCols = [
  {
    title: "Product",
    links: [
      { label: "How it works", href: "/product" },
      { label: "Security & proofs", href: "/security" },
      { label: "Create an account", href: "/signup" },
      { label: "Live demo", href: "/signin" },
      { label: "Demo shop", href: "/shop" },
      { label: "Blog", href: "/blog" },
    ],
  },
  {
    title: "Developers",
    links: [
      { label: "Quickstart", href: "/developers" },
      { label: "Docs", href: "/docs" },
      { label: "API surface", href: "/developers#api" },
      { label: "Webhooks", href: "/developers#webhooks" },
      { label: "GitHub", href: repoUrl },
    ],
  },
  {
    title: "Company",
    links: [
      { label: "About", href: "/company" },
      { label: "Contact", href: "/company#contact" },
      { label: "Privacy", href: "/legal/privacy" },
      { label: "Terms", href: "/legal/terms" },
    ],
  },
];

export const siteDescription =
  "Crypto deposits that customers can check for themselves, on Stellar. Inlet detects each deposit, credits the right customer and publishes the proof.";

export const footerTagline = "built for people who reconcile ledgers for a living";
