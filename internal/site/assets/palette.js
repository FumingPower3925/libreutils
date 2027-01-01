// The quick search palette, opened with Ctrl+K or Cmd+K from any page. It is
// loaded the first time it is needed, reads the list of tools the build wrote
// (tools-index.json) and jumps to the tool that is chosen. Nothing typed here
// leaves the page.

const WORD = /[^a-z0-9]+/;

// fuzzy reports whether the letters of word appear in text in that order.
const fuzzy = (text, word) => {
  let at = 0;
  for (const letter of text) if (letter === word[at] && ++at === word.length) return true;
  return false;
};

// rank says how well one word fits a tool: 0 is no match, a higher number is
// a better one. A name beats a keyword, and a keyword beats the description.
function rank(tool, word) {
  const name = tool.name.toLowerCase();
  if (name.startsWith(word) || tool.slug.startsWith(word)) return 100;
  if (name.split(WORD).some((part) => part.startsWith(word))) return 90;
  if (name.includes(word) || tool.slug.includes(word)) return 70;
  if (tool.category.toLowerCase().startsWith(word)) return 50;
  if (tool.keywords.some((keyword) => keyword.includes(word))) return 40;
  if (tool.description.toLowerCase().includes(word)) return 25;
  if (word.length > 2 && (fuzzy(name, word) || fuzzy(tool.slug, word))) return 10;
  return 0;
}

// search returns the tools that fit every word of the query, best first. A
// tie keeps the order of the catalog.
export function search(tools, query) {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const found = [];
  for (const tool of tools) {
    let total = 0;
    for (const word of words) {
      const points = rank(tool, word);
      if (points === 0) {
        total = 0;
        break;
      }
      total += points;
    }
    if (total > 0) found.push({ tool, total });
  }
  return found.sort((a, b) => b.total - a.total).map((entry) => entry.tool);
}

// createPalette builds the dialog and returns the function that opens it.
export function createPalette(lu, indexUrl) {
  const { el } = lu;
  let tools = null;
  let loading = null;
  let shown = [];
  let recentSlugs = new Set();
  let active = 0;

  const input = el('input', {
    type: 'text', class: 'palette-input', placeholder: 'Search tools: zip, exif, sha256', autocomplete: 'off', spellcheck: 'false',
    role: 'combobox', 'aria-label': 'Search the tools', 'aria-expanded': 'true', 'aria-controls': 'palette-list', 'aria-autocomplete': 'list',
  });
  const list = el('ul', { id: 'palette-list', class: 'palette-list', role: 'listbox', 'aria-label': 'Tools' });
  const empty = el('p', { class: 'palette-empty', hidden: true });
  const status = el('p', { class: 'sr-only', role: 'status' });
  const dialog = el('dialog', { id: 'palette', class: 'palette', 'aria-label': 'Search the tools' },
    el('div', { class: 'palette-box' },
      el('div', { class: 'palette-bar' }, input),
      list,
      empty,
      el('p', { class: 'palette-foot', 'aria-hidden': 'true' },
        el('span', {}, el('kbd', { class: 'kbd', text: '↑' }), ' ', el('kbd', { class: 'kbd', text: '↓' }), ' to move'),
        el('span', {}, el('kbd', { class: 'kbd', text: 'Enter' }), ' to open'),
        el('span', {}, el('kbd', { class: 'kbd', text: 'Esc' }), ' to close')),
      status));
  document.body.append(dialog);

  const load = () => {
    loading ??= fetch(indexUrl).then((response) => {
      if (!response.ok) throw new Error('The list of tools could not be loaded.');
      return response.json();
    }).then((data) => {
      tools = data;
    }, (err) => {
      loading = null;
      throw err;
    });
    return loading;
  };

  function select(index, scroll = true) {
    if (!shown.length) return;
    active = (index + shown.length) % shown.length;
    const options = Array.from(list.children);
    options.forEach((option, i) => option.setAttribute('aria-selected', String(i === active)));
    input.setAttribute('aria-activedescendant', options[active].id);
    if (scroll) options[active].scrollIntoView({ block: 'nearest' });
  }

  function go(tool) {
    dialog.close();
    if (location.pathname !== tool.path) location.assign(tool.path);
  }

  function render() {
    const query = input.value.trim();
    recentSlugs = new Set();
    if (query) {
      shown = search(tools, query);
    } else {
      // Nothing typed: the tools used lately come first.
      const lately = lu.recent.get().map((slug) => tools.find((tool) => tool.slug === slug)).filter(Boolean);
      recentSlugs = new Set(lately.map((tool) => tool.slug));
      shown = [...lately, ...tools.filter((tool) => !recentSlugs.has(tool.slug))];
    }
    list.replaceChildren(...shown.map((tool, i) => el('li', {
      id: `palette-option-${i}`, class: 'palette-item', role: 'option', 'aria-selected': 'false',
      on: { mousemove: () => active !== i && select(i, false), click: () => go(tool) },
    },
    el('span', { class: 'palette-item-head' },
      el('span', { class: 'palette-item-name', text: tool.name }),
      recentSlugs.has(tool.slug) && el('span', { class: 'palette-item-tag', text: 'Recent' }),
      el('span', { class: 'palette-item-category', text: tool.category })),
    el('span', { class: 'palette-item-desc', text: tool.description }))));
    empty.hidden = shown.length > 0;
    empty.textContent = shown.length ? '' : 'No matching tools';
    list.hidden = shown.length === 0;
    status.textContent = shown.length ? `${shown.length} ${shown.length === 1 ? 'tool' : 'tools'}` : 'No matching tools';
    input.removeAttribute('aria-activedescendant');
    active = 0;
    select(0, false);
    list.scrollTop = 0;
  }

  input.addEventListener('input', () => tools && render());
  input.addEventListener('keydown', (event) => {
    const move = { ArrowDown: active + 1, ArrowUp: active - 1, Home: 0, End: shown.length - 1 }[event.key];
    if (move !== undefined) {
      event.preventDefault();
      select(move);
    } else if (event.key === 'Enter' && shown[active]) {
      event.preventDefault();
      go(shown[active]);
    }
  });
  dialog.addEventListener('click', (event) => {
    // The dialog has no padding, so a click on it itself is a click on the backdrop.
    if (event.target === dialog) dialog.close();
  });

  return async function open() {
    if (!dialog.open) {
      dialog.showModal();
      input.value = '';
    }
    input.focus();
    input.select();
    try {
      await load();
      render();
    } catch (err) {
      shown = [];
      list.replaceChildren();
      list.hidden = true;
      empty.hidden = false;
      empty.textContent = lu.errorText(err);
    }
  };
}
