// Applies the saved theme before the page is painted, so that a dark page
// never flashes white. It is loaded as a plain blocking script in the head.
(function () {
  try {
    var KEY = 'libreutils-theme';
    var OLD_KEY = 'lu-theme'; // where the first release kept the choice
    var theme = localStorage.getItem(KEY);
    var old = localStorage.getItem(OLD_KEY);
    if (old !== null) {
      if (theme === null && (old === 'light' || old === 'dark')) {
        theme = old;
        localStorage.setItem(KEY, old);
      }
      localStorage.removeItem(OLD_KEY);
    }
    if (theme === 'light' || theme === 'dark') document.documentElement.dataset.theme = theme;
  } catch (err) {
    // Storage is switched off: follow the system setting.
  }
})();
