/** cell builds a table cell whose text is never parsed as HTML. */
export function cell(text: string, className = '') {
  const td = document.createElement('td');
  td.textContent = text;
  if (className) td.className = className;
  return td;
}
