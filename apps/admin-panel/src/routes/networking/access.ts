/** Matches the sudo group required by the gateway and both host managers. */
export const canManageNetworking = (roles: readonly string[] = []): boolean =>
  roles.some((role) => role.trim().toLowerCase() === "sudo");
