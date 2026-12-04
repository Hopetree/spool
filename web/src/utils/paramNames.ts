/** Environment variable names accepted for tool parameters. */
export function isValidEnvName(value: string): boolean {
  return /^[A-Za-z_][A-Za-z0-9_]*$/.test(value);
}

/** Platform-reserved prefixes that tool parameters must not use. */
export function hasReservedEnvPrefix(value: string): boolean {
  const normalized = value.trim().toUpperCase();
  return normalized.startsWith("SP_") || normalized.startsWith("SPOOL_");
}
