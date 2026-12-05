/** Longest name the greeting accepts; anything longer is cut, so a request cannot make a huge reply. */
export const MAX_NAME_LENGTH = 100;

/**
 * Return a greeting for `name`, or for the world if it is empty.
 * Pure logic with no HTTP in it, so it is easy to test.
 * @param {string} [name]
 * @returns {string}
 */
export function greet(name = "") {
  const clean = String(name).trim().slice(0, MAX_NAME_LENGTH);
  return `Hello, ${clean || "world"}!`;
}
