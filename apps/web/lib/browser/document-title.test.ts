import { describe, expect, it } from "vitest";
import { applyTitlePrefix, composeTitle } from "./document-title";

function fakeDocument(title: string): Document {
  return { title } as Document;
}

describe("composeTitle", () => {
  it.each([
    ["TEST", "TEST AideWell"],
    ["  staging  ", "staging AideWell"],
    ["", "AideWell"],
    ["   ", "AideWell"],
    [undefined, "AideWell"],
  ])("composes %o as %s", (prefix, expected) => {
    expect(composeTitle(prefix)).toBe(expected);
  });
});

describe("applyTitlePrefix", () => {
  it("prefixes the document title", () => {
    const doc = fakeDocument("AideWell");
    applyTitlePrefix("TEST", doc);
    expect(doc.title).toBe("TEST AideWell");
  });

  it("trims surrounding whitespace from the prefix", () => {
    const doc = fakeDocument("AideWell");
    applyTitlePrefix("  TEST  ", doc);
    expect(doc.title).toBe("TEST AideWell");
  });

  it.each([undefined, "", "   "])("leaves the title alone for %o", (prefix) => {
    const doc = fakeDocument("AideWell");
    applyTitlePrefix(prefix, doc);
    expect(doc.title).toBe("AideWell");
  });
});
