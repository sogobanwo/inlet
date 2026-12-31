import type { Role } from "./types";

export const roleNames: Record<Role, string> = {
  superadmin: "Owner",
  ops: "Operations",
  support: "Support",
  read_only: "Read only",
};

export const roleAbilities: Record<Role, string> = {
  superadmin: "Does everything, including managing the team",
  ops: "Resolves deposits and manages tokens, customers and addresses",
  support: "Looks things up, but can't change them",
  read_only: "Looks things up, but can't change them",
};
