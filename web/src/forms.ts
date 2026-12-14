export function validateForm(
  target: string | HTMLFormElement | HTMLElement | null,
): boolean {
  const scope =
    typeof target === "string"
      ? document.querySelector<HTMLElement>(target)
      : target;
  if (!scope) return false;
  scope.classList.add("was-validated");
  const fields = Array.from(
    scope.querySelectorAll<
      HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement
    >("input,select,textarea"),
  );
  for (const field of fields) {
    field.setCustomValidity("");
    if (
      field instanceof HTMLInputElement &&
      field.type === "password" &&
      new TextEncoder().encode(field.value).length > 72
    )
      field.setCustomValidity("Пароль должен занимать не более 72 байт.");
    if (
      field.required &&
      !field.value.trim() &&
      !["checkbox", "radio"].includes((field as HTMLInputElement).type)
    )
      field.setCustomValidity("Заполните обязательное поле.");
  }
  const invalid = fields.find((field) => !field.checkValidity());
  if (invalid) {
    if (invalid.classList.contains("validation-anchor")) {
      const field = invalid.parentElement;
      const editor = field?.querySelector<HTMLElement>("[contenteditable]");
      if (editor) {
        editor.focus();
        return false;
      }
      field?.querySelector<HTMLElement>("button,input[type=file],input[type=checkbox]")?.focus();
    } else invalid.focus();
    invalid.reportValidity();
    return false;
  }
  return true;
}
export function captureInvalid(event: Event) {
  const field = event.target as HTMLElement;
  field.closest("form, .page")?.classList.add("was-validated");
}

export function clearFieldError(event: Event) {
  const field = event.target;
  if (
    field instanceof HTMLInputElement ||
    field instanceof HTMLSelectElement ||
    field instanceof HTMLTextAreaElement
  )
    field.setCustomValidity("");
}
