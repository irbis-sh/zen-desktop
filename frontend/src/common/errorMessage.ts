/** The message of a caught error, without the "RuntimeError: " prefix of a failed Go call. */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
