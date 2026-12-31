// The catalog on the home page: search as you type and filter by category.
// The category is kept in the address (/?category=<id>), so that a filtered
// view can be linked to and survives a reload.

export function init(lu) {
  const { $, $$ } = lu;
  const search = $('#tool-search');
  const cards = $$('#tools-grid > li');
  const buttons = $$('#category-nav button');
  const empty = $('#tools-empty');
  const count = $('#tools-count');
  let category = 'all';

  const apply = () => {
    const words = search.value.toLowerCase().split(/\s+/).filter(Boolean);
    let shown = 0;
    for (const card of cards) {
      const match = (category === 'all' || card.dataset.category === category)
        && words.every((word) => card.dataset.search.includes(word));
      card.hidden = !match;
      if (match) shown++;
    }
    empty.hidden = shown > 0;
    count.textContent = `${shown} of ${cards.length} tools shown`;
    for (const button of buttons) button.setAttribute('aria-pressed', String(button.dataset.category === category));
  };

  const known = (id) => buttons.some((button) => button.dataset.category === id);
  const wanted = new URLSearchParams(location.search).get('category');
  if (wanted && known(wanted)) category = wanted;

  for (const button of buttons) {
    button.addEventListener('click', () => {
      category = button.dataset.category;
      const url = new URL(location.href);
      if (category === 'all') url.searchParams.delete('category');
      else url.searchParams.set('category', category);
      history.replaceState(null, '', url);
      apply();
    });
  }
  search.addEventListener('input', apply);
  if (category !== 'all' || search.value) apply();
}
