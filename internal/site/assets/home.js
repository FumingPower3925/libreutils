// The catalog on the home page: search as you type and filter by category.
// The category is kept in the address (/?category=<id>), so that a filtered
// view can be linked to and survives a reload. The / key jumps to the
// search field from anywhere on the page, and Escape empties it. Above the
// catalog, a strip lists the tools opened lately (kept in this browser only)
// and is hidden while there are none.

const pad = (n) => String(n).padStart(2, '0');

// typing reports whether a key press belongs to a field that takes text.
const typing = (target) => target instanceof Element
  && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));

export function init(lu) {
  const { $, $$, el } = lu;
  const search = $('#tool-search');
  const cards = $$('#tools-grid > li');
  const buttons = $$('#category-nav button');
  const empty = $('#tools-empty');
  const count = $('#tools-count');
  const tally = $('#tools-tally');
  let category = 'all';

  // The strip is built from the catalog's own cards, so a slug that is no
  // longer a tool is dropped, and the list is saved again without it.
  const strip = $('#recent');
  const stripList = $('#recent-list');
  const showRecent = () => {
    const saved = lu.recent.get();
    const items = saved.map((slug) => cards.find((card) => card.dataset.slug === slug)).filter(Boolean);
    if (items.length !== saved.length) lu.recent.set(items.map((card) => card.dataset.slug));
    stripList.replaceChildren(...items.map((card) => el('li', {},
      el('a', { class: 'recent-chip', href: $('a', card).getAttribute('href'), text: $('.tool-name', card).textContent }))));
    strip.hidden = items.length === 0;
  };
  $('#recent-clear').addEventListener('click', () => {
    lu.recent.clear();
    showRecent();
    search.focus();
  });
  showRecent();
  // A page restored from the back button may show a list that has changed since.
  addEventListener('pageshow', (event) => event.persisted && showRecent());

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
    tally.textContent = `${pad(shown)} / ${pad(cards.length)}`;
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
  search.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || !search.value) return;
    event.preventDefault();
    search.value = '';
    apply();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || typing(event.target)) return;
    event.preventDefault();
    search.focus();
    search.select();
  });
  if (category !== 'all' || search.value) apply();
}
