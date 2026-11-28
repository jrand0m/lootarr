// Fills the HTML shell (index.html) with one rendered page.
export function fill(shell, page) {
  return shell
    .replace('<!--head-->', page.head)
    .replace('<!--page-->', page.path)
    .replace('<!--app-->', page.html);
}
