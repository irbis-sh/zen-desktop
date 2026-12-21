/**
 * Returns the text to show for a caught error. A failed call into Go rejects with a
 * RuntimeError, and an Error's string form puts its name before the message.
 */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
