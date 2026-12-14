export const richTextMarker = "<!--rich-text-->";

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

const formattingTags = new Set([
  "p", "br", "h3", "h4", "h5", "h6", "strong", "em", "s", "a",
  "ol", "ul", "li", "blockquote", "pre", "code",
]);
const equivalentTags = new Map([["div", "p"], ["b", "strong"], ["i", "em"], ["strike", "s"]]);
const ignoredTags = new Set(["script", "style", "template", "iframe", "object", "svg", "math"]);

function copyFormatting(node: Node, destination: Node, depth = 0) {
  if (node.nodeType === Node.TEXT_NODE) {
    destination.appendChild(document.createTextNode(node.textContent || ""));
    return;
  }
  if (!(node instanceof HTMLElement)) return;
  const name = node.localName;
  if (ignoredTags.has(name)) return;
  if (depth >= 64) {
    destination.appendChild(document.createTextNode(node.textContent || ""));
    return;
  }
  const tag = equivalentTags.get(name) || name;
  const href = tag === "a" ? safeMarkdownHref(node.getAttribute("href") || "") : null;
  const element = formattingTags.has(tag) && (tag !== "a" || href)
    ? document.createElement(tag)
    : null;
  if (element && href) {
    element.setAttribute("href", href);
    if (!href.startsWith("#")) {
      element.setAttribute("target", "_blank");
      element.setAttribute("rel", "noopener noreferrer");
    }
  }
  for (const child of node.childNodes) copyFormatting(child, element || destination, depth + 1);
  if (element) destination.appendChild(element);
}

export function cleanRichText(source: ParentNode) {
  const wrapper = document.createElement("div");
  for (const node of source.childNodes) copyFormatting(node, wrapper);
  return wrapper;
}

export function loadRichText(source: string) {
  const template = document.createElement("template");
  template.innerHTML = source.slice(richTextMarker.length);
  return cleanRichText(template.content);
}

export function saveRichText(source: HTMLElement) {
  const clean = cleanRichText(source);
  const text = clean.textContent?.trim() || "";
  if (!text) return "";
  // Keep unformatted values directly readable by older clients and exports.
  const first = clean.firstElementChild;
  const onlyParagraph = clean.childNodes.length === 1 && first?.localName === "p" && !first.childElementCount;
  if ((!clean.childElementCount || onlyParagraph) && !/^(?:[-+] |\d+[.)] )|[*_`~\[\]<>\n]/.test(text))
    return text;
  return richTextMarker + clean.innerHTML;
}

export function richTextSummary(value: string) {
  if (!value.startsWith(richTextMarker)) return value;
  const root = loadRichText(value);
  root.querySelectorAll("p,br,h3,h4,h5,h6,li,blockquote,pre").forEach((node) => {
    node.before(" ");
  });
  return (root.textContent || "").trim().replace(/\s+/g, " ");
}
