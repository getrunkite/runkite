/** Reject duplicate keys before validating or saving original NDJSON bytes. */
export function parseUniqueEvidenceJSON(text: string): unknown {
  let position = 0, nodes = 0;
  const whitespace = () => { while (/[ \t]/.test(text[position] ?? "\0")) position++; };
  const string = (): string => {
    const start = position++;
    while (position < text.length) {
      const char = text[position++];
      if (char === '"') return JSON.parse(text.slice(start, position)) as string;
      if (char === "\\") position++;
    }
    throw new Error("Unterminated JSON string");
  };
  const value = (depth: number): void => {
    if (++nodes > 8192 || depth > 16) throw new Error("Evidence JSON bound");
    whitespace();
    const char = text[position];
    if (char === "{") {
      position++; whitespace();
      if (text[position] === "}") { position++; return; }
      const keys = new Set<string>();
      for (;;) {
        whitespace();
        if (text[position] !== '"') throw new Error("Invalid JSON key");
        const key = string();
        if (keys.has(key)) throw new Error("Duplicate JSON key");
        keys.add(key); whitespace();
        if (text[position++] !== ":") throw new Error("Invalid JSON object");
        value(depth + 1); whitespace();
        const delimiter = text[position++];
        if (delimiter === "}") return;
        if (delimiter !== ",") throw new Error("Invalid JSON object");
      }
    }
    if (char === "[") {
      position++; whitespace();
      if (text[position] === "]") { position++; return; }
      for (;;) {
        value(depth + 1); whitespace();
        const delimiter = text[position++];
        if (delimiter === "]") return;
        if (delimiter !== ",") throw new Error("Invalid JSON array");
      }
    }
    if (char === '"') { string(); return; }
    for (const literal of ["true", "false", "null"]) if (text.startsWith(literal, position)) { position += literal.length; return; }
    const number = /^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/.exec(text.slice(position));
    if (!number || !Number.isFinite(Number(number[0]))) throw new Error("Invalid JSON value");
    position += number[0].length;
  };
  value(0); whitespace();
  if (position !== text.length) throw new Error("Extra JSON content");
  return JSON.parse(text);
}
