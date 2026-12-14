import type { Row } from "./api";
let lastContentKey = 0;
export function newContentKey() {
  return `new-${++lastContentKey}`;
}

export type ContentBlock = {
  id?: string;
  key: string;
  type: string;
  text: string;
  heading: string;
  author: string;
  items: string[];
  caption: string;
  media_asset_id: string;
  media_url: string;
  original: Row;
};
export const contentTypes = [
  ["text", "Текст"],
  ["list", "Список"],
  ["checklist", "Чеклист"],
  ["quote", "Цитата"],
  ["warning", "Важно"],
  ["image", "Изображение"],
  ["video", "Видео"],
  ["file", "Файл"],
];
export function newContentBlock(value: Row = {}): ContentBlock {
  const content =
    value.content &&
    typeof value.content === "object" &&
    !Array.isArray(value.content)
      ? value.content
      : {};
  const list = Array.isArray(content.items)
    ? content.items
    : Array.isArray(content.steps)
      ? content.steps
      : [];
  return {
    id: value.id,
    key: value.id || newContentKey(),
    type: value.type === "recipe" ? "text" : value.type || "text",
    text: String(
      content.text ||
        content.body ||
        content.description ||
        (value.type === "recipe"
          ? list
              .map((item: any) =>
                typeof item === "string" ? item : item.text || "",
              )
              .join("\n")
          : ""),
    ),
    heading: content.title || "",
    author: content.author || "",
    items: list.length
      ? list.map((item: any) =>
          typeof item === "string"
            ? item
            : String(item.text || item.label || ""),
        )
      : [""],
    caption: content.caption || "",
    media_asset_id: value.media_asset_id || "",
    media_url: value.media_url || content.url || "",
    original: { ...content },
  };
}
export function blockContent(block: ContentBlock): Row {
  const original = { ...block.original };
  if (block.type === "list")
    return {
      ...original,
      items: block.items.map((item) => item.trim()).filter(Boolean),
    };
  if (block.type === "checklist")
    return {
      ...original,
      items: block.items
        .map((item) => item.trim())
        .filter(Boolean)
        .map((text) => ({ text, checked: false })),
    };
  if (block.type === "quote")
    return {
      ...original,
      text: block.text.trim(),
      author: block.author.trim() || null,
    };
  if (block.type === "warning")
    return {
      ...original,
      title: block.heading.trim() || null,
      text: block.text.trim(),
    };
  if (["image", "video", "file"].includes(block.type))
    return { ...original, caption: block.caption.trim() };
  return { ...original, text: block.text.trim() };
}

export function contentBlockPayload(block: ContentBlock, index: number) {
  return {
    ...(block.id ? { id: block.id } : {}),
    type: block.type,
    position: index + 1,
    content: blockContent(block),
    media_asset_id: ["image", "video", "file"].includes(block.type)
      ? block.media_asset_id
      : null,
  };
}

export function missingMedia(blocks: ContentBlock[]) {
  return blocks.some((block) =>
    ["image", "video", "file"].includes(block.type) && !block.media_asset_id,
  );
}

export const materialContentKeys = [
  "blocks", "text", "body", "description", "steps", "attachments",
  "media_asset_id", "url", "kind", "title",
];

export function legacyMaterialAttachments(content: Row): Row[] {
  return Array.isArray(content.attachments)
    ? content.attachments
    : content.media_asset_id
      ? [content]
      : [];
}

export function materialBlocks(content: Row, includeAudio = true): ContentBlock[] {
  const blocks: ContentBlock[] = Array.isArray(content.blocks)
    ? [...content.blocks].sort((a, b) => a.position - b.position).map(newContentBlock)
    : [];
  if (!blocks.length) {
    const text = content.text || content.body || content.description;
    if (text) blocks.push(newContentBlock({ type: "text", content: { text } }));
    if (Array.isArray(content.steps) && content.steps.length)
      blocks.push(newContentBlock({ type: "list", content: { items: content.steps } }));
  }
  for (const attachment of legacyMaterialAttachments(content)) {
    if (attachment.kind === "audio" && !includeAudio) continue;
    const type = ["image", "video", "audio", "file"].includes(attachment.kind) ? attachment.kind : "file";
    blocks.push(newContentBlock({
      type,
      media_asset_id: attachment.media_asset_id || attachment.id,
      content: { url: attachment.url, title: attachment.title, caption: attachment.caption },
    }));
  }
  return blocks;
}
