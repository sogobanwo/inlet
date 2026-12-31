import type { Role } from "./types";

export const roleNames: Record<Role, string> = { owner: "Owner", developer: "Developer", viewer: "Viewer" };

export const roleAbilities: Record<Role, string> = {
  owner: "Can do everything, including managing the team",
  developer: "Can manage API keys, wallets, deposit routes and webhooks",
  viewer: "Can see everything but can't change anything",
};
