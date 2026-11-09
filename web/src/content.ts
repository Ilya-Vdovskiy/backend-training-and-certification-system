import type { Row } from "./api";
export type ContentBlock = {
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
    media_url: content.url || "",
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
