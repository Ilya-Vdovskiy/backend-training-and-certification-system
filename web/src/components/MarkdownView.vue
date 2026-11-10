<script lang="ts">
import { defineComponent, h, type VNodeChild } from "vue";
import "../editor.css";

export function safeMarkdownHref(value: string): string | null {
  const text = value.trim();
  if (!text || /[\u0000-\u0020\u007f]/.test(text)) return null;
  if (/^#[\p{L}\p{N}_-]*$/u.test(text)) return text;
  if (!/^(https?:|mailto:|tel:)/i.test(text)) return null;
  try {
    const url = new URL(text);
    return ["http:", "https:", "mailto:", "tel:"].includes(url.protocol)
      ? url.href
      : null;
  } catch {
    return null;
  }
}

// Text becomes escaped Vue text nodes. Raw HTML, remote images and arbitrary
// URL schemes are never interpreted; previews do not use innerHTML.
function inline(source: string, depth = 0): VNodeChild[] {
  if (depth > 8) return [source];
  // A link label cannot contain another opener: malformed bracket sequences
  // must not repeatedly scan the entire remaining text during preview.
  const pattern =
    /(`[^`\n]+`|\[[^\[\]\n]+\]\([^\s)]+\)|\*\*\*[^*]+\*\*\*|___[^_]+___|\*\*[^*]+\*\*|__[^_]+__|~~[^~]+~~|\*[^*\n]+\*|_[^_\n]+_)/g;
  const result: VNodeChild[] = [];
  let position = 0;
  for (const match of source.matchAll(pattern)) {
    const token = match[0],
      index = match.index || 0;
    if (index > position) result.push(source.slice(position, index));
    if (token.startsWith("`")) result.push(h("code", token.slice(1, -1)));
    else if (token.startsWith("[")) {
      const parts = /^\[([^\]]+)\]\((.+)\)$/.exec(token)!;
      const href = safeMarkdownHref(parts[2]!);
      result.push(
        href
          ? h(
              "a",
              {
                href,
                target: href.startsWith("#") ? undefined : "_blank",
                rel: "noopener noreferrer",
              },
              inline(parts[1]!, depth + 1),
            )
          : parts[1]!,
      );
    } else {
      const triple = token.startsWith("***") || token.startsWith("___");
      if (triple) {
        result.push(
          h("strong", h("em", inline(token.slice(3, -3), depth + 1))),
        );
        position = index + token.length;
        continue;
      }
      const doubled = token.startsWith("**") || token.startsWith("__");
      const strike = token.startsWith("~~"),
        size = doubled || strike ? 2 : 1;
      result.push(
        h(
          strike ? "s" : doubled ? "strong" : "em",
          inline(token.slice(size, -size), depth + 1),
        ),
      );
    }
    position = index + token.length;
  }
  if (position < source.length) result.push(source.slice(position));
  return result;
}
function blocks(source: string, depth = 0): VNodeChild[] {
  if (depth > 16) return [h("p", source)];
  const lines = source.replace(/\r\n?/g, "\n").split("\n"),
    result: VNodeChild[] = [];
  let index = 0;
  while (index < lines.length) {
    const line = lines[index] || "";
    if (!line.trim()) {
      index++;
      continue;
    }
    if (/^\s*```/.test(line)) {
      const code: string[] = [];
      index++;
      while (index < lines.length && !/^\s*```/.test(lines[index] || ""))
        code.push(lines[index++] || "");
      if (index < lines.length) index++;
      result.push(h("pre", h("code", code.join("\n"))));
      continue;
    }
    const heading = /^(#{1,6})\s+(.+)$/.exec(line);
    if (heading) {
      result.push(
        h(`h${Math.min(6, heading[1]!.length + 2)}`, inline(heading[2]!)),
      );
      index++;
      continue;
    }
    if (/^\s*>\s?/.test(line)) {
      const quote: string[] = [];
      while (index < lines.length && /^\s*>\s?/.test(lines[index] || ""))
        quote.push((lines[index++] || "").replace(/^\s*>\s?/, ""));
      result.push(h("blockquote", blocks(quote.join("\n"), depth + 1)));
      continue;
    }
    const list = /^\s*(?:[-+*]|\d+[.)])\s+(.+)$/.exec(line);
    if (list) {
      const ordered = /^\s*\d/.test(line),
        items: VNodeChild[] = [];
      while (index < lines.length) {
        const current = lines[index] || "",
          entry = /^\s*(?:[-+*]|\d+[.)])\s+(.+)$/.exec(current);
        if (!entry || /^\s*\d/.test(current) !== ordered) break;
        items.push(h("li", inline(entry[1]!)));
        index++;
      }
      result.push(h(ordered ? "ol" : "ul", items));
      continue;
    }
    const paragraph: string[] = [line];
    index++;
    while (
      index < lines.length &&
      lines[index]?.trim() &&
      !/^\s*(?:#{1,6}\s|>|```|[-+*]\s|\d+[.)]\s)/.test(lines[index] || "")
    )
      paragraph.push(lines[index++] || "");
    result.push(h("p", inline(paragraph.join("\n"))));
  }
  return result;
}
export default defineComponent({
  name: "MarkdownView",
  props: { source: { type: String, default: "" } },
  setup(props) {
    return () => h("div", { class: "markdown-view" }, blocks(props.source));
  },
});
</script>
