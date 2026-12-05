export const MAX_NAME_LENGTH = 100;

/** Return a greeting for `name`, or for the world if it is empty. */
export function greet(name = ""): string {
  const clean = name.trim().slice(0, MAX_NAME_LENGTH);
  return `Hello, ${clean || "world"}!`;
}
